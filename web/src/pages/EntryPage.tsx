import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type Dispatch, Fragment, type SetStateAction, useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { ApiError, api, type Entry, type EntryInput, type GroupMember, type Kind, type Person } from '../api/client'
import { MemoryBadge, MoodBadge } from '../components/EntryCard'
import { GoTreeSend } from '../components/GoTreeSend'
import { Icon } from '../components/Icon'
import { PhotoGallery, PhotosField } from '../components/Photos'
import { SplitEditor } from '../components/SplitEditor'
import { useI18n } from '../i18n'
import { dateHint, onDay } from '../lib/dateHint'
import { errorText } from '../lib/errors'
import { firstOfGroup, groupKey, groupsOf, splitPerson, undoSplit } from '../lib/groups'
import {
  formatDate,
  formatPeriod,
  maxPlaceLength,
  maxPlaces,
  maxTopics,
  moodOf,
  moods,
  personName,
  personPage,
  placeLink,
  relationLabel,
  relations,
  topics,
} from '../lib/labels'
import { useMe } from '../lib/me'
import { checkRow, chip, field, hint, pageTitle, primary, secondary, textArea, textButton } from '../lib/ui'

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
        <Link to="/review" className={`${textButton} text-accent`}>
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
    recordedAt: e.recordedAt,
    title: e.title,
    text: e.text,
    mood: e.mood,
    family: e.family,
    shared: e.shared,
    persons: e.persons,
    kind: e.kind,
    period: e.period,
    places: e.places,
    topics: e.topics,
  }
}

const kinds: Kind[] = ['diary', 'memory']

function sameSet(a: string[], b: string[]) {
  const key = (l: string[]) => JSON.stringify(l.map((x) => x.toLowerCase()).sort())
  return key(a) === key(b)
}

