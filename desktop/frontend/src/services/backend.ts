import { Browser, Clipboard, Events } from '@wailsio/runtime'
import * as Diagnostics from '../../bindings/tracivra/desktop/diagnostics.js'
import * as Preferences from '../../bindings/tracivra/desktop/preferences.js'
import type {
  PingUpdate,
  RouteUpdate,
} from '../../bindings/tracivra/desktop/models.js'

export type {
  AppInfo,
  CompareResult,
  DelegationOutcome,
  PingOutcome,
  PingRequest,
  RegistrationOutcome,
  RouteOutcome,
  TargetInfo,
} from '../../bindings/tracivra/desktop/models.js'
export type {
  DNSRecord,
  DNSResult,
  HealthCheck,
  HealthResult,
  PingResult,
  PingSample,
  RouteResult,
  TCPResult,
} from '../../bindings/tracivra/internal/diagnostic/models.js'
export type {
  CustomResolver,
  Settings,
} from '../../bindings/tracivra/internal/config/models.js'

/** Everything the interface asks of Go goes through this object. */
export const backend = {
  ...Diagnostics,
  loadSettings: Preferences.Load,
  saveSettings: Preferences.Save,
  history: Preferences.History,
  clearHistory: Preferences.ClearHistory,
  info: Preferences.Info,
  exportFile: Preferences.Export,
  copy: (text: string) => Clipboard.SetText(text),
  open: (url: string) => Browser.OpenURL(url),
  onPing: (handler: (update: PingUpdate) => void) =>
    Events.On('ping:progress', (event) => handler(event.data as PingUpdate)),
  onRoute: (handler: (update: RouteUpdate) => void) =>
    Events.On('route:progress', (event) => handler(event.data as RouteUpdate)),
}
