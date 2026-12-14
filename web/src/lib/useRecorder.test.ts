import { act, renderHook } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { pickMime, useRecorder } from './useRecorder'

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

describe('useRecorder', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('hands over a running recording when the page goes away', async () => {
    const track = { stop: vi.fn() }
    class FakeRecorder {
      static isTypeSupported = () => true
      state = 'inactive'
      mimeType = 'audio/webm'
      ondataavailable: ((e: { data: Blob }) => void) | null = null
      onstop: (() => void) | null = null
      start() {
        this.state = 'recording'
      }
      stop() {
        this.state = 'inactive'
        this.ondataavailable?.({ data: new Blob(['audio']) })
        this.onstop?.()
      }
    }
    vi.stubGlobal('MediaRecorder', FakeRecorder)
    vi.stubGlobal(
      'AudioContext',
      class {
        state = 'running'
        createAnalyser = () => ({ fftSize: 0, getByteTimeDomainData: () => {} })
        createMediaStreamSource = () => ({ connect: () => {} })
        close = async () => {}
      },
    )
    vi.stubGlobal('requestAnimationFrame', () => 1)
    vi.stubGlobal('cancelAnimationFrame', () => {})
    const getUserMedia = vi.fn(async () => ({ getTracks: () => [track] }))
    Object.defineProperty(navigator, 'mediaDevices', {
      configurable: true,
      value: { getUserMedia },
    })
    const onDone = vi.fn()
    const { result, unmount } = renderHook(() => useRecorder(onDone))
    await act(() => result.current.start())
    expect(result.current.state).toBe('recording')
    expect(getUserMedia).toHaveBeenCalledWith({
      audio: { echoCancellation: false, noiseSuppression: false, autoGainControl: true },
    })
    unmount()
    expect(onDone).toHaveBeenCalledOnce()
    expect(onDone.mock.calls[0]?.[0].blob.size).toBeGreaterThan(0)
    expect(track.stop).toHaveBeenCalled()
  })
})
