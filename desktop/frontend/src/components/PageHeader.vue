<script setup lang="ts">
defineProps<{ title: string; description: string }>()
</script>

<template>
  <div>
    <h1
      class="text-2xl font-semibold tracking-tight text-balance wrap-anywhere"
    >
      {{ title }}
    </h1>
    <p class="mt-1 text-sm text-muted-foreground">{{ description }}</p>
  </div>
</template>
