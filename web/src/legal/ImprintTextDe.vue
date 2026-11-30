<!-- Copyright 2026 Simon Ostendorf -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

<script setup lang="ts">
import { OPERATOR } from './operator'

// The German imprint follows the ostendorf.tech imprint. ImprintTextEn.vue says the same.
</script>

<template>
  <div class="flex flex-col gap-6 text-text">
    <p class="text-text-muted">Rechtlich verbindlich ist die deutsche Fassung.</p>

    <section class="flex flex-col gap-3">
      <p>
        {{ OPERATOR.name }}<br />
        {{ OPERATOR.street }}<br />
        {{ OPERATOR.postalCode }} {{ OPERATOR.city }}
      </p>
    </section>

    <section class="flex flex-col gap-3">
      <h2 class="text-xl font-semibold text-text">Kontakt</h2>
      <p>
        Telefon:
        <a class="text-accent-text hover:underline" :href="OPERATOR.phoneHref">{{
          OPERATOR.phone
        }}</a><br />
        E-Mail:
        <a class="text-accent-text hover:underline" :href="`mailto:${OPERATOR.email}`">{{
          OPERATOR.email
        }}</a>
      </p>
    </section>

    <section class="flex flex-col gap-3">
      <h2 class="text-xl font-semibold text-text">Umsatzsteuer-ID</h2>
      <p>Umsatzsteuer-Identifikationsnummer gemäß §27a Umsatzsteuergesetz: {{ OPERATOR.vatId }}</p>
    </section>

    <section class="flex flex-col gap-3">
      <h2 class="text-xl font-semibold text-text">
        Redaktionell verantwortlich nach § 18 Abs. 2 MStV
      </h2>
      <p>
        {{ OPERATOR.name }}<br />
        {{ OPERATOR.street }}<br />
        {{ OPERATOR.postalCode }} {{ OPERATOR.city }}
      </p>
    </section>
  </div>
</template>
