<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import type { NuxtError } from '#app'

defineProps<{ error: NuxtError }>()
const { t } = useI18n()
const localePath = useLocalePath()
</script>

<template>
  <div class="fixed top-3 right-3 z-50 flex items-center gap-1 sm:top-4 sm:right-4">
    <LocaleMenu />
    <ColorModeButton />
  </div>
  <main id="main" class="mx-auto flex min-h-dvh max-w-md flex-col justify-center gap-4 p-4">
    <h1 class="text-xl font-semibold">{{ t('errors.page.title') }}</h1>
    <p class="text-muted-foreground">{{ t('errors.page.text') }}</p>
    <div>
      <UiButton as-child>
        <a :href="localePath('/')">{{ t('errors.page.home') }}</a>
      </UiButton>
    </div>
  </main>
</template>
