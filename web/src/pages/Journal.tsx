import { keepPreviousData, useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { useDeferredValue } from 'react'
import { useSearchParams } from 'react-router'
import { api, type Entry, type Scope } from '../api/client'
import { EntryCard } from '../components/EntryCard'
import { Icon } from '../components/Icon'
import { JournalTabs } from '../components/JournalTabs'
import { LoadMore } from '../components/LoadMore'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { moods, topics } from '../lib/labels'
import { chip, field, hint, pageTitle, sidebarGrid } from '../lib/ui'

const PAGE = 100

export function Journal({ scope }: { scope: Scope }) {
  const { t } = useI18n()
  const [params, setParams] = useSearchParams()
  const q = params.get('q') ?? ''
  const mood = params.get('mood') ?? ''
  const family = params.get('family') ?? ''
  const person = params.get('person') ?? ''
  const place = params.get('place') ?? ''
  const kind = params.get('kind') ?? ''
  const topic = params.get('topic') ?? ''
  const gotree = scope === 'mine' ? (params.get('gotree') ?? '') : ''
  const query = useDeferredValue(q)
  const gotreeMe = useQuery({
    queryKey: ['gotree-me'],
    queryFn: ({ signal }) => api.gotreeMe(signal),
    enabled: scope === 'mine',
  })

  const set = (key: string, value: string) =>
    setParams(
      (p) => {
        if (value) p.set(key, value)
        else p.delete(key)
        return p
      },
      { replace: true },
    )

  const filter: Record<string, string> = scope === 'family' ? { scope: 'family' } : { status: 'confirmed' }
  if (query) filter.q = query
  if (mood) filter.mood = mood
  if (family) filter.family = family
  if (person) filter.person = person
  if (place) filter.place = place
  if (kind) filter.kind = kind
  if (topic) filter.topic = topic
  if (gotree) filter.gotree = gotree
  const list = useInfiniteQuery({
    queryKey: ['entries', 'journal', filter],
    queryFn: ({ signal, pageParam }) =>
      api.entries({ ...filter, limit: String(PAGE), offset: String(pageParam) }, signal),
    initialPageParam: 0,
    getNextPageParam: (last, pages) => (last.length < PAGE ? undefined : pages.length * PAGE),
    placeholderData: keepPreviousData,
  })
  const entries = uniqueEntries(list.data?.pages)

  return (
    <section className="space-y-4">
      <JournalTabs scope={scope} current="entries" />
      <div className={sidebarGrid}>
        <div className="space-y-4 lg:sticky lg:top-20">
          <h1 className={pageTitle}>{scope === 'family' ? t.journal.family : t.journal.mine}</h1>
          {scope === 'family' && <p className={hint}>{t.journal.familyHint}</p>}
          <input
            type="search"
            placeholder={t.journal.search}
            aria-label={t.journal.searchLabel}
            value={q}
            onChange={(e) => set('q', e.target.value)}
            className={field}
          />
          {(person || place) && (
            <div className="flex flex-wrap gap-2">
              {person && (
                <button
                  type="button"
                  aria-label={t.people.removeFilter(person)}
                  className={chip(true)}
                  onClick={() => set('person', '')}
                >
                  {t.people.filter(person)}
                  <Icon name="close" size={18} />
                </button>
              )}
              {place && (
                <button
                  type="button"
                  aria-label={t.people.removeFilter(place)}
                  className={chip(true)}
                  onClick={() => set('place', '')}
                >
                  {t.journal.placeFilter(place)}
                  <Icon name="close" size={18} />
                </button>
              )}
            </div>
          )}
          {/* One scrollable row, so the filters take a single line on a phone. */}
          <fieldset className="scrollbar-none -mx-4 flex min-w-0 gap-2 overflow-x-auto px-4 pb-1 sm:mx-0 sm:flex-wrap sm:px-0">
            <legend className="sr-only">{t.journal.filters}</legend>
            {moods.map((m) => (
              <button
                key={m.value}
                type="button"
                aria-pressed={mood === m.value}
                className={`${chip(mood === m.value)} shrink-0`}
                onClick={() => set('mood', mood === m.value ? '' : m.value)}
              >
                {t.moods[m.value]}
              </button>
            ))}
            <button
              type="button"
              aria-pressed={family === 'true'}
              className={`${chip(family === 'true')} shrink-0`}
              onClick={() => set('family', family === 'true' ? '' : 'true')}
            >
              {t.journal.familyFilter}
            </button>
            <button
              type="button"
              aria-pressed={kind === 'memory'}
              className={`${chip(kind === 'memory')} shrink-0`}
              onClick={() => set('kind', kind === 'memory' ? '' : 'memory')}
            >
              {t.journal.memories}
            </button>
            {(gotreeMe.data?.configured || gotree) && (
              <button
                type="button"
                aria-pressed={gotree === 'pending'}
                className={`${chip(gotree === 'pending')} shrink-0`}
                onClick={() => set('gotree', gotree === 'pending' ? '' : 'pending')}
              >
                {t.journal.notInGoTree}
              </button>
            )}
            <span className="relative inline-flex shrink-0">
              <select
                aria-label={t.journal.topic}
                value={topic}
                onChange={(e) => set('topic', e.target.value)}
                className={`min-h-11 appearance-none rounded-full border pr-10 pl-4 text-base font-medium ${
                  topic
                    ? 'border-accent bg-accent text-on-accent'
                    : 'border-line-strong bg-surface text-ink hover:bg-surface-2'
                }`}
              >
                <option value="">{t.journal.allTopics}</option>
                {topics.map((x) => (
                  <option key={x} value={x}>
                    {t.topics[x]}
                  </option>
                ))}
              </select>
              <Icon
                name="chevron"
                size={18}
                className={`pointer-events-none absolute top-1/2 right-3.5 -translate-y-1/2 ${topic ? 'text-on-accent' : ''}`}
              />
            </span>
          </fieldset>
        </div>
        <div className="mt-4 space-y-3 lg:mt-0">
          {list.isError && <p role="alert">{t.common.loadFailed(errorText(t, list.error))}</p>}
          {list.isSuccess && entries.length === 0 && (
            <p className="text-muted">
              {q || mood || family || person || place || kind || topic || gotree
                ? t.journal.noMatch
                : scope === 'family'
                  ? t.journal.noneShared
                  : t.journal.none}
            </p>
          )}
          <div className="grid gap-3 xl:grid-cols-2">
            {entries.map((e) => (
              <EntryCard key={e.id} entry={e} showAuthor={scope === 'family'} level={2} />
            ))}
          </div>
          {list.hasNextPage && (
            // A new observer per page reports at once if the end is still in view.
            <LoadMore
              key={list.data?.pages.length}
              label={t.journal.loadingMore}
              loading={list.isFetchingNextPage}
              onVisible={() => {
                if (!list.isFetchingNextPage) void list.fetchNextPage()
              }}
            />
          )}
        </div>
      </div>
    </section>
  )
}

/** An entry recorded while scrolling shifts later pages by one; it is shown once. */
function uniqueEntries(pages: Entry[][] | undefined): Entry[] {
  const seen = new Set<number>()
  return (pages ?? []).flat().filter((e) => {
    if (seen.has(e.id)) return false
    seen.add(e.id)
    return true
  })
}
