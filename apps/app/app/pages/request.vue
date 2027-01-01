<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { ApiError } from '@burnlink/api-client'

const { t, locale } = useI18n()
const localePath = useLocalePath()
const router = useRouter()

// Both languages share one page instance, so a language switch keeps an opened reply.
definePageMeta({ key: 'request' })

useHead({
  title: () => t('request.title'),
  meta: [{ name: 'robots', content: 'noindex, nofollow' }],
})

const supported = hasWebCrypto()

const config = ref<SecretConfig | null>(null)
const lifetime = ref('')
const creating = ref(false)
const errorKey = ref('')

interface Row {
  record: RequestRecord
  busy: boolean
  state: ReplyState | ''
  errorKey: string
  copyState: '' | 'copied' | 'failed'
}
const rows = ref<Row[]>([])
const loaded = ref(false)

// The replies opened on this page. They are held in memory only and shown until the page is left.
interface Opened {
  id: string
  content: Content
  downloadUrl: string
}
const opened = ref<Opened[]>([])
const leftKey = ref('')
const repliesRegion = ref<HTMLElement | null>(null)

// The ids by which the focus finds a control. "Check for a reply" and "Open reply" replace each other
// and share one.
const linkId = (id: string) => `request-${id}`
const actionId = (id: string) => `request-action-${id}`
const errorId = 'request-error'

function toRow(record: RequestRecord): Row {
  return { record, busy: false, state: '', errorKey: '', copyState: '' }
}

onMounted(async () => {
  window.addEventListener('pagehide', onPageHide)
  window.addEventListener('pageshow', onPageShow)
  // IndexedDB and the limits of the server do not wait for each other.
  void (async () => {
    try {
      config.value = await getConfig(await apiClient())
      lifetime.value = String(config.value.lifetime.defaultSeconds)
    } catch {
      config.value = null
    }
  })()
  try {
    rows.value = (await listRequests()).map(toRow)
    loaded.value = true
  } catch {
    errorKey.value = messageKey('request.error.load')
  }
})

// Drops every opened reply. The generation tells a call that was in flight when it ran to stop.
let generation = 0
function wipe() {
  generation++
  for (const reply of opened.value) {
    if (reply.content.type === 'file') reply.content.data.fill(0)
    if (reply.downloadUrl) URL.revokeObjectURL(reply.downloadUrl)
  }
  opened.value = []
}

function onPageHide() {
  if (opened.value.length > 0) leftKey.value = messageKey('request.error.left')
  wipe()
}

function onPageShow(event: PageTransitionEvent) {
  // A restored page is never trusted with what it held before.
  if (event.persisted) onPageHide()
}

onBeforeUnmount(() => {
  window.removeEventListener('pagehide', onPageHide)
  window.removeEventListener('pageshow', onPageShow)
  wipe()
})

// The link is built from the record, so it follows the language and a base path.
const requestPath = computed(() => router.resolve(localePath({ name: 'r' })).href)
let linkVersion = 0
watch(requestPath, () => {
  linkVersion++
  for (const row of rows.value) row.copyState = ''
})

function linkOf(record: RequestRecord): string {
  return requestURL(window.location.origin, requestPath.value, record.id, record.publicKey)
}

function time(milliseconds: number): string {
  return new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(
    milliseconds,
  )
}

async function create() {
  if (creating.value || !supported) return
  // The lock of the form takes the focus from the control in use.
  const focused = document.activeElement
  let createdId = ''
  creating.value = true
  errorKey.value = ''
  try {
    const keys = await generateRequestKeys()
    const seconds = lifetime.value ? Number(lifetime.value) : undefined
    const created = await createRequest(await apiClient(), seconds)
    const record: RequestRecord = {
      id: created.id,
      token: created.token,
      privateKey: keys.privateKey,
      publicKey: keys.publicKey,
      createdAt: Date.now(),
      expiresAt: created.expiresAt.getTime(),
    }
    // The link is shown only once its private key is saved: without it no reply can be read.
    try {
      await saveRequest(record)
    } catch {
      errorKey.value = messageKey('request.error.save')
      return
    }
    rows.value.unshift(toRow(record))
    loaded.value = true
    createdId = record.id
  } catch (error) {
    errorKey.value =
      error instanceof ApiError && error.code !== 'unknown'
        ? `errors.code.${error.code}`
        : messageKey('errors.code.unknown')
  } finally {
    creating.value = false
    // A keyboard user lands on the new link, ready to copy. Without one, back to where they were.
    if (createdId) {
      await nextTick()
      selectLink(createdId)
    } else {
      await returnFocus(() => focused)
    }
  }
}

