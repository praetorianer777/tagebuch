import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useDeferredValue, useEffect, useRef, useState } from 'react'
import { api, type Entry } from '../api/client'
import { useI18n } from '../i18n'
import { addDays, periodRange } from '../lib/dates'
import { errorText } from '../lib/errors'
import { personName } from '../lib/labels'
import { chip, field, hint, primary, secondary, textButton } from '../lib/ui'
import { Icon } from './Icon'

/** The entry's linked photos; a tap shows one large. */
export function PhotoGallery({ entry, onRemove }: { entry: Entry; onRemove?: (asset: string) => void }) {
  const { t } = useI18n()
  const [open, setOpen] = useState<number>()
  const dialog = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    if (open === undefined) dialog.current?.close()
    else if (!dialog.current?.open) dialog.current?.showModal()
  }, [open])
  if (!entry.photos?.length) return null
  const shown = open === undefined ? undefined : entry.photos[open]
  return (
    <>
      <ul className="grid grid-cols-3 gap-2 sm:grid-cols-4">
        {entry.photos.map((asset, i) => (
          <li key={asset} className="relative">
            <button
              type="button"
              aria-label={t.photos.open(i + 1)}
              className="block aspect-square w-full overflow-hidden rounded-lg bg-surface-2"
              onClick={() => setOpen(i)}
            >
              <img src={api.photoUrl(entry.id, asset)} alt="" loading="lazy" className="h-full w-full object-cover" />
            </button>
            {onRemove && (
              <button
                type="button"
                aria-label={t.photos.remove(i + 1)}
                className="absolute top-1 right-1 flex h-9 w-9 items-center justify-center rounded-full bg-canvas/90 text-ink shadow"
                onClick={() => onRemove(asset)}
              >
                <Icon name="close" size={18} />
              </button>
            )}
          </li>
        ))}
      </ul>
      <dialog
        ref={dialog}
        onClose={() => setOpen(undefined)}
        className="m-auto max-h-[95dvh] max-w-[95vw] rounded-xl bg-canvas p-2 backdrop:bg-black/80"
      >
        {shown && (
          <img
            src={api.photoUrl(entry.id, shown, 'preview')}
            alt={t.photos.open((open ?? 0) + 1)}
            className="max-h-[85dvh] max-w-full object-contain"
          />
        )}
        <form method="dialog" className="mt-2 text-right">
          <button type="submit" className={secondary}>
            {t.photos.close}
          </button>
        </form>
      </dialog>
    </>
  )
}

type Source = 'day' | 'people' | 'search'

/**
 * The photos of the author's own entry: linked ones, a picker that looks in
 * their Immich library, and noting the entry in the photos' descriptions.
 */
export function PhotosField({ entry }: { entry: Entry }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const immich = useQuery({ queryKey: ['immich-me'], queryFn: ({ signal }) => api.immichMe(signal) })
  const [picking, setPicking] = useState(false)
  const save = useMutation({
    mutationFn: (photos: string[]) => api.setPhotos(entry.id, photos),
    onSuccess: (e) => {
      qc.setQueryData(['entry', e.id], e)
      void qc.invalidateQueries({ queryKey: ['entries'] })
      setPicking(false)
    },
  })
  const date = new Date(entry.recordedAt).toLocaleDateString(t.locale)
  const note = useMutation({
    mutationFn: () => api.noteInImmich(entry.id, t.photos.noteText(entry.title || t.common.untitled, date)),
  })
  if (!immich.data?.configured) return null
  return (
    <section className="space-y-3">
      <h2 className="text-sm font-medium">{t.photos.heading}</h2>
      <PhotoGallery entry={entry} onRemove={(a) => save.mutate(entry.photos.filter((p) => p !== a))} />
      {!immich.data.connected ? (
        <p className={hint}>{t.photos.setup}</p>
      ) : picking ? (
        <Picker
          entry={entry}
          busy={save.isPending}
          onApply={(chosen) => save.mutate([...entry.photos, ...chosen])}
          onCancel={() => setPicking(false)}
        />
      ) : (
        <div className="flex flex-wrap items-center gap-x-4">
          <button type="button" className={`${textButton} -ml-2 text-accent`} onClick={() => setPicking(true)}>
            {t.photos.add}
          </button>
          {entry.photos.length > 0 && (
            <button
              type="button"
              className={`${textButton} text-accent`}
              title={t.photos.noteHint}
              disabled={note.isPending}
              onClick={() => note.mutate()}
            >
              {t.photos.note}
            </button>
          )}
        </div>
      )}
      {note.isSuccess && (
        <p role="status" className={hint}>
          {t.photos.noted(note.data.changed)}
        </p>
      )}
      {(save.error ?? note.error) && (
        <p role="alert" className="text-danger">
          {errorText(t, save.error ?? note.error)}
        </p>
      )}
    </section>
  )
}

