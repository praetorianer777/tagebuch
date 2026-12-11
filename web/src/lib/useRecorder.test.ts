import { afterEach, describe, expect, it, vi } from 'vitest'
import { pickMime } from './useRecorder'

describe('pickMime', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('prefers Opus in WebM and falls back to MP4 on older Safari', () => {
    vi.stubGlobal('MediaRecorder', class {})
    expect(pickMime(() => true)).toBe('audio/webm;codecs=opus')
    expect(pickMime((m) => m === 'audio/mp4')).toBe('audio/mp4')
    expect(pickMime(() => false)).toBeUndefined()
  })

  it('reports nothing without MediaRecorder', () => {
    vi.stubGlobal('MediaRecorder', undefined)
    expect(pickMime(() => true)).toBeUndefined()
  })
})
