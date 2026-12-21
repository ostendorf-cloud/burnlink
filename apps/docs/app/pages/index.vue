<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// The product has no landing page, so the root of the documentation leads straight to the first page
// of Getting started, in the language of the route. This page replaces the landing page of the
// duxt layer (Nuxt's layer override). In the static export the redirect becomes a prerendered page
// with a meta refresh and a link, which needs no script. The root of the site has no language, so
// the redirect goes to the default language.
import { firstPage } from '~~/site'

const localeLink = useDuxtLink()

await navigateTo(localeLink(firstPage), { redirectCode: 301 })
</script>

<template>
  <div />
</template>
