<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { toast } from 'vue-sonner'
import Choice from '@/components/Choice.vue'
import PageHeader from '@/components/PageHeader.vue'
import Panel from '@/components/Panel.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { errorText } from '@/composables/useTask'
import { useWorkspace } from '@/composables/useWorkspace'
import { resolverLabel, transportLabels } from '@/lib/format'
import { recordTypes } from '@/lib/options'
import { backend, type AppInfo, type Settings } from '@/services/backend'

const app = useWorkspace()
const info = ref<AppInfo>()
const blank = () => ({ name: '', endpoint: '', transport: 'udp' })
const draft = reactive(blank())
const draftError = ref('')
const timeouts = [3, 5, 10, 20].map((value) => ({
  value: String(value),
  label: `${value} seconds`,
}))
const themes = [
  { value: 'system', label: 'Match system' },
  { value: 'light', label: 'Light' },
  { value: 'dark', label: 'Dark' },
]

onMounted(async () => {
  info.value = await backend.info()
})

/** Each change saves at once. Go validates it, so a rejected value never sticks. */
async function change(patch: Partial<Settings>): Promise<string> {
  try {
    await app.saveSettings({ ...app.settings, ...patch })
    return ''
  } catch (error) {
    return errorText(error)
  }
}
async function update(patch: Partial<Settings>) {
  const problem = await change(patch)
  if (problem) toast.error(problem)
}
async function addResolver() {
  draftError.value = await change({
    custom_resolvers: [
      ...app.settings.custom_resolvers,
      {
        name: draft.name.trim(),
        endpoint: draft.endpoint.trim(),
        transport: draft.transport,
      },
    ],
  })
  if (!draftError.value) Object.assign(draft, blank())
}
function removeResolver(name: string) {
  return update({
    custom_resolvers: app.settings.custom_resolvers.filter(
      (item) => item.name !== name,
    ),
    resolver: app.settings.resolver === name ? 'system' : app.settings.resolver,
  })
}
async function clearHistory() {
  try {
    await backend.clearHistory()
    await app.loadHistory()
    toast.success('History cleared')
  } catch (error) {
    toast.error(errorText(error))
  }
}
</script>

<template>
  <PageHeader title="Settings" description="Saved on this computer only." />
  <Panel title="Lookups">
    <div class="flex flex-wrap gap-4">
      <Choice
        label="Default resolver"
        :model-value="app.settings.resolver"
        :options="
          app.resolvers.map((value) => ({ value, label: resolverLabel(value) }))
        "
        @update:model-value="update({ resolver: $event })"
      />
      <Choice
        label="Default record type"
        :model-value="app.settings.record_type"
        :options="recordTypes(false)"
        @update:model-value="update({ record_type: $event })"
      />
      <Choice
        label="Lookup timeout"
        :model-value="String(app.settings.timeout_seconds)"
        :options="timeouts"
        @update:model-value="update({ timeout_seconds: Number($event) })"
      />
    </div>
  </Panel>

  <Panel title="Custom resolvers">
    <Table v-if="app.settings.custom_resolvers.length" class="mb-4">
      <TableHeader>
        <TableRow>
          <TableHead>Name</TableHead>
          <TableHead>Endpoint</TableHead>
          <TableHead>Transport</TableHead>
          <TableHead><span class="sr-only">Actions</span></TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        <TableRow
          v-for="item in app.settings.custom_resolvers"
          :key="item.name"
        >
          <TableCell class="font-medium">{{ item.name }}</TableCell>
          <TableCell
            class="font-mono text-[13px] whitespace-normal wrap-anywhere"
            >{{ item.endpoint }}</TableCell
          >
          <TableCell>{{ transportLabels[item.transport] }}</TableCell>
          <TableCell class="text-right">
            <Button
              variant="ghost"
              :aria-label="`Remove ${item.name}`"
              @click="removeResolver(item.name)"
              >Remove</Button
            >
          </TableCell>
        </TableRow>
      </TableBody>
    </Table>
    <form class="flex flex-wrap items-end gap-3" @submit.prevent="addResolver">
      <div class="grid gap-2">
        <Label for="resolver-name">Name</Label>
        <Input
          id="resolver-name"
          v-model="draft.name"
          class="h-9 w-40"
          placeholder="Home router"
        />
      </div>
      <div class="grid flex-1 basis-56 gap-2">
        <Label for="resolver-endpoint">Endpoint</Label>
        <Input
          id="resolver-endpoint"
          v-model="draft.endpoint"
          class="h-9 font-mono"
          :placeholder="
            draft.transport === 'doh'
              ? 'https://dns.example/dns-query'
              : draft.transport === 'dot'
                ? 'dns.example'
                : '192.168.1.1'
          "
          :aria-invalid="draftError ? true : undefined"
          aria-describedby="resolver-error"
        />
      </div>
      <Choice
        v-model="draft.transport"
        label="Transport"
        :options="
          Object.entries(transportLabels).map(([value, label]) => ({
            value,
            label,
          }))
        "
      />
      <Button type="submit" size="lg" variant="outline">Add resolver</Button>
    </form>
    <p
      id="resolver-error"
      role="alert"
      class="mt-2 text-destructive empty:hidden"
    >
      {{ draftError }}
    </p>
  </Panel>

  <Panel title="Appearance">
    <Choice
      label="Theme"
      class="justify-items-start"
      :model-value="app.settings.theme"
      :options="themes"
      @update:model-value="update({ theme: $event })"
    />
  </Panel>

  <Panel title="Privacy">
    <label class="flex min-h-9 items-center gap-3">
      <Switch
        :model-value="app.settings.history"
        @update:model-value="update({ history: $event })"
      />
      Keep a history of targets on this computer
    </label>
    <p class="mt-1 text-muted-foreground">
      Off by default. Tracivra sends no telemetry.
    </p>
    <Button variant="outline" size="lg" class="mt-3" @click="clearHistory"
      >Clear history</Button
    >
  </Panel>

  <Panel title="About">
    <p>
      Tracivra {{ info?.version }}, made by
      <Button
        variant="link"
        class="h-auto p-0"
        @click="backend.open('https://github.com/vanam-san')"
        >vanam-san</Button
      >. MIT licensed.
    </p>
  </Panel>
</template>
