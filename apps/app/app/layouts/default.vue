<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { Flame } from '@lucide/vue'

const { t } = useI18n()
const localePath = useLocalePath()

// The imprint and the privacy policy are hosted by the operator elsewhere, and so are the docs. Their
// addresses are run-time settings: without one, the link is left out.
const imprintUrl = ref('')
const privacyUrl = ref('')
const docsUrl = ref('')
onMounted(async () => {
  const loaded = await settings()
  imprintUrl.value = loaded.imprintUrl
  privacyUrl.value = loaded.privacyUrl
  docsUrl.value = loaded.docsUrl
})
const sourceUrl = 'https://github.com/ostendorf-cloud/burnlink'
</script>

<template>
  <div class="flex min-h-dvh flex-col">
    <SkipLink />
    <header class="border-b">
      <div class="mx-auto flex max-w-2xl items-center justify-between gap-3 px-4 py-3">
        <NuxtLink
          :to="localePath('/')"
          class="flex items-center gap-2 rounded-sm text-lg font-semibold focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none"
        >
          <Flame class="size-5 text-primary" aria-hidden="true" />
          {{ t('app.name') }}
        </NuxtLink>
        <div class="flex items-center gap-1">
          <LocaleMenu />
          <ColorModeButton />
        </div>
      </div>
    </header>

    <main id="main" tabindex="-1" class="mx-auto w-full max-w-2xl flex-1 px-4 py-8 outline-none">
      <slot />
    </main>

    <footer class="border-t">
      <nav
        :aria-label="t('footer.label')"
        class="mx-auto flex max-w-2xl flex-wrap gap-x-4 gap-y-1 px-4 py-4 text-sm text-muted-foreground"
      >
        <NuxtLink :to="localePath('/security')" class="underline-offset-4 hover:underline">{{
          t('footer.security')
        }}</NuxtLink>
        <NuxtLink :to="localePath('/request')" class="underline-offset-4 hover:underline">{{
          t('footer.request')
        }}</NuxtLink>
        <NuxtLink :to="localePath('/cli')" class="underline-offset-4 hover:underline">{{
          t('footer.cli')
        }}</NuxtLink>
        <a
          v-if="docsUrl"
          :href="docsUrl"
          target="_blank"
          rel="noopener noreferrer"
          class="underline-offset-4 hover:underline"
          >{{ t('footer.docs') }}<span class="sr-only"> {{ t('footer.newTab') }}</span></a
        >
        <a
          v-if="imprintUrl"
          :href="imprintUrl"
          target="_blank"
          rel="noopener noreferrer"
          class="underline-offset-4 hover:underline"
          >{{ t('footer.imprint') }}<span class="sr-only"> {{ t('footer.newTab') }}</span></a
        >
        <a
          v-if="privacyUrl"
          :href="privacyUrl"
          target="_blank"
          rel="noopener noreferrer"
          class="underline-offset-4 hover:underline"
          >{{ t('footer.privacy') }}<span class="sr-only"> {{ t('footer.newTab') }}</span></a
        >
        <a
          :href="sourceUrl"
          target="_blank"
          rel="noopener noreferrer"
          class="underline-offset-4 hover:underline"
          >{{ t('footer.source') }}<span class="sr-only"> {{ t('footer.newTab') }}</span></a
        >
      </nav>
    </footer>
  </div>
</template>
