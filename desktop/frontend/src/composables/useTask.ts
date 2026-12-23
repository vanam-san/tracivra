import { shallowReactive } from 'vue'

export type TaskStatus = 'idle' | 'running' | 'done' | 'error' | 'cancelled'

export interface Cancellable<T> extends PromiseLike<T> {
  cancel?: () => unknown
}

export interface TaskState<T> {
  status: TaskStatus
  data: T | undefined
  error: string
}

export function errorText(error: unknown): string {
  const text = error instanceof Error ? error.message : String(error)
  return text.charAt(0).toUpperCase() + text.slice(1)
}

/** Tracks one cancellable call. A newer run or a cancel always wins over an older reply. */
export function useTask<T>() {
  const state = shallowReactive<TaskState<T>>({
    status: 'idle',
    data: undefined,
    error: '',
  })
  let current: Cancellable<T> | undefined

  function stop() {
    const running = current
    current = undefined
    running?.cancel?.()
  }

  async function run(start: () => Cancellable<T>) {
    stop()
    state.status = 'running'
    state.data = undefined
    state.error = ''
    const mine = start()
    current = mine
    try {
      const data = await mine
      if (current !== mine) return
      state.data = data
      state.status = 'done'
    } catch (error) {
      if (current !== mine) return
      state.error = errorText(error)
      state.status = 'error'
    }
    current = undefined
  }

  /** Shows partial data while the call is still running. */
  function progress(data: T) {
    if (state.status === 'running') state.data = data
  }

  /** Stops the work and keeps whatever had already arrived. */
  function cancel() {
    if (!current) return
    state.status = 'cancelled'
    stop()
  }

  function reset() {
    stop()
    state.status = 'idle'
    state.data = undefined
    state.error = ''
  }

  return { state, run, progress, cancel, reset }
}
