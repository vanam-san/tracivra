<script setup lang="ts">
import { useElementSize } from '@vueuse/core'
import { computed, ref } from 'vue'
import { layoutChart, ms } from '@/lib/format'
import type { PingResult } from '@/services/backend'

const props = defineProps<{ result: PingResult }>()
const maxPoints = 60
const height = 196
const host = ref<HTMLElement>()
const { width } = useElementSize(host)
const samples = computed(() => props.result.samples.slice(-maxPoints))
const chart = computed(() =>
  layoutChart(samples.value, Math.max(width.value, 240), height),
)
const summary = computed(() => {
  const stats = props.result.stats_ms
  return `Round-trip time for ${samples.value.length} probes. ${
    stats ? `Median ${ms(stats.median)}, maximum ${ms(stats.max)}. ` : ''
  }${props.result.lost} without a reply.`
})
const peakAnchor = computed(() => {
  const x = chart.value.peak?.x ?? 0
  if (x < 80) return 'start'
  return x > Math.max(width.value, 240) - 60 ? 'end' : 'middle'
})
const base = height - 26
</script>

<template>
  <div ref="host" class="w-full">
    <svg
      v-if="width > 0"
      role="img"
      :aria-label="summary"
      :width="Math.max(width, 240)"
      :height="height"
      class="block text-xs"
    >
      <g v-for="tick in chart.ticks" :key="tick.label">
        <line
          x1="44"
          :x2="Math.max(width, 240) - 12"
          :y1="tick.y"
          :y2="tick.y"
          class="stroke-border"
        />
        <text
          x="36"
          :y="tick.y + 4"
          text-anchor="end"
          class="fill-muted-foreground"
        >
          {{ tick.label }}
        </text>
      </g>
      <g v-for="(line, index) in chart.lines" :key="index">
        <polygon
          v-if="line.length > 1"
          :points="`${line[0]!.x},${base} ${line.map((p) => `${p.x},${p.y}`).join(' ')} ${line[line.length - 1]!.x},${base}`"
          class="fill-accent"
        />
        <polyline
          :points="line.map((p) => `${p.x},${p.y}`).join(' ')"
          fill="none"
          stroke-width="2.5"
          stroke-linejoin="round"
          class="stroke-primary"
        />
        <circle
          v-for="point in samples.length <= 30 || line.length === 1 ? line : []"
          :key="point.sample.sequence"
          :cx="point.x"
          :cy="point.y"
          r="3.5"
          class="fill-primary"
        >
          <title>
            Probe {{ point.sample.sequence }}: {{ ms(point.sample.rtt_ms) }}
          </title>
        </circle>
      </g>
      <line
        v-for="loss in chart.losses"
        :key="loss.sample.sequence"
        :x1="loss.x"
        :x2="loss.x"
        y1="28"
        :y2="base"
        stroke-width="2"
        stroke-dasharray="4 4"
        class="stroke-[#a35c00] dark:stroke-[#e0a33c]"
      >
        <title>
          Probe {{ loss.sample.sequence }}: {{ loss.sample.status }}
        </title>
      </line>
      <text
        v-if="chart.losses.length === 1"
        :x="chart.losses[0]!.x"
        y="16"
        :text-anchor="chart.losses[0]!.x < 80 ? 'start' : 'middle'"
        class="fill-[#6b4300] font-semibold dark:fill-[#ffd98a]"
      >
        No reply
      </text>
      <text
        v-if="chart.peak && samples.length > 1"
        :x="chart.peak.x"
        :y="chart.peak.y - 9"
        :text-anchor="peakAnchor"
        class="fill-foreground font-semibold"
      >
        {{ ms(chart.peak.sample.rtt_ms) }}
      </text>
      <text
        v-if="samples.length"
        x="52"
        :y="height - 6"
        class="fill-muted-foreground"
      >
        Probe {{ samples[0]!.sequence }}
      </text>
      <text
        v-if="samples.length > 1"
        :x="Math.max(width, 240) - 20"
        :y="height - 6"
        text-anchor="end"
        class="fill-muted-foreground"
      >
        Probe {{ samples[samples.length - 1]!.sequence }}
      </text>
    </svg>
    <p
      v-if="chart.losses.length > 1"
      class="mt-2 text-sm text-muted-foreground"
    >
      Dashed lines mark probes without a reply.
    </p>
  </div>
</template>
