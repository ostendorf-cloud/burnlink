<!-- Copyright 2026 Simon Ostendorf -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

<script setup lang="ts">
import { useLanguage } from '@ostendorf-cloud/govue'

import ImprintTextDe from './ImprintTextDe.vue'
import ImprintTextEn from './ImprintTextEn.vue'

// The imprint text of burnlink, one component per language. German is the binding text.
const { locale } = useLanguage()
</script>

<template>
  <ImprintTextDe v-if="locale === 'de'" data-testid="imprint-de" />
  <ImprintTextEn v-else data-testid="imprint-en" />
</template>
