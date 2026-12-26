<script setup lang="ts">
import { computed } from 'vue'
import PageHeader from '@/components/PageHeader.vue'
import Panel from '@/components/Panel.vue'
import Problem from '@/components/Problem.vue'
import Stats from '@/components/Stats.vue'
import StatusBadge, { type Tone } from '@/components/StatusBadge.vue'
import TaskView from '@/components/TaskView.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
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
        ? `Email, certificate, and DNS checks for ${data.zone}, with a suggested fix for each problem.`
        : 'Email, certificate, and DNS checks on one page, with a suggested fix for each problem.'
    "
  />
  <Problem v-if="app.isIP" title="Domain health needs a domain name">
    The current target is an IP address. Enter a domain to check its email
    records, certificate, and name servers.
  </Problem>
  <template v-else>
    <form
      class="flex flex-wrap items-end gap-3"
      @submit.prevent="app.runHealth()"
    >
      <div class="grid basis-72 gap-2">
        <Label for="dkim-selectors">DKIM selectors (optional)</Label>
        <Input
          id="dkim-selectors"
          v-model="app.form.selectors"
          class="h-9 bg-card font-mono"
          placeholder="s1, mail2026"
          aria-describedby="health-note"
          :disabled="app.health.state.status === 'running'"
        />
      </div>
      <Button
        v-if="app.health.state.status === 'running'"
        type="button"
        size="lg"
        variant="outline"
        @click="app.health.cancel()"
        >Cancel</Button
      >
      <Button v-else type="submit" size="lg">{{
        data ? 'Run checks again' : 'Run checks'
      }}</Button>
      <p id="health-note" class="basis-full text-sm text-muted-foreground">
        Common selectors are always tried. The check also connects to the target
        on port 443 to read its certificate.
      </p>
    </form>
    <TaskView
      :state="app.health.state"
      idle="Select Run checks to test email records, the certificate, and name servers."
      running="Checking email records, the certificate, and name servers…"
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
              <p v-if="check.fix" class="wrap-anywhere sm:col-start-3">
                <strong class="font-medium">Suggested fix:</strong>
                {{ check.fix }}
              </p>
            </li>
          </ul>
        </Panel>
      </div>
    </TaskView>
  </template>
</template>
