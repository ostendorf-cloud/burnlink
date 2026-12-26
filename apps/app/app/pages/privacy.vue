<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { privacySections, sectionIds, type LegalLocale } from '~/legal/privacy'

const { t, locale } = useI18n()
const switchLocalePath = useSwitchLocalePath()
const loaded = useRuntimeSettings()
useHead({ title: () => t('privacy.title') })

const operator = computed(() => loaded.value?.operator ?? null)
const selfHosting = computed(() => loaded.value?.privacySelfHosting ?? '')
const hetznerHosting = computed(() => loaded.value?.privacyHetznerHosting ?? '')
const cloudflare = computed(() => loaded.value?.privacyCloudflare ?? '')
const hetznerMail = computed(() => loaded.value?.privacyHetznerMail ?? '')

// The sections that only this site has. The German text is the binding one.
const language = computed<LegalLocale>(() => (locale.value.startsWith('de') ? 'de-DE' : 'en-US'))
const sections = computed(() => sectionIds.map((id) => ({ id, ...privacySections[language.value][id] })))
</script>

<template>
  <CustomLegalPage
    :title="t('privacy.title')"
    :locale="locale"
    :operator="operator"
    :missing-label="t('legal.missing')"
    :german-to="switchLocalePath('de-DE')"
  >
    <LegalHosting :locale="locale" :self-hosting="selfHosting" :hetzner-hosting="hetznerHosting" />
    <LegalCloudflare :locale="locale" :cloudflare="cloudflare" />
    <LegalController :locale="locale" :operator="operator" />
    <LegalRights :locale="locale" />
    <LegalEncryption :locale="locale" :cloudflare="cloudflare" />
    <div :lang="language" class="flex flex-col gap-8">
      <section v-for="section in sections" :id="section.id" :key="section.id" class="flex flex-col gap-3">
        <h2 class="text-xl font-semibold">{{ section.title }}</h2>
        <template v-for="(block, index) in section.blocks" :key="index">
          <ul v-if="Array.isArray(block)" class="flex list-disc flex-col gap-2 pl-6">
            <li v-for="item in block" :key="item">{{ item }}</li>
          </ul>
          <p v-else>{{ block }}</p>
        </template>
      </section>
    </div>
    <LegalServerLogs :locale="locale" :self-hosting="selfHosting" :hetzner-hosting="hetznerHosting" />
    <LegalContact :locale="locale" :hetzner-mail="hetznerMail" />
  </CustomLegalPage>
</template>
