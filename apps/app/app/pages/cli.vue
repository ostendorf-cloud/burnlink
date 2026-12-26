<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
const localePath = useLocalePath()
useHead({ title: () => t('cli.title') })

// The docs are a run-time setting: without an address, the link is left out.
const docsUrl = ref('')
onMounted(async () => {
  docsUrl.value = (await settings()).docsUrl
})

// Commands, the same in every language.
const createCommands = 'burnlink create\nburnlink create --file report.pdf --lifetime 1h'
const openCommand = 'burnlink open'
const releaseUrl = 'https://github.com/ostendorf-cloud/burnlink/releases/latest'
</script>

<template>
  <div class="flex flex-col gap-6">
    <div class="flex flex-col gap-2">
      <h1 class="text-2xl font-semibold">{{ t('cli.title') }}</h1>
      <p class="text-muted-foreground">{{ t('cli.lead') }}</p>
    </div>

    <section class="flex flex-col gap-3 rounded-lg border p-5">
      <h2 class="text-lg font-semibold">{{ t('cli.install.title') }}</h2>
      <p class="text-muted-foreground">{{ t('cli.install.text') }}</p>
      <p>
        <a
          :href="releaseUrl"
          target="_blank"
          rel="noopener noreferrer"
          class="text-primary underline underline-offset-4"
          >{{ t('cli.install.link') }}<span class="sr-only"> {{ t('footer.newTab') }}</span></a
        >
      </p>
    </section>

    <section class="flex flex-col gap-3 rounded-lg border p-5">
      <h2 class="text-lg font-semibold">{{ t('cli.create.title') }}</h2>
      <p class="text-muted-foreground">{{ t('cli.create.text') }}</p>
      <pre
        tabindex="0"
        class="overflow-x-auto rounded-md border bg-muted p-3 font-mono text-xs"
      ><code>{{ createCommands }}</code></pre>
      <p class="text-muted-foreground">{{ t('cli.create.server') }}</p>
    </section>

    <section class="flex flex-col gap-3 rounded-lg border p-5">
      <h2 class="text-lg font-semibold">{{ t('cli.open.title') }}</h2>
      <p class="text-muted-foreground">{{ t('cli.open.text') }}</p>
      <pre
        tabindex="0"
        class="overflow-x-auto rounded-md border bg-muted p-3 font-mono text-xs"
      ><code>{{ openCommand }}</code></pre>
      <p class="text-muted-foreground">{{ t('cli.open.passphrase') }}</p>
    </section>

    <p v-if="docsUrl">
      <a
        :href="docsUrl"
        target="_blank"
        rel="noopener noreferrer"
        class="text-primary underline underline-offset-4"
        >{{ t('cli.docs') }}<span class="sr-only"> {{ t('footer.newTab') }}</span></a
      >
    </p>

    <p>
      <NuxtLink :to="localePath('/')" class="text-primary underline underline-offset-4">{{
        t('cli.back')
      }}</NuxtLink>
    </p>
  </div>
</template>
