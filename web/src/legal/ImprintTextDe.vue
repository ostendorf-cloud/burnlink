<!-- Copyright 2026 Simon Ostendorf -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

<script setup lang="ts">
import OperatorAddress from './OperatorAddress.vue'
import OperatorContact from './OperatorContact.vue'
import { useOperator } from './operator'

// The German imprint follows the ostendorf.tech imprint. ImprintTextEn.vue says the same.
// The operator comes from the deployment. A value that is not set leaves its line out, and a
// page without an operator shows none.
const operator = useOperator()
</script>

<template>
  <div class="flex flex-col gap-6 text-text">
    <p class="text-text-muted">Rechtlich verbindlich ist die deutsche Fassung.</p>

    <template v-if="operator">
      <section class="flex flex-col gap-3">
        <OperatorAddress :operator="operator" />
      </section>

      <section class="flex flex-col gap-3">
        <h2 class="text-xl font-semibold text-text">Kontakt</h2>
        <OperatorContact :operator="operator" phone-label="Telefon" email-label="E-Mail" />
      </section>

      <section v-if="operator.vatId" class="flex flex-col gap-3">
        <h2 class="text-xl font-semibold text-text">Umsatzsteuer-ID</h2>
        <p>
          Umsatzsteuer-Identifikationsnummer gemäß §27a Umsatzsteuergesetz: {{ operator.vatId }}
        </p>
      </section>

      <section class="flex flex-col gap-3">
        <h2 class="text-xl font-semibold text-text">
          Redaktionell verantwortlich nach § 18 Abs. 2 MStV
        </h2>
        <OperatorAddress :operator="operator" />
      </section>
    </template>
  </div>
</template>
