import { useQuery } from '@tanstack/react-query'
import { useContext } from 'react'
import { useSearchParams } from 'react-router'
import { api, type Entry, type Scope } from '../api/client'
import { EntryCard } from '../components/EntryCard'
import { JournalTabs } from '../components/JournalTabs'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { MeContext } from '../lib/me'
import { ageAt, agesIn, items, timeline } from '../lib/timeline'
import { hint, pageTitle } from '../lib/ui'

export function Timeline() {
  const { t } = useI18n()
  const [params] = useSearchParams()
  const scope: Scope = params.get('scope') === 'family' ? 'family' : 'mine'
  const filter: Record<string, string> =
    scope === 'family' ? { scope: 'family', kind: 'memory' } : { status: 'confirmed', kind: 'memory' }
  const list = useQuery({
    queryKey: ['entries', 'timeline', filter],
    queryFn: ({ signal }) => api.allEntries(filter, signal),
  })
  // Ages and diary years are extras: the timeline shows without them.
  const gotree = useQuery({ queryKey: ['gotree-me'], queryFn: ({ signal }) => api.gotreeMe(signal) })
  const members = useQuery({
    queryKey: ['members'],
    queryFn: ({ signal }) => api.members(signal),
    enabled: scope === 'family',
  })
  const diary = useQuery({
    queryKey: ['diary-years'],
    queryFn: ({ signal }) => api.diaryYears(signal),
    enabled: scope === 'mine',
  })
  const myId = useContext(MeContext)?.id
  const born = gotree.data?.person?.birthYear
  const isMine = (e: Entry) => scope === 'mine' || e.userId === myId
  const bornOf = (e: Entry) => (isMine(e) ? born : members.data?.find((m) => m.id === e.userId)?.birthYear)
  const decades = list.data ? timeline(list.data, scope === 'mine' ? diary.data : []) : []

  return (
    <section className="space-y-4">
      <JournalTabs scope={scope} current="timeline" />
      <h1 className={pageTitle}>{t.timeline.heading}</h1>
      <p className={hint}>{scope === 'family' ? t.timeline.familyHint : t.timeline.hint}</p>
      {scope === 'mine' && gotree.data?.configured && !gotree.data.person && (
        <p className={hint}>{t.timeline.linkGoTree}</p>
      )}
      {list.isError && <p role="alert">{t.common.loadFailed(errorText(t, list.error))}</p>}
      {list.isSuccess && decades.length === 0 && <p className="text-muted">{t.timeline.none}</p>}
      {decades.map((d) => (
        <section
          key={d.decade ?? 'undated'}
          aria-labelledby={`decade-${d.decade ?? 'undated'}`}
          className="lg:grid lg:grid-cols-[12rem_minmax(0,42rem)] lg:items-start lg:gap-10"
        >
          <h2 className="sticky top-14 z-[1] -mx-4 flex flex-wrap items-baseline gap-x-3 bg-canvas/90 px-4 py-2 backdrop-blur lg:top-20 lg:mx-0 lg:flex-col lg:bg-transparent lg:px-0 lg:backdrop-blur-none">
            <span id={`decade-${d.decade ?? 'undated'}`} className="font-display text-2xl font-semibold">
              {d.decade === null ? t.timeline.undated : t.timeline.decade(d.decade)}
            </span>
            {scope === 'mine' && d.decade !== null && <Ages decade={d.decade} born={born} />}
          </h2>
          <ol className="ml-2 space-y-3 border-l-2 border-accent-soft pl-4">
            {items(d).map((item) =>
              item.kind === 'diary' ? (
                <li key={`diary-${item.year}`} className="relative py-1 text-sm text-muted">
                  <span
                    aria-hidden="true"
                    className="absolute top-2 -left-[1.4rem] h-3 w-3 rounded-full border-2 border-accent bg-canvas"
                  />
                  {t.timeline.diaryYear(item.year, item.entries)}
                </li>
              ) : (
                <li key={item.entry.id} className="relative">
                  <span
                    aria-hidden="true"
                    className="absolute top-5 -left-[1.4rem] h-3 w-3 rounded-full border-2 border-canvas bg-accent"
                  />
                  <Age entry={item.entry} born={bornOf(item.entry)} mine={isMine(item.entry)} />
                  <EntryCard entry={item.entry} showAuthor={scope === 'family'} level={3} />
                </li>
              ),
            )}
          </ol>
        </section>
      ))}
    </section>
  )
}

function Ages({ decade, born }: { decade: number; born: number | undefined }) {
  const { t } = useI18n()
  const ages = agesIn(decade, born)
  if (!ages || !born) return null
  return (
    <span className="text-sm text-muted">
      {ages[0] === 0 ? t.timeline.born(born) : t.timeline.ages(ages[0], ages[1])}
    </span>
  )
}

function Age({ entry, born, mine }: { entry: Entry; born: number | undefined; mine: boolean }) {
  const { t } = useI18n()
  const age = ageAt(entry.period, born)
  if (!age) return null
  return (
    <p className="mb-1 text-sm text-muted">
      {mine ? t.timeline.youWere(age.age, age.approx) : t.timeline.wasAge(entry.author, age.age, age.approx)}
    </p>
  )
}
