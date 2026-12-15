import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link } from 'react-router'
import { api, type Entry, type GoTreeMention, type GoTreePreview, type GoTreeResult } from '../api/client'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { formatDate, formatPeriod, relationLabel } from '../lib/labels'
import { card, checkRow, field, hint, primary, secondary, textButton } from '../lib/ui'
import { personWithYears } from './GoTreeSelf'

/**
 * Sending a confirmed family entry to GoTree: what was sent before, and a preview of the story with the
 * people found in the tree, for the author to check before it goes. Nothing shows while GoTree is not set up.
 */
export function GoTreeSend({ entry, dirty }: { entry: Entry; dirty: boolean }) {
  const { t } = useI18n()
  const me = useQuery({ queryKey: ['gotree-me'], queryFn: ({ signal }) => api.gotreeMe(signal) })
  const [open, setOpen] = useState(false)
  const [result, setResult] = useState<GoTreeResult | null>(null)
  if (!me.data?.configured) return null
  const sent = entry.gotree
  const audioNote = sent ? t.gotree.audio[sent.audio] : ''

  return (
    <section className={`${card} space-y-3 p-4`} aria-labelledby="gotree-heading">
      <h2 id="gotree-heading" className="text-lg font-semibold">
        {t.gotree.heading}
      </h2>
      {sent && (
        <div className="space-y-1 text-sm">
          <p>{t.gotree.sentAt(formatDate(sent.sentAt, t.locale))}</p>
          {sent.changed && <p className="text-warning">{t.gotree.changedHere}</p>}
          {audioNote && <p className="text-warning">{audioNote}</p>}
        </div>
      )}
      {result && (
        <p role="status" className="text-success">
          {result.audio === 'sent' ? t.gotree.sent : t.gotree.sentWithoutAudio(t.gotree.audio[result.audio] ?? '')}
        </p>
      )}
      {!me.data.person ? (
        <p className={hint}>
          {t.gotree.needsPerson}{' '}
          <Link to="/account?tab=people" className={`${textButton} text-accent`}>
            {t.gotree.choose}
          </Link>
        </p>
      ) : open ? (
        <PreviewLoader
          entry={entry}
          onCancel={() => setOpen(false)}
          onSent={(r) => {
            setResult(r)
            setOpen(false)
          }}
        />
      ) : (
        <button
          type="button"
          className={sent ? secondary : primary}
          disabled={dirty}
          onClick={() => {
            setResult(null)
            setOpen(true)
          }}
        >
          {sent ? t.gotree.sendAgain : t.gotree.send}
        </button>
      )}
      {me.data.person && !open && !entry.shared && <p className={hint}>{t.gotree.privateHint}</p>}
    </section>
  )
}

function PreviewLoader({
  entry,
  onCancel,
  onSent,
}: {
  entry: Entry
  onCancel: () => void
  onSent: (r: GoTreeResult) => void
}) {
  const { t } = useI18n()
  const preview = useQuery({
    queryKey: ['gotree-preview', entry.id],
    queryFn: ({ signal }) => api.gotreePreview(entry.id, signal),
    gcTime: 0,
    staleTime: 0,
  })
  if (preview.isPending) return <p role="status">{t.gotree.loading}</p>
  if (preview.isError) {
    return (
      <div className="space-y-2">
        <p role="alert" className="text-danger">
          {errorText(t, preview.error)}
        </p>
        <button type="button" className={`${textButton} -ml-2`} onClick={onCancel}>
          {t.common.cancel}
        </button>
      </div>
    )
  }
  return <PreviewForm entry={entry} preview={preview.data} onCancel={onCancel} onSent={onSent} />
}

function mentionHint(t: ReturnType<typeof useI18n>['t'], m: GoTreeMention) {
  if (m.source === 'sent') return m.selected ? t.gotree.sentBefore : t.gotree.leftOutBefore
  if (m.source === 'remembered') return t.gotree.remembered
  if (m.source === 'match') return t.gotree.match
  if (m.candidates.length === 0) return t.gotree.noneFits
  return t.gotree.several
}

