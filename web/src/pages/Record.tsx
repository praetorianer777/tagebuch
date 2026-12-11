import { useQueryClient } from '@tanstack/react-query'
import { type ChangeEvent, useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { formatDuration } from '../lib/labels'
import { useMe } from '../lib/me'
import { addPending, flushPending, listPending, UPLOADS_CHANGED } from '../lib/uploads'
import { type Recording, useRecorder } from '../lib/useRecorder'

export function Record() {
  const qc = useQueryClient()
  const me = useMe()
  const { t } = useI18n()
  const [pending, setPending] = useState(0)
  const [message, setMessage] = useState<{
    kind: 'ok' | 'warn'
    text: string
  } | null>(null)

  const refreshPending = useCallback(
    () => void listPending().then((l) => setPending(l.filter((p) => p.userId === me.id).length)),
    [me.id],
  )
  useEffect(() => {
    refreshPending()
    window.addEventListener(UPLOADS_CHANGED, refreshPending)
    return () => window.removeEventListener(UPLOADS_CHANGED, refreshPending)
  }, [refreshPending])

  const save = useCallback(
    async (blob: Blob, recordedAt: Date, duration: number) => {
      await addPending({
        clientId: crypto.randomUUID(),
        userId: me.id,
        blob,
        recordedAt: recordedAt.toISOString(),
        duration,
      })
      const r = await flushPending(me.id)
      if (r.uploaded > 0) void qc.invalidateQueries()
      setMessage(
        r.left === 0 && r.error === undefined
          ? {
              kind: 'ok',
              text: t.record.saved,
            }
          : {
              kind: 'warn',
              text: t.record.later(r.error === undefined ? 'offline' : errorText(t, r.error)),
            },
      )
    },
    [qc, me.id, t],
  )

  const onDone = useCallback((r: Recording) => void save(r.blob, r.startedAt, r.duration), [save])
  const rec = useRecorder(onDone)

  const onFile = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    e.target.value = ''
    if (!file) return
    const duration = await new Promise<number>((resolve) => {
      const a = new Audio()
      const url = URL.createObjectURL(file)
      const finish = (d: number) => {
        URL.revokeObjectURL(url)
        resolve(d)
      }
      a.preload = 'metadata'
      a.onloadedmetadata = () => finish(Number.isFinite(a.duration) ? a.duration : 0)
      a.onerror = () => finish(0)
      a.src = url
    })
    await save(file, new Date(file.lastModified || Date.now()), duration)
  }

  const recording = rec.state !== 'idle'
  const ring = recording ? Math.round(rec.level * 40) : 0

  return (
    <section className="flex flex-col items-center gap-6 pt-6">
      <h1 className="text-2xl font-semibold">{t.record.heading}</h1>

      <button
        type="button"
        onClick={recording ? rec.stop : rec.start}
        aria-label={recording ? t.record.stop : t.record.start}
        style={{
          boxShadow: recording ? `0 0 0 ${ring}px rgb(244 63 94 / 0.25)` : undefined,
        }}
        className={`flex h-48 w-48 items-center justify-center rounded-full text-white shadow-lg transition-[box-shadow,background-color] duration-100 focus-visible:outline-4 focus-visible:outline-offset-4 focus-visible:outline-rose-400 ${
          recording ? 'bg-rose-600' : 'bg-stone-900 dark:bg-stone-700'
        }`}
      >
        {recording ? (
          <span className="h-14 w-14 rounded-lg bg-white" aria-hidden="true" />
        ) : (
          <span className="h-16 w-16 rounded-full bg-rose-500" aria-hidden="true" />
        )}
      </button>

      <p className="text-4xl tabular-nums" aria-live="off">
        {formatDuration(rec.elapsed)}
      </p>
      <p className="h-6 text-stone-600 dark:text-stone-400" aria-live="polite">
        {rec.state === 'recording' && t.record.recording}
        {rec.state === 'paused' && t.record.paused}
        {rec.state === 'idle' && t.record.tap}
      </p>

      {recording && (
        <button
          type="button"
          onClick={rec.togglePause}
          className="rounded-full border border-stone-300 px-6 py-2 dark:border-stone-700"
        >
          {rec.state === 'paused' ? t.record.resume : t.record.pause}
        </button>
      )}

      {rec.error && (
        <p role="alert" className="max-w-sm text-center text-rose-700 dark:text-rose-400">
          {t.record[rec.error]}
        </p>
      )}
      {message && !recording && (
        <p
          role="status"
          className={`max-w-sm rounded-lg px-4 py-3 text-center ${
            message.kind === 'ok'
              ? 'bg-emerald-50 text-emerald-900 dark:bg-emerald-950 dark:text-emerald-100'
              : 'bg-amber-50 text-amber-900 dark:bg-amber-950 dark:text-amber-100'
          }`}
        >
          {message.text}{' '}
          {message.kind === 'ok' && (
            <Link to="/review" className="underline">
              {t.record.toReview}
            </Link>
          )}
        </p>
      )}
      {pending > 0 && (
        <p className="text-sm text-amber-800 dark:text-amber-300">
          {t.record.waiting(pending)}{' '}
          <button type="button" className="underline" onClick={() => void flushPending(me.id)}>
            {t.record.sendNow}
          </button>
        </p>
      )}

      <label className="mt-4 cursor-pointer text-sm text-stone-600 underline dark:text-stone-400">
        {t.record.upload}
        <input type="file" accept="audio/*" className="sr-only" onChange={(e) => void onFile(e)} disabled={recording} />
      </label>
    </section>
  )
}