function selectLink(id: string) {
  const field = document.getElementById(linkId(id))
  if (field instanceof HTMLInputElement) {
    field.focus()
    field.select()
  }
}

async function copy(row: Row) {
  const version = linkVersion
  try {
    await navigator.clipboard.writeText(linkOf(row.record))
    if (version === linkVersion) row.copyState = 'copied'
  } catch {
    if (version !== linkVersion) return
    row.copyState = 'failed'
    selectLink(row.record.id)
  }
}

// A 404, a 429 and a network error keep the record: only a fetched reply removes it.
function failureKey(error: unknown, otherwise: string): string {
  if (error instanceof ApiError && error.status === 404) return messageKey('request.error.gone')
  if (error instanceof ApiError && error.status === 429) return messageKey('request.error.rateLimited')
  return otherwise
}

async function check(row: Row) {
  if (row.busy) return
  row.busy = true
  row.errorKey = ''
  row.state = ''
  try {
    row.state = await checkReply(await apiClient(), row.record.id, row.record.token)
  } catch (error) {
    row.errorKey = failureKey(error, messageKey('request.error.unreachable'))
  } finally {
    row.busy = false
    await returnFocus(() => document.getElementById(actionId(row.record.id)))
  }
}

async function open(row: Row) {
  if (row.busy || row.state !== 'ready') return
  row.busy = true
  row.errorKey = ''
  const current = generation
  const { id, token, privateKey, publicKey } = row.record
  try {
    let sealed: Bytes
    try {
      sealed = await takeReply(await apiClient(), id, token)
    } catch (error) {
      // Refused before the reply was taken: it can be opened with another press.
      if (!(error instanceof ApiError && error.status === 429)) row.state = ''
      row.errorKey = failureKey(error, messageKey('request.error.openFailed'))
      return
    }
    // The server has deleted the reply: the record is of no use, whether the reply opens or not.
    let content: Content | null = null
    let failure = ''
    try {
      content = await unsealReply(privateKey, publicKey, sealed)
    } catch (error) {
      failure =
        error instanceof DecryptError && error.code === 'unsupported'
          ? messageKey('request.error.unsupported')
          : messageKey('request.error.damaged')
    }
    try {
      await deleteRequest(id)
    } catch {
      // The record stays. A later check finds no reply, and the record is removed after its expiry.
    }
    rows.value = rows.value.filter((other) => other.record.id !== id)
    if (current !== generation) {
      if (content?.type === 'file') content.data.fill(0)
      return
    }
    if (!content) {
      errorKey.value = failure
      // The button is gone with its record: the focus goes to what says why.
      await nextTick()
      document.getElementById(errorId)?.focus()
      return
    }
    // Never rendered by the browser: a download with a neutral type.
    const downloadUrl =
      content.type === 'file'
        ? URL.createObjectURL(new Blob([content.data], { type: 'application/octet-stream' }))
        : ''
    leftKey.value = ''
    opened.value.unshift({ id, content, downloadUrl })
    // The button that was pressed is gone with its record: the focus goes to the reply.
    await nextTick()
    repliesRegion.value?.querySelector<HTMLElement>('h2')?.focus()
  } finally {
    row.busy = false
    // The reply is still to be fetched: its button is there again.
    await returnFocus(() => document.getElementById(actionId(id)))
  }
}
</script>

