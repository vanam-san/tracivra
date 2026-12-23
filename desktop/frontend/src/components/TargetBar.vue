<script setup lang="ts">
import { useEventListener } from '@vueuse/core'
import { Command, Download } from '@lucide/vue'
import { ref } from 'vue'
import StatusBadge from '@/components/StatusBadge.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { SidebarTrigger } from '@/components/ui/sidebar'
import { useOutput } from '@/composables/useOutput'
import { useWorkspace } from '@/composables/useWorkspace'

defineEmits<{ commands: [] }>()
const app = useWorkspace()
const { save } = useOutput()
const form = ref<HTMLFormElement>()

useEventListener(window, 'keydown', (event: KeyboardEvent) => {
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'l') {
    event.preventDefault()
    form.value?.querySelector('input')?.select()
  }
})

function exportReport() {
  const name = (app.target?.value ?? 'report').replace(/[^a-z0-9.-]/gi, '-')
  return save(`tracivra-${name}.json`, JSON.stringify(app.report(), null, 2))
}
</script>

<template>
  <form ref="form" class="grid gap-1.5" @submit.prevent="app.accept()">
    <div class="flex flex-wrap items-center gap-2">
      <SidebarTrigger
        type="button"
        class="size-9 md:hidden"
        aria-label="Open navigation"
      />
      <Input
        v-model="app.input"
        aria-label="Domain, IP address, or URL"
        placeholder="Domain, IP address, or URL"
        autocomplete="off"
        autocapitalize="off"
        spellcheck="false"
        class="h-10 min-w-48 flex-1 bg-card font-mono md:text-[15px]"
        :aria-invalid="app.inputError ? true : undefined"
        :aria-describedby="app.inputError ? 'target-error' : undefined"
      />
      <StatusBadge v-if="app.target && !app.inputError" tone="good">
        {{ app.isIP ? 'Valid IP address' : 'Valid domain' }}
      </StatusBadge>
      <Button type="submit" variant="outline" size="lg">Set target</Button>
      <Button
        type="button"
        variant="outline"
        size="lg"
        :disabled="!app.hasResults"
        @click="exportReport"
      >
        <Download aria-hidden="true" />Export
      </Button>
      <Button
        type="button"
        variant="outline"
        size="icon-lg"
        aria-label="Open command menu"
        title="Command menu (Ctrl+K)"
        @click="$emit('commands')"
      >
        <Command aria-hidden="true" />
      </Button>
    </div>
    <p
      v-if="app.inputError"
      id="target-error"
      role="alert"
      class="text-sm text-destructive"
    >
      {{ app.inputError }}
    </p>
  </form>
</template>
