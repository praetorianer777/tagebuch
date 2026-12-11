import { useQuery } from '@tanstack/react-query'
import { useDeferredValue } from 'react'
import { useSearchParams } from 'react-router'
import { api } from '../api/client'
import { EntryCard } from '../components/EntryCard'
import { moods } from '../lib/labels'

export function Journal({ scope }: { scope: 'mine' | 'family' }) {
  const [params, setParams] = useSearchParams()
  const q = params.get('q') ?? ''
  const mood = params.get('mood') ?? ''
  const family = params.get('family') ?? ''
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
  const list = useQuery({
    queryKey: ['entries', 'journal', filter],
    queryFn: ({ signal }) => api.entries(filter, signal),
    placeholderData: (prev) => prev,
  })

  const chip = (active: boolean) =>
    `rounded-full border px-3 py-1 text-sm ${
      active
        ? 'border-stone-900 bg-stone-900 text-white dark:border-white dark:bg-white dark:text-stone-900'
        : 'border-stone-300 dark:border-stone-700'
    }`

  return (
    <section className="space-y-4">
      <h1 className="text-2xl font-semibold">{scope === 'family' ? 'Familie' : 'Mein Tagebuch'}</h1>
      {scope === 'family' && (
        <p className="text-sm text-stone-600 dark:text-stone-400">
          Bestätigte Einträge, die jemand für die Familie freigegeben hat.
        </p>
      )}
      <input
        type="search"
        placeholder="Suchen: Text, Titel, Personen"
        aria-label="Suchen"
        value={q}
        onChange={(e) => set('q', e.target.value)}
        className="w-full rounded-lg border border-stone-300 bg-white px-3 py-2 dark:border-stone-700 dark:bg-stone-900"
      />
      <div className="flex flex-wrap gap-2">
        {moods.map((m) => (
          <button
            key={m.value}
            type="button"
            aria-pressed={mood === m.value}
            className={chip(mood === m.value)}
            onClick={() => set('mood', mood === m.value ? '' : m.value)}
          >
            {m.label}
          </button>
        ))}
        <button
          type="button"
          aria-pressed={family === 'true'}
          className={chip(family === 'true')}
          onClick={() => set('family', family === 'true' ? '' : 'true')}
        >
          Familie
        </button>
      </div>
      {list.isError && <p role="alert">Laden fehlgeschlagen: {list.error.message}</p>}
      {list.isSuccess && list.data.length === 0 && (
        <p className="text-stone-600 dark:text-stone-400">
          {q || mood || family
            ? 'Keine passenden Einträge.'
            : scope === 'family'
              ? 'Noch hat niemand etwas freigegeben.'
              : 'Noch keine bestätigten Einträge.'}
        </p>
      )}
      <div className="space-y-3">
        {list.data?.map((e) => (
          <EntryCard key={e.id} entry={e} showAuthor={scope === 'family'} />
        ))}
      </div>
    </section>
  )
}
