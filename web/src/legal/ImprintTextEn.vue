<!-- Copyright 2026 Simon Ostendorf -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

<script setup lang="ts">
import OperatorAddress from './OperatorAddress.vue'
import OperatorContact from './OperatorContact.vue'
import OperatorLine from './OperatorLine'
import OperatorUnavailable from './OperatorUnavailable.vue'
import { isTokenOperator, useOperator } from './operator'

// The English imprint says what ImprintTextDe.vue says. The German text is the binding one.
// The operator comes from the deployment. A value that is not set leaves its line out, and a
// page without an operator shows a status line that names nobody. In the prerender the operator is a set of tokens, and the
// editorial section names the operator only: contentResponsible shows after the browser render.
const operator = useOperator()
const tokens = isTokenOperator(operator)
</script>

<template>
  <div class="flex flex-col gap-6 text-text">
    <p class="text-text-muted">
      This English text is a convenience translation. The German version is the legally binding one.
      <a class="text-accent-text hover:underline" href="/de/imprint" lang="de" hreflang="de"
        >View the German version</a
      >
    </p>

    <template v-if="operator">
      <section class="flex flex-col gap-3">
        <OperatorAddress :operator="operator" />
      </section>

      <section class="flex flex-col gap-3">
        <h2 class="text-xl font-semibold text-text">Contact</h2>
        <OperatorContact :operator="operator" phone-label="Phone" email-label="Email" />
      </section>

      <OperatorLine field="representative">
        <section class="flex flex-col gap-3">
          <h2 class="text-xl font-semibold text-text">Represented by</h2>
          <p>{{ operator.representative }}</p>
        </section>
      </OperatorLine>

      <OperatorLine field="register">
        <section class="flex flex-col gap-3">
          <h2 class="text-xl font-semibold text-text">Register entry</h2>
          <p>{{ operator.register }}</p>
        </section>
      </OperatorLine>

      <OperatorLine field="vatId">
        <section class="flex flex-col gap-3">
          <h2 class="text-xl font-semibold text-text">VAT ID</h2>
          <p>
            VAT identification number per Section 27a of the German VAT Act: {{ operator.vatId }}
          </p>
        </section>
      </OperatorLine>

      <section class="flex flex-col gap-3">
        <h2 class="text-xl font-semibold text-text">
          Editorially responsible under Section 18(2) of the German Interstate Media Treaty (MStV)
        </h2>
        <!-- A named person is shown with the operator's postal address, which Section 18(2) MStV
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
    <OperatorUnavailable v-else message="The operator details are not available at the moment." />
  </div>
</template>
