import { computed, reactive, ref, watch } from 'vue'
import { errorText, useTask } from '@/composables/useTask'
import { findings, headline, type View } from '@/lib/findings'
import { splitList } from '@/lib/format'
import {
  backend,
  type CompareResult,
  type DelegationOutcome,
  type DNSResult,
  type HealthResult,
  type PingOutcome,
  type RegistrationOutcome,
  type RouteOutcome,
  type Settings,
  type TargetInfo,
  type TCPResult,
} from '@/services/backend'

export type CheckId = 'dns' | 'compare' | 'registration' | 'ping' | 'health'
export const publicResolvers = ['google', 'cloudflare', 'quad9']

function createWorkspace() {
  const view = ref<View>('overview')
  const input = ref('')
  const inputError = ref('')
  const target = ref<TargetInfo>()
  const history = ref<string[]>([])
  const settingsError = ref('')
  const settings = ref<Settings>({
    resolver: 'system',
    record_type: 'A',
    timeout_seconds: 5,
    theme: 'system',
    history: false,
    custom_resolvers: [],
  })

  const dns = useTask<DNSResult>()
  const delegation = useTask<DelegationOutcome>()
  const compare = useTask<CompareResult>()
  const registration = useTask<RegistrationOutcome>()
  const ping = useTask<PingOutcome>()
  const route = useTask<RouteOutcome>()
  const tcp = useTask<TCPResult>()
  const health = useTask<HealthResult>()
  const tasks = [
    dns,
    delegation,
    compare,
    registration,
    ping,
    route,
    tcp,
    health,
  ]

  const form = reactive({
    record: 'A',
    resolver: 'system',
    transport: 'udp',
    compareRecord: 'A',
    compareWith: [...publicResolvers],
    family: 'auto',
    probes: '10',
    interval: '1000',
    selectors: '',
  })
  // Compare names third parties, so it starts unticked.
  const selected = reactive<Record<CheckId, boolean>>({
    dns: true,
    compare: false,
    registration: true,
    ping: true,
    health: true,
  })

  const isIP = computed(() => target.value?.kind === 'ip')
  const resolvers = computed(() => [
    'system',
    ...publicResolvers,
    ...settings.value.custom_resolvers.map((custom) => custom.name),
  ])

  let pingRun = ''
  let routeRun = ''
  let runs = 0
  let checkedSelectors = ''
  function listen() {
    backend.onPing((update) => {
      if (update.run === pingRun)
        ping.progress({ result: update.result, blocked: false, error: '' })
    })
    backend.onRoute((update) => {
      if (update.run === routeRun)
        route.progress({
          result: update.result,
          blocked: false,
          unsupported: false,
          error: '',
        })
    })
  }

  /** Accepts the typed target. Old results are cleared because they describe another host. */
  async function accept(value = input.value): Promise<boolean> {
    input.value = value
    inputError.value = ''
    try {
      const next = await backend.Validate(value)
      if (next.value !== target.value?.value) {
        tasks.forEach((task) => task.reset())
        form.record = next.kind === 'ip' ? 'PTR' : settings.value.record_type
        form.compareRecord = form.record
        // Selectors belong to one domain. Keep only what was typed since the last check.
        if (form.selectors === checkedSelectors) form.selectors = ''
      }
      target.value = next
      return true
    } catch (error) {
      inputError.value = errorText(error)
      return false
    }
  }

  async function ready(): Promise<string | undefined> {
    return (await accept()) ? target.value!.value : undefined
  }

  async function runDNS() {
    const name = await ready()
    if (name)
      await dns.run(() =>
        backend.DNS(name, form.record, form.resolver, form.transport),
      )
  }
  async function runDelegation() {
    const name = await ready()
    if (name && !isIP.value)
      await delegation.run(() => backend.Delegation(name, form.record))
  }
  async function runCompare() {
    const name = await ready()
    if (name)
      await compare.run(() =>
        backend.Compare(name, form.compareRecord, [...form.compareWith]),
      )
  }
  async function runRegistration(whois = false) {
    const name = await ready()
    if (name) await registration.run(() => backend.Registration(name, whois))
  }
  async function runPing() {
    const name = await ready()
    if (!name) return
    pingRun = String(++runs)
    const continuous = form.probes === 'continuous'
    await ping.run(() =>
      backend.Ping(pingRun, name, {
        count: continuous ? 0 : Number(form.probes),
        continuous,
        interval_ms: Number(form.interval),
        family: form.family,
        resolver: 'system',
      }),
    )
  }
  async function runRoute() {
    const name = await ready()
    if (!name) return
    routeRun = String(++runs)
    await route.run(() => backend.Route(routeRun, name, form.family, 'system'))
  }
  async function runTCP(port = 443) {
    const name = await ready()
    if (name) await tcp.run(() => backend.TCP(name, port, form.family))
  }
  async function runHealth() {
    const name = await ready()
    if (!name || isIP.value) return
    checkedSelectors = form.selectors
    await health.run(() => backend.Health(name, splitList(form.selectors)))
  }

  const checks = {
    dns: { task: dns, run: runDNS },
    compare: { task: compare, run: runCompare },
    registration: { task: registration, run: () => runRegistration() },
    ping: { task: ping, run: runPing },
    health: { task: health, run: runHealth },
  }
  const available = (id: CheckId) => id !== 'health' || !isIP.value
  const batch = ref<CheckId[]>([])
  const busy = computed(() =>
    batch.value.some((id) => checks[id].task.state.status === 'running'),
  )
  const finished = computed(
    () =>
      batch.value.filter((id) => checks[id].task.state.status !== 'running')
        .length,
  )

  async function runSelected() {
    if (!(await ready())) return
    // An endless ping would keep the batch from ever finishing.
    if (form.probes === 'continuous') form.probes = '10'
    batch.value = (Object.keys(checks) as CheckId[]).filter(
      (id) => selected[id] && available(id),
    )
    await Promise.all(batch.value.map((id) => checks[id].run()))
    if (settings.value.history) await loadHistory()
  }
  function cancelAll() {
    tasks.forEach((task) => task.cancel())
  }

  const reports = computed(() => ({
    dns: dns.state.data,
    registration: registration.state.data,
    ping: ping.state.data,
    health: health.state.data,
  }))
  const issues = computed(() => findings(reports.value))
  const title = computed(() =>
    headline(target.value?.display ?? '', reports.value, issues.value.length),
  )
  const hasResults = computed(() =>
    tasks.some((task) => task.state.data !== undefined),
  )

  function report() {
    return {
      target: target.value,
      created: new Date().toISOString(),
      dns: dns.state.data,
      delegation: delegation.state.data,
      compare: compare.state.data,
      registration: registration.state.data,
      ping: ping.state.data,
      route: route.state.data,
      tcp: tcp.state.data,
      health: health.state.data,
    }
  }

  async function loadHistory() {
    history.value = settings.value.history ? await backend.history() : []
  }
  async function loadSettings() {
    try {
      settings.value = await backend.loadSettings()
      form.record = form.compareRecord = settings.value.record_type
      form.resolver = settings.value.resolver
      await loadHistory()
    } catch (error) {
      settingsError.value = errorText(error)
    }
  }
  async function saveSettings(next: Settings) {
    await backend.saveSettings(next)
    settings.value = next
    settingsError.value = ''
    form.resolver = next.resolver
    form.compareWith = form.compareWith.filter((name) =>
      resolvers.value.includes(name),
    )
    await loadHistory()
  }

  const systemDark = matchMedia('(prefers-color-scheme: dark)')
  const prefersDark = ref(systemDark.matches)
  systemDark.addEventListener('change', (event) => {
    prefersDark.value = event.matches
  })
  const dark = computed(
    () =>
      settings.value.theme === 'dark' ||
      (settings.value.theme === 'system' && prefersDark.value),
  )
  watch(
    dark,
    (value) => {
      document.documentElement.classList.toggle('dark', value)
      document.documentElement.style.colorScheme = value ? 'dark' : 'light'
    },
    { immediate: true },
  )

  return reactive({
    view,
    input,
    inputError,
    target,
    isIP,
    history,
    settings,
    settingsError,
    resolvers,
    form,
    selected,
    dark,
    dns,
    delegation,
    compare,
    registration,
    ping,
    route,
    tcp,
    health,
    checks,
    available,
    batch,
    busy,
    finished,
    issues,
    title,
    hasResults,
    listen,
    accept,
    runDNS,
    runDelegation,
    runCompare,
    runRegistration,
    runPing,
    runRoute,
    runTCP,
    runHealth,
    runSelected,
    cancelAll,
    report,
    loadSettings,
    saveSettings,
    loadHistory,
  })
}

let workspace: ReturnType<typeof createWorkspace> | undefined
/** One workspace is shared by every view, so results survive moving between them. */
export function useWorkspace() {
  return (workspace ??= createWorkspace())
}
