import type { DNSResult, PingSample } from '@/services/backend'

export function ms(value: number | undefined | null): string {
  if (value === undefined || value === null) return 'Not available'
  if (value > 0 && value < 0.1) return '< 0.1 ms'
  return `${value.toFixed(value >= 100 ? 0 : 1)} ms`
}

export function percent(value: number): string {
  return `${Number.isInteger(value) ? value : value.toFixed(1)}%`
}

/** Shows a registry date in the reader's locale, or the raw text if it is not a date. */
export function date(value: string | undefined): string {
  if (!value) return 'Not published'
  const parsed = new Date(value)
  if (Number.isNaN(parsed.getTime())) return value
  return parsed.toLocaleDateString(undefined, {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
  })
}

export function resolverLabel(name: string): string {
  const known: Record<string, string> = {
    system: 'System',
    google: 'Google',
    cloudflare: 'Cloudflare',
    quad9: 'Quad9',
  }
  return known[name] ?? name
}

export const transportLabels: Record<string, string> = {
  udp: 'UDP',
  tcp: 'TCP',
  dot: 'DNS over TLS',
  doh: 'DNS over HTTPS',
}

export function answered(result: DNSResult): boolean {
  return result.status === 'NOERROR' || result.status.startsWith('OK')
}

/** Identifies an answer set without TTLs or order, matching how Go compares them. */
export function answerKey(result: DNSResult): string {
  return [
    ...new Set(
      (result.records ?? []).map(
        (record) => `${record.type} ${record.value.toLowerCase()}`,
      ),
    ),
  ]
    .sort()
    .join('\n')
}

/** Splits typed text at commas and spaces. */
export function splitList(text: string): string[] {
  return text.split(/[\s,]+/).filter(Boolean)
}

/** Quotes CSV cells and stops spreadsheets from running a value as a formula. */
export function csv(rows: (string | number)[][]): string {
  return rows
    .map((row) =>
      row
        .map((cell) => {
          let text = String(cell)
          if (typeof cell === 'string' && /^[=+\-@\t\r]/.test(text))
            text = `'${text}`
          return /[",\r\n]/.test(text)
            ? `"${text.replaceAll('"', '""')}"`
            : text
        })
        .join(','),
    )
    .join('\r\n')
}

export interface ChartPoint {
  x: number
  y: number
  sample: PingSample
}

export interface Chart {
  lines: ChartPoint[][]
  losses: { x: number; sample: PingSample }[]
  ticks: { y: number; label: string }[]
  peak: ChartPoint | undefined
}

/** Lays samples out in pixels. A lost probe breaks the line rather than drawing a zero. */
export function layoutChart(
  samples: PingSample[],
  width: number,
  height: number,
): Chart {
  const box = { left: 44, right: width - 12, top: 28, bottom: height - 26 }
  const times = samples.flatMap((sample) =>
    sample.rtt_ms === undefined ? [] : [sample.rtt_ms],
  )
  const highest = Math.max(1, ...times)
  const magnitude = 10 ** Math.floor(Math.log10(highest / 3))
  const step =
    [1, 2, 5, 10]
      .map((n) => n * magnitude)
      .find((n) => n * 4 >= highest * 1.1) ?? magnitude * 10
  const top = Math.ceil((highest * 1.1) / step) * step
  const y = (value: number) =>
    box.bottom - (value / top) * (box.bottom - box.top)
  const x = (index: number) =>
    samples.length < 2
      ? (box.left + box.right) / 2
      : box.left +
        8 +
        (index * (box.right - box.left - 16)) / (samples.length - 1)

  const chart: Chart = { lines: [], losses: [], ticks: [], peak: undefined }
  for (let value = 0; value <= top + step / 2; value += step)
    chart.ticks.push({
      y: y(value),
      label: String(Number(value.toPrecision(3))),
    })
  let line: ChartPoint[] = []
  samples.forEach((sample, index) => {
    if (sample.rtt_ms === undefined) {
      chart.losses.push({ x: x(index), sample })
      if (line.length) chart.lines.push(line)
      line = []
      return
    }
    const point = { x: x(index), y: y(sample.rtt_ms), sample }
    line.push(point)
    if (!chart.peak || sample.rtt_ms > chart.peak.sample.rtt_ms!)
      chart.peak = point
  })
  if (line.length) chart.lines.push(line)
  return chart
}
