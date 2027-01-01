<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { ApiError } from '@burnlink/api-client'

const { t, locale } = useI18n()
const localePath = useLocalePath()
useHead({ title: () => t('share.title') })

// Both languages share one page instance, so a language switch keeps what was typed, the chosen file
// and the created link.
definePageMeta({ key: 'share' })

const supported = hasWebCrypto()

const config = ref<SecretConfig | null>(null)
const text = ref('')
const file = ref<File | null>(null)
// A new key renders a new file input: the old one would keep the file and its name.
const fileKey = ref(0)
const passphrase = ref('')
const lifetime = ref('')
const sending = ref(false)
const errorKey = ref('')
const errorValues = ref<Record<string, string | number>>({})
const notify = ref(emptyNotifyForm())
const advanced = ref(false)
const invalid = ref<NotifyField | null>(null)
const link = ref<{
  url: string
  expiresAt: Date
  passphrase: boolean
  notify: NotifyForm['channel']
} | null>(null)
const copyState = ref<'' | 'copied' | 'failed'>('')
const linkRegion = ref<HTMLElement | null>(null)

// The page asks the server for its limits once. Without them it still sends, with the default
// lifetime of the server, and the server enforces its limits.
onMounted(async () => {
  try {
    config.value = await getConfig(await apiClient())
    lifetime.value = String(config.value.lifetime.defaultSeconds)
  } catch {
    config.value = null
  }
})

// The channels the server has on. A server that does not name them, or no config, means none.
const channels = computed(() => {
  const on = config.value?.notify
  return on && (on.webhook || on.mail) ? on : null
})

const expires = computed(() =>
  link.value
    ? new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(
        link.value.expiresAt,
      )
    : '',
)

function fail(key: string, values: Record<string, string | number> = {}) {
  errorKey.value = key
  errorValues.value = values
}

function tooLarge() {
  fail(messageKey('share.error.tooLarge'), { bytes: config.value?.maxCiphertextBytes ?? 0 })
}

function failFor(error: unknown) {
  if (error instanceof ApiError) {
    if (error.code === 'payload_too_large') return tooLarge()
    if (error.code !== 'unknown') return fail(`errors.code.${error.code}`)
  }
  fail(messageKey('errors.code.unknown'))
}

async function send() {
  if (sending.value || !supported) return
  // What is sent is what the form holds now, whatever happens to the form afterwards.
  const form = {
    text: text.value,
    file: file.value,
    passphrase: passphrase.value,
    lifetime: lifetime.value,
    notify: { ...notify.value },
  }
  // The lock of the form takes the focus from the field in use.
  const focused = document.activeElement
  errorKey.value = ''
  link.value = null
  copyState.value = ''
  // Before anything is encrypted. The wrong field opens its area and takes the focus.
  invalid.value = checkNotify(form.notify)
  if (invalid.value) {
    advanced.value = true
    // An area that was closed renders its fields a frame later.
    await nextTick()
    await new Promise((resolve) => requestAnimationFrame(resolve))
    document.getElementById(`notify-${invalid.value}`)?.focus()
    return
  }
  if (!form.file && form.text === '') {
    fail(messageKey('share.error.empty'))
    return
  }
  // The ciphertext is never smaller than the file: refuse before reading it.
  if (form.file && config.value && form.file.size > config.value.maxCiphertextBytes) {
    tooLarge()
    return
  }
  sending.value = true
  try {
    const content: ContentInput = form.file
      ? {
          type: 'file',
          name: form.file.name,
          mime: form.file.type,
          data: new Uint8Array(await form.file.arrayBuffer()),
        }
      : { type: 'text', text: form.text }
    // The key is made here and only leaves this function in the fragment of the link shown
    // below: it is never sent to the server.
    const linkKey = generateLinkKey()
    const payload = await encryptSecret(content, linkKey, form.passphrase)
    if (config.value && payload.length > config.value.maxCiphertextBytes) {
      tooLarge()
      return
    }
    const seconds = form.lifetime ? Number(form.lifetime) : undefined
    const stored = await storeSecret(await apiClient(), payload, seconds, notifyRequest(form.notify))
    const path = localePath({ name: 's' })
    link.value = {
      url: secretURL(window.location.origin, path, stored.id, linkKey),
      expiresAt: stored.expiresAt,
      passphrase: form.passphrase.length > 0,
      notify: form.notify.channel,
    }
    // Nothing of the secret stays in the form once the link exists.
    text.value = ''
    file.value = null
    fileKey.value += 1
    passphrase.value = ''
    notify.value = emptyNotifyForm()
    advanced.value = false
    sending.value = false
    // The link is below the form: a keyboard user lands on it, ready to copy.
    await nextTick()
    selectLink()
  } catch (error) {
    // The server checks more than the page does, so it can refuse a target the page let through.
    if (form.notify.channel && error instanceof ApiError && error.code === 'validation_failed') {
      fail(messageKey('share.notify.refused'))
    } else {
      failFor(error)
    }
  } finally {
    sending.value = false
    // No link: the form is open again, and the focus goes back to where it was.
    if (!link.value && focused instanceof HTMLElement) {
      await nextTick()
      focused.focus()
    }
  }
}

