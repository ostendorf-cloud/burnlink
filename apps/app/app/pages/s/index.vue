<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { ApiError } from '@burnlink/api-client'

const { t } = useI18n()
const localePath = useLocalePath()
const router = useRouter()

// Both languages share one page instance, so a language switch keeps the state in memory.
definePageMeta({ key: 'secret' })

// A link to a secret is private: no search engine may list it. robots.txt says the same.
useHead({
  title: () => t('reveal.title'),
  meta: [{ name: 'robots', content: 'noindex, nofollow' }],
})

// checking: the key is valid and the server is asked whether the secret is still there. That
// check takes nothing. ready: the secret is waiting. Opening takes it from the server for good,
// so it only happens on a click: a link preview or a crawler that fetches this page never opens
// it.
type Mode = 'checking' | 'ready' | 'opening' | 'passphrase' | 'revealed' | 'error'
const mode = ref<Mode>('checking')
const errorKey = ref('')
// An error that leaves the secret waiting, shown beside the button.
const readyErrorKey = ref('')
const passphrase = ref('')
const passphraseErrorKey = ref('')
const content = ref<Content | null>(null)
const downloadUrl = ref('')
// True while a passphrase is tried: PBKDF2 takes a moment and a second click must not start a
// second decrypt.
const busy = ref(false)

let linkKey: Bytes | null = null
// The id of the secret, read from the fragment together with the key. Never part of the path.
let id = ''
// The payload is held in memory only while a passphrase is still needed: the server no longer
// has it, so a wrong passphrase must not cost the secret.
let payload: Bytes | null = null

const region = ref<HTMLElement | null>(null)
// Set when the visitor caused the next view, so focus follows it. The first view on load leaves
// focus alone, where the skip link expects it.
let moveFocus = false

function fail(key: string) {
  errorKey.value = key
  mode.value = 'error'
}

// A view replaces the one the visitor just used, and the control they pressed goes with it. Focus
// moves to the heading of the new view, or to the passphrase field.
function focusView() {
  const input = mode.value === 'passphrase' ? region.value?.querySelector('input') : null
  if (input) {
    input.focus()
    return
  }
  const heading = region.value?.querySelector<HTMLElement>('h1, h2, h3')
  if (heading) {
    heading.setAttribute('tabindex', '-1')
    heading.focus()
  }
}

watch(mode, async (next) => {
  if (!moveFocus || next === 'checking' || next === 'opening') return
  moveFocus = false
  await nextTick()
  focusView()
})

// Drops every trace of the secret from this page: the key and the payload are zeroed, the shown
// content and the download URL are released. Runs on unmount and when the page is hidden, so a
// page restored from the back/forward cache cannot show the secret again. The generation tells a
// call that was in flight when it ran to stop.
let generation = 0
function wipe() {
  generation++
  if (linkKey) linkKey.fill(0)
  linkKey = null
  id = ''
  if (payload) payload.fill(0)
  payload = null
  if (content.value?.type === 'file') content.value.data.fill(0)
  content.value = null
  passphrase.value = ''
  if (downloadUrl.value) URL.revokeObjectURL(downloadUrl.value)
  downloadUrl.value = ''
}

function onPageHide() {
  wipe()
  fail(messageKey('reveal.error.left'))
}

function onPageShow(event: PageTransitionEvent) {
  // A restored page is never trusted with what it held before.
  if (event.persisted) onPageHide()
}

// Reads the key and asks the server whether the secret is still there. The check never takes it,
// and a link with no usable key never reaches the server.
async function start() {
  const current = generation
  mode.value = 'checking'
  readyErrorKey.value = ''
  if (linkKey) linkKey.fill(0)
  linkKey = null
  id = ''
  try {
    const link = linkFromFragment(window.location.hash.slice(1))
    linkKey = link.key
    id = link.id
  } catch {
    fail(messageKey('reveal.error.noKey'))
    return
  }
  try {
    await checkSecret(await apiClient(), id)
  } catch (error) {
    if (current !== generation) return
    if (error instanceof ApiError && error.status === 404) {
      // Nothing left to open, so the key has no use either.
      if (linkKey) linkKey.fill(0)
      linkKey = null
      id = ''
      fail(messageKey('reveal.error.gone'))
    } else if (error instanceof ApiError && error.status === 429) {
      fail(messageKey('reveal.error.rateLimited'))
    } else {
      fail(messageKey('reveal.error.unreachable'))
    }
    return
  }
  if (current !== generation) return
  // Said before the button is offered: a secret that is opened here could not be shown.
  if (!hasWebCrypto()) {
    fail(messageKey('reveal.error.noWebCrypto'))
    return
  }
  mode.value = 'ready'
}

