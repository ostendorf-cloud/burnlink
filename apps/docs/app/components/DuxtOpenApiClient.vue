<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// Replaces the component of @kirchdev/duxt-api-reference of the same name (Nuxt's layer override)
// with nothing. The layer has no option to turn the try-it client off. The API answers a request
// from another origin with 403 (decision 0002), so a client in the docs could only fail. The
// reference stays: the operations, the schemas and the answers are all generated from the contract.
</script>

<template>
  <div />
</template>
