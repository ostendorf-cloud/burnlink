<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { ChevronRightIcon } from '@lucide/vue'

// The notification of the create form, inside an area that is closed on load. It offers only the
// channels the server has on, and only the fields of the chosen one.
const props = defineProps<{
  channels: { webhook: boolean; mail: boolean }
  /** The field the last check refused, or null. */
  invalid: NotifyField | null
}>()
const form = defineModel<NotifyForm>({ required: true })
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()

const ERRORS = {
  url: messageKey('share.notify.url.invalid'),
  secret: messageKey('share.notify.secret.invalid'),
  label: messageKey('share.notify.name.invalid'),
  address: messageKey('share.notify.address.invalid'),
}

/** The attributes that tie a field to its hint and, when it is wrong, to its message. */
function describe(field: NotifyField) {
  const wrong = props.invalid === field
  return {
    id: `notify-${field}`,
    'aria-invalid': wrong,
    'aria-describedby': wrong ? `notify-${field}-hint notify-${field}-error` : `notify-${field}-hint`,
  }
}
</script>

<template>
  <UiCollapsible v-model:open="open" class="flex flex-col gap-4">
    <div>
      <UiCollapsibleTrigger as-child>
        <UiButton type="button" variant="ghost" class="group -ml-3">
          <ChevronRightIcon
            aria-hidden="true"
            class="size-4 transition-transform group-data-[state=open]:rotate-90"
          />
          {{ t('share.notify.advanced') }}
        </UiButton>
      </UiCollapsibleTrigger>
    </div>
    <UiCollapsibleContent class="flex flex-col gap-5">
      <UiField>
        <UiFieldLabel for="notify-channel">{{ t('share.notify.channel.label') }}</UiFieldLabel>
        <UiNativeSelect id="notify-channel" v-model="form.channel">
          <UiNativeSelectOption value="">{{ t('share.notify.channel.none') }}</UiNativeSelectOption>
          <UiNativeSelectOption v-if="channels.webhook" value="webhook">
            {{ t('share.notify.channel.webhook') }}
          </UiNativeSelectOption>
          <UiNativeSelectOption v-if="channels.mail" value="mail">
            {{ t('share.notify.channel.mail') }}
          </UiNativeSelectOption>
        </UiNativeSelect>
      </UiField>

      <template v-if="form.channel === 'webhook'">
        <UiField>
          <UiFieldLabel for="notify-url">{{ t('share.notify.url.label') }}</UiFieldLabel>
          <UiInput v-model="form.url" v-bind="describe('url')" type="url" autocomplete="off" />
          <UiFieldDescription id="notify-url-hint">{{ t('share.notify.url.hint') }}</UiFieldDescription>
          <UiFieldError v-if="invalid === 'url'" id="notify-url-error">{{ t(ERRORS.url) }}</UiFieldError>
        </UiField>
        <UiField>
          <UiFieldLabel for="notify-secret">{{ t('share.notify.secret.label') }}</UiFieldLabel>
          <UiInput
            v-model="form.secret"
            v-bind="describe('secret')"
            type="password"
            autocomplete="new-password"
          />
          <UiFieldDescription id="notify-secret-hint">{{ t('share.notify.secret.hint') }}</UiFieldDescription>
          <UiFieldError v-if="invalid === 'secret'" id="notify-secret-error">{{
            t(ERRORS.secret)
          }}</UiFieldError>
        </UiField>
        <UiField>
          <UiFieldLabel for="notify-label">{{ t('share.notify.name.label') }}</UiFieldLabel>
          <UiInput v-model="form.label" v-bind="describe('label')" autocomplete="off" />
          <UiFieldDescription id="notify-label-hint">{{ t('share.notify.name.hint') }}</UiFieldDescription>
          <UiFieldError v-if="invalid === 'label'" id="notify-label-error">{{
            t(ERRORS.label)
          }}</UiFieldError>
        </UiField>
      </template>

      <UiField v-if="form.channel === 'mail'">
        <UiFieldLabel for="notify-address">{{ t('share.notify.address.label') }}</UiFieldLabel>
        <UiInput v-model="form.address" v-bind="describe('address')" type="email" autocomplete="email" />
        <UiFieldDescription id="notify-address-hint">{{ t('share.notify.address.hint') }}</UiFieldDescription>
        <UiFieldError v-if="invalid === 'address'" id="notify-address-error">{{
          t(ERRORS.address)
        }}</UiFieldError>
      </UiField>
    </UiCollapsibleContent>
  </UiCollapsible>
</template>
