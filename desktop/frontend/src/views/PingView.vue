<script setup lang="ts">
import { computed } from 'vue'
import Choice from '@/components/Choice.vue'
import LatencyChart from '@/components/LatencyChart.vue'
import PageHeader from '@/components/PageHeader.vue'
import Panel from '@/components/Panel.vue'
import Problem from '@/components/Problem.vue'
import Stats from '@/components/Stats.vue'
import TaskView from '@/components/TaskView.vue'
import { Button } from '@/components/ui/button'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { useWorkspace } from '@/composables/useWorkspace'
import { ms, percent } from '@/lib/format'

const app = useWorkspace()
const families = [
  { value: 'auto', label: 'Automatic' },
  { value: '4', label: 'IPv4' },
  { value: '6', label: 'IPv6' },
]
const counts = [
  { value: '4', label: '4' },
  { value: '10', label: '10' },
  { value: '20', label: '20' },
  { value: '60', label: '60' },
  { value: 'continuous', label: 'Until stopped' },
]
const intervals = [
  { value: '500', label: '0.5 seconds' },
  { value: '1000', label: '1 second' },
  { value: '5000', label: '5 seconds' },
]
const pinging = computed(() => app.ping.state.status === 'running')
const tracing = computed(() => app.route.state.status === 'running')
const ping = computed(() => app.ping.state.data)
const route = computed(() => app.route.state.data)
const tcp = computed(() => app.tcp.state.data)
const stats = computed(() => {
  const result = ping.value?.result
  if (!result) return []
  const s = result.stats_ms
  return [
    { label: 'Loss', value: percent(result.loss_percent) },
    { label: 'Replies', value: `${result.received} of ${result.sent}` },
    { label: 'Minimum', value: ms(s?.min) },
    { label: 'Median', value: ms(s?.median) },
    { label: 'Mean', value: ms(s?.mean) },
    { label: 'Maximum', value: ms(s?.max) },
    {
      label: 'Jitter',
      value: result.received > 1 ? ms(s?.jitter) : 'Not available',
    },
  ]
})
</script>

<template>
  <PageHeader
    title="Ping and route"
    description="ICMP sent from this computer to the target."
  />
  <Panel>
    <form
      class="flex flex-wrap items-end gap-3"
      @submit.prevent="app.runPing()"
    >
      <Choice
        v-model="app.form.family"
        label="Address family"
        :options="families"
        :disabled="pinging || tracing"
      />
      <Choice
        v-model="app.form.probes"
        label="Probes"
        :options="counts"
        :disabled="pinging"
      />
      <Choice
        v-model="app.form.interval"
        label="Interval"
        :options="intervals"
        :disabled="pinging"
      />
      <Button
        v-if="pinging"
        type="button"
        size="lg"
        variant="outline"
        @click="app.ping.cancel()"
        >Stop ping</Button
      >
      <Button v-else type="submit" size="lg">Start ping</Button>
      <Button
        v-if="tracing"
        type="button"
        size="lg"
        variant="outline"
        @click="app.route.cancel()"
        >Stop trace</Button
      >
      <Button
        v-else
        type="button"
        size="lg"
        variant="outline"
        @click="app.runRoute()"
        >Trace route</Button
      >
    </form>
  </Panel>

  <TaskView
    :state="app.ping.state"
    idle="Select Start ping to measure the round trip from this computer."
    running="Finding the address and sending the first probe…"
    @retry="app.runPing()"
  >
    <Problem v-if="ping?.blocked" title="Ping is blocked on this computer">
      The operating system refused to open an ICMP socket. DNS and registration
      checks still work. On Linux, an administrator can allow it with the
      net.ipv4.ping_group_range setting.
      <template #actions>
        <Button variant="outline" size="lg" @click="app.runTCP()"
          >Test TCP port 443</Button
        >
      </template>
    </Problem>
    <Problem
      v-else-if="ping && ping.result.sent === 0"
      title="Ping could not start"
    >
      {{ ping.error || 'No probe was sent.' }}
    </Problem>
    <Panel v-else-if="ping" :title="`${ping.result.address}, ICMP RTT in ms`">
      <template v-if="ping.result.received === 0 && !pinging" #actions>
        <Button variant="outline" @click="app.runTCP()"
          >Test TCP port 443</Button
        >
      </template>
      <LatencyChart :result="ping.result" />
      <Stats :items="stats" class="mt-4" />
      <p
        v-if="ping.result.received === 0 && !pinging"
        class="mt-3 text-muted-foreground"
      >
        No replies arrived. Many hosts and firewalls ignore ping, so this does
        not prove that the host is down.
      </p>
      <p
        v-else-if="app.ping.state.status === 'cancelled'"
        class="mt-3 text-muted-foreground"
      >
        Stopped after {{ ping.result.sent }} probes.
      </p>
    </Panel>
  </TaskView>

  <TaskView
    v-if="app.tcp.state.status !== 'idle'"
    :state="app.tcp.state"
    idle=""
    running="Connecting…"
    @retry="app.runTCP()"
  >
    <Panel v-if="tcp" :title="`TCP port ${tcp.port}`">
      <p v-if="tcp.status === 'connected'">
        Connected to {{ tcp.address }}. TCP connect time was
        <strong>{{ ms(tcp.connect_ms) }}</strong>, which is not an ICMP
        measurement.
      </p>
      <p v-else>Could not connect: {{ tcp.error }}</p>
    </Panel>
  </TaskView>

  <TaskView
    v-if="app.route.state.status !== 'idle'"
    :state="app.route.state"
    idle=""
    running="Probing the first hop…"
    @retry="app.runRoute()"
  >
    <Problem
      v-if="route?.blocked || route?.unsupported"
      title="Route tracing is not available on this computer"
    >
      {{ route.error }}
    </Problem>
    <Problem
      v-else-if="route?.error && !route.result.hops.length"
      title="The trace could not start"
    >
      {{ route.error }}
    </Problem>
    <Panel v-else-if="route" :title="tracing ? 'Route, tracing…' : 'Route'">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Hop</TableHead>
            <TableHead>Address</TableHead>
            <TableHead>No reply</TableHead>
            <TableHead>Median RTT</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-for="hop in route.result.hops" :key="hop.ttl">
            <TableCell class="tabular-nums">{{ hop.ttl }}</TableCell>
            <TableCell class="whitespace-normal wrap-anywhere">
              <span v-if="hop.address" class="font-mono text-[13px]">{{
                hop.address
              }}</span>
              <span v-else class="text-muted-foreground"
                >No reply. Many routers ignore probes.</span
              >
            </TableCell>
            <TableCell class="tabular-nums">{{
              percent(Math.round(hop.no_reply_percent))
            }}</TableCell>
            <TableCell class="tabular-nums">{{
              hop.received ? ms(hop.median_ms) : 'Not available'
            }}</TableCell>
          </TableRow>
        </TableBody>
      </Table>
      <p v-if="route.result.note" class="mt-3 text-muted-foreground">
        {{ route.result.note }}
      </p>
    </Panel>
  </TaskView>
</template>
