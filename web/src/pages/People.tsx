import { useQuery } from '@tanstack/react-query'
import { Link, useSearchParams } from 'react-router'
import { type Scope, api } from '../api/client'
import { JournalTabs } from '../components/JournalTabs'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { formatDay, personLink, relationLabel } from '../lib/labels'

export function People() {
  const { t } = useI18n()
  const [params, setParams] = useSearchParams()
  const scope: Scope = params.get('scope') === 'family' ? 'family' : 'mine'
  const list = useQuery({
    queryKey: ['persons', scope],
    queryFn: ({ signal }) => api.persons(scope, signal),
  })

  const toggle = (active: boolean) =>
    `flex-1 rounded-full border px-3 py-1 text-sm ${
      active
        ? 'border-stone-900 bg-stone-900 text-white dark:border-white dark:bg-white dark:text-stone-900'
        : 'border-stone-300 dark:border-stone-700'
    }`

  return (
    <section className="space-y-4">
      <JournalTabs scope={scope} current="people" />
      <h1 className="text-2xl font-semibold">{t.people.heading}</h1>
      <fieldset className="flex gap-2">
        <legend className="sr-only">{t.people.scope}</legend>
        {(['mine', 'family'] as const).map((s) => (
          <button
            key={s}
            type="button"
            aria-pressed={scope === s}
            className={toggle(scope === s)}
            onClick={() => setParams(s === 'family' ? { scope: s } : {}, { replace: true })}
          >
            {t.people[s]}
          </button>
        ))}
      </fieldset>
      <p className="text-sm text-stone-600 dark:text-stone-400">{t.people.hint}</p>
      {list.isError && <p role="alert">{t.common.loadFailed(errorText(t, list.error))}</p>}
      {list.isSuccess && list.data.length === 0 && (
        <p className="text-stone-600 dark:text-stone-400">{t.people.none}</p>
      )}
      {list.isSuccess && list.data.length > 0 && (
        <ul className="divide-y divide-stone-200 rounded-xl border border-stone-200 bg-white dark:divide-stone-800 dark:border-stone-800 dark:bg-stone-900">
          {list.data.map((p) => (
            <li key={`${p.name.toLowerCase()}/${p.relation}`}>
              <Link
                to={personLink(scope, p.name)}
                className="flex items-center justify-between gap-3 px-4 py-3 hover:bg-stone-50 dark:hover:bg-stone-800"
              >
                <span>
                  <span className="font-medium">{p.name}</span>
                  <span className="block text-sm text-stone-500">{relationLabel(t, p.relation)}</span>
                </span>
                <span className="text-right text-sm">
                  {t.people.count(p.count)}
                  <span className="block text-stone-500">{t.people.latest(formatDay(p.latest, t.locale))}</span>
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
