import { useQuery } from '@tanstack/react-query'
import { useDeferredValue } from 'react'
import { useSearchParams } from 'react-router'
import { api, type Scope } from '../api/client'
import { EntryCard } from '../components/EntryCard'
import { Icon } from '../components/Icon'
import { JournalTabs } from '../components/JournalTabs'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { moods } from '../lib/labels'
import { chip, field, hint, pageTitle } from '../lib/ui'

export function Journal({ scope }: { scope: Scope }) {
  const { t } = useI18n()
  const [params, setParams] = useSearchParams()
  const q = params.get('q') ?? ''
  const mood = params.get('mood') ?? ''
  const family = params.get('family') ?? ''
  const person = params.get('person') ?? ''
  const query = useDeferredValue(q)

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
  const list = useQuery({
    queryKey: ['entries', 'journal', filter],
    queryFn: ({ signal }) => api.entries(filter, signal),
    placeholderData: (prev) => prev,
  })

  return (
    <section className="space-y-4">
      <JournalTabs scope={scope} current="entries" />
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
        {moods.map((m) => (
          <button
            key={m.value}
            type="button"
            aria-pressed={mood === m.value}
            className={chip(mood === m.value)}
            onClick={() => set('mood', mood === m.value ? '' : m.value)}
          >
            {t.moods[m.value]}
          </button>
        ))}
        <button
          type="button"
          aria-pressed={family === 'true'}
          className={chip(family === 'true')}
          onClick={() => set('family', family === 'true' ? '' : 'true')}
        >
          {t.journal.familyFilter}
        </button>
      </div>
      {list.isError && <p role="alert">{t.common.loadFailed(errorText(t, list.error))}</p>}
      {list.isSuccess && list.data.length === 0 && (
        <p className="text-muted">
          {q || mood || family || person
            ? t.journal.noMatch
            : scope === 'family'
              ? t.journal.noneShared
              : t.journal.none}
        </p>
      )}
      <div className="space-y-3">
        {list.data?.map((e) => (
          <EntryCard key={e.id} entry={e} showAuthor={scope === 'family'} level={2} />
        ))}
      </div>
    </section>
  )
}
