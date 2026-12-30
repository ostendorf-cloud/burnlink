<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// The two ways to hand in a secret: a text, or a file instead of it. A new fileKey renders a new
// file input: the old one would keep the file and its name.
defineProps<{ file: File | null; fileKey: number }>()
const emit = defineEmits<{ 'update:file': [file: File | null] }>()
const text = defineModel<string>('text', { required: true })
const { t } = useI18n()

function onFileChange(event: Event) {
  emit('update:file', (event.target as HTMLInputElement).files?.[0] ?? null)
}

async function removeFile() {
  const input = document.getElementById('secret-file')
  if (input instanceof HTMLInputElement) input.value = ''
  emit('update:file', null)
  await nextTick()
  document.getElementById('secret-text')?.focus()
}
</script>

<template>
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
    <div v-if="file">
      <UiButton type="button" variant="outline" @click="removeFile">
        {{ t('share.file.remove') }}
      </UiButton>
    </div>
  </UiField>
</template>
