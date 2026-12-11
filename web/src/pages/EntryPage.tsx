import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { ApiError, api, type Entry, type EntryInput, type Person } from '../api/client'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { formatDate, moodOf, moods, personLink, personName, relationLabel, relations } from '../lib/labels'
import { useMe } from '../lib/me'

export function EntryPage() {
  const { t } = useI18n()
  const me = useMe()
  const id = Number(useParams().id)
  const entry = useQuery({
    queryKey: ['entry', id],
    queryFn: ({ signal }) => api.entry(id, signal),
  })
  if (entry.isPending) return <p>{t.common.loading}</p>
  if (entry.isError) {
    return (
      <p role="alert">
        {entry.error instanceof ApiError && entry.error.code === 'not_found'
          ? t.entry.notFound
          : errorText(t, entry.error)}{' '}
        <Link to="/review" className="underline">
          {t.common.back}
        </Link>
      </p>
    )
  }
  if (entry.data.userId !== me.id) return <SharedEntry entry={entry.data} />
  return <EntryForm key={entry.data.updatedAt} entry={entry.data} />
}

function toInput(e: Entry): EntryInput {
  return {
    title: e.title,
    text: e.text,
    mood: e.mood,
    family: e.family,
    shared: e.shared,
    persons: e.persons,
  }
}

