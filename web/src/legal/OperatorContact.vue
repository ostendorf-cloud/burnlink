<!-- Copyright 2026 Simon Ostendorf -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

<script setup lang="ts">
import { computed } from 'vue'

import OperatorLine from './OperatorLine'
import { isTokenOperator, phoneHref, type Operator } from './operator'

// The contact lines of the operator. The phone line is optional and left out when the
// deployment sets no number. The email is required. The labels are the language's own.
// In the prerender the values are tokens, which sit in text only, so the email and the phone
// print as plain text and the links appear after the browser render.
const props = defineProps<{ operator: Operator; phoneLabel: string; emailLabel: string }>()

const tokens = computed(() => isTokenOperator(props.operator))
const telephone = computed(() =>
  props.operator.phone && !tokens.value ? phoneHref(props.operator.phone) : null,
)
</script>

<template>
  <p>
    <OperatorLine field="phone"
      >{{ phoneLabel }}:
      <a v-if="telephone" class="text-accent-text hover:underline" :href="telephone">{{
        operator.phone
      }}</a>
      <template v-else>{{ operator.phone }}</template><br
    /></OperatorLine>
    {{ emailLabel }}:
    <template v-if="tokens">{{ operator.email }}</template>
    <a v-else class="text-accent-text hover:underline" :href="`mailto:${operator.email}`">{{
      operator.email
    }}</a>
  </p>
</template>
