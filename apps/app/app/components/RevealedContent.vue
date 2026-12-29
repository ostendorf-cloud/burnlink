<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// An opened text or file. The page creates and releases the download URL itself, so that it can do
// so while it wipes.
defineProps<{ content: Content | null; downloadUrl: string }>()
const { t } = useI18n()
</script>

<template>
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
      class="wrap-anywhere text-primary underline underline-offset-4"
      data-testid="revealed-file"
      >{{ t('reveal.done.download', { name: safeName(content.name) }) }}</a
    >
  </p>
</template>