function EntryForm({ entry }: { entry: Entry }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [form, setForm] = useState<EntryInput>(() => toInput(entry))
  const [confirmDelete, setConfirmDelete] = useState(false)
  const dirty = JSON.stringify(form) !== JSON.stringify(toInput(entry))
  const confirmed = entry.status === 'confirmed'
  const busy = entry.status === 'queued' || entry.status === 'transcribed'

  useEffect(() => {
    if (!dirty) return
    const warn = (e: BeforeUnloadEvent) => e.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [dirty])

  const done = (e: Entry) => {
    qc.setQueryData(['entry', e.id], e)
    void qc.invalidateQueries({ queryKey: ['entries'] })
    void qc.invalidateQueries({ queryKey: ['persons'] })
    void qc.invalidateQueries({ queryKey: ['status'] })
  }

  const save = useMutation({
    mutationFn: () => api.update(entry.id, form),
    onSuccess: done,
  })
  const confirm = useMutation({
    mutationFn: async () => {
      if (dirty) await api.update(entry.id, form)
      return api.confirm(entry.id)
    },
    onSuccess: (e) => {
      done(e)
      navigate('/review')
    },
  })
  const reprocess = useMutation({
    mutationFn: async () => {
      if (dirty && !busy && entry.status !== 'failed') await api.update(entry.id, form)
      return api.process(entry.id)
    },
    onSuccess: (e) => {
      done(e)
      navigate('/review')
    },
  })
  const remove = useMutation({
    mutationFn: () => api.remove(entry.id),
    onSuccess: () => {
      void qc.invalidateQueries()
      navigate(confirmed ? '/journal' : '/review')
    },
  })
  const error = save.error ?? confirm.error ?? reprocess.error ?? remove.error

  const setPerson = (i: number, p: Partial<Person>) =>
    setForm((f) => ({
      ...f,
      persons: f.persons.map((x, j) => (j === i ? { ...x, ...p } : x)),
    }))

  const field = 'w-full rounded-lg border border-stone-300 bg-white px-3 py-2 dark:border-stone-700 dark:bg-stone-900'
  const suggested = moodOf(entry.suggestedMood)

  return (
    <article className="space-y-5">
      <div className="text-sm text-stone-500">
        <Link to={confirmed ? '/journal' : '/review'} className="underline">
          {t.common.back}
        </Link>
        <span className="ml-3">{formatDate(entry.recordedAt, t.locale)}</span>
      </div>

      {/* biome-ignore lint/a11y/useMediaCaption: the transcript below is the text of the recording */}
      <audio controls preload="metadata" src={api.audioUrl(entry.id)} className="w-full" />

      {entry.status === 'failed' && (
        <p role="alert" className="rounded-lg bg-rose-50 px-4 py-3 text-rose-900 dark:bg-rose-950 dark:text-rose-100">
          {t.entry.failed(entry.error)}
        </p>
      )}

      <label className="block">
        <span className="mb-1 block text-sm font-medium">{t.entry.title}</span>
        <input className={field} value={form.title} onChange={(e) => setForm({ ...form, title: e.target.value })} />
      </label>

      <label className="block">
        <span className="mb-1 block text-sm font-medium">{t.entry.text}</span>
        <textarea
          className={`${field} min-h-48 leading-relaxed`}
          value={form.text}
          onChange={(e) => setForm({ ...form, text: e.target.value })}
        />
      </label>

      <fieldset>
        <legend className="mb-2 text-sm font-medium">
          {t.entry.mood}
          {suggested && (
            <span className="font-normal text-stone-500">{t.entry.suggestion(t.moods[suggested.value])}</span>
          )}
        </legend>
        <div className="grid grid-cols-3 gap-2">
          {moods.map((m) => (
            <button
              key={m.value}
              type="button"
              aria-pressed={form.mood === m.value}
              onClick={() => setForm({ ...form, mood: m.value })}
              className={`rounded-lg border-2 py-3 font-medium ${
                form.mood === m.value ? `${m.className} border-current` : 'border-stone-200 dark:border-stone-700'
              }`}
            >
              {t.moods[m.value]}
            </button>
          ))}
        </div>
      </fieldset>

      <label className="flex items-center gap-3">
        <input
          type="checkbox"
          className="h-6 w-6 accent-amber-600"
          checked={form.family}
          onChange={(e) => setForm({ ...form, family: e.target.checked })}
        />
        <span>
          {t.entry.family}
          {entry.suggestedFamily !== null && (
            <span className="text-sm text-stone-500">
              {t.entry.suggestion(entry.suggestedFamily ? t.common.yes : t.common.no)}
            </span>
          )}
        </span>
      </label>

      <label className="flex items-center gap-3">
        <input
          type="checkbox"
          className="h-6 w-6 accent-violet-600"
          checked={form.shared}
          onChange={(e) => setForm({ ...form, shared: e.target.checked })}
        />
        <span>
          {t.entry.share}
          <span className="block text-sm text-stone-500">
            {confirmed ? t.entry.sharedConfirmed : t.entry.sharedLater}
          </span>
        </span>
      </label>

      <fieldset className="space-y-3">
        <legend className="mb-2 text-sm font-medium">{t.entry.persons}</legend>
        {form.persons.length === 0 && <p className="text-sm text-stone-500">{t.entry.none}</p>}
        {form.persons.map((p, i) => (
          <div
            // biome-ignore lint/suspicious/noArrayIndexKey: persons have no id and keep their order while editing
            key={i}
            className={`grid grid-cols-[1fr_auto] gap-2 rounded-lg border p-3 ${
              p.relation === 'unknown'
                ? 'border-amber-400 bg-amber-50 dark:bg-amber-950/40'
                : 'border-stone-200 dark:border-stone-800'
            }`}
          >
            <div className="grid gap-2 sm:grid-cols-3">
              <input
                aria-label={t.entry.mention}
                className={field}
                value={p.mention}
                onChange={(e) => setPerson(i, { mention: e.target.value })}
              />
              <input
                aria-label={t.entry.name}
                placeholder={t.entry.name}
                className={field}
                value={p.name}
                onChange={(e) => setPerson(i, { name: e.target.value })}
              />
              <select
                aria-label={t.entry.relation}
                className={field}
                value={p.relation}
                onChange={(e) => setPerson(i, { relation: e.target.value })}
              >
                {relations.map((r) => (
                  <option key={r} value={r}>
                    {t.relations[r]}
                  </option>
                ))}
              </select>
              {confirmed && !dirty && personName(p) && (
                <Link to={personLink('mine', personName(p))} className="text-sm underline sm:col-span-3">
                  {t.people.entriesWith(personName(p))}
                </Link>
              )}
            </div>
            <button
              type="button"
              aria-label={t.entry.remove(p.mention)}
              className="self-start rounded-lg px-3 py-2 text-stone-500 hover:bg-stone-100 dark:hover:bg-stone-800"
              onClick={() =>
                setForm((f) => ({
                  ...f,
                  persons: f.persons.filter((_, j) => j !== i),
                }))
              }
            >
              ✕
            </button>
          </div>
        ))}
        <button
          type="button"
          className="text-sm underline"
          onClick={() =>
            setForm((f) => ({
              ...f,
              persons: [...f.persons, { mention: '', name: '', relation: 'unknown' }],
            }))
          }
        >
          {t.entry.addPerson}
        </button>
      </fieldset>

      {error && (
        <p role="alert" className="text-rose-700 dark:text-rose-400">
          {errorText(t, error)}
        </p>
      )}

      <div className="flex flex-col gap-3 sm:flex-row">
        {!confirmed && (
          <button
            type="button"
            disabled={!form.mood || !form.text.trim() || confirm.isPending || busy}
            onClick={() => confirm.mutate()}
            className="flex-1 rounded-lg bg-emerald-700 py-3 font-semibold text-white disabled:opacity-40"
          >
            {t.entry.confirm}
          </button>
        )}
        <button
          type="button"
          disabled={!dirty || save.isPending || busy || (confirmed && !form.mood)}
          onClick={() => save.mutate()}
          className="flex-1 rounded-lg border border-stone-300 py-3 font-medium disabled:opacity-40 dark:border-stone-700"
        >
          {save.isSuccess && !dirty ? t.entry.saved : t.entry.save}
        </button>
      </div>

      <div className="flex flex-wrap gap-x-6 gap-y-2 border-t border-stone-200 pt-4 text-sm dark:border-stone-800">
        {!confirmed && (
          <button type="button" className="underline" disabled={reprocess.isPending} onClick={() => reprocess.mutate()}>
            {entry.transcript ? t.entry.reclassify : t.entry.retranscribe}
          </button>
        )}
        {confirmDelete ? (
          <span className="flex gap-3">
            {t.entry.reallyDelete}
            <button type="button" className="font-semibold text-rose-700 underline" onClick={() => remove.mutate()}>
              {t.entry.yesDelete}
            </button>
            <button type="button" className="underline" onClick={() => setConfirmDelete(false)}>
              {t.common.no}
            </button>
          </span>
        ) : (
          <button
            type="button"
            className="text-rose-700 underline dark:text-rose-400"
            onClick={() => setConfirmDelete(true)}
          >
            {t.entry.delete}
          </button>
        )}
      </div>

      {entry.transcript && entry.transcript !== form.text && (
        <details className="text-sm text-stone-600 dark:text-stone-400">
          <summary className="cursor-pointer">{t.entry.original}</summary>
          <p className="mt-2 whitespace-pre-wrap">{entry.transcript}</p>
        </details>
      )}
    </article>
  )
}

/** A confirmed entry someone else shared: read only. */
function SharedEntry({ entry }: { entry: Entry }) {
  const { t } = useI18n()
  const mood = moodOf(entry.mood)
  return (
    <article className="space-y-5">
      <div className="text-sm text-stone-500">
        <Link to="/family" className="underline">
          {t.common.back}
        </Link>
        <span className="ml-3">
          {entry.author} · {formatDate(entry.recordedAt, t.locale)}
        </span>
      </div>
      <h1 className="text-2xl font-semibold">{entry.title || t.common.untitled}</h1>
      <div className="flex flex-wrap gap-2">
        {mood && (
          <span className={`rounded-full px-2 py-0.5 text-xs font-medium ${mood.className}`}>
            {t.moods[mood.value]}
          </span>
        )}
      </div>
      {/* biome-ignore lint/a11y/useMediaCaption: the text below is the transcript of the recording */}
      <audio controls preload="metadata" src={api.audioUrl(entry.id)} className="w-full" />
      <p className="leading-relaxed whitespace-pre-wrap">{entry.text}</p>
      {entry.persons.length > 0 && (
        <section>
          <h2 className="mb-2 text-sm font-medium">{t.entry.persons}</h2>
          <ul className="space-y-1">
            {entry.persons.map((p) => (
              <li key={`${p.mention}-${p.relation}`}>
                <Link
                  to={personLink('family', personName(p))}
                  title={t.people.entriesWith(personName(p))}
                  className="underline decoration-stone-300 underline-offset-2 hover:decoration-current"
                >
                  {p.mention}
                  {p.name && p.name !== p.mention && ` (${p.name})`}
                </Link>
                <span className="text-stone-500"> · {relationLabel(t, p.relation)}</span>
              </li>
            ))}
          </ul>
        </section>
      )}
    </article>
  )
}