function retry() {
  moveFocus = true
  void start()
}

// The id and the key sit in the fragment, so opening another link in this tab changes only the
// fragment: the page is not loaded again. What the page held is dropped and the new link is read.
// An emptied fragment resets the page as well: start() then says that the key is missing. show()
// clears the fragment with replaceState, which raises no hashchange.
function onHashChange() {
  wipe()
  passphraseErrorKey.value = ''
  void start()
}

onMounted(() => {
  window.addEventListener('hashchange', onHashChange)
  window.addEventListener('pagehide', onPageHide)
  window.addEventListener('pageshow', onPageShow)
  void start()
})

onBeforeUnmount(() => {
  window.removeEventListener('hashchange', onHashChange)
  window.removeEventListener('pagehide', onPageHide)
  window.removeEventListener('pageshow', onPageShow)
  wipe()
})

async function reveal() {
  if (!linkKey || mode.value !== 'ready') return
  readyErrorKey.value = ''
  if (!hasWebCrypto()) {
    fail(messageKey('reveal.error.noWebCrypto'))
    return
  }
  const current = generation
  moveFocus = true
  mode.value = 'opening'
  let fetched: Bytes
  try {
    fetched = await openSecret(await apiClient(), id)
  } catch (error) {
    if (current !== generation) return
    if (error instanceof ApiError && error.status === 429) {
      // Refused before the secret was taken: the id and the key stay for another press.
      readyErrorKey.value = messageKey('reveal.error.rateLimited')
      mode.value = 'ready'
      return
    }
    fail(
      error instanceof ApiError && error.status === 404
        ? messageKey('reveal.error.gone')
        : messageKey('reveal.error.openFailed'),
    )
    return
  }
  if (current !== generation) {
    fetched.fill(0)
    return
  }
  payload = fetched
  await decrypt('')
}

async function decrypt(pass: string) {
  if (!linkKey || !payload) return
  const current = generation
  try {
    const result = await decryptSecret(payload, linkKey, pass)
    // The page was wiped or moved to another link while the key was being derived.
    if (current !== generation) return
    show(result)
  } catch (error) {
    if (current !== generation) return
    if (error instanceof DecryptError && error.code === 'passphrase_required') {
      mode.value = 'passphrase'
      return
    }
    if (error instanceof DecryptError && error.code === 'failed' && pass !== '') {
      // A wrong passphrase, or a damaged key that is still well formed: the two cannot be told
      // apart. The payload is still in memory, so it can be tried again without the server.
      passphraseErrorKey.value = messageKey('reveal.passphrase.wrong')
      mode.value = 'passphrase'
      await nextTick()
      focusView()
      return
    }
    if (payload) payload.fill(0)
    payload = null
    fail(
      error instanceof DecryptError && error.code === 'unsupported'
        ? messageKey('reveal.error.unsupported')
        : messageKey('reveal.error.damaged'),
    )
  }
}

async function submitPassphrase() {
  if (busy.value) return
  if (passphrase.value === '') {
    passphraseErrorKey.value = messageKey('reveal.passphrase.empty')
    return
  }
  passphraseErrorKey.value = ''
  busy.value = true
  try {
    await decrypt(passphrase.value)
  } finally {
    busy.value = false
  }
}