function EntryForm({ entry }: { entry: Entry }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [form, setForm] = useState<EntryInput>(() => toInput(entry))
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [splitting, setSplitting] = useState<number | null>(null)
  // The rows split in this edit, so that undoing one restores it exactly.
  const [splitFrom, setSplitFrom] = useState<Record<string, Person>>({})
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

  const update = () =>
    api.update(entry.id, { ...form, groups: groupsOf(form.persons, new Set(Object.keys(splitFrom))) })
  const save = useMutation({
    mutationFn: update,
    onSuccess: done,
  })
  const confirm = useMutation({
    mutationFn: async () => {
      if (dirty) await update()
      return api.confirm(entry.id)
    },
    onSuccess: (e) => {
      done(e)
      void qc.invalidateQueries({ queryKey: ['known-people'] })
      void qc.invalidateQueries({ queryKey: ['known-groups'] })
      navigate('/review')
    },
  })
  const reprocess = useMutation({
    mutationFn: async () => {
      if (dirty && !busy && entry.status !== 'failed') await update()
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

  const split = (i: number, members: GroupMember[]) => {
    const p = form.persons[i]
    if (!p) return
    setSplitFrom((s) => ({ ...s, [groupKey(p.mention)]: p }))
    setForm((f) => ({ ...f, persons: splitPerson(f.persons, i, members) }))
    setSplitting(null)
  }
  const undo = (i: number) => {
    const group = form.persons[i]?.group
    if (!group) return
    const key = groupKey(group)
    const original = splitFrom[key] ??
      entry.suggestedPersons?.find((p) => groupKey(p.mention) === key) ?? {
        mention: group,
        name: '',
        relation: 'unknown',
      }
    setForm((f) => ({ ...f, persons: undoSplit(f.persons, group, original) }))
    setSplitting(null)
  }

  const suggested = moodOf(entry.suggestedMood)

  return (
    <article className={wideGrid}>
      <div className="space-y-5">
        <header className="space-y-1">
          <BackLink to={confirmed ? '/journal' : '/review'} />
          <h1 className={pageTitle}>{entry.title || (busy ? t.common.newRecording : t.common.untitled)}</h1>
          <DateField entry={entry} form={form} setForm={setForm} />
        </header>

        {/* biome-ignore lint/a11y/useMediaCaption: the transcript below is the text of the recording */}
        <audio controls preload="metadata" src={api.audioUrl(entry.id)} className="w-full" />
        <Prompt text={entry.prompt} asker={entry.asker} shareHint={!form.shared} />
        {!busy && <PhotosField entry={entry} />}

        {entry.status === 'failed' && (
          <p role="alert" className="rounded-xl bg-rose-50 px-4 py-3 text-rose-900 dark:bg-rose-950 dark:text-rose-100">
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
            className={`${textArea} lg:min-h-[60vh]`}
            value={form.text}
            onChange={(e) => setForm({ ...form, text: e.target.value })}
          />
        </label>

        {entry.transcript && entry.transcript !== form.text && (
          <details className="text-muted">
            <summary className="cursor-pointer py-2.5 font-medium">{t.entry.original}</summary>
            <p className="mt-1 leading-relaxed whitespace-pre-wrap">{entry.transcript}</p>
          </details>
        )}
      </div>

      <div className="space-y-5">
        <KindField entry={entry} form={form} setForm={setForm} />

        <fieldset>
          <legend className="mb-2 text-sm font-medium">
            {t.entry.mood}
            {suggested && (
              <span className="font-normal text-muted">{t.entry.suggestion(t.moods[suggested.value])}</span>
            )}
          </legend>
          <div className="grid grid-cols-3 gap-2">
            {moods.map((m) => (
              <button
                key={m.value}
                type="button"
                aria-pressed={form.mood === m.value}
                onClick={() => setForm({ ...form, mood: m.value })}
                className={`min-h-12 rounded-xl border-2 px-1 py-2 font-medium ${
                  form.mood === m.value
                    ? `${m.className} border-current`
                    : 'border-line-strong bg-surface hover:bg-surface-2'
                }`}
              >
                {t.moods[m.value]}
              </button>
            ))}
          </div>
        </fieldset>

        <label className={checkRow}>
          <input
            type="checkbox"
            className="h-6 w-6 shrink-0 accent-amber-600"
            checked={form.family}
            onChange={(e) => setForm({ ...form, family: e.target.checked })}
          />
          <span>
            {t.entry.family}
            {entry.suggestedFamily !== null && (
              <span className="text-sm text-muted">
                {t.entry.suggestion(entry.suggestedFamily ? t.common.yes : t.common.no)}
              </span>
            )}
          </span>
        </label>

        <label className={checkRow}>
          <input
            type="checkbox"
            className="h-6 w-6 shrink-0 accent-violet-600"
            checked={form.shared}
            onChange={(e) => setForm({ ...form, shared: e.target.checked })}
          />
          <span>
            {t.entry.share}
            <span className="block text-sm text-muted">
              {confirmed ? t.entry.sharedConfirmed : t.entry.sharedLater}
            </span>
          </span>
        </label>

        <fieldset className="@container space-y-3">
          <legend className="mb-2 text-sm font-medium">{t.entry.persons}</legend>
          {form.persons.length === 0 && <p className={hint}>{t.entry.none}</p>}
          {form.persons.map((p, i) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: persons have no id and keep their order while editing
            <Fragment key={i}>
              <div
                className={`grid grid-cols-[1fr_auto] gap-2 rounded-xl border p-3 ${
                  p.relation === 'unknown'
                    ? 'border-amber-500 bg-amber-50 dark:bg-amber-950/40'
                    : 'border-line bg-surface'
                }`}
              >
                <div className="grid gap-2 @md:grid-cols-3">
                  <label className="block">
                    <FieldLabel text={t.entry.mention} hint={t.entry.mentionHint} />
                    <input
                      aria-label={t.entry.mention}
                      autoComplete="off"
                      className={field}
                      value={p.mention}
                      onChange={(e) => setPerson(i, { mention: e.target.value })}
                    />
                  </label>
                  <label className="block">
                    <FieldLabel text={t.entry.name} hint={t.entry.nameHint} />
                    <input
                      aria-label={t.entry.name}
                      autoComplete="off"
                      className={field}
                      value={p.name}
                      onChange={(e) => setPerson(i, { name: e.target.value })}
                    />
                  </label>
                  <label className="block">
                    <FieldLabel text={t.entry.relation} hint={t.entry.relationHint} />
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
                  </label>
                  {confirmed && !dirty && personName(p) && (
                    <Link
                      to={personPage('mine', personName(p), p.relation)}
                      className={`${textButton} -ml-2 justify-self-start text-accent @md:col-span-3`}
                    >
                      {t.people.entriesWith(personName(p))}
                    </Link>
                  )}
                  {p.group ? (
                    <div className="flex flex-wrap items-center gap-x-3 @md:col-span-3">
                      <span className={hint}>{t.entry.fromGroup(p.group)}</span>
                      {firstOfGroup(form.persons, i) && (
                        <button type="button" className={`${textButton} text-accent`} onClick={() => undo(i)}>
                          {t.entry.undoSplit}
                        </button>
                      )}
                    </div>
                  ) : (
                    splitting !== i &&
                    p.mention.trim() &&
                    !p.name.trim() && (
                      <button
                        type="button"
                        className={`${textButton} -ml-2 justify-self-start text-accent @md:col-span-3`}
                        onClick={() => setSplitting(i)}
                      >
                        {t.entry.split}
                      </button>
                    )
                  )}
                </div>
                <button
                  type="button"
                  aria-label={t.entry.remove(p.mention)}
                  className="flex h-11 w-11 items-center justify-center self-start rounded-lg text-muted hover:bg-surface-2 hover:text-ink"
                  onClick={() => {
                    setSplitting(null)
                    setForm((f) => ({
                      ...f,
                      persons: f.persons.filter((_, j) => j !== i),
                    }))
                  }}
                >
                  <Icon name="close" size={20} />
                </button>
              </div>
              {splitting === i && (
                <SplitEditor
                  mention={p.mention.trim()}
                  onApply={(members) => split(i, members)}
                  onCancel={() => setSplitting(null)}
                />
              )}
            </Fragment>
          ))}
          <button
            type="button"
            className={`${textButton} -ml-2 text-accent`}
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

        <PlacesField entry={entry} form={form} setForm={setForm} linked={confirmed && !dirty} />
        <TopicsField entry={entry} form={form} setForm={setForm} />

        {error && (
          <p role="alert" className="text-danger">
            {errorText(t, error)}
          </p>
        )}

        <div className="flex flex-col gap-3 sm:flex-row">
          {!confirmed && (
            <button
              type="button"
              disabled={!form.mood || !form.text.trim() || confirm.isPending || busy}
              onClick={() => confirm.mutate()}
              className={`${primary} flex-1`}
            >
              {t.entry.confirm}
            </button>
          )}
          <button
            type="button"
            disabled={!dirty || save.isPending || busy || (confirmed && !form.mood)}
            onClick={() => save.mutate()}
            className={`${secondary} flex-1`}
          >
            {save.isSuccess && !dirty ? t.entry.saved : t.entry.save}
          </button>
        </div>

        {confirmed && entry.family && <GoTreeSend entry={entry} dirty={dirty} />}

        <div className="border-t border-line pt-3">
          <div className="-mx-2 flex flex-wrap items-center gap-x-6">
            {!confirmed && (
              <button
                type="button"
                className={textButton}
                disabled={reprocess.isPending}
                onClick={() => reprocess.mutate()}
              >
                {entry.transcript ? t.entry.reclassify : t.entry.retranscribe}
              </button>
            )}
            {confirmDelete ? (
              <span className="flex flex-wrap items-center gap-x-4">
                <span className="px-2">{t.entry.reallyDelete}</span>
                <button type="button" className={`${textButton} text-danger`} onClick={() => remove.mutate()}>
                  {t.entry.yesDelete}
                </button>
                <button type="button" className={textButton} onClick={() => setConfirmDelete(false)}>
                  {t.common.no}
                </button>
              </span>
            ) : (
              <button type="button" className={`${textButton} text-danger`} onClick={() => setConfirmDelete(true)}>
                {t.entry.delete}
              </button>
            )}
          </div>
        </div>
      </div>
    </article>
  )
}

/** A confirmed entry someone else shared: read only. */
function SharedEntry({ entry }: { entry: Entry }) {
  const { t } = useI18n()
  return (
    <article className={wideGrid}>
      <div className="space-y-5">
        <header className="space-y-1">
          <BackLink to="/family" />
          <h1 className={pageTitle}>{entry.title || t.common.untitled}</h1>
          <p className={hint}>
            {entry.author} · <time dateTime={entry.recordedAt}>{formatDate(entry.recordedAt, t.locale)}</time>
          </p>
        </header>
        <div className="flex flex-wrap gap-2">
          <MoodBadge mood={entry.mood} />
          <MemoryBadge kind={entry.kind} period={entry.period} />
          {entry.topics.map((topic) => (
            <span key={topic} className="rounded-full border border-line px-2 py-0.5 text-badge font-medium text-muted">
              {t.topics[topic] ?? topic}
            </span>
          ))}
        </div>
        {/* biome-ignore lint/a11y/useMediaCaption: the text below is the transcript of the recording */}
        <audio controls preload="metadata" src={api.audioUrl(entry.id)} className="w-full" />
        <Prompt text={entry.prompt} asker={entry.asker} />
        <PhotoGallery entry={entry} />
        <p className="max-w-prose text-lg leading-relaxed whitespace-pre-wrap">{entry.text}</p>
      </div>
      <div className="space-y-5">
        {entry.persons.length > 0 && (
          <section>
            <h2 className="mb-1 font-semibold">{t.entry.persons}</h2>
            <ul>
              {entry.persons.map((p) => (
                <li key={`${p.mention}-${p.relation}`}>
                  <Link
                    to={personPage('family', personName(p), p.relation)}
                    title={t.people.entriesWith(personName(p))}
                    className="inline-flex min-h-11 items-center font-medium text-accent underline decoration-1 underline-offset-4"
                  >
                    {p.mention}
                    {p.name && p.name !== p.mention && ` (${p.name})`}
                  </Link>
                  <span className="text-muted"> · {relationLabel(t, p.relation)}</span>
                </li>
              ))}
            </ul>
          </section>
        )}
        {entry.places.length > 0 && (
          <section>
            <h2 className="mb-1 font-semibold">{t.entry.places}</h2>
            <ul className="flex flex-wrap gap-x-4">
              {entry.places.map((p) => (
                <li key={p}>
                  <Link
                    to={placeLink('family', p)}
                    title={t.entry.entriesAt(p)}
                    className="inline-flex min-h-11 items-center font-medium text-accent underline decoration-1 underline-offset-4"
                  >
                    {p}
                  </Link>
                </li>
              ))}
            </ul>
          </section>
        )}
      </div>
    </article>
  )
}

/** The day the entry is about: shown, editable, and proposed from words such as "gestern" in the text. */
function DateField({ entry, form, setForm }: FieldProps) {
  const { t } = useI18n()
  const [editing, setEditing] = useState(false)
  const at = new Date(form.recordedAt ?? entry.recordedAt)
  const found = form.kind === 'memory' ? null : dateHint(form.text, new Date(entry.spokenAt || entry.recordedAt))
  const suggestion = found && found.day.toDateString() !== at.toDateString() ? found : null
  const set = (d: Date) => setForm((f) => ({ ...f, recordedAt: d.toISOString() }))
  const moved = Boolean(entry.spokenAt) && new Date(entry.spokenAt).toDateString() !== at.toDateString()
  return (
    <div className="space-y-1">
      <p className={`${hint} flex flex-wrap items-center gap-x-2`}>
        <time dateTime={at.toISOString()}>{formatDate(at.toISOString(), t.locale)}</time>
        {!editing && (
          <button type="button" className={`${textButton} text-accent`} onClick={() => setEditing(true)}>
            {t.entry.changeDate}
          </button>
        )}
      </p>
      {editing && (
        <label className="block max-w-xs">
          <span className="mb-1 block text-sm font-medium">{t.entry.date}</span>
          <input
            type="datetime-local"
            className={field}
            value={localInput(at)}
            max={localInput(new Date())}
            onChange={(e) => e.target.value && set(new Date(e.target.value))}
          />
        </label>
      )}
      {moved && <p className={hint}>{t.entry.spokenOn(formatDate(entry.spokenAt, t.locale))}</p>}
      {suggestion && (
        <p className="flex flex-wrap items-center gap-x-2 rounded-xl bg-accent-soft/60 px-3 py-1 text-sm">
          <span>
            {t.entry.dateInText(
              suggestion.words,
              suggestion.day.toLocaleDateString(t.locale, { weekday: 'long', day: 'numeric', month: 'long' }),
            )}
          </span>
          <button type="button" className={`${textButton} text-accent`} onClick={() => set(onDay(at, suggestion.day))}>
            {t.entry.useDate}
          </button>
        </p>
      )}
    </div>
  )
}

/** A date as a datetime-local input wants it, in local time. */
function localInput(d: Date) {
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`
}

/** The question the author answered with the recording. */
function Prompt({ text, asker, shareHint = false }: { text: string; asker?: string; shareHint?: boolean }) {
  const { t } = useI18n()
  if (!text) return null
  return (
    <div className="rounded-xl border-l-4 border-accent bg-accent-soft/50 px-4 py-2">
      <p className="text-sm font-medium text-muted">{asker ? t.questions.askedBy(asker) : t.entry.prompt}</p>
      <p className="font-display text-lg">{text}</p>
      {asker && shareHint && <p className="mt-1 text-sm">{t.questions.shareHint(asker)}</p>}
    </div>
  )
}

/**
 * One column on a phone; on a large screen the text on the left and what
 * describes it on the right, so neither has to be scrolled past.
 */
const wideGrid = 'space-y-5 lg:grid lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)] lg:items-start lg:gap-10 lg:space-y-0'

interface FieldProps {
  entry: Entry
  form: EntryInput
  setForm: Dispatch<SetStateAction<EntryInput>>
}

function Suggestion({ text }: { text: string }) {
  const { t } = useI18n()
  return <span className="font-normal text-muted">{t.entry.suggestion(text)}</span>
}

/** Diary or memory, and for a memory the period it tells of. */
function KindField({ entry, form, setForm }: FieldProps) {
  const { t } = useI18n()
  const preview = formatPeriod(form.period, t.locale)
  const suggestedPeriod =
    entry.suggestedPeriod && (formatPeriod(entry.suggestedPeriod, t.locale) || entry.suggestedPeriod)
  return (
    <>
      <fieldset>
        <legend className="mb-2 text-sm font-medium">
          {t.entry.kind}
          {entry.suggestedKind && entry.suggestedKind !== form.kind && (
            <Suggestion text={t.kinds[entry.suggestedKind]} />
          )}
        </legend>
        <div className="grid grid-cols-2 gap-1 rounded-xl border border-line-strong bg-surface p-1">
          {kinds.map((k) => (
            <button
              key={k}
              type="button"
              aria-pressed={form.kind === k}
              onClick={() => setForm((f) => ({ ...f, kind: k }))}
              className={`min-h-11 rounded-lg px-2 font-medium ${
                form.kind === k ? 'bg-accent text-on-accent' : 'text-ink hover:bg-surface-2'
              }`}
            >
              {t.kinds[k]}
            </button>
          ))}
        </div>
      </fieldset>
      {form.kind === 'memory' && (
        <div>
          <label className="block">
            <span className="mb-1 block text-sm font-medium">
              {t.entry.period}
              {suggestedPeriod && entry.suggestedPeriod !== form.period.trim().toUpperCase().split(/\s+/).join(' ') && (
                <Suggestion text={suggestedPeriod} />
              )}
            </span>
            <input
              className={field}
              value={form.period}
              autoCapitalize="characters"
              autoComplete="off"
              spellCheck={false}
              aria-describedby="period-hint"
              onChange={(e) => setForm((f) => ({ ...f, period: e.target.value }))}
            />
          </label>
          <p className={`mt-1 ${hint}`} aria-live="polite">
            {preview === null ? (
              <span className="text-warning">{t.entry.periodInvalid}</span>
            ) : (
              preview && <span className="font-medium text-ink">{t.entry.periodReads(preview)}</span>
            )}
          </p>
          <p id="period-hint" className={`mt-1 ${hint}`}>
            {t.entry.periodHint}
          </p>
        </div>
      )}
    </>
  )
}

/** Places as removable chips with a field to add more. */
function PlacesField({ entry, form, setForm, linked }: FieldProps & { linked: boolean }) {
  const { t } = useI18n()
  const [draft, setDraft] = useState('')
  const full = form.places.length >= maxPlaces
  const add = () => {
    const name = draft.trim().replace(/\s+/g, ' ')
    if (!name) return
    setForm((f) =>
      f.places.some((p) => p.toLowerCase() === name.toLowerCase()) || f.places.length >= maxPlaces
        ? f
        : { ...f, places: [...f.places, name] },
    )
    setDraft('')
  }
  const suggested = entry.suggestedPlaces
  return (
    <fieldset>
      <legend className="mb-2 text-sm font-medium">
        {t.entry.places}
        {suggested && !sameSet(suggested, form.places) && (
          <Suggestion text={suggested.length ? suggested.join(', ') : t.entry.suggestionNone} />
        )}
      </legend>
      {form.places.length > 0 && (
        <ul className="mb-2 flex flex-wrap gap-2">
          {form.places.map((p) => (
            <li
              key={p}
              className="inline-flex min-h-11 items-center rounded-full border border-line-strong bg-surface pl-4"
            >
              {linked ? (
                <Link
                  to={placeLink('mine', p)}
                  title={t.entry.entriesAt(p)}
                  className="inline-flex min-h-11 items-center font-medium text-accent underline decoration-1 underline-offset-4"
                >
                  {p}
                </Link>
              ) : (
                <span>{p}</span>
              )}
              <button
                type="button"
                aria-label={t.entry.removePlace(p)}
                className="ml-1 flex h-11 w-11 items-center justify-center rounded-full text-muted hover:bg-surface-2 hover:text-ink"
                onClick={() => setForm((f) => ({ ...f, places: f.places.filter((x) => x !== p) }))}
              >
                <Icon name="close" size={18} />
              </button>
            </li>
          ))}
        </ul>
      )}
      <div className="flex gap-2">
        <input
          className={field}
          value={draft}
          disabled={full}
          maxLength={maxPlaceLength}
          aria-label={t.entry.newPlace}
          placeholder={t.entry.newPlace}
          aria-describedby="places-hint"
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault()
              add()
            }
          }}
        />
        <button type="button" className={secondary} disabled={full || !draft.trim()} onClick={add}>
          {t.entry.addPlace}
        </button>
      </div>
      <p id="places-hint" className={`mt-1 ${hint}`}>
        {t.entry.placesHint(maxPlaces)}
      </p>
    </fieldset>
  )
}

/** Topics as toggle chips; once maxTopics are chosen, the others are disabled. */
function TopicsField({ entry, form, setForm }: FieldProps) {
  const { t } = useI18n()
  const full = form.topics.length >= maxTopics
  const toggle = (topic: string) =>
    setForm((f) => {
      const next = f.topics.includes(topic) ? f.topics.filter((x) => x !== topic) : [...f.topics, topic]
      return { ...f, topics: topics.filter((x) => next.includes(x)) }
    })
  const suggested = entry.suggestedTopics
  return (
    <fieldset>
      <legend className="mb-2 text-sm font-medium">
        {t.entry.topics}
        <span className="font-normal text-muted"> · {t.entry.topicsHint(maxTopics)}</span>
        {suggested && !sameSet(suggested, form.topics) && (
          <Suggestion
            text={suggested.length ? suggested.map((x) => t.topics[x] ?? x).join(', ') : t.entry.suggestionNone}
          />
        )}
      </legend>
      <div className="flex flex-wrap gap-2">
        {topics.map((topic) => {
          const on = form.topics.includes(topic)
          return (
            <button
              key={topic}
              type="button"
              aria-pressed={on}
              disabled={!on && full}
              className={`${chip(on)} disabled:opacity-40 disabled:hover:bg-surface`}
              onClick={() => toggle(topic)}
            >
              {t.topics[topic]}
            </button>
          )
        })}
      </div>
    </fieldset>
  )
}

function BackLink({ to }: { to: string }) {
  const { t } = useI18n()
  return (
    <Link
      to={to}
      className="-ml-3 inline-flex min-h-11 items-center gap-1 rounded-lg pr-3 pl-1 font-medium text-accent hover:bg-surface-2"
    >
      <Icon name="back" size={20} />
      {t.common.back}
    </Link>
  )
}

/** A person field's visible label with what belongs in it; the input keeps the short label as its name. */
function FieldLabel({ text, hint: what }: { text: string; hint: string }) {
  return (
    <span aria-hidden="true" className="mb-1 block text-xs">
      <span className="font-medium">{text}</span> <span className="text-muted">· {what}</span>
    </span>
  )
}
