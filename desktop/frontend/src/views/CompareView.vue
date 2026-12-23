<script setup lang="ts">
import { computed } from 'vue'
import Choice from '@/components/Choice.vue'
import PageHeader from '@/components/PageHeader.vue'
import Panel from '@/components/Panel.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import TaskView from '@/components/TaskView.vue'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { useWorkspace } from '@/composables/useWorkspace'
import { answerKey, answered, ms, resolverLabel } from '@/lib/format'
import { recordTypes } from '@/lib/options'

const app = useWorkspace()
const data = computed(() => app.compare.state.data)
const good = computed(() => data.value?.results.filter(answered) ?? [])
const slowest = computed(() => Math.max(1, ...good.value.map((r) => r.rtt_ms)))
const recipients = computed(() =>
  app.form.compareWith.map(resolverLabel).join(', '),
)
// The most common answer is only a reference point, not the correct one.
const reference = computed(() => {
  const counts = new Map<string, number>()
  for (const result of good.value) {
    const key = answerKey(result)
    counts.set(key, (counts.get(key) ?? 0) + 1)
  }
  return [...counts].sort((a, b) => b[1] - a[1])[0]?.[0]
})
const differs = computed(() =>
  good.value.some((r) => answerKey(r) !== reference.value),
)

const verdict = computed(() => {
  if (good.value.length < 2) return 'Not enough answers to compare'
  return differs.value ? 'Answers differ' : 'Answers match'
})

function toggle(name: string, on: boolean) {
  app.form.compareWith = app.resolvers.filter((item) =>
    item === name ? on : app.form.compareWith.includes(item),
  )
}
</script>

<template>
  <PageHeader
    title="Resolver compare"
    description="The same question, sent to several resolvers from this computer."
  />
  <Panel>
    <form class="grid gap-4" @submit.prevent="app.runCompare()">
      <div class="flex flex-wrap items-end gap-x-6 gap-y-3">
        <Choice
          v-model="app.form.compareRecord"
          label="Record type"
          :options="recordTypes(app.isIP)"
        />
        <fieldset>
          <legend class="mb-2 text-sm font-medium">Resolvers</legend>
          <div class="flex min-h-9 flex-wrap items-center gap-x-5 gap-y-2">
            <label
              v-for="name in app.resolvers"
              :key="name"
              class="flex items-center gap-2"
            >
              <Checkbox
                :model-value="app.form.compareWith.includes(name)"
                @update:model-value="toggle(name, $event === true)"
              />
              {{ resolverLabel(name) }}
            </label>
          </div>
        </fieldset>
      </div>
      <div
        class="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-accent px-3 py-2.5 text-accent-foreground"
      >
        <p v-if="app.form.compareWith.length >= 2" class="flex-1 basis-64">
          <strong class="font-semibold">{{ recipients }}</strong> will receive
          {{ app.target?.value ?? 'the name' }} and the record type
          {{ app.form.compareRecord }}.
        </p>
        <p v-else class="flex-1 basis-64">Choose at least two resolvers.</p>
        <Button
          v-if="app.compare.state.status === 'running'"
          type="button"
          size="lg"
          variant="outline"
          class="text-foreground"
          @click="app.compare.cancel()"
        >
          Cancel
        </Button>
        <Button
          v-else
          type="submit"
          size="lg"
          :disabled="
            app.form.compareWith.length < 2 || app.form.compareWith.length > 8
          "
        >
          Send to {{ app.form.compareWith.length }} resolvers
        </Button>
      </div>
    </form>
  </Panel>

  <TaskView
    :state="app.compare.state"
    idle="Nothing has been sent to these resolvers."
    running="Waiting for the resolvers…"
    @retry="app.runCompare()"
  >
    <div v-if="data" class="grid gap-5">
      <Panel v-if="good.length" title="Time to answer">
        <ul class="grid gap-3">
          <li
            v-for="result in good"
            :key="result.resolver"
            class="grid grid-cols-[minmax(0,8rem)_minmax(0,1fr)_5rem] items-center gap-3"
          >
            <span class="truncate font-medium">{{
              resolverLabel(result.resolver)
            }}</span>
            <span
              class="h-5 rounded bg-primary"
              :style="{
                width: `${Math.max(2, (result.rtt_ms / slowest) * 100)}%`,
              }"
            />
            <span class="text-right tabular-nums">{{ ms(result.rtt_ms) }}</span>
          </li>
        </ul>
        <p class="mt-3 text-muted-foreground">
          DNS query RTT for this one question. This is not ping to the target.
        </p>
      </Panel>
      <Panel :title="verdict">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Resolver</TableHead>
              <TableHead>Response</TableHead>
              <TableHead>TTL</TableHead>
              <TableHead>Answers</TableHead>
              <TableHead>Compared</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-for="result in data.results" :key="result.resolver">
              <TableCell class="font-medium">{{
                resolverLabel(result.resolver)
              }}</TableCell>
              <TableCell class="whitespace-normal">{{
                result.resolver === 'system' && answered(result)
                  ? 'Answered'
                  : result.status
              }}</TableCell>
              <TableCell class="tabular-nums">{{
                (result.records?.[0]?.ttl ?? -1) < 0
                  ? '–'
                  : `${result.records![0]!.ttl} s`
              }}</TableCell>
              <TableCell
                class="min-w-56 font-mono text-[13px] whitespace-normal wrap-anywhere"
              >
                {{
                  result.records?.map((record) => record.value).join(', ') ||
                  result.error ||
                  'No records'
                }}
              </TableCell>
              <TableCell>
                <StatusBadge v-if="!answered(result)" tone="review"
                  >No answer</StatusBadge
                >
                <StatusBadge
                  v-else-if="answerKey(result) === reference"
                  tone="good"
                  >Same</StatusBadge
                >
                <StatusBadge v-else tone="neutral">Different</StatusBadge>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
        <p v-if="differs" class="mt-3 text-muted-foreground">
          Different answers can be normal for sites that use a CDN.
        </p>
      </Panel>
    </div>
  </TaskView>
</template>
