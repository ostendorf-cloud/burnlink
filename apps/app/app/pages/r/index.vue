<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { ApiError } from '@burnlink/api-client'

const { t } = useI18n()
const localePath = useLocalePath()
const router = useRouter()

// Both languages share one page instance, so a language switch keeps what was typed and chosen.
definePageMeta({ key: 'reply' })

// A request link is private: no search engine may list it. robots.txt says the same.
useHead({
  title: () => t('reply.title'),
  meta: [{ name: 'robots', content: 'noindex, nofollow' }],
})

type Mode = 'checking' | 'ready' | 'sent' | 'error'
const mode = ref<Mode>('checking')
const errorKey = ref('')
// An error that leaves the form, shown above it.
const formErrorKey = ref('')
const formErrorValues = ref<Record<string, number>>({})
const config = ref<SecretConfig | null>(null)
const text = ref('')
const file = ref<File | null>(null)
const fileKey = ref(0)
const sending = ref(false)

// The id and the public key of the owner, read from the fragment. Never part of the path.
let target: { id: string; publicKey: Bytes } | null = null

const region = ref<HTMLElement | null>(null)
// Set when the visitor caused the next view, so focus follows it.
let moveFocus = false

watch(mode, async (next) => {
  if (!moveFocus || next === 'checking') return
  moveFocus = false
  await nextTick()
  // The error view has no heading: the focus goes to its alert.
  const start = region.value?.querySelector<HTMLElement>('h1, h2, h3, [role="alert"]')
  if (start) {
    start.setAttribute('tabindex', '-1')
    start.focus()
  }
})

function fail(key: string) {
  errorKey.value = key
  mode.value = 'error'
}

function formFail(key: string, values: Record<string, number> = {}) {
  formErrorKey.value = key
  formErrorValues.value = values
}

function clearForm() {
  text.value = ''
  file.value = null
  fileKey.value += 1
}

// The generation tells a call that was in flight when the page moved on to stop.
let generation = 0
function reset() {
  generation++
  target = null
  clearForm()
  formErrorKey.value = ''
  sending.value = false
}

// Reads the link and asks the server whether it still takes a reply. A link with no usable key
// never reaches the server.
async function start() {
  const current = generation
  mode.value = 'checking'
  target = null
  let link: { id: string; publicKey: Bytes }
  try {
    link = requestFromFragment(window.location.hash.slice(1))
    if (hasWebCrypto()) await importPublicKey(link.publicKey)
  } catch {
    if (current === generation) fail(messageKey('reply.error.noKey'))
    return
  }
  if (current !== generation) return
  if (!hasWebCrypto()) {
    fail(messageKey('reply.error.noWebCrypto'))
    return
  }
  try {
    await checkRequest(await apiClient(), link.id)
  } catch (error) {
    if (current !== generation) return
    if (error instanceof ApiError && error.status === 404) fail(messageKey('reply.error.gone'))
    else if (error instanceof ApiError && error.status === 429) fail(messageKey('reply.error.rateLimited'))
    else fail(messageKey('reply.error.unreachable'))
    return
  }
  if (current !== generation) return
  target = link
  mode.value = 'ready'
}

function retry() {
  moveFocus = true
  void start()
}

// Another link in this tab changes only the fragment: what was typed was meant for the first one.
function onHashChange() {
  reset()
  void start()
}

onMounted(async () => {
  window.addEventListener('hashchange', onHashChange)
  void start()
  try {
    config.value = await getConfig(await apiClient())
  } catch {
    // The server enforces its limits.
    config.value = null
  }
})

onBeforeUnmount(() => {
  window.removeEventListener('hashchange', onHashChange)
  reset()
})

function tooLarge() {
  formFail(messageKey('share.error.tooLarge'), { bytes: config.value?.maxCiphertextBytes ?? 0 })
}

