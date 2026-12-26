<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import type { NuxtError } from '#app'
import { storeLocale } from '#ui/locale'

defineProps<{ error: NuxtError }>()
const { t } = useI18n()
const localePath = useLocalePath()
const loadFailed = useLoadFailed()

const { languages, language, languageName } = useLanguage()

function chooseLanguage(code: string) {
  storeLocale(code)
  language.value = code
}

function reload() {
  window.location.reload()
}
</script>

<template>
  <div class="fixed top-3 right-3 z-50 sm:top-4 sm:right-4">
    <!-- A page that did not load offers no language: a switch would leave the address. -->
    <CustomHeaderControls
      :model-value="language"
      :locales="loadFailed ? [] : languages"
      :language-label="t('preferences.languageNow', { name: languageName })"
      :theme-label="t('preferences.theme')"
      :light-label="t('theme.light')"
      :dark-label="t('theme.dark')"
      :system-label="t('theme.system')"
      @update:model-value="chooseLanguage"
    />
  </div>
  <main id="main" class="mx-auto flex min-h-dvh max-w-md flex-col justify-center gap-4 p-4">
    <template v-if="loadFailed">
      <h1 class="text-xl font-semibold">{{ t('errors.load.title') }}</h1>
      <p class="text-muted-foreground">{{ t('errors.load.text') }}</p>
      <div>
        <UiButton @click="reload">{{ t('errors.load.reload') }}</UiButton>
      </div>
    </template>
    <template v-else>
      <h1 class="text-xl font-semibold">{{ t('errors.page.title') }}</h1>
      <p class="text-muted-foreground">{{ t('errors.page.text') }}</p>
      <div>
        <UiButton as-child>
          <a :href="localePath('/')">{{ t('errors.page.home') }}</a>
        </UiButton>
      </div>
    </template>
  </main>
</template>
