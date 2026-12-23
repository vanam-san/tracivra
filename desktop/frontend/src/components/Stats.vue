<script setup lang="ts">
defineProps<{ items: { label: string; value: string }[] }>()
</script>

<template>
  <dl class="grid grid-cols-[repeat(auto-fit,minmax(7.5rem,1fr))] gap-4">
    <div v-for="item in items" :key="item.label">
      <dt class="text-sm text-muted-foreground">{{ item.label }}</dt>
      <dd class="text-xl font-semibold tabular-nums wrap-anywhere">
        {{ item.value }}
      </dd>
    </div>
  </dl>
</template>
