<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// Replaces the component of @kirchdev/duxt-api-reference of the same name (Nuxt's layer override)
// with nothing. The layer has no option to turn the try-it client off. Production uses one origin for the app and API.
// ALLOWED_ORIGINS supports separate local origins, but cross-site POSTs still get 403.
// Keep the docs read-only. The reference comes from the contract.
</script>

<template>
  <div />
</template>
