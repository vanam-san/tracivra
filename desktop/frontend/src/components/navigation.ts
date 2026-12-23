import {
  Activity,
  Columns3,
  FileText,
  LayoutDashboard,
  Search,
  Settings2,
  ShieldCheck,
} from '@lucide/vue'
import type { Component } from 'vue'
import type { View } from '@/lib/findings'

export const navigation: { view: View; label: string; icon: Component }[] = [
  { view: 'overview', label: 'Overview', icon: LayoutDashboard },
  { view: 'dns', label: 'DNS lookup', icon: Search },
  { view: 'compare', label: 'Resolver compare', icon: Columns3 },
  { view: 'registration', label: 'Registration', icon: FileText },
  { view: 'ping', label: 'Ping and route', icon: Activity },
  { view: 'health', label: 'Domain health', icon: ShieldCheck },
  { view: 'settings', label: 'Settings', icon: Settings2 },
]