function Picker({
  entry,
  busy,
  onApply,
  onCancel,
}: {
  entry: Entry
  busy: boolean
  onApply: (assets: string[]) => void
  onCancel: () => void
}) {
  const { t } = useI18n()
  const names = [...new Set(entry.persons.map((p) => p.name.trim()).filter(Boolean))]
  const [source, setSource] = useState<Source>('day')
  const [text, setText] = useState('')
  const query = useDeferredValue(text.trim())
  const [chosen, setChosen] = useState<string[]>([])

  const params: Record<string, string> = {}
  const day = new Date(entry.recordedAt)
  const range =
    entry.kind === 'memory'
      ? periodRange(entry.period)
      : { from: new Date(day.getFullYear(), day.getMonth(), day.getDate()), to: addDays(day, 1) }
  if (range && source !== 'search') {
    params.from = range.from.toISOString()
    params.to = range.to.toISOString()
  }
  if (source === 'people') params.persons = names.join(',')
  if (source === 'search') params.q = query
  const enabled = source !== 'search' || query.length > 1
  const found = useQuery({
    queryKey: ['immich-search', params],
    queryFn: ({ signal }) => api.immichSearch(params, signal),
    enabled,
  })
  const toggle = (id: string) => setChosen((c) => (c.includes(id) ? c.filter((x) => x !== id) : [...c, id]))
  const sources: { key: Source; label: string; show: boolean }[] = [
    { key: 'day', label: entry.kind === 'memory' ? t.photos.fromPeriod : t.photos.fromDay, show: Boolean(range) },
    { key: 'people', label: t.photos.withPeople, show: names.length > 0 },
    { key: 'search', label: t.photos.searchLabel, show: true },
  ]
  const list = (found.data ?? []).filter((a) => !entry.photos.includes(a.id))
  return (
    <div className="space-y-3 rounded-xl border border-line p-3">
      <div className="flex flex-wrap gap-2">
        {sources
          .filter((s) => s.show)
          .map((s) => (
            <button
              key={s.key}
              type="button"
              aria-pressed={source === s.key}
              className={chip(source === s.key)}
              onClick={() => setSource(s.key)}
            >
              {s.label}
            </button>
          ))}
      </div>
      {source === 'people' && (
        <p className={hint}>{names.map((n) => personName({ mention: n, name: n, relation: '' })).join(', ')}</p>
      )}
      {source === 'search' && (
        <input
          type="search"
          aria-label={t.photos.searchLabel}
          placeholder={t.photos.search}
          className={field}
          value={text}
          onChange={(e) => setText(e.target.value)}
        />
      )}
      {found.isFetching && <p className={hint}>{t.photos.loading}</p>}
      {found.isError && (
        <p role="alert" className="text-danger">
          {errorText(t, found.error)}
        </p>
      )}
      {found.isSuccess && !found.isFetching && list.length === 0 && <p className={hint}>{t.photos.none}</p>}
      <ul className="grid max-h-96 grid-cols-3 gap-2 overflow-y-auto sm:grid-cols-4">
        {list.map((a) => {
          const on = chosen.includes(a.id)
          return (
            <li key={a.id}>
              <button
                type="button"
                aria-pressed={on}
                aria-label={t.photos.pick(`${a.fileName} · ${new Date(a.takenAt).toLocaleString(t.locale)}`)}
                className={`relative block aspect-square w-full overflow-hidden rounded-lg bg-surface-2 ${
                  on ? 'ring-4 ring-accent' : ''
                }`}
                onClick={() => toggle(a.id)}
              >
                <img src={api.immichThumbnailUrl(a.id)} alt="" loading="lazy" className="h-full w-full object-cover" />
                {on && (
                  <span className="absolute top-1 right-1 flex h-7 w-7 items-center justify-center rounded-full bg-accent text-on-accent">
                    <Icon name="check" size={16} />
                  </span>
                )}
              </button>
            </li>
          )
        })}
      </ul>
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className={primary}
          disabled={chosen.length === 0 || busy}
          onClick={() => onApply(chosen)}
        >
          {t.photos.apply(chosen.length)}
        </button>
        <button type="button" className={secondary} onClick={onCancel}>
          {t.photos.cancel}
        </button>
      </div>
    </div>
  )
}
