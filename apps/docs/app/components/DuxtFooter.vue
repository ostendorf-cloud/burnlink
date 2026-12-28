<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { footerVersion } from '../../../version'

const { t } = useI18n()
const { burnlinkVersion } = useAppConfig()
const version = computed(() =>
  footerVersion(burnlinkVersion, t('footer.development'), (value) => t('footer.version', { value })),
)
const duxt = useDuxtConfig()
const localeLink = useDuxtLink()
const consent = useDuxtConsent()
const sidebarFoot = inject(duxtSidebarFootKey, undefined)
const legal = computed(() => duxtLegalLinks(duxt.legal, duxt.footer?.legal, (key) => t(key)))
</script>

<template>
  <footer class="mx-auto mt-16 w-full max-w-(--duxt-container-width) px-4 lg:px-8">
    <div
      class="flex flex-col items-center gap-3 border-t py-5 text-sm text-muted-foreground sm:flex-row sm:justify-between sm:flex-wrap"
    >
      <div class="flex flex-wrap items-center justify-center gap-2">
        <NuxtLink :to="localeLink('/')" :aria-label="duxt.logo?.alt || duxt.title">
          <DuxtBrand size="sm" />
        </NuxtLink>
        <span v-if="duxt.footer?.copyright">{{ duxt.footer.copyright }}</span>
      </div>
      <a
        v-if="duxt.poweredBy !== false && duxt.layerVersion"
        :class="{ 'lg:hidden': sidebarFoot }"
        :href="duxt.layerHomepage ?? duxt.layerRepository"
        target="_blank"
        rel="noopener"
        class="hover:text-foreground"
      >
        {{ t('duxt.footer.poweredBy') }} duxt&nbsp;v{{ duxt.layerVersion }}
      </a>
      <div class="flex flex-wrap items-center justify-center gap-x-4 gap-y-1">
        <NuxtLink
          v-for="link in legal"
          :key="link.to"
          :to="localeLink(link.to)"
          :target="link.external ? '_blank' : undefined"
          :rel="link.external ? 'noopener' : undefined"
          class="hover:text-foreground"
          >{{ link.label }}</NuxtLink
        >
        <CustomAppVersion :version="version" />
        <button
          v-if="consent.connected.value"
          type="button"
          class="cursor-pointer hover:text-foreground"
          @click="consent.open()"
        >
          {{ t('duxt.footer.consent') }}
        </button>
      </div>
    </div>
  </footer>
</template>
