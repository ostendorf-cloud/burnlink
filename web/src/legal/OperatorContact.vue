<!-- Copyright 2026 Simon Ostendorf -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

<script setup lang="ts">
import { computed } from 'vue'

import { phoneHref, type Operator } from './operator'

// The contact lines of the operator. The phone line is optional and left out when the
// deployment sets no number. The email is required. The labels are the language's own.
const props = defineProps<{ operator: Operator; phoneLabel: string; emailLabel: string }>()

const telephone = computed(() => (props.operator.phone ? phoneHref(props.operator.phone) : null))
</script>

<template>
  <p>
    <template v-if="operator.phone">
      {{ phoneLabel }}:
      <a v-if="telephone" class="text-accent-text hover:underline" :href="telephone">{{
        operator.phone
      }}</a>
      <template v-else>{{ operator.phone }}</template><br />
    </template>
    {{ emailLabel }}:
    <a class="text-accent-text hover:underline" :href="`mailto:${operator.email}`">{{
      operator.email
    }}</a>
  </p>
</template>
