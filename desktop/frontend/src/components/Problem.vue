<script setup lang="ts">
import { CircleAlert } from '@lucide/vue'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'

defineProps<{ title: string }>()
</script>

<template>
  <Alert role="alert">
    <CircleAlert aria-hidden="true" />
    <AlertTitle>{{ title }}</AlertTitle>
    <AlertDescription class="wrap-anywhere">
      <slot />
      <div v-if="$slots.actions" class="mt-3 flex flex-wrap gap-2">
        <slot name="actions" />
      </div>
    </AlertDescription>
  </Alert>
</template>