<template>
  <div class="flex flex-col gap-6">
    <div class="flex flex-col gap-2">
      <h1 class="text-2xl font-semibold">{{ t('request.title') }}</h1>
      <p class="max-w-prose text-muted-foreground">{{ t('request.lead') }}</p>
      <p class="max-w-prose text-muted-foreground">{{ t('request.keep') }}</p>
    </div>

    <UiAlert v-if="errorKey" :id="errorId" variant="destructive" role="alert" tabindex="-1">
      <UiAlertDescription class="max-w-prose">{{ t(errorKey) }}</UiAlertDescription>
    </UiAlert>

    <UiAlert v-if="!supported" variant="destructive" role="alert">
      <UiAlertDescription class="max-w-prose">{{ t('request.error.noWebCrypto') }}</UiAlertDescription>
    </UiAlert>

    <p v-if="leftKey" class="text-muted-foreground" role="status">{{ t(leftKey) }}</p>

    <div v-if="opened.length > 0" ref="repliesRegion" class="flex flex-col gap-4">
      <section v-for="reply in opened" :key="reply.id" class="flex flex-col gap-3 rounded-lg border p-5">
        <h2 tabindex="-1" class="text-lg font-semibold">{{ t('request.reply.title') }}</h2>
        <p class="max-w-prose text-muted-foreground">{{ t('request.reply.text') }}</p>
        <RevealedContent :content="reply.content" :download-url="reply.downloadUrl" />
      </section>
    </div>

    <form class="max-w-[45rem]" @submit.prevent="create">
      <fieldset class="flex min-w-0 flex-col gap-5" :disabled="creating || !supported">
        <LifetimeSelect v-model="lifetime" :limits="config?.lifetime" />
        <div>
          <UiButton type="submit">
            {{ creating ? t('request.creating') : t('request.submit') }}
          </UiButton>
        </div>
      </fieldset>
    </form>

    <div v-if="loaded" class="flex flex-col gap-4">
      <h2 class="text-lg font-semibold">{{ t('request.list.title') }}</h2>
      <p v-if="rows.length === 0" class="text-muted-foreground">{{ t('request.list.empty') }}</p>
      <ul v-else class="flex flex-col gap-4">
        <li
          v-for="row in rows"
          :key="row.record.id"
          class="flex flex-col gap-3 rounded-lg border p-5"
          data-testid="request"
        >
          <p class="text-sm text-muted-foreground">
            {{ t('request.list.once', { time: time(row.record.expiresAt) }) }}
          </p>
          <UiField class="max-w-[45rem]">
            <UiFieldLabel :for="linkId(row.record.id)">{{ t('request.list.label') }}</UiFieldLabel>
            <UiInput :id="linkId(row.record.id)" :model-value="linkOf(row.record)" readonly />
            <UiFieldDescription v-if="row.copyState === 'failed'" role="status">
              {{ t('share.link.copyFailed') }}
            </UiFieldDescription>
          </UiField>
          <p v-if="row.state" class="text-sm" role="status">
            {{ row.state === 'ready' ? t('request.list.ready') : t('request.list.waiting') }}
          </p>
          <p v-if="row.errorKey" class="text-sm text-destructive" role="alert">{{ t(row.errorKey) }}</p>
          <div class="flex flex-wrap gap-3">
            <UiButton
              v-if="row.state === 'ready'"
              :id="actionId(row.record.id)"
              :disabled="row.busy"
              @click="open(row)"
            >
              {{ row.busy ? t('reveal.opening') : t('request.list.open') }}
            </UiButton>
            <UiButton
              v-else
              :id="actionId(row.record.id)"
              variant="outline"
              :disabled="row.busy || !supported"
              @click="check(row)"
            >
              {{ row.busy ? t('request.list.checking') : t('request.list.check') }}
            </UiButton>
            <UiButton variant="outline" @click="copy(row)">
              {{ row.copyState === 'copied' ? t('share.link.copied') : t('share.link.copy') }}
            </UiButton>
          </div>
        </li>
      </ul>
    </div>
  </div>
</template>
