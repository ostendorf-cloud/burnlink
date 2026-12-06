<!-- Copyright 2026 Simon Ostendorf -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

<script setup lang="ts">
// The line a legal page shows when it carries no operator, so the visitor sees that data is
// missing instead of an empty section. It names nobody. The text is the language's own.
defineProps<{ message: string }>()
</script>

<template>
  <p role="status" class="text-text-muted">{{ message }}</p>
</template>
