import { afterEach, describe, expect, it, vi } from 'vitest'
import { withTimeout } from './timeout'

describe('withTimeout', () => {
  afterEach(() => vi.useRealTimers())

  it('aborts with a TimeoutError after the time', () => {
    vi.useFakeTimers()
    const s = withTimeout(new AbortController().signal, 100)
    vi.advanceTimersByTime(99)
    expect(s.aborted).toBe(false)
    vi.advanceTimersByTime(1)
    expect(s.aborted).toBe(true)
    expect((s.reason as DOMException).name).toBe('TimeoutError')
  })

  it('aborts with the outer signal and its reason', () => {
    const outer = new AbortController()
    const s = withTimeout(outer.signal, 10000)
    outer.abort('gone')
    expect(s.aborted).toBe(true)
    expect(s.reason).toBe('gone')
  })

  it('is aborted at once when the outer signal already is', () => {
    const outer = new AbortController()
    outer.abort('early')
    expect(withTimeout(outer.signal, 10000).reason).toBe('early')
  })
})
