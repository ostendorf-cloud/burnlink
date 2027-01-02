<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// Replaces the component of @kirchdev/duxt-api-reference of the same name (Nuxt's layer override)
// with nothing. The layer has no option to turn the try-it client off. The API answers only its own
// origin and those in ALLOWED_ORIGINS, which name the app, and cross-site POSTs always get 403.
// Keep the docs read-only. The reference comes from the contract.
</script>

<template>
  <div />
</template>
