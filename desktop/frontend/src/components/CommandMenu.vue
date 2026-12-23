<script setup lang="ts">
import { useEventListener } from '@vueuse/core'
import { History, Play, Square } from '@lucide/vue'
import { navigation } from '@/components/navigation'
import {
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command'
import { useWorkspace } from '@/composables/useWorkspace'

const app = useWorkspace()
const open = defineModel<boolean>('open', { required: true })

useEventListener(window, 'keydown', (event: KeyboardEvent) => {
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
    event.preventDefault()
    open.value = !open.value
  }
})

// A resting mouse pointer can clear the highlight while results change, so Enter
// falls back to the top match. With a highlight, the list stops this event.
function pickFirst() {
  document.querySelector<HTMLElement>('[data-slot="command-item"]')?.click()
}

function act(action: () => unknown) {
  open.value = false
  void action()
}
</script>

<template>
  <CommandDialog
    v-model:open="open"
    title="Command menu"
    description="Go to a view or run a check"
  >
    <div @keydown.enter="pickFirst">
      <CommandInput placeholder="Go to a view or run a check" />
    </div>
    <CommandList>
      <CommandEmpty>No matching command.</CommandEmpty>
      <CommandGroup heading="Go to">
        <CommandItem
          v-for="item in navigation"
          :key="item.view"
          :value="`go-${item.view}`"
          @select="act(() => (app.view = item.view))"
        >
          <component :is="item.icon" aria-hidden="true" />{{ item.label }}
        </CommandItem>
      </CommandGroup>
      <CommandGroup heading="Actions">
        <CommandItem value="run" @select="act(() => app.runSelected())">
          <Play aria-hidden="true" />Run selected checks
        </CommandItem>
        <CommandItem value="cancel" @select="act(() => app.cancelAll())">
          <Square aria-hidden="true" />Cancel running checks
        </CommandItem>
      </CommandGroup>
      <CommandGroup v-if="app.history.length" heading="Recent targets">
        <CommandItem
          v-for="name in app.history.slice(0, 8)"
          :key="name"
          :value="`target-${name}`"
          @select="act(() => app.accept(name))"
        >
          <History aria-hidden="true" />{{ name }}
        </CommandItem>
      </CommandGroup>
    </CommandList>
  </CommandDialog>
</template>
