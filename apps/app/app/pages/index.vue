<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { ApiError } from '@burnlink/api-client'

const { t, locale } = useI18n()
const localePath = useLocalePath()
useHead({ title: () => t('share.title') })

const PRESETS = [300, 3600, 86400, 604800]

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
const link = ref<{ url: string; expiresAt: Date; passphrase: boolean } | null>(null)
const copied = ref(false)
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

function describe(seconds: number): string {
  if (seconds % 86400 === 0) return t('share.lifetime.days', { count: seconds / 86400 })
  if (seconds % 3600 === 0) return t('share.lifetime.hours', { count: seconds / 3600 })
  if (seconds % 60 === 0) return t('share.lifetime.minutes', { count: seconds / 60 })
  return t('share.lifetime.seconds', { count: seconds })
}

const lifetimeOptions = computed(() => {
  const limits = config.value?.lifetime
  if (!limits) return []
  const seconds = new Set<number>([limits.defaultSeconds])
  for (const preset of PRESETS) {
    if (preset >= limits.minSeconds && preset <= limits.maxSeconds) seconds.add(preset)
  }
  return [...seconds].sort((a, b) => a - b).map((value) => ({ value: String(value), label: describe(value) }))
})

const expires = computed(() =>
  link.value
    ? new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(
        link.value.expiresAt,
      )
    : '',
)

function onFileChange(event: Event) {
  file.value = (event.target as HTMLInputElement).files?.[0] ?? null
}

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
  }
  // The lock of the form takes the focus from the field in use.
  const focused = document.activeElement
  errorKey.value = ''
  link.value = null
  copied.value = false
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
    const stored = await storeSecret(await apiClient(), payload, seconds)
    const path = localePath({ name: 's' })
    link.value = {
      url: secretURL(window.location.origin, path, stored.id, linkKey),
      expiresAt: stored.expiresAt,
      passphrase: form.passphrase.length > 0,
    }
    // Nothing of the secret stays in the form once the link exists.
    text.value = ''
    file.value = null
    fileKey.value += 1
    passphrase.value = ''
    sending.value = false
    // The link is below the form: a keyboard user lands on it, ready to copy.
    await nextTick()
    const field = linkRegion.value?.querySelector('input')
    field?.focus()
    field?.select()
  } catch (error) {
    failFor(error)
  } finally {
    sending.value = false
    // No link: the form is open again, and the focus goes back to where it was.
    if (!link.value && focused instanceof HTMLElement) {
      await nextTick()
      focused.focus()
    }
  }
}

async function copy() {
  if (!link.value) return
  try {
    await navigator.clipboard.writeText(link.value.url)
    copied.value = true
  } catch {
    copied.value = false
  }
}
</script>

<template>
  <div class="flex flex-col gap-6">
    <div class="flex flex-col gap-2">
      <h1 class="text-2xl font-semibold">{{ t('share.title') }}</h1>
      <p class="text-muted-foreground">{{ t('share.lead') }}</p>
    </div>

    <UiAlert v-if="errorKey" variant="destructive" role="alert">
      <UiAlertDescription>{{ t(errorKey, errorValues) }}</UiAlertDescription>
    </UiAlert>

    <UiAlert v-if="!supported" variant="destructive" role="alert">
      <UiAlertDescription>{{ t('share.error.noWebCrypto') }}</UiAlertDescription>
    </UiAlert>

    <form @submit.prevent="send">
      <fieldset class="flex min-w-0 flex-col gap-5" :disabled="sending || !supported">
        <UiField>
          <UiFieldLabel for="secret-text">{{ t('share.text.label') }}</UiFieldLabel>
          <UiTextarea
            id="secret-text"
            v-model="text"
            rows="6"
            :disabled="Boolean(file)"
            autocomplete="off"
            spellcheck="false"
          />
        </UiField>

        <UiField>
          <UiFieldLabel for="secret-file">{{ t('share.file.label') }}</UiFieldLabel>
          <UiInput id="secret-file" :key="fileKey" type="file" @change="onFileChange" />
        </UiField>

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

        <UiField v-if="lifetimeOptions.length > 0">
          <UiFieldLabel for="secret-lifetime">{{ t('share.lifetime.label') }}</UiFieldLabel>
          <UiNativeSelect id="secret-lifetime" v-model="lifetime">
            <UiNativeSelectOption v-for="option in lifetimeOptions" :key="option.value" :value="option.value">
              {{ option.label }}
            </UiNativeSelectOption>
          </UiNativeSelect>
        </UiField>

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
          <UiField>
            <UiFieldLabel for="secret-link">{{ t('share.link.label') }}</UiFieldLabel>
            <UiInput id="secret-link" :model-value="link.url" readonly />
          </UiField>
          <div>
            <UiButton variant="outline" @click="copy">{{
              copied ? t('share.link.copied') : t('share.link.copy')
            }}</UiButton>
          </div>
        </UiCardContent>
      </UiCard>
    </div>
  </div>
</template>
