<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { displayName } from '../../shared/brand'

const { t, n } = useI18n()
const localePath = useLocalePath()
useHead({ title: () => t('security.title') })

// The numbers come from the format itself, so a change to crypto.ts cannot leave this page
// claiming the old ones.
const iterations = n(PBKDF2_ITERATIONS)
// Technical notation, the same in every language.
const linkShape = 'https://burnlink.de/en-US/s#<id>.<key>'
const layout = 'version | flags | salt (16, passphrase only) | iv (12) | ciphertext + tag (16)'
</script>

<template>
  <div class="flex flex-col gap-6 [&_li]:max-w-prose [&_dd]:max-w-prose">
    <div class="flex flex-col gap-2">
      <h1 class="text-2xl font-semibold">{{ t('security.title') }}</h1>
      <p class="max-w-prose text-muted-foreground">{{ t('security.lead') }}</p>
    </div>

    <section data-layout-frame="content" class="flex flex-col gap-3 rounded-lg border p-5">
      <h2 class="text-lg font-semibold">{{ t('security.server.title') }}</h2>
      <div>
        <dl class="flex flex-col gap-4">
          <div class="flex flex-col gap-1">
            <dt class="text-sm font-medium">{{ t('security.server.stores.term') }}</dt>
            <dd class="text-muted-foreground">{{ t('security.server.stores.text') }}</dd>
          </div>
          <div class="flex flex-col gap-1">
            <dt class="text-sm font-medium">{{ t('security.server.notify.term') }}</dt>
            <dd class="text-muted-foreground">{{ t('security.server.notify.text') }}</dd>
          </div>
          <div class="flex flex-col gap-1">
            <dt class="text-sm font-medium">{{ t('security.server.sees.term') }}</dt>
            <dd class="text-muted-foreground">{{ t('security.server.sees.text') }}</dd>
          </div>
          <div class="flex flex-col gap-1">
            <dt class="text-sm font-medium">{{ t('security.server.never.term') }}</dt>
            <dd class="text-muted-foreground">{{ t('security.server.never.text') }}</dd>
          </div>
          <div class="flex flex-col gap-1">
            <dt class="text-sm font-medium">{{ t('security.server.browser.term') }}</dt>
            <dd class="text-muted-foreground">{{ t('security.server.browser.text') }}</dd>
          </div>
        </dl>
      </div>
    </section>

    <section data-layout-frame="content" class="flex flex-col gap-3 rounded-lg border p-5">
      <h2 class="text-lg font-semibold">{{ t('security.link.title') }}</h2>
      <div class="flex flex-col gap-3">
        <p class="overflow-x-auto font-mono text-sm">{{ linkShape }}</p>
        <ul class="flex list-disc flex-col gap-2 pl-5 text-muted-foreground">
          <li>{{ t('security.link.key') }}</li>
          <li>{{ t('security.link.fragment', { name: displayName }) }}</li>
          <li>{{ t('security.link.whole') }}</li>
        </ul>
      </div>
    </section>

    <section data-layout-frame="content" class="flex flex-col gap-3 rounded-lg border p-5">
      <h2 class="text-lg font-semibold">{{ t('security.crypto.title') }}</h2>
      <div class="flex flex-col gap-3">
        <p class="max-w-prose text-muted-foreground">{{ t('security.crypto.intro') }}</p>
        <pre class="overflow-x-auto rounded-md border bg-muted p-3 font-mono text-xs">{{ layout }}</pre>
        <ul class="flex list-disc flex-col gap-2 pl-5 text-muted-foreground">
          <li>{{ t('security.crypto.cipher') }}</li>
          <li>{{ t('security.crypto.key') }}</li>
          <li>{{ t('security.crypto.format', { version: VERSION }) }}</li>
          <li>{{ t('security.crypto.header') }}</li>
          <li>{{ t('security.crypto.padding', { block: PAD_BLOCK }) }}</li>
        </ul>
      </div>
    </section>

    <section data-layout-frame="content" class="flex flex-col gap-3 rounded-lg border p-5">
      <h2 class="text-lg font-semibold">{{ t('security.passphrase.title') }}</h2>
      <div>
        <ul class="flex list-disc flex-col gap-2 pl-5 text-muted-foreground">
          <li>{{ t('security.passphrase.factor') }}</li>
          <li>{{ t('security.passphrase.kdf', { iterations }) }}</li>
          <li>{{ t('security.passphrase.joined') }}</li>
          <li>{{ t('security.passphrase.fixed') }}</li>
          <li>{{ t('security.passphrase.channel') }}</li>
        </ul>
      </div>
    </section>

    <section data-layout-frame="content" class="flex flex-col gap-3 rounded-lg border p-5">
      <h2 class="text-lg font-semibold">{{ t('security.once.title') }}</h2>
      <div>
        <ul class="flex list-disc flex-col gap-2 pl-5 text-muted-foreground">
          <li>{{ t('security.once.atomic') }}</li>
          <li>{{ t('security.once.check') }}</li>
          <li>{{ t('security.once.click') }}</li>
          <li>{{ t('security.once.retry') }}</li>
          <li>{{ t('security.once.same') }}</li>
          <li>{{ t('security.once.limits') }}</li>
        </ul>
      </div>
    </section>

    <section data-layout-frame="content" class="flex flex-col gap-3 rounded-lg border p-5">
      <h2 class="text-lg font-semibold">{{ t('security.request.title') }}</h2>
      <div>
        <ul class="flex list-disc flex-col gap-2 pl-5 text-muted-foreground">
          <li>{{ t('security.request.key') }}</li>
          <li>{{ t('security.request.seal') }}</li>
          <li>{{ t('security.request.once') }}</li>
          <li>{{ t('security.request.lost') }}</li>
          <li>{{ t('security.request.swapped') }}</li>
          <li>{{ t('security.request.anyone') }}</li>
        </ul>
      </div>
    </section>

    <section data-layout-frame="content" class="flex flex-col gap-3 rounded-lg border p-5">
      <h2 class="text-lg font-semibold">{{ t('security.hardening.title') }}</h2>
      <div>
        <ul class="flex list-disc flex-col gap-2 pl-5 text-muted-foreground">
          <li>{{ t('security.hardening.csp') }}</li>
          <li>{{ t('security.hardening.assets') }}</li>
          <li>{{ t('security.hardening.referrer') }}</li>
          <li>{{ t('security.hardening.logs') }}</li>
          <li>{{ t('security.hardening.cache') }}</li>
        </ul>
      </div>
    </section>

    <section data-layout-frame="content" class="flex flex-col gap-3 rounded-lg border p-5">
      <h2 class="text-lg font-semibold">{{ t('security.limits.title') }}</h2>
      <div>
        <ul class="flex list-disc flex-col gap-2 pl-5 text-muted-foreground">
          <li>{{ t('security.limits.channel') }}</li>
          <li>{{ t('security.limits.history') }}</li>
          <li>{{ t('security.limits.weak') }}</li>
          <li>{{ t('security.limits.server') }}</li>
          <li>{{ t('security.limits.ends', { name: displayName }) }}</li>
          <li>{{ t('security.limits.visible') }}</li>
        </ul>
      </div>
    </section>

    <p>
      <NuxtLink :to="localePath('/')" class="text-primary underline underline-offset-4">{{
        t('security.back')
      }}</NuxtLink>
    </p>
  </div>
</template>
