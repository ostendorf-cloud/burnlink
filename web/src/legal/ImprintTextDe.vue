<!-- Copyright 2026 Simon Ostendorf -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

<script setup lang="ts">
import OperatorAddress from './OperatorAddress.vue'
import OperatorContact from './OperatorContact.vue'
import OperatorLine from './OperatorLine'
import OperatorUnavailable from './OperatorUnavailable.vue'
import { isTokenOperator, useOperator } from './operator'

// The German imprint follows the ostendorf.tech imprint. ImprintTextEn.vue says the same.
// The operator comes from the deployment. A value that is not set leaves its line out, and a
// page without an operator shows a status line that names nobody. In the prerender the operator is a set of tokens, and the
// editorial section names the operator only: contentResponsible shows after the browser render.
const operator = useOperator()
const tokens = isTokenOperator(operator)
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

      <OperatorLine field="representative">
        <section class="flex flex-col gap-3">
          <h2 class="text-xl font-semibold text-text">Vertretungsberechtigt</h2>
          <p>{{ operator.representative }}</p>
        </section>
      </OperatorLine>

      <OperatorLine field="register">
        <section class="flex flex-col gap-3">
          <h2 class="text-xl font-semibold text-text">Registereintrag</h2>
          <p>{{ operator.register }}</p>
        </section>
      </OperatorLine>

      <OperatorLine field="vatId">
        <section class="flex flex-col gap-3">
          <h2 class="text-xl font-semibold text-text">Umsatzsteuer-ID</h2>
          <p>
            Umsatzsteuer-Identifikationsnummer gemäß §27a Umsatzsteuergesetz: {{ operator.vatId }}
          </p>
        </section>
      </OperatorLine>

      <section class="flex flex-col gap-3">
        <h2 class="text-xl font-semibold text-text">
          Redaktionell verantwortlich nach § 18 Abs. 2 MStV
        </h2>
        <!-- A named person is shown with the operator's postal address, which § 18 Abs. 2 MStV
             asks for next to the name. Without one, the operator is the responsible party. -->
        <p v-if="operator.contentResponsible && !tokens">
          {{ operator.contentResponsible }}<br />
          {{ operator.street }}<br />
          {{ operator.postalCode }} {{ operator.city }}
          <template v-if="operator.country"><br />{{ operator.country }}</template>
        </p>
        <OperatorAddress v-else :operator="operator" />
      </section>
    </template>
    <OperatorUnavailable v-else message="Die Angaben zum Betreiber sind derzeit nicht verfügbar." />
  </div>
</template>
