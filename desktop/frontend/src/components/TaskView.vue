<script setup lang="ts">
import Problem from '@/components/Problem.vue'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import type { TaskState } from '@/composables/useTask'

defineProps<{ state: TaskState<unknown>; idle: string; running: string }>()
defineEmits<{ retry: [] }>()
</script>

<template>
  <div aria-live="polite">
    <p
      v-if="state.status === 'idle'"
      class="rounded-xl border border-dashed border-border px-4 py-10 text-center text-sm text-muted-foreground"
    >
      {{ idle }}
    </p>
    <Problem
      v-else-if="state.status === 'error'"
      title="This check did not finish"
    >
      {{ state.error }}
      <template #actions>
        <Button variant="outline" size="lg" @click="$emit('retry')">
          Try again
        </Button>
      </template>
    </Problem>
    <template v-else-if="state.data === undefined">
      <div
        v-if="state.status === 'running'"
        class="grid gap-3 rounded-xl bg-card p-4 ring-1 ring-foreground/10"
      >
        <p class="text-sm text-muted-foreground">{{ running }}</p>
        <Skeleton class="h-4 w-3/5" />
        <Skeleton class="h-4 w-4/5" />
        <Skeleton class="h-4 w-2/5" />
      </div>
      <Problem v-else title="Cancelled">Nothing had arrived yet.</Problem>
    </template>
    <slot v-else />
  </div>
</template>
