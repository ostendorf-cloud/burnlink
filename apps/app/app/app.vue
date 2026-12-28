<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { displayName } from '../shared/brand'

const { locale } = useI18n()

useHead({
  htmlAttrs: { lang: locale },
  titleTemplate: (title) => (title ? `${title} - ${displayName}` : displayName),
  // The base path comes from the runtime config: the image builds with a placeholder.
  link: [{ rel: 'icon', type: 'image/svg+xml', href: `${useRuntimeConfig().app.baseURL}favicon.svg` }],
})
</script>

<template>
  <NuxtRouteAnnouncer />
  <NuxtLayout>
    <NuxtPage />
  </NuxtLayout>
</template>