function PreviewForm({
  entry,
  preview,
  onCancel,
  onSent,
}: {
  entry: Entry
  preview: GoTreePreview
  onCancel: () => void
  onSent: (r: GoTreeResult) => void
}) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [picks, setPicks] = useState(() => preview.mentions.map((m) => m.selected))
  const [overwrite, setOverwrite] = useState(false)
  const needsOverwrite = !!preview.sent?.changedThere
  const send = useMutation({
    mutationFn: () =>
      api.sendToGotree(
        entry.id,
        preview.mentions.map((m, i) => ({ name: m.name, relation: m.relation, personId: picks[i] ?? 0 })),
        overwrite,
      ),
    onSuccess: (r) => {
      qc.setQueryData(['entry', entry.id], r.entry)
      void qc.invalidateQueries({ queryKey: ['entries'] })
      onSent(r)
    },
  })
  const date = formatPeriod(preview.date, t.locale) || preview.date

  return (
    <div className="space-y-4">
      <div className="rounded-xl border border-line p-3">
        <p className="font-semibold">{preview.title}</p>
        <p className={hint}>{[date, t.gotree.author(preview.author.name)].filter(Boolean).join(' · ')}</p>
      </div>
      <p className={preview.privacy === 'private' ? 'text-warning' : hint}>
        {preview.privacy === 'private' ? t.gotree.privateHint : t.gotree.familyHint}
      </p>
      {preview.sent?.goneThere && <p className="text-warning">{t.gotree.goneThere}</p>}

      <fieldset className="space-y-3">
        <legend className="font-semibold">{t.gotree.people}</legend>
        {preview.mentions.length === 0 && <p className={hint}>{t.gotree.noPeople}</p>}
        {preview.mentions.map((m, i) => {
          const relation = relationLabel(t, m.relation)
          const id = `gotree-pick-${i}`
          return (
            <div key={`${m.name}|${m.relation}`}>
              <label htmlFor={id} className="mb-1 block text-sm font-medium">
                {m.name ? t.gotree.personLabel(m.name, relation) : relation}
              </label>
              <select
                id={id}
                className={field}
                value={picks[i] ?? 0}
                aria-describedby={`${id}-hint`}
                onChange={(e) => setPicks((p) => p.map((x, j) => (j === i ? Number(e.target.value) : x)))}
              >
                <option value={0}>{t.gotree.leaveOut}</option>
                {m.candidates.length > 0 && (
                  <optgroup label={t.gotree.fits}>
                    {m.candidates.map((c) => (
                      <option key={c.id} value={c.id}>
                        {personWithYears(c)}
                      </option>
                    ))}
                  </optgroup>
                )}
                {m.others.length > 0 && (
                  <optgroup label={t.gotree.otherMatches}>
                    {m.others.map((c) => (
                      <option key={c.id} value={c.id}>
                        {personWithYears(c)}
                      </option>
                    ))}
                  </optgroup>
                )}
              </select>
              <p id={`${id}-hint`} className={`mt-1 ${hint}`}>
                {mentionHint(t, m)}
              </p>
            </div>
          )
        })}
        {preview.mentions.length > 0 && <p className={hint}>{t.gotree.notCreated}</p>}
      </fieldset>

      {needsOverwrite && (
        <div className="space-y-1">
          <p className="text-warning">{t.gotree.changedThere}</p>
          <label className={checkRow}>
            <input
              type="checkbox"
              className="h-6 w-6 shrink-0 accent-accent"
              checked={overwrite}
              onChange={(e) => setOverwrite(e.target.checked)}
            />
            {t.gotree.overwrite}
          </label>
        </div>
      )}
      {send.isError && (
        <p role="alert" className="text-danger">
          {errorText(t, send.error)}
        </p>
      )}
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <button
          type="button"
          className={primary}
          disabled={send.isPending || (needsOverwrite && !overwrite)}
          onClick={() => send.mutate()}
        >
          {send.isPending ? t.gotree.sending : t.gotree.confirm}
        </button>
        <button type="button" className={textButton} disabled={send.isPending} onClick={onCancel}>
          {t.common.cancel}
        </button>
      </div>
    </div>
  )
}
