<!-- Copyright 2026 Simon Ostendorf -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

<script setup lang="ts">
import { useLanguage } from '@ostendorf-cloud/govue'

import PrivacyTextDe from './PrivacyTextDe.vue'
import PrivacyTextEn from './PrivacyTextEn.vue'

// The privacy text of burnlink, one component per language. German is the binding text. A change
// to what the server stores, logs or counts changes both in the same commit.
const { locale } = useLanguage()
</script>

<template>
  <PrivacyTextDe v-if="locale === 'de'" data-testid="privacy-de" />
  <PrivacyTextEn v-else data-testid="privacy-en" />
</template>
