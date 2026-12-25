<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// The first stop of the keyboard: jumps over the navigation to the content.
const { t } = useI18n()

// Only the focus moves. The fragment of a link holds the id and the key of a secret, and a change
// of it would throw them away.
function skip() {
  document.getElementById('main')?.focus()
}
</script>

<template>
  <UiButton
    as-child
    variant="outline"
    class="fixed top-2 left-2 z-50 -translate-y-16 focus-visible:translate-y-0"
  >
    <a href="#main" @click.prevent="skip">{{ t('a11y.skip') }}</a>
  </UiButton>
</template>
