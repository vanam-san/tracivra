<script setup lang="ts">
import { computed } from 'vue'
import LatencyChart from '@/components/LatencyChart.vue'
import PageHeader from '@/components/PageHeader.vue'
import Panel from '@/components/Panel.vue'
import StatusBadge, { type Tone } from '@/components/StatusBadge.vue'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Progress } from '@/components/ui/progress'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { useWorkspace, type CheckId } from '@/composables/useWorkspace'
import {
  answerKey,
  answered,
  date,
  ms,
  percent,
  resolverLabel,
} from '@/lib/format'

const app = useWorkspace()
const examples = ['example.com', '1.1.1.1', '2606:4700:4700::1111']
const labels: Record<CheckId, string> = {
  dns: 'DNS lookup',
  compare: 'Resolver compare',
  registration: 'Registration',
  ping: 'Ping',
  health: 'Domain health',
}

interface Row {
  id: CheckId
  tone: Tone
  status: string
  detail: string
}

// Names every third party before a check can send anything to it.
function recipients(id: CheckId): string {
  const names =
    id === 'compare'
      ? app.form.compareWith
      : id === 'dns'
        ? [app.form.resolver]
        : []
  const outside = names.filter((name) => name !== 'system').map(resolverLabel)
  return outside.length ? `Sends the target to ${outside.join(', ')}` : ''
}

function outcome(id: CheckId): Omit<Row, 'id'> {
  if (!app.available(id))
    return {
      tone: 'neutral',
      status: 'Not available',
      detail: 'Needs a domain name',
    }
  const state = app.checks[id].task.state
  if (state.status === 'idle')
    return {
      tone: 'neutral',
      status: 'Not run',
      detail: recipients(id),
    }
  if (state.status === 'running')
    return {
      tone: 'neutral',
      status: 'Running',
      detail:
        id === 'ping' && app.ping.state.data
          ? `${app.ping.state.data.result.sent} probes sent`
          : '',
    }
  if (state.status === 'error')
    return { tone: 'bad', status: 'Failed', detail: state.error }
  if (state.data === undefined)
    return { tone: 'neutral', status: 'Cancelled', detail: '' }

  if (id === 'dns') {
    const data = app.dns.state.data!
    const count = data.records?.length ?? 0
    return answered(data)
      ? {
          tone: 'good',
          status: 'Answered',
          detail: `${count} ${data.type} ${count === 1 ? 'record' : 'records'} from ${resolverLabel(data.resolver)}`,
        }
      : { tone: 'review', status: data.status, detail: data.error ?? '' }
  }
  if (id === 'compare') {
    const data = app.compare.state.data!
    const good = data.results.filter(answered)
    const same = new Set(good.map(answerKey)).size <= 1
    if (good.length < 2)
      return { tone: 'review', status: 'Incomplete', detail: data.summary }
    return {
      tone: same ? 'good' : 'neutral',
      status: same ? 'Same' : 'Differs',
      detail: data.summary,
    }
  }
  if (id === 'registration') {
    const data = app.registration.state.data!
    if (data.error)
      return {
        tone: 'review',
        status: data.not_found ? 'No record' : 'Failed',
        detail: data.not_found ? 'The registry has no record' : data.error,
      }
    const expires = data.result.details?.expires
    return {
      tone: 'good',
      status: 'Found',
      detail: expires
        ? `Expires ${date(expires)}`
        : `From ${data.result.protocol}`,
    }
  }
  if (id === 'ping') {
    const { result, blocked, error } = app.ping.state.data!
    if (blocked)
      return {
        tone: 'review',
        status: 'Blocked',
        detail: 'This computer does not allow ping',
      }
    if (result.sent === 0)
      return { tone: 'review', status: 'Failed', detail: error }
    return {
      tone: result.lost ? 'review' : 'good',
      status: result.lost ? `${percent(result.loss_percent)} loss` : 'Replies',
      detail: `${result.received} of ${result.sent} replies${result.stats_ms ? `, ${ms(result.stats_ms.median)} median ICMP RTT` : ''}`,
    }
  }
  const { checks } = app.health.state.data!
  const count = (status: string) =>
    checks.filter((check) => check.status === status).length
  const review = count('review') + count('fail')
  return {
    tone: count('fail') ? 'bad' : review ? 'review' : 'good',
    status: review ? `${review} to review` : 'No problems',
    detail: `${count('pass')} passed, ${count('info')} for information`,
  }
}