// The key is of no use once the secret is shown, and the link is spent: the address bar and the
// history entry stop carrying the id and the key, which both sit in the fragment.
function show(result: Content) {
  if (payload) payload.fill(0)
  payload = null
  if (linkKey) linkKey.fill(0)
  linkKey = null
  passphrase.value = ''
  if (downloadUrl.value) URL.revokeObjectURL(downloadUrl.value)
  content.value = result
  if (result.type === 'file') {
    // Never rendered by the browser: a download with a neutral type.
    downloadUrl.value = URL.createObjectURL(new Blob([result.data], { type: 'application/octet-stream' }))
  }
  try {
    window.history.replaceState(window.history.state, '', window.location.pathname)
  } catch {
    // Not fatal: the secret is shown either way.
  }
  mode.value = 'revealed'
  // The router keeps its own copy of the fragment: without this a language switch would write the
  // spent id and key back into the address and the history.
  void router.replace({ hash: '' })
}
</script>

<template>
  <div ref="region" class="flex flex-col gap-4">
    <template v-if="mode === 'error'">
      <UiAlert variant="destructive" role="alert">
        <UiAlertTitle>{{ t('reveal.error.title') }}</UiAlertTitle>
        <UiAlertDescription>{{ t(errorKey) }}</UiAlertDescription>
      </UiAlert>
      <div class="flex flex-wrap gap-3">
        <UiButton as-child>
          <NuxtLink :to="localePath('/')">{{ t('reveal.toStart') }}</NuxtLink>
        </UiButton>
        <UiButton variant="outline" @click="retry">{{ t('reveal.retry') }}</UiButton>
      </div>
    </template>

    <template v-else-if="mode === 'checking'">
      <h1 class="text-2xl font-semibold">{{ t('reveal.checking.title') }}</h1>
      <p class="text-muted-foreground" role="status">{{ t('reveal.checking.text') }}</p>
    </template>

    <template v-else-if="mode === 'ready' || mode === 'opening'">
      <h1 class="text-2xl font-semibold">{{ t('reveal.ready.title') }}</h1>
      <p class="text-muted-foreground">{{ t('reveal.ready.text') }}</p>
      <UiAlert v-if="readyErrorKey" variant="destructive" role="alert">
        <UiAlertDescription>{{ t(readyErrorKey) }}</UiAlertDescription>
      </UiAlert>
      <div>
        <UiButton :disabled="mode === 'opening'" @click="reveal">
          {{ mode === 'opening' ? t('reveal.opening') : t('reveal.ready.action') }}
        </UiButton>
      </div>
    </template>

    <template v-else-if="mode === 'passphrase'">
      <h1 class="text-2xl font-semibold">{{ t('reveal.passphrase.title') }}</h1>
      <p class="text-muted-foreground">{{ t('reveal.passphrase.text') }}</p>
      <form class="flex flex-col gap-4" @submit.prevent="submitPassphrase">
        <UiField :data-invalid="!!passphraseErrorKey">
          <UiFieldLabel for="reveal-passphrase">{{ t('reveal.passphrase.label') }}</UiFieldLabel>
          <UiInput
            id="reveal-passphrase"
            v-model="passphrase"
            type="password"
            autocomplete="off"
            :aria-invalid="!!passphraseErrorKey"
            :aria-describedby="passphraseErrorKey ? 'reveal-passphrase-error' : undefined"
          />
          <UiFieldError
            id="reveal-passphrase-error"
            :errors="passphraseErrorKey ? [t(passphraseErrorKey)] : []"
          />
        </UiField>
        <div>
          <UiButton type="submit" :disabled="busy">{{
            busy ? t('reveal.opening') : t('reveal.passphrase.action')
          }}</UiButton>
        </div>
      </form>
    </template>

    <template v-else>
      <h1 class="text-2xl font-semibold">{{ t('reveal.done.title') }}</h1>
      <p class="text-muted-foreground">{{ t('reveal.done.text') }}</p>
      <pre
        v-if="content?.type === 'text'"
        role="region"
        :aria-label="t('reveal.done.textLabel')"
        tabindex="0"
        class="overflow-x-auto rounded-md border bg-muted p-3 font-mono text-sm break-words whitespace-pre-wrap"
        data-testid="revealed-text"
        >{{ content.text }}</pre>
      <p v-else-if="content?.type === 'file'">
        <a
          :href="downloadUrl"
          :download="safeName(content.name)"
          class="text-primary underline underline-offset-4"
          data-testid="revealed-file"
          >{{ t('reveal.done.download', { name: safeName(content.name) }) }}</a
        >
      </p>
    </template>
  </div>
</template>
