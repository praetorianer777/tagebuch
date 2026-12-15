import { useQuery } from '@tanstack/react-query'
import { api, type Entry } from '../api/client'
import { useI18n } from '../i18n'
import { sectionLabel } from '../lib/ui'
import { EntryCard } from './EntryCard'

/** The author's entries from this calendar day in earlier years, grouped by how long ago. */
export function OnThisDay({ today = new Date() }: { today?: Date }) {
  const { t } = useI18n()
  const key = today.toDateString()
  const list = useQuery({
    queryKey: ['entries', 'on-this-day', key],
    queryFn: ({ signal }) => api.onThisDay(today, signal),
    staleTime: 60 * 60 * 1000,
  })
  if (!list.data?.length) return null
  const byYears = new Map<number, Entry[]>()
  for (const e of list.data) {
    const years = today.getFullYear() - new Date(e.recordedAt).getFullYear()
    byYears.set(years, [...(byYears.get(years) ?? []), e])
  }
  return (
    <div className="w-full space-y-6 text-left">
      {[...byYears].map(([years, entries]) => (
        <section key={years} className="space-y-3">
          <h2 className={sectionLabel}>{t.onThisDay.heading(years)}</h2>
          {entries.map((e) => (
            <EntryCard key={e.id} entry={e} />
          ))}
        </section>
      ))}
    </div>
  )
}
