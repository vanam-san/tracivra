import { describe, expect, it } from 'vitest'
import { findings, headline } from '@/lib/findings'
import { answerKey, csv, layoutChart, ms, splitList } from '@/lib/format'
import type {
  DNSResult,
  HealthResult,
  PingOutcome,
  RegistrationOutcome,
} from '@/services/backend'

const ping = (
  sent: number,
  received: number,
  extra: Partial<PingOutcome> = {},
): PingOutcome => ({
  blocked: false,
  error: '',
  result: {
    address: '192.0.2.10',
    source: 'local machine',
    samples: [],
    sent,
    received,
    lost: sent - received,
    loss_percent: sent ? ((sent - received) * 100) / sent : 0,
  },
  ...extra,
})

describe('findings', () => {
  it('never says a silent host is down', () => {
    const list = findings({ ping: ping(4, 0) })
    expect(list[0]!.title).toBe('No ping replies')
    expect(headline('example.com', { ping: ping(4, 0) }, 1)).toBe(
      'Results for example.com, with 1 thing to review',
    )
  })
  it('separates blocked ping from packet loss', () => {
    expect(findings({ ping: ping(0, 0, { blocked: true }) })[0]!.title).toBe(
      'Ping is blocked on this computer',
    )
    expect(findings({ ping: ping(20, 19) })[0]!.title).toBe(
      '5% of pings got no reply',
    )
  })
  it('lists only health checks that need attention, and near expiry', () => {
    const health = {
      zone: 'example.com',
      checks: [
        { group: 'a', name: 'SPF', status: 'pass', detail: '' },
        { group: 'a', name: 'DMARC', status: 'review', detail: 'none' },
        { group: 'a', name: 'CAA', status: 'info', detail: '' },
        { group: 'a', name: 'SOA', status: 'unavailable', detail: '' },
      ],
    } as HealthResult
    const registration = {
      not_found: false,
      error: '',
      result: {
        protocol: 'RDAP',
        source: '',
        elapsed: '',
        details: { expires: '2026-01-10T00:00:00Z' },
      },
    } as RegistrationOutcome
    const list = findings(
      { health, registration },
      Date.parse('2026-01-01T00:00:00Z'),
    )
    expect(list.map((item) => item.title)).toEqual([
      'Registration expires soon',
      'DMARC',
    ])
  })
  it('claims the target is reachable only after a reply', () => {
    expect(headline('example.com', { ping: ping(4, 4) }, 0)).toBe(
      'example.com is reachable',
    )
    expect(headline('example.com', {}, 0)).toBe('Results for example.com')
  })
})

describe('format', () => {
  it('compares answers without TTL, order, or case', () => {
    const result = (records: [number, string][]) =>
      ({
        records: records.map(([ttl, value]) => ({
          name: 'x.',
          type: 'NS',
          ttl,
          value,
        })),
      }) as DNSResult
    expect(
      answerKey(
        result([
          [1, 'A.test.'],
          [1, 'b.test.'],
        ]),
      ),
    ).toBe(
      answerKey(
        result([
          [9, 'b.test.'],
          [9, 'a.test.'],
        ]),
      ),
    )
  })
  it('quotes CSV and defuses formulas', () => {
    expect(csv([['a,b', '=1+1', 'say "hi"', 5]])).toBe(
      `"a,b",'=1+1,"say ""hi""",5`,
    )
  })
  it('splits typed selectors at commas and spaces', () => {
    expect(splitList(' s1, mail2026  k1,')).toEqual(['s1', 'mail2026', 'k1'])
    expect(splitList('')).toEqual([])
  })
  it('formats small and missing times', () => {
    expect([ms(0.04), ms(18.26), ms(145.3), ms(undefined)]).toEqual([
      '< 0.1 ms',
      '18.3 ms',
      '145 ms',
      'Not available',
    ])
  })
})

describe('layoutChart', () => {
  it('breaks the line at a lost probe and stays inside the box', () => {
    const chart = layoutChart(
      [
        { sequence: 1, status: 'reply', rtt_ms: 18 },
        { sequence: 2, status: 'timeout' },
        { sequence: 3, status: 'reply', rtt_ms: 26 },
        { sequence: 4, status: 'reply', rtt_ms: 19 },
      ],
      600,
      196,
    )
    expect(chart.lines.map((line) => line.length)).toEqual([1, 2])
    expect(chart.losses).toHaveLength(1)
    expect(chart.peak!.sample.sequence).toBe(3)
    for (const tick of chart.ticks) expect(tick.y).toBeGreaterThanOrEqual(27.9)
  })
  it('handles no samples and identical zeros', () => {
    expect(layoutChart([], 600, 196).lines).toEqual([])
    const flat = layoutChart(
      [{ sequence: 1, status: 'reply', rtt_ms: 0 }],
      600,
      196,
    )
    expect(Number.isFinite(flat.lines[0]![0]!.y)).toBe(true)
  })
})
