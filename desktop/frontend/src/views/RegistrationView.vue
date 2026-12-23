<script setup lang="ts">
import { computed, ref } from 'vue'
import PageHeader from '@/components/PageHeader.vue'
import Panel from '@/components/Panel.vue'
import Problem from '@/components/Problem.vue'
import TaskView from '@/components/TaskView.vue'
import { Button } from '@/components/ui/button'
import { useOutput } from '@/composables/useOutput'
import { useWorkspace } from '@/composables/useWorkspace'
import { date } from '@/lib/format'
import { backend } from '@/services/backend'

const app = useWorkspace()
const { copy } = useOutput()
const showRaw = ref(false)
const outcome = computed(() => app.registration.state.data)
const result = computed(() => outcome.value?.result)
const details = computed(() => result.value?.details)
const raw = computed(() =>
  result.value?.rdap
    ? JSON.stringify(result.value.rdap, null, 2)
    : (result.value?.whois ?? ''),
)
const none = 'Not published'
const fields = computed(() => {
  const d = details.value
  if (!d) return []
  const rows: [string, string][] = [['Name', d.name || d.handle || none]]
  if (d.network_range)
    rows.push(['Network', d.network_range], ['Country', d.country || none])
  else
    rows.push(
      ['Registrar', d.registrar || none],
      ['Name servers', d.name_servers?.join('\n') || none],
      ['DNSSEC', d.dnssec || none],
    )
  rows.push(
    ['Status', d.status?.join('\n') || none],
    [
      'Registrant',
      d.registrant_redacted ? 'Redacted by the registry' : d.registrant || none,
    ],
    ['Abuse contact', d.abuse_contact || none],
  )
  return rows
})
const dates = computed<[string, string][]>(() => [
  ['Created', date(details.value?.created)],
  ['Updated', date(details.value?.updated)],
  ['Expires', date(details.value?.expires)],
])
</script>

<template>
  <PageHeader
    title="Registration"
    description="Public details from the authoritative RDAP service, with WHOIS as fallback."
  />
  <div class="flex flex-wrap gap-2">
    <Button
      v-if="app.registration.state.status === 'running'"
      size="lg"
      variant="outline"
      @click="app.registration.cancel()"
    >
      Cancel
    </Button>
    <template v-else>
      <Button size="lg" @click="app.runRegistration()"
        >Look up registration</Button
      >
      <Button size="lg" variant="outline" @click="app.runRegistration(true)"
        >Use WHOIS</Button
      >
    </template>
  </div>

  <TaskView
    :state="app.registration.state"
    idle="Select Look up registration to ask the registry."
    running="Finding the registry and reading its record…"
    @retry="app.runRegistration()"
  >
    <Problem
      v-if="outcome?.not_found"
      title="The registry has no record for this name"
    >
      This does not guarantee that the name can be registered.
    </Problem>
    <Problem
      v-else-if="outcome?.error"
      title="Registration details are unavailable"
    >
      {{ outcome.error }} {{ result?.notice }}
    </Problem>
    <div v-else-if="result" class="grid gap-5">
      <div
        class="grid items-start gap-5 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]"
      >
        <Panel :title="app.isIP ? 'Network' : 'Domain'">
          <dl class="divide-y divide-border">
            <div
              v-for="[label, value] in fields"
              :key="label"
              class="grid gap-1 py-2.5 sm:grid-cols-[9rem_minmax(0,1fr)]"
            >
              <dt class="text-muted-foreground">{{ label }}</dt>
              <dd class="whitespace-pre-line wrap-anywhere">{{ value }}</dd>
            </div>
          </dl>
        </Panel>
        <div class="grid gap-5">
          <Panel title="Dates">
            <dl class="divide-y divide-border">
              <div
                v-for="[label, value] in dates"
                :key="label"
                class="grid grid-cols-[6rem_minmax(0,1fr)] py-2.5"
              >
                <dt class="text-muted-foreground">{{ label }}</dt>
                <dd :class="label === 'Expires' && 'font-medium'">
                  {{ value }}
                </dd>
              </div>
            </dl>
          </Panel>
          <Panel title="Source">
            <p>{{ result.protocol }}, answered in {{ result.elapsed }}</p>
            <p v-if="result.notice" class="mt-1 text-muted-foreground">
              {{ result.notice }}
            </p>
            <Button
              v-if="result.source.startsWith('https://')"
              variant="link"
              class="h-auto max-w-full justify-start p-0 text-left whitespace-normal wrap-anywhere"
              @click="backend.open(result.source)"
            >
              {{ result.source }}
            </Button>
            <p v-else class="font-mono text-[13px]">{{ result.source }}</p>
          </Panel>
        </div>
      </div>
      <Panel title="Raw response">
        <template #actions>
          <Button
            variant="outline"
            :aria-expanded="showRaw"
            @click="showRaw = !showRaw"
          >
            {{ showRaw ? 'Hide' : 'Show' }}
          </Button>
          <Button variant="outline" @click="copy(raw, 'Response')">Copy</Button>
        </template>
        <pre
          v-if="showRaw"
          tabindex="0"
          class="max-h-96 overflow-auto rounded-lg bg-background p-3 font-mono text-[13px]"
          >{{ raw }}</pre>
        <p v-else class="text-muted-foreground">
          The full record exactly as the service sent it.
        </p>
      </Panel>
    </div>
  </TaskView>
</template>
