<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { Flame } from '@lucide/vue'

import { footerVersion } from '../../../version'
import { displayName } from '../../shared/brand'

const { t } = useI18n()
const { burnlinkVersion } = useAppConfig()
const version = computed(() =>
  footerVersion(burnlinkVersion, t('footer.development'), (value) => t('footer.version', { value })),
)
const localePath = useLocalePath()
const { languages, language, languageName } = useLanguage()

// The imprint, the privacy policy and the docs are run-time settings: without an address, the link
// is left out.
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
const year = new Date().getFullYear()
</script>

<template>
  <div class="flex min-h-dvh flex-col">
    <SkipLink />
    <CustomSiteHeader
      v-model="language"
      class="px-4 sm:px-6"
      container-class="max-w-7xl px-0 sm:px-0"
      :home-to="localePath('/')"
      :home-label="displayName"
      :nav-label="t('nav.label')"
      :locales="languages"
      :language-label="t('preferences.languageNow', { name: languageName })"
      :theme-label="t('preferences.theme')"
      :light-label="t('theme.light')"
      :dark-label="t('theme.dark')"
      :system-label="t('theme.system')"
    >
      <template #logo>
        <span class="flex items-center gap-2 text-lg font-semibold">
          <Flame class="size-5 text-primary" aria-hidden="true" />
          {{ displayName }}
        </span>
      </template>
    </CustomSiteHeader>

    <main id="main" tabindex="-1" class="flex-1 px-4 py-8 outline-none sm:px-6">
      <CustomPageFrame kind="full"><slot /></CustomPageFrame>
    </main>

    <CustomSiteFooter
      :version="version"
      container-class="max-w-7xl"
      :copyright="t('footer.copyright', { year, name: displayName })"
      :repository-url="sourceUrl"
      :docs-url="docsUrl"
      :imprint-url="imprintUrl"
      :privacy-url="privacyUrl"
      :repository-label="t('footer.source')"
      :docs-label="t('footer.docs')"
      :imprint-label="t('footer.imprint')"
      :privacy-label="t('footer.privacy')"
      :links-label="t('footer.label')"
      :legal-label="t('footer.legal')"
      :links="[
        { to: localePath('/security'), label: t('footer.security') },
        { to: localePath('/request'), label: t('footer.request') },
        { to: localePath('/cli'), label: t('footer.cli') },
      ]"
    />
  </div>
</template>
