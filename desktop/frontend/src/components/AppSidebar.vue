<script setup lang="ts">
import Logo from '@/components/Logo.vue'
import { navigation } from '@/components/navigation'
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from '@/components/ui/sidebar'
import { useWorkspace } from '@/composables/useWorkspace'
import type { View } from '@/lib/findings'

const app = useWorkspace()
const { setOpenMobile } = useSidebar()

function show(view: View) {
  app.view = view
  setOpenMobile(false)
}
</script>

<template>
  <Sidebar>
    <SidebarHeader class="flex-row items-center gap-2.5 px-4 pt-4 pb-2">
      <Logo />
      <span class="text-base font-semibold">Tracivra</span>
    </SidebarHeader>
    <SidebarContent>
      <SidebarGroup>
        <nav aria-label="Views">
          <SidebarMenu>
            <SidebarMenuItem v-for="item in navigation" :key="item.view">
              <SidebarMenuButton
                class="h-9"
                :is-active="app.view === item.view"
                :aria-current="app.view === item.view ? 'page' : undefined"
                @click="show(item.view)"
              >
                <component :is="item.icon" aria-hidden="true" />
                <span>{{ item.label }}</span>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </nav>
      </SidebarGroup>
    </SidebarContent>
    <SidebarFooter class="px-4 pb-4 text-xs text-muted-foreground">
      {{ app.settings.history ? 'History is on' : 'History is off' }}
    </SidebarFooter>
  </Sidebar>
</template>
