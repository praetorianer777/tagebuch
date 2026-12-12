import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { api, type ChangeCount, type CorrectionStats, type FieldStats } from '../api/client'
import { useI18n } from '../i18n'
import type { Messages } from '../i18n/en'
import { errorText } from '../lib/errors'
import { relationLabel } from '../lib/labels'
import { card, field, hint } from '../lib/ui'

const fields = ['mood', 'family', 'kind', 'period', 'places', 'topics', 'persons'] as const
type Field = (typeof fields)[number]

function valueLabel(t: Messages, f: Field, value: string) {
  switch (f) {
    case 'mood':
      return t.moods[value as keyof Messages['moods']] ?? value
    case 'family':
      return value === 'yes' ? t.common.yes : t.common.no
    case 'kind':
      return t.kinds[value as keyof Messages['kinds']] ?? value
    case 'persons':
      return relationLabel(t, value)
    default:
      return value
  }
}

/** The parts after the percentage: the most common change and the field's own counts. */
function details(t: Messages, f: Field, s: CorrectionStats): string[] {
  const a = t.accuracy
  const top = (c: ChangeCount | undefined) =>
    c ? [a.mostOften(a.change(valueLabel(t, f, c.from), valueLabel(t, f, c.to)))] : []
  const topics = (list: { topic: string }[]) =>
    list
      .slice(0, 2)
      .map((x) => t.topics[x.topic] ?? x.topic)
      .join(', ')
  switch (f) {
    case 'period':
      return [
        s.period.modified ? a.periodModified(s.period.modified) : '',
        s.period.cleared ? a.periodCleared(s.period.cleared) : '',
        s.period.added ? a.periodAdded(s.period.added) : '',
      ].filter(Boolean)
    case 'places':
      return [
        s.places.removed ? a.placesRemoved(s.places.removed) : '',
        s.places.added ? a.placesAdded(s.places.added) : '',
      ].filter(Boolean)
    case 'topics':
      return [
        s.topics.removed.length ? a.topicsRemoved(topics(s.topics.removed)) : '',
        s.topics.added.length ? a.topicsAdded(topics(s.topics.added)) : '',
      ].filter(Boolean)
    case 'persons':
      return [
        ...top(s.persons.changes[0]),
        s.persons.entriesAdded ? a.personsAdded(s.persons.entriesAdded) : '',
        s.persons.entriesRemoved ? a.personsRemoved(s.persons.entriesRemoved) : '',
        s.persons.nameChanged ? a.personsRenamed(s.persons.nameChanged) : '',
      ].filter(Boolean)
    default:
      return top(s[f].changes[0])
  }
}

function line(t: Messages, f: Field, s: CorrectionStats) {
  const st: FieldStats = s[f]
  if (st.total === 0) return t.accuracy.none
  const percent = Math.round((st.changed / st.total) * 100)
  return [t.accuracy.corrected(percent, st.changed, st.total), ...details(t, f, s)].join(' · ')
}

/** Admins only: how often the model's suggestions were corrected, as numbers without any entry content. */
export function ModelAccuracy() {
  const { t } = useI18n()
  const [since, setSince] = useState('')
  const stats = useQuery({
    queryKey: ['correction-stats', since],
    queryFn: ({ signal }) => api.correctionStats(since, signal),
  })
  return (
    <div className={`${card} space-y-3 p-4`}>
      <h2 className="text-lg font-semibold">{t.accuracy.heading}</h2>
      <p className={hint}>{t.accuracy.hint}</p>
      <label className="block">
        <span className="mb-1 block text-sm font-medium">{t.accuracy.since}</span>
        <input type="date" className={field} value={since} onChange={(e) => setSince(e.target.value)} />
      </label>
      {stats.isError && <p role="alert">{t.common.loadFailed(errorText(t, stats.error))}</p>}
      {stats.data && (
        <dl className="space-y-2">
          {fields.map((f) => (
            <div key={f}>
              <dt className="inline font-medium">{t.accuracy.fields[f]}: </dt>
              <dd className="inline">{line(t, f, stats.data)}</dd>
            </div>
          ))}
        </dl>
      )}
    </div>
  )
}
