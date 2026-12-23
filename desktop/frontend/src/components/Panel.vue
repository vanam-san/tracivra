<script setup lang="ts">
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'

defineProps<{ title?: string }>()
</script>

<template>
  <Card>
    <CardHeader
      v-if="title"
      class="flex flex-wrap items-center justify-between gap-2"
    >
      <CardTitle
        role="heading"
        aria-level="2"
        class="text-base font-semibold"
        >{{ title }}</CardTitle
      >
      <div class="flex flex-wrap gap-2"><slot name="actions" /></div>
    </CardHeader>
    <CardContent><slot /></CardContent>
  </Card>
</template>
