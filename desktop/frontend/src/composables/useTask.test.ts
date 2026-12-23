import { describe, expect, it, vi } from 'vitest'
import { useTask, type Cancellable } from '@/composables/useTask'

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<T>((yes, no) => {
    resolve = yes
    reject = no
  }) as Promise<T> & Cancellable<T>
  promise.cancel = vi.fn(() => reject(new Error('cancelled')))
  return { promise, resolve, reject }
}

describe('useTask', () => {
  it('reports success and failure', async () => {
    const task = useTask<number>()
    await task.run(() => Promise.resolve(3))
    expect(task.state).toMatchObject({ status: 'done', data: 3 })
    await task.run(() => Promise.reject(new Error('No route')))
    expect(task.state).toMatchObject({
      status: 'error',
      error: 'No route',
      data: undefined,
    })
  })
  it('cancels the call and keeps partial data', async () => {
    const task = useTask<number>()
    const call = deferred<number>()
    const run = task.run(() => call.promise)
    task.progress(2)
    task.cancel()
    await run
    expect(call.promise.cancel).toHaveBeenCalledOnce()
    expect(task.state).toMatchObject({
      status: 'cancelled',
      data: 2,
      error: '',
    })
    task.progress(9)
    expect(task.state.data).toBe(2)
  })
  it('ignores a slow reply after a newer run', async () => {
    const task = useTask<string>()
    const old = deferred<string>()
    old.promise.cancel = vi.fn()
    const first = task.run(() => old.promise)
    await task.run(() => Promise.resolve('new'))
    old.resolve('old')
    await first
    expect(task.state.data).toBe('new')
  })
})
