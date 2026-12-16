import { useQuery, useQueryClient } from '@tanstack/react-query'
import { type ChangeEvent, useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { api } from '../api/client'
import { Icon } from '../components/Icon'
import { InstallBanner } from '../components/Install'
import { OnThisDay } from '../components/OnThisDay'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { formatDuration } from '../lib/labels'
import { useMe } from '../lib/me'
import { pick, prompts } from '../lib/prompts'
import { card, pageTitle, secondary, textButton } from '../lib/ui'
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

  const people = useQuery({ queryKey: ['known-people'], queryFn: ({ signal }) => api.knownPeople(signal) })
  const questions = useMemo(() => prompts(t, people.data ?? []), [t, people.data])
  const [idea, setIdea] = useState<string>()
  const [answering, setAnswering] = useState<Answering>()
  // Read when a recording ends, which happens outside this render.
  const answeringRef = useRef<Answering>(undefined)
  answeringRef.current = answering
  const answeredList = useQuery({
    queryKey: ['answered-prompts'],
    queryFn: ({ signal }) => api.answeredPrompts(signal),
  })
  const answered = useMemo(() => new Map((answeredList.data ?? []).map((a) => [a.prompt, a.at])), [answeredList.data])
  const shown = idea ?? pick(questions, undefined, seeded(new Date().toDateString()), answered)

  const family = useQuery({ queryKey: ['questions'], queryFn: ({ signal }) => api.questions(signal) })
  const received = family.data?.received ?? []
  const open = received.filter((q) => !q.answered && !q.declined)
  const asked = open[0]
  // The questions page links here with ?question= to answer one, the
  // review's hints with ?prompt= to tell about something.
  const [params, setParams] = useSearchParams()
  const chosen = params.get('question')
  const suggested = params.get('prompt')
  useEffect(() => {
    if (suggested) {
      setAnswering({ text: suggested.slice(0, 300) })
      setParams({}, { replace: true })
    }
  }, [suggested, setParams])
  useEffect(() => {
    if (!chosen) return
    const q = received.find((x) => String(x.id) === chosen)
    if (!q && !family.isSuccess) return
    if (q) setAnswering({ text: q.text, questionId: q.id, asker: q.from.displayName })
    setParams({}, { replace: true })
  }, [chosen, received, family.isSuccess, setParams])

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
        prompt: answeringRef.current?.text,
        questionId: answeringRef.current?.questionId,
      })
      setAnswering(undefined)
      setIdea(undefined)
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
    <section className="flex flex-col items-center gap-6 pt-4 text-center">
      {answering ? (
        <div className="space-y-1">
          <p className="text-sm font-medium text-muted">
            {answering.asker ? t.questions.answering(answering.asker) : t.prompts.answering}
          </p>
          <h1 className={pageTitle}>{answering.text}</h1>
          {!recording && (
            <button type="button" className={`${textButton} text-muted`} onClick={() => setAnswering(undefined)}>
              {t.prompts.drop}
            </button>
          )}
        </div>
      ) : (
        <h1 className={pageTitle}>{t.record.heading}</h1>
      )}

      <button
        type="button"
        onClick={recording ? rec.stop : rec.start}
        aria-label={recording ? t.record.stop : t.record.start}
        style={{
          boxShadow: recording ? `0 0 0 ${ring}px rgb(244 63 94 / 0.25)` : undefined,
        }}
        className={`mt-2 flex h-48 w-48 items-center justify-center rounded-full text-white shadow-xl shadow-slate-900/15 ring-8 transition-[box-shadow,background-color] duration-100 focus-visible:outline-4 focus-visible:outline-offset-8 ${
          recording ? 'bg-rose-600 ring-rose-600/15' : 'bg-[#1d3a5c] ring-accent-soft dark:bg-[#2b4a70]'
        }`}
      >
        {recording ? (
          <span className="h-14 w-14 rounded-lg bg-white" aria-hidden="true" />
        ) : (
          <span className="h-16 w-16 rounded-full bg-rose-500" aria-hidden="true" />
        )}
      </button>

      <p className="font-display text-4xl tabular-nums" aria-live="off">
        {formatDuration(rec.elapsed)}
      </p>
      <p className="-mt-4 min-h-6 text-muted" aria-live="polite">
        {rec.state === 'recording' && t.record.recording}
        {rec.state === 'paused' && t.record.paused}
        {rec.state === 'idle' && t.record.tap}
      </p>

      {recording && (
        <button
          type="button"
          onClick={rec.togglePause}
          className="min-h-11 rounded-full border border-line-strong bg-surface px-8 font-medium hover:bg-surface-2"
        >
          {rec.state === 'paused' ? t.record.resume : t.record.pause}
        </button>
      )}

      {rec.error && (
        <p role="alert" className="max-w-sm text-danger">
          {t.record[rec.error]}
        </p>
      )}
      {message && !recording && (
        <p
          role="status"
          className={`max-w-sm rounded-xl px-4 py-3 ${
            message.kind === 'ok'
              ? 'bg-emerald-50 text-emerald-900 dark:bg-emerald-950 dark:text-emerald-100'
              : 'bg-amber-50 text-amber-900 dark:bg-amber-950 dark:text-amber-100'
          }`}
        >
          {message.text}{' '}
          {message.kind === 'ok' && (
            <Link to="/review" className="font-semibold underline underline-offset-4">
              {t.record.toReview}
            </Link>
          )}
        </p>
      )}
      {pending > 0 && (
        <p className="text-sm text-warning">
          {t.record.waiting(pending)}{' '}
          <button type="button" className={textButton} onClick={() => void flushPending(me.id)}>
            {t.record.sendNow}
          </button>
        </p>
      )}

      <label
        className={`inline-flex min-h-11 cursor-pointer items-center gap-2 rounded-full px-4 text-muted hover:bg-surface-2 hover:text-ink has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-accent ${
          recording ? 'pointer-events-none opacity-40' : ''
        }`}
      >
        <Icon name="upload" size={20} />
        {t.record.upload}
        <input type="file" accept="audio/*" className="sr-only" onChange={(e) => void onFile(e)} disabled={recording} />
      </label>

      {!recording && !answering && asked && (
        <div className={`${card} w-full space-y-3 border-l-4 border-l-accent p-4 text-left`}>
          <p className="text-sm font-medium text-muted">{t.questions.from(asked.from.displayName)}</p>
          <p className="font-display text-xl leading-snug">{asked.text}</p>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              className={secondary}
              onClick={() => setAnswering({ text: asked.text, questionId: asked.id, asker: asked.from.displayName })}
            >
              {t.questions.answer}
            </button>
            {open.length > 1 && (
              <Link to="/questions" className={`${textButton} text-accent`}>
                {t.questions.more(open.length - 1)}
              </Link>
            )}
          </div>
        </div>
      )}

      {!recording && !answering && shown && (
        <div className={`${card} w-full space-y-3 p-4 text-left`}>
          <p className="text-sm text-muted">{t.prompts.idea}</p>
          <p className="font-display text-xl leading-snug">{shown}</p>
          <div className="flex flex-wrap gap-2">
            <button type="button" className={secondary} onClick={() => setAnswering({ text: shown })}>
              {t.prompts.answer}
            </button>
            <button
              type="button"
              className={`${textButton} text-accent`}
              onClick={() => setIdea(pick(questions, shown, Math.random, answered))}
            >
              {t.prompts.another}
            </button>
          </div>
        </div>
      )}

      {!recording && <OnThisDay />}

      <InstallBanner />
    </section>
  )
}

interface Answering {
  text: string
  /** Set when answering a question someone in the family asked. */
  questionId?: number
  asker?: string
}

/** A random source that gives the same numbers all day, so the suggested question does not change on every visit. */
function seeded(seed: string) {
  let h = 2166136261
  for (const c of seed) h = Math.imul(h ^ c.charCodeAt(0), 16777619)
  return () => {
    h = Math.imul(h ^ (h >>> 15), 2246822507) >>> 0
    return h / 2 ** 32
  }
}
