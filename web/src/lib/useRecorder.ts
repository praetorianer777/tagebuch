import { useCallback, useEffect, useRef, useState } from 'react'

export interface Recording {
  blob: Blob
  startedAt: Date
  duration: number
}

// Opus in WebM where available (Chrome, Firefox, Android, Safari 18.4+);
// older Safari only records MP4/AAC.
const candidates = ['audio/webm;codecs=opus', 'audio/webm', 'audio/mp4', 'audio/ogg;codecs=opus']

export function pickMime(isTypeSupported = (m: string) => MediaRecorder.isTypeSupported(m)) {
  if (typeof MediaRecorder === 'undefined') return undefined
  return candidates.find((m) => isTypeSupported(m))
}

export type RecorderState = 'idle' | 'recording' | 'paused'

export function useRecorder(onDone: (r: Recording) => void) {
  const [state, setState] = useState<RecorderState>('idle')
  const [elapsed, setElapsed] = useState(0)
  const [level, setLevel] = useState(0)
  const [error, setError] = useState<'insecure' | 'denied' | 'unsupported' | null>(null)
  const rec = useRef<MediaRecorder | null>(null)
  const chunks = useRef<Blob[]>([])
  const started = useRef<Date>(new Date())
  const activeMs = useRef(0)
  const resumedAt = useRef(0)
  const cleanup = useRef<() => void>(() => {})
  const onDoneRef = useRef(onDone)
  onDoneRef.current = onDone

  useEffect(() => {
    if (state !== 'recording') return
    const t = setInterval(() => setElapsed((activeMs.current + performance.now() - resumedAt.current) / 1000), 250)
    return () => clearInterval(t)
  }, [state])

  // Leaving the page mid-recording, also when the app switches to the login
  // because the server says the session ended, still hands the recording
  // over: onstop saves it, and the microphone is released there.
  useEffect(
    () => () => {
      const mr = rec.current
      if (mr && mr.state !== 'inactive') {
        if (mr.state === 'paused') resumedAt.current = 0
        mr.stop()
      } else cleanup.current()
    },
    [],
  )

  const start = useCallback(async () => {
    setError(null)
    if (!navigator.mediaDevices?.getUserMedia) {
      setError('insecure')
      return
    }
    if (typeof MediaRecorder === 'undefined') {
      setError('unsupported')
      return
    }
    let stream: MediaStream
    try {
      // The call filters for echo and noise clip word endings and quiet
      // consonants, and Whisper copes with background noise better than with
      // that; only the level is evened out.
      stream = await navigator.mediaDevices.getUserMedia({
        audio: {
          echoCancellation: false,
          noiseSuppression: false,
          autoGainControl: true,
        },
      })
    } catch {
      setError('denied')
      return
    }
    const mimeType = pickMime()
    let mr: MediaRecorder
    try {
      mr = new MediaRecorder(stream, mimeType ? { mimeType, audioBitsPerSecond: 48000 } : undefined)
    } catch {
      // Otherwise the microphone would stay on with nothing recording.
      for (const t of stream.getTracks()) t.stop()
      setError('unsupported')
      return
    }
    chunks.current = []
    mr.ondataavailable = (e) => {
      if (e.data.size > 0) chunks.current.push(e.data)
    }
    mr.onstop = () => {
      const duration = (activeMs.current + (resumedAt.current ? performance.now() - resumedAt.current : 0)) / 1000
      const blob = new Blob(chunks.current, {
        type: mr.mimeType || mimeType || 'audio/webm',
      })
      cleanup.current()
      setState('idle')
      setElapsed(0)
      setLevel(0)
      if (blob.size > 0) onDoneRef.current({ blob, startedAt: started.current, duration })
    }

    const ctx = new AudioContext()
    // Safari may create the context suspended because it is not made
    // directly in the tap handler but after the permission prompt; the level
    // meter would then stay flat although the recording runs.
    if (ctx.state === 'suspended') void ctx.resume()
    const analyser = ctx.createAnalyser()
    analyser.fftSize = 512
    ctx.createMediaStreamSource(stream).connect(analyser)
    const data = new Uint8Array(analyser.fftSize)
    let raf = 0
    const tick = () => {
      analyser.getByteTimeDomainData(data)
      let peak = 0
      for (const v of data) peak = Math.max(peak, Math.abs(v - 128))
      setLevel(peak / 128)
      raf = requestAnimationFrame(tick)
    }
    raf = requestAnimationFrame(tick)
    cleanup.current = () => {
      cancelAnimationFrame(raf)
      void ctx.close()
      for (const t of stream.getTracks()) t.stop()
      cleanup.current = () => {}
    }

    // A timeslice makes the recorder hand over data every few seconds, so
    // a crash or closed tab loses at most that much.
    mr.start(5000)
    rec.current = mr
    started.current = new Date()
    activeMs.current = 0
    resumedAt.current = performance.now()
    setState('recording')
  }, [])

  const stop = useCallback(() => {
    const mr = rec.current
    if (!mr || mr.state === 'inactive') return
    if (mr.state === 'paused') resumedAt.current = 0
    mr.stop()
  }, [])

  const togglePause = useCallback(() => {
    const mr = rec.current
    if (!mr) return
    if (mr.state === 'recording') {
      mr.pause()
      activeMs.current += performance.now() - resumedAt.current
      resumedAt.current = 0
      setState('paused')
    } else if (mr.state === 'paused') {
      mr.resume()
      resumedAt.current = performance.now()
      setState('recording')
    }
  }, [])

  return {
    state,
    elapsed,
    level,
    error,
    start,
    stop,
    togglePause,
    supported: pickMime() !== undefined,
  }
}
