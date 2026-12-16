import { useQuery } from '@tanstack/react-query'
import { useSearchParams } from 'react-router'
import { api, type Scope } from '../api/client'
import { EntryCard } from '../components/EntryCard'
import { JournalTabs } from '../components/JournalTabs'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { timeline } from '../lib/timeline'
import { hint, pageTitle } from '../lib/ui'

export function Timeline() {
  const { t } = useI18n()
  const [params] = useSearchParams()
  const scope: Scope = params.get('scope') === 'family' ? 'family' : 'mine'
  const filter: Record<string, string> =
    scope === 'family' ? { scope: 'family', kind: 'memory' } : { status: 'confirmed', kind: 'memory' }
  const list = useQuery({
    queryKey: ['entries', 'timeline', filter],
    queryFn: ({ signal }) => api.entries(filter, signal),
  })
  const decades = list.data ? timeline(list.data) : []

  return (
    <section className="space-y-4">
      <JournalTabs scope={scope} current="timeline" />
      <h1 className={pageTitle}>{t.timeline.heading}</h1>
      <p className={hint}>{scope === 'family' ? t.timeline.familyHint : t.timeline.hint}</p>
      {list.isError && <p role="alert">{t.common.loadFailed(errorText(t, list.error))}</p>}
      {list.isSuccess && decades.length === 0 && <p className="text-muted">{t.timeline.none}</p>}
      {decades.map((d) => (
        <section key={d.decade ?? 'undated'} aria-labelledby={`decade-${d.decade ?? 'undated'}`}>
          <h2
            id={`decade-${d.decade ?? 'undated'}`}
            className="sticky top-14 z-[1] -mx-4 bg-canvas/90 px-4 py-2 font-display text-2xl font-semibold backdrop-blur"
          >
            {d.decade === null ? t.timeline.undated : t.timeline.decade(d.decade)}
          </h2>
          <ol className="ml-2 space-y-3 border-l-2 border-accent-soft pl-4">
            {d.entries.map((e) => (
              <li key={e.id} className="relative">
                <span
                  aria-hidden="true"
                  className="absolute top-5 -left-[1.4rem] h-3 w-3 rounded-full border-2 border-canvas bg-accent"
                />
                <EntryCard entry={e} showAuthor={scope === 'family'} level={3} />
              </li>
            ))}
          </ol>
        </section>
      ))}
    </section>
  )
}