async function send() {
  if (sending.value || !target) return
  const link = target
  // What is sent is what the form holds now.
  const form = { text: text.value, file: file.value }
  formErrorKey.value = ''
  if (!form.file && form.text === '') {
    formFail(messageKey('share.error.empty'))
    return
  }
  // The reply is never smaller than the file: refuse before reading it.
  if (form.file && config.value && form.file.size > config.value.maxCiphertextBytes) {
    tooLarge()
    return
  }
  const current = generation
  // The lock of the form takes the focus from the control in use.
  const focused = document.activeElement
  sending.value = true
  try {
    // Nothing is sent yet: a failure here, such as a file the browser cannot read, leaves the link
    // unused.
    let client: Awaited<ReturnType<typeof apiClient>>
    let sealed: Bytes
    try {
      const content: ContentInput = form.file
        ? {
            type: 'file',
            name: form.file.name,
            mime: form.file.type,
            data: new Uint8Array(await form.file.arrayBuffer()),
          }
        : { type: 'text', text: form.text }
      sealed = await sealReply(link.publicKey, content)
      client = await apiClient()
    } catch {
      if (current === generation) formFail(messageKey('errors.code.unknown'))
      return
    }
    if (current !== generation) return
    if (config.value && sealed.length > config.value.maxCiphertextBytes) {
      tooLarge()
      return
    }
    try {
      await sendReply(client, link.id, sealed)
    } catch (error) {
      if (current === generation) sendFailed(error)
      return
    }
    if (current !== generation) return
    sent()
  } finally {
    if (current === generation) {
      sending.value = false
      // The form stays: the focus goes back to where it was. Another view takes the focus itself.
      if (mode.value === 'ready') await returnFocus(() => focused)
    }
  }
}

function sendFailed(error: unknown) {
  if (error instanceof ApiError && error.status === 404) {
    moveFocus = true
    target = null
    clearForm()
    fail(messageKey('reply.error.gone'))
  } else if (error instanceof ApiError && error.code === 'payload_too_large') {
    tooLarge()
  } else if (error instanceof ApiError && error.status === 429) {
    formFail(messageKey('reply.error.rateLimited'))
  } else if (error instanceof ApiError && error.status < 500 && error.code !== 'unknown') {
    formFail(`errors.code.${error.code}`)
  } else {
    // A network error or a failure of the server: the request may have been taken.
    formFail(messageKey('reply.error.maybeUsed'))
  }
}

// The link is used up: the address bar and the history entry stop carrying it.
function sent() {
  target = null
  clearForm()
  try {
    window.history.replaceState(window.history.state, '', window.location.pathname)
  } catch {
    // Not fatal: the secret is sent either way.
  }
  moveFocus = true
  mode.value = 'sent'
  // The router keeps its own copy of the fragment.
  void router.replace({ hash: '' })
}
</script>

<template>
  <div ref="region" class="flex flex-col gap-6">
    <template v-if="mode === 'error'">
      <UiAlert variant="destructive" role="alert">
        <UiAlertTitle>{{ t('reply.error.title') }}</UiAlertTitle>
        <UiAlertDescription class="max-w-prose">{{ t(errorKey) }}</UiAlertDescription>
      </UiAlert>
      <div class="flex flex-wrap gap-3">
        <UiButton as-child>
          <NuxtLink :to="localePath('/')">{{ t('reveal.toStart') }}</NuxtLink>
        </UiButton>
        <UiButton variant="outline" @click="retry">{{ t('reply.retry') }}</UiButton>
      </div>
    </template>

    <template v-else-if="mode === 'checking'">
      <h1 class="text-2xl font-semibold">{{ t('reply.checking.title') }}</h1>
      <p class="max-w-prose text-muted-foreground" role="status">{{ t('reply.checking.text') }}</p>
    </template>

    <template v-else-if="mode === 'ready'">
      <div class="flex flex-col gap-2">
        <h1 class="text-2xl font-semibold">{{ t('reply.title') }}</h1>
        <p class="max-w-prose text-muted-foreground">{{ t('reply.lead') }}</p>
      </div>
      <UiAlert v-if="formErrorKey" variant="destructive" role="alert">
        <UiAlertDescription class="max-w-prose">{{ t(formErrorKey, formErrorValues) }}</UiAlertDescription>
      </UiAlert>
      <form class="max-w-[45rem]" @submit.prevent="send">
        <fieldset class="flex min-w-0 flex-col gap-5" :disabled="sending">
          <SecretContentFields v-model:text="text" v-model:file="file" :file-key="fileKey" />
          <div>
            <UiButton type="submit">{{ sending ? t('share.sending') : t('reply.submit') }}</UiButton>
          </div>
        </fieldset>
      </form>
    </template>

    <template v-else>
      <h1 class="text-2xl font-semibold">{{ t('reply.sent.title') }}</h1>
      <p class="max-w-prose text-muted-foreground">{{ t('reply.sent.text') }}</p>
    </template>
  </div>
</template>
