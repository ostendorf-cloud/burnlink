<!-- Copyright 2026 Simon Ostendorf -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

<script setup lang="ts">
import { OPERATOR } from './operator'

// The English imprint says what ImprintTextDe.vue says. The German text is the binding one.
</script>

<template>
  <div class="flex flex-col gap-6 text-text">
    <p class="text-text-muted">
      This English text is a convenience translation. The German version is the legally binding one.
      <a class="text-accent-text hover:underline" href="/de/imprint" lang="de" hreflang="de"
        >View the German version</a
      >
    </p>

    <section class="flex flex-col gap-3">
      <p>
        {{ OPERATOR.name }}<br />
        {{ OPERATOR.street }}<br />
        {{ OPERATOR.postalCode }} {{ OPERATOR.city }}, {{ OPERATOR.country }}
      </p>
    </section>

    <section class="flex flex-col gap-3">
      <h2 class="text-xl font-semibold text-text">Contact</h2>
      <p>
        Phone:
        <a class="text-accent-text hover:underline" :href="OPERATOR.phoneHref">{{
          OPERATOR.phone
        }}</a><br />
        Email:
        <a class="text-accent-text hover:underline" :href="`mailto:${OPERATOR.email}`">{{
          OPERATOR.email
        }}</a>
      </p>
    </section>

    <section class="flex flex-col gap-3">
      <h2 class="text-xl font-semibold text-text">VAT ID</h2>
      <p>VAT identification number per Section 27a of the German VAT Act: {{ OPERATOR.vatId }}</p>
    </section>

    <section class="flex flex-col gap-3">
      <h2 class="text-xl font-semibold text-text">
        Editorially responsible under Section 18(2) of the German Interstate Media Treaty (MStV)
      </h2>
      <p>
        {{ OPERATOR.name }}<br />
        {{ OPERATOR.street }}<br />
        {{ OPERATOR.postalCode }} {{ OPERATOR.city }}, {{ OPERATOR.country }}
      </p>
    </section>
  </div>
</template>
