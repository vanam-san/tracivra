import { answered, percent } from '@/lib/format'
import type {
  DNSResult,
  HealthResult,
  PingOutcome,
  RegistrationOutcome,
} from '@/services/backend'

export type View =
  | 'overview'
  | 'dns'
  | 'compare'
  | 'registration'
  | 'ping'
  | 'health'
  | 'settings'

export interface Finding {
  title: string
  detail: string
  view: View
}

export interface Reports {
  dns?: DNSResult
  registration?: RegistrationOutcome
  ping?: PingOutcome
  health?: HealthResult
}

const expiryWarningDays = 30

/** Turns finished checks into the short list on Overview. It never guesses at causes. */
export function findings(reports: Reports, now = Date.now()): Finding[] {
  const list: Finding[] = []
  const { dns, registration, ping, health } = reports
  if (dns && !answered(dns))
    list.push({
      title: 'DNS lookup did not succeed',
      detail: dns.error || dns.status,
      view: 'dns',
    })
  if (ping?.blocked)
    list.push({
      title: 'Ping is blocked on this computer',
      detail: 'This says nothing about the target.',
      view: 'ping',
    })
  else if (ping && ping.error && ping.result.sent === 0)
    list.push({
      title: 'Ping could not start',
      detail: ping.error,
      view: 'ping',
    })
  else if (ping && ping.result.lost > 0)
    list.push({
      title:
        ping.result.received === 0
          ? 'No ping replies'
          : `${percent(ping.result.loss_percent)} of pings got no reply`,
      detail:
        ping.result.received === 0
          ? 'Many hosts ignore ping, so the site may still be up.'
          : `${ping.result.received} of ${ping.result.sent} probes got a reply.`,
      view: 'ping',
    })
  if (registration?.not_found)
    list.push({
      title: 'No registration record',
      detail: 'The registry has no record for this name.',
      view: 'registration',
    })
  else if (registration?.error)
    list.push({
      title: 'Registration lookup failed',
      detail: registration.error,
      view: 'registration',
    })
  const expires = Date.parse(registration?.result.details?.expires ?? '')
  if (!Number.isNaN(expires)) {
    const days = Math.floor((expires - now) / 86_400_000)
    if (days < expiryWarningDays)
      list.push({
        title:
          days < 0 ? 'Registration has expired' : 'Registration expires soon',
        detail: days < 0 ? 'The expiry date has passed.' : `${days} days left.`,
        view: 'registration',
      })
  }
  for (const check of health?.checks ?? [])
    if (check.status === 'review' || check.status === 'fail')
      list.push({ title: check.name, detail: check.detail, view: 'health' })
  return list
}

export function headline(
  target: string,
  reports: Reports,
  issues: number,
): string {
  const start =
    (reports.ping?.result.received ?? 0) > 0
      ? `${target} is reachable`
      : `Results for ${target}`
  if (issues === 0) return start
  return `${start}, with ${issues} ${issues === 1 ? 'thing' : 'things'} to review`
}
