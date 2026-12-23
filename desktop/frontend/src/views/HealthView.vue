<script setup lang="ts">
import { computed } from 'vue'
import PageHeader from '@/components/PageHeader.vue'
import Panel from '@/components/Panel.vue'
import Problem from '@/components/Problem.vue'
import Stats from '@/components/Stats.vue'
import StatusBadge, { type Tone } from '@/components/StatusBadge.vue'
import TaskView from '@/components/TaskView.vue'
import { Button } from '@/components/ui/button'
import { useWorkspace } from '@/composables/useWorkspace'

const app = useWorkspace()
const data = computed(() => app.health.state.data)
const badges: Record<string, { tone: Tone; label: string }> = {
  pass: { tone: 'good', label: 'Pass' },
  review: { tone: 'review', label: 'Review' },
  fail: { tone: 'bad', label: 'Fail' },
  info: { tone: 'neutral', label: 'Info' },
  unavailable: { tone: 'neutral', label: 'Not checked' },
}
const groups = computed(() => {
  const names = [...new Set(data.value?.checks.map((check) => check.group))]
  return names.map((name) => ({
    name,
    checks: data.value!.checks.filter((check) => check.group === name),
  }))
})
const count = (status: string) =>
  String(
    data.value?.checks.filter((check) => check.status === status).length ?? 0,
  )
const stats = computed(() => [
  { label: 'Passed', value: count('pass') },
  { label: 'To review', value: count('review') },
  { label: 'Failed', value: count('fail') },
  { label: 'For information', value: count('info') },
])
</script>

<template>
  <PageHeader
    title="Domain health"
    :description="
      data
        ? `DNS setup checks for ${data.zone}, with the evidence behind each one.`
        : 'DNS setup checks, asked directly of the domain\'s own name servers.'
    "
  />
  <Problem v-if="app.isIP" title="Domain health needs a domain name">
    The current target is an IP address. Enter a domain to check its name
    servers, DNSSEC, and email records.
  </Problem>
  <template v-else>
    <div>
      <Button
        v-if="app.health.state.status === 'running'"
        size="lg"
        variant="outline"
        @click="app.health.cancel()"
        >Cancel</Button
      >
      <Button v-else size="lg" @click="app.runHealth()">{{
        data ? 'Run checks again' : 'Run checks'
      }}</Button>
    </div>
    <TaskView
      :state="app.health.state"
      idle="Select Run checks to test delegation, DNSSEC, and email records."
      running="Asking each name server…"
      @retry="app.runHealth()"
    >
      <div class="grid gap-5">
        <Panel><Stats :items="stats" /></Panel>
        <Panel v-for="group in groups" :key="group.name" :title="group.name">
          <ul class="divide-y divide-border">
            <li
              v-for="check in group.checks"
              :key="check.name"
              class="grid items-center gap-x-4 gap-y-1 py-2.5 sm:grid-cols-[6rem_10rem_minmax(0,1fr)]"
            >
              <StatusBadge :tone="badges[check.status]?.tone ?? 'neutral'">
                {{ badges[check.status]?.label ?? check.status }}
              </StatusBadge>
              <span class="font-medium">{{ check.name }}</span>
              <span class="wrap-anywhere">{{ check.detail }}</span>
            </li>
          </ul>
        </Panel>
      </div>
    </TaskView>
  </template>
</template>
