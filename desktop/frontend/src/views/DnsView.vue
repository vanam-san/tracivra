<script setup lang="ts">
import { computed } from 'vue'
import Choice from '@/components/Choice.vue'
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
import { useOutput } from '@/composables/useOutput'
import { useWorkspace } from '@/composables/useWorkspace'
import { answered, csv, ms, resolverLabel, transportLabels } from '@/lib/format'
import { recordTypes } from '@/lib/options'

const app = useWorkspace()
const { copy } = useOutput()
const result = computed(() => app.dns.state.data)
const records = computed(() => result.value?.records ?? [])
const custom = computed(() =>
  app.settings.custom_resolvers.find((item) => item.name === app.form.resolver),
)
const transports = Object.entries(transportLabels).map(([value, label]) => ({
  value,
  label,
}))
const stats = computed(() => {
  const data = result.value
  if (!data) return []
  return [
    {
      label: 'Response',
      value:
        data.resolver === 'system' && answered(data) ? 'Answered' : data.status,
    },
    {
      label:
        data.resolver === 'system' ? 'System lookup time' : 'DNS query RTT',
      value: ms(data.rtt_ms),
    },
    { label: 'Answers', value: String(records.value.length) },
    {
      label: 'DNSSEC, per resolver',
      value:
        data.resolver === 'system'
          ? 'Not available'
          : data.resolver_validated
            ? 'Validated'
            : 'Not validated',
    },
  ]
})

function copyRecords() {
  return copy(
    csv([
      ['Name', 'Type', 'TTL', 'Value'],
      ...records.value.map((r) => [
        r.name,
        r.type,
        r.ttl < 0 ? '' : r.ttl,
        r.value,
      ]),
    ]),
    'Records',
  )
}
</script>

<template>
  <PageHeader
    title="DNS lookup"
    description="Query one record type through the resolver you choose."
  />
  <Panel>
    <form class="flex flex-wrap items-end gap-3" @submit.prevent="app.runDNS()">
      <Choice
        v-model="app.form.record"
        label="Record type"
        :options="recordTypes(app.isIP)"
      />
      <Choice
        v-model="app.form.resolver"
        label="Resolver"
        :options="
          app.resolvers.map((value) => ({ value, label: resolverLabel(value) }))
        "
      />
      <Choice
        v-if="app.form.resolver !== 'system' && !custom"
        v-model="app.form.transport"
        label="Transport"
        :options="transports"
      />
      <Button
        v-if="app.dns.state.status === 'running'"
        type="button"
        size="lg"
        variant="outline"
        @click="app.dns.cancel()"
      >
        Cancel
      </Button>
      <Button v-else type="submit" size="lg">Look up</Button>
      <Button
        type="button"
        size="lg"
        variant="outline"
        :disabled="app.isIP || app.delegation.state.status === 'running'"
        @click="app.runDelegation()"
      >
        Trace delegation
      </Button>
    </form>
    <p v-if="app.form.resolver !== 'system'" class="mt-3 text-muted-foreground">
      {{ custom ? custom.endpoint : resolverLabel(app.form.resolver) }} will
      receive this name and record type.
    </p>
  </Panel>

  <TaskView
    :state="app.dns.state"
    idle="Choose a record type and select Look up."
    running="Waiting for the resolver…"
    @retry="app.runDNS()"
  >
    <Panel v-if="result" title="Answer">
      <template #actions>
        <Button v-if="records.length" variant="outline" @click="copyRecords"
          >Copy CSV</Button
        >
      </template>
      <Stats :items="stats" class="mb-4" />
      <Table v-if="records.length">
        <TableHeader>
          <TableRow>
            <TableHead>Name</TableHead>
            <TableHead>Type</TableHead>
            <TableHead>TTL</TableHead>
            <TableHead>Value</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-for="(record, index) in records" :key="index">
            <TableCell class="font-mono text-[13px]">{{
              record.name
            }}</TableCell>
            <TableCell>{{ record.type }}</TableCell>
            <TableCell class="tabular-nums">{{
              record.ttl < 0 ? 'Not given' : `${record.ttl} s`
            }}</TableCell>
            <TableCell
              class="min-w-56 font-mono text-[13px] whitespace-normal wrap-anywhere"
              >{{ record.value }}</TableCell
            >
          </TableRow>
        </TableBody>
      </Table>
      <Problem
        v-else-if="result.status === 'NXDOMAIN'"
        title="This name does not exist"
      >
        {{ resolverLabel(result.resolver) }} answered NXDOMAIN for
        {{ result.query }}. Check the spelling.
      </Problem>
      <Problem
        v-else-if="result.status === 'timeout'"
        title="The resolver did not answer in time"
      >
        A timeout does not mean the domain is down.
      </Problem>
      <Problem v-else-if="result.error" title="No answer">{{
        result.error
      }}</Problem>
      <p v-else class="text-muted-foreground">
        The name exists, but it has no {{ result.type }} records.
      </p>
    </Panel>
  </TaskView>

  <TaskView
    v-if="app.delegation.state.status !== 'idle'"
    :state="app.delegation.state"
    idle=""
    running="Following referrals from the root…"
    @retry="app.runDelegation()"
  >
    <Panel v-if="app.delegation.state.data" title="Delegation path">
      <ol class="grid gap-4 sm:grid-cols-[repeat(auto-fit,minmax(12rem,1fr))]">
        <li
          v-for="step in app.delegation.state.data.result.steps"
          :key="step.zone"
        >
          <p class="font-medium">
            {{ step.zone === '.' ? 'Root' : step.zone }}
          </p>
          <p class="font-mono text-[13px] wrap-anywhere">{{ step.server }}</p>
          <p class="text-muted-foreground">
            {{
              step.refers_to
                ? `Refers to ${step.refers_to}`
                : `Authoritative answer, ${step.status}`
            }}
            in {{ ms(step.rtt_ms) }}
          </p>
        </li>
      </ol>
      <Problem
        v-if="app.delegation.state.data.error"
        class="mt-4"
        title="The trace stopped early"
      >
        {{ app.delegation.state.data.error }}
      </Problem>
    </Panel>
  </TaskView>
</template>