function selectLink() {
  const field = linkRegion.value?.querySelector('input')
  field?.focus()
  field?.select()
}

async function copy() {
  const current = link.value
  if (!current) return
  try {
    await navigator.clipboard.writeText(current.url)
    if (link.value === current) copyState.value = 'copied'
  } catch {
    if (link.value !== current) return
    copyState.value = 'failed'
    selectLink()
  }
}
</script>

<template>
  <div class="flex flex-col gap-6">
    <div class="flex flex-col gap-2">
      <h1 class="text-2xl font-semibold">{{ t('share.title') }}</h1>
      <p class="max-w-prose text-muted-foreground">{{ t('share.lead') }}</p>
    </div>

    <UiAlert v-if="errorKey" variant="destructive" role="alert">
      <UiAlertDescription class="max-w-prose">{{ t(errorKey, errorValues) }}</UiAlertDescription>
    </UiAlert>

    <UiAlert v-if="!supported" variant="destructive" role="alert">
      <UiAlertDescription class="max-w-prose">{{ t('share.error.noWebCrypto') }}</UiAlertDescription>
    </UiAlert>

    <form class="max-w-[45rem]" novalidate @submit.prevent="send">
      <fieldset class="flex min-w-0 flex-col gap-5" :disabled="sending || !supported">
        <SecretContentFields v-model:text="text" v-model:file="file" :file-key="fileKey" />

        <UiField>
          <UiFieldLabel for="secret-passphrase">{{ t('share.passphrase.label') }}</UiFieldLabel>
          <UiInput
            id="secret-passphrase"
            v-model="passphrase"
            type="password"
            autocomplete="new-password"
            aria-describedby="secret-passphrase-hint"
          />
          <UiFieldDescription id="secret-passphrase-hint">{{
            t('share.passphrase.hint')
          }}</UiFieldDescription>
        </UiField>

        <LifetimeSelect v-model="lifetime" :limits="config?.lifetime" />

        <NotifyFields
          v-if="channels"
          v-model="notify"
          v-model:open="advanced"
          :channels="channels"
          :invalid="invalid"
        />

        <div>
          <UiButton type="submit">
            {{ sending ? t('share.sending') : t('share.submit') }}
          </UiButton>
        </div>
      </fieldset>
    </form>

    <div v-if="link" ref="linkRegion" data-testid="secret-link">
      <UiCard>
        <UiCardHeader>
          <UiCardTitle>{{ t('share.link.title') }}</UiCardTitle>
          <UiCardDescription>{{ t('share.link.once', { time: expires }) }}</UiCardDescription>
        </UiCardHeader>
        <UiCardContent class="flex flex-col gap-3">
          <p v-if="link.passphrase" class="text-sm text-muted-foreground">{{ t('share.link.passphrase') }}</p>
          <p v-if="link.notify === 'webhook'" class="text-sm text-muted-foreground">
            {{ t('share.link.notifyWebhook') }}
          </p>
          <p v-if="link.notify === 'mail'" class="text-sm text-muted-foreground">
            {{ t('share.link.notifyMail') }}
          </p>
          <UiField>
            <UiFieldLabel for="secret-link">{{ t('share.link.label') }}</UiFieldLabel>
            <UiInput id="secret-link" class="max-w-[45rem]" :model-value="link.url" readonly />
            <UiFieldDescription v-if="copyState === 'failed'" role="status">
              {{ t('share.link.copyFailed') }}
            </UiFieldDescription>
          </UiField>
          <div>
            <UiButton variant="outline" @click="copy">{{
              copyState === 'copied' ? t('share.link.copied') : t('share.link.copy')
            }}</UiButton>
          </div>
        </UiCardContent>
      </UiCard>
    </div>
  </div>
</template>
