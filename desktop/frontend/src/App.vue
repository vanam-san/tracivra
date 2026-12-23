<script setup lang="ts">
import { computed, nextTick, ref, watch, type Component } from 'vue'
import AppSidebar from '@/components/AppSidebar.vue'
import CommandMenu from '@/components/CommandMenu.vue'
import Problem from '@/components/Problem.vue'
import TargetBar from '@/components/TargetBar.vue'
import { SidebarInset, SidebarProvider } from '@/components/ui/sidebar'
import { Toaster } from '@/components/ui/sonner'
import { TooltipProvider } from '@/components/ui/tooltip'
import { useWorkspace } from '@/composables/useWorkspace'
import type { View } from '@/lib/findings'
import CompareView from '@/views/CompareView.vue'
import DnsView from '@/views/DnsView.vue'
import HealthView from '@/views/HealthView.vue'
import OverviewView from '@/views/OverviewView.vue'
import PingView from '@/views/PingView.vue'
import RegistrationView from '@/views/RegistrationView.vue'
import SettingsView from '@/views/SettingsView.vue'

const app = useWorkspace()
app.listen()
void app.loadSettings()

const views: Record<View, Component> = {
  overview: OverviewView,
  dns: DnsView,
  compare: CompareView,
  registration: RegistrationView,
  ping: PingView,
  health: HealthView,
  settings: SettingsView,
}
const current = computed(() => views[app.view])
const commands = ref(false)
const page = ref<HTMLElement>()

watch(
  () => app.view,
  async () => {
    await nextTick()
    page.value?.scrollTo({ top: 0 })
  },
)
</script>

<template>
  <TooltipProvider>
    <SidebarProvider
      class="h-dvh min-h-0"
      :style="{ '--sidebar-width': '13rem' }"
    >
      <AppSidebar />
      <SidebarInset class="min-w-0 overflow-hidden">
        <header class="px-4 pt-4 pb-3 md:px-6">
          <TargetBar @commands="commands = true" />
        </header>
        <div
          ref="page"
          class="min-h-0 flex-1 overflow-y-auto px-4 pt-1 pb-8 md:px-6"
        >
          <div class="mx-auto grid max-w-6xl gap-5">
            <Problem
              v-if="app.settingsError"
              title="Settings could not be read"
            >
              {{ app.settingsError }}. Default settings are in use.
            </Problem>
            <component :is="current" />
          </div>
        </div>
      </SidebarInset>
    </SidebarProvider>
    <CommandMenu v-model:open="commands" />
    <Toaster :theme="app.dark ? 'dark' : 'light'" position="bottom-right" />
  </TooltipProvider>
</template>