const rows = computed<Row[]>(() =>
  (Object.keys(labels) as CheckId[]).map((id) => ({ id, ...outcome(id) })),
)
const nothingSelected = computed(
  () =>
    !rows.value.some((row) => app.selected[row.id] && app.available(row.id)),
)
const description = computed(() => {
  if (app.busy) return `${app.finished} of ${app.batch.length} checks finished`
  return app.hasResults
    ? 'Checked from this computer'
    : 'Nothing is sent until you run a check.'
})
const pingData = computed(() => app.ping.state.data)
</script>

<template>
  <section
    v-if="!app.target"
    class="grid min-h-[60vh] place-content-center justify-items-center gap-4 text-center"
  >
    <svg aria-hidden="true" viewBox="0 0 320 60" class="w-72" fill="none">
      <path
        d="M40 30H280"
        class="stroke-primary/35"
        stroke-width="3"
        stroke-dasharray="6 8"
      />
      <circle cx="40" cy="30" r="20" class="fill-primary" />
      <circle
        cx="120"
        cy="30"
        r="11"
        class="fill-accent stroke-primary"
        stroke-width="3"
      />
      <circle
        cx="200"
        cy="30"
        r="11"
        class="fill-accent stroke-primary"
        stroke-width="3"
      />
      <circle
        cx="280"
        cy="30"
        r="20"
        class="fill-card stroke-primary"
        stroke-width="3"
      />
      <path
        d="m271 30 6 6 12-12"
        class="stroke-primary"
        stroke-width="3"
        stroke-linecap="round"
        stroke-linejoin="round"
      />
    </svg>
    <h1 class="text-2xl font-semibold tracking-tight text-balance">
      Enter a domain or IP address to begin
    </h1>
    <p class="max-w-md text-sm text-muted-foreground">
      Look up its DNS records, find who registered it, and test the connection
      from this computer. Nothing is sent until you run a check.
    </p>
    <div class="flex flex-wrap justify-center gap-2">
      <Button
        v-for="example in examples"
        :key="example"
        variant="outline"
        size="lg"
        class="font-mono font-normal"
        @click="app.accept(example)"
      >
        {{ example }}
      </Button>
    </div>
  </section>

  <template v-else>
    <PageHeader
      :title="
        app.busy
          ? `Checking ${app.target.display}`
          : app.hasResults
            ? app.title
            : `Ready to check ${app.target.display}`
      "
      :description="description"
    />
    <div
      class="grid items-start gap-5"
      :class="{
        'lg:grid-cols-[minmax(0,5fr)_minmax(0,2fr)]': app.issues.length > 0,
      }"
    >
      <Panel title="Checks">
        <template #actions>
          <Button
            v-if="app.busy"
            variant="outline"
            size="lg"
            @click="app.cancelAll()"
          >
            Cancel
          </Button>
          <Button
            v-else
            size="lg"
            :disabled="nothingSelected"
            @click="app.runSelected()"
          >
            Run selected
          </Button>
        </template>
        <Progress
          v-if="app.busy"
          class="mb-3"
          aria-label="Checks finished"
          :model-value="(app.finished / app.batch.length) * 100"
        />
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Check</TableHead>
              <TableHead>Status</TableHead>
              <TableHead>Result</TableHead>
              <TableHead><span class="sr-only">Details</span></TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-for="row in rows" :key="row.id">
              <TableCell>
                <label class="flex min-h-8 items-center gap-2.5 font-medium">
                  <Checkbox
                    v-model="app.selected[row.id]"
                    :disabled="app.busy || !app.available(row.id)"
                  />
                  {{ labels[row.id] }}
                </label>
              </TableCell>
              <TableCell
                ><StatusBadge :tone="row.tone">{{
                  row.status
                }}</StatusBadge></TableCell
              >
              <TableCell class="min-w-52 whitespace-normal">{{
                row.detail
              }}</TableCell>
              <TableCell class="text-right">
                <Button
                  variant="link"
                  :aria-label="`Open ${labels[row.id]}`"
                  @click="app.view = row.id"
                >
                  Open
                </Button>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </Panel>
      <Panel v-if="app.issues.length" title="To review">
        <ul class="divide-y divide-border">
          <li v-for="issue in app.issues" :key="issue.title + issue.detail">
            <button
              type="button"
              class="w-full rounded-sm py-2.5 text-left outline-none hover:underline focus-visible:ring-3 focus-visible:ring-ring/50"
              @click="app.view = issue.view"
            >
              <span class="block font-medium">{{ issue.title }}</span>
              <span class="block text-muted-foreground wrap-anywhere">{{
                issue.detail
              }}</span>
            </button>
          </li>
        </ul>
      </Panel>
    </div>
    <Panel
      v-if="pingData && pingData.result.sent > 0"
      :title="`Ping to ${pingData.result.address}, ICMP RTT in ms`"
    >
      <LatencyChart :result="pingData.result" />
    </Panel>
  </template>
</template>
