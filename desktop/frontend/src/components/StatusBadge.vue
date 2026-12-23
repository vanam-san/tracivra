<script setup lang="ts">
import { Badge } from '@/components/ui/badge'

export type Tone = 'good' | 'review' | 'bad' | 'neutral'
defineProps<{ tone: Tone }>()

const tones: Record<Tone, string> = {
  good: 'bg-accent text-accent-foreground',
  review: 'bg-[#fdeccb] text-[#6b4300] dark:bg-[#46340f] dark:text-[#ffd98a]',
  bad: 'bg-[#fbdcd9] text-[#8a1c13] dark:bg-[#4d1f1b] dark:text-[#ffb4ab]',
  neutral: 'bg-[#e9edeb] text-[#3f4e47] dark:bg-[#2b3833] dark:text-[#cbd6d1]',
}
</script>

<template>
  <Badge variant="secondary" :class="tones[tone]"><slot /></Badge>
</template>
