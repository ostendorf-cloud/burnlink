<!-- Copyright 2026 Simon Ostendorf -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

<script setup lang="ts">
import OperatorLine from './OperatorLine'
import type { Operator } from './operator'

// The postal address of the operator, as the imprint and the privacy text both print it. The
// country is optional and its line is left out when the deployment sets none.
defineProps<{ operator: Operator }>()
</script>

<template>
  <p>
    {{ operator.name }}<br />
    {{ operator.street }}<br />
    {{ operator.postalCode }} {{ operator.city }}
    <OperatorLine field="country"><br />{{ operator.country }}</OperatorLine>
  </p>
</template>
