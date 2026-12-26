<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// The choice of a lifetime within the limits of the server. Without limits there is no choice, and
// the server applies its default.
const props = defineProps<{ limits?: SecretConfig['lifetime'] }>()
const lifetime = defineModel<string>({ required: true })
const { t } = useI18n()

const PRESETS = [300, 3600, 86400, 604800]

function describe(seconds: number): string {
  if (seconds % 86400 === 0) return t('share.lifetime.days', { count: seconds / 86400 })
  if (seconds % 3600 === 0) return t('share.lifetime.hours', { count: seconds / 3600 })
  if (seconds % 60 === 0) return t('share.lifetime.minutes', { count: seconds / 60 })
  return t('share.lifetime.seconds', { count: seconds })
}

const options = computed(() => {
  const limits = props.limits
  if (!limits) return []
  const seconds = new Set<number>([limits.defaultSeconds])
  for (const preset of PRESETS) {
    if (preset >= limits.minSeconds && preset <= limits.maxSeconds) seconds.add(preset)
  }
  return [...seconds].sort((a, b) => a - b).map((value) => ({ value: String(value), label: describe(value) }))
})
</script>

<template>
  <UiField v-if="options.length > 0">
    <UiFieldLabel for="secret-lifetime">{{ t('share.lifetime.label') }}</UiFieldLabel>
    <UiNativeSelect id="secret-lifetime" v-model="lifetime">
      <UiNativeSelectOption v-for="option in options" :key="option.value" :value="option.value">
        {{ option.label }}
      </UiNativeSelectOption>
    </UiNativeSelect>
  </UiField>
</template>
