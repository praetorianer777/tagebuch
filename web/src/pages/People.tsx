import { useQuery } from '@tanstack/react-query'
import { Link, useSearchParams } from 'react-router'
import { api, type Scope } from '../api/client'
import { JournalTabs } from '../components/JournalTabs'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { formatDay, personPage, relationLabel } from '../lib/labels'
import { card, chip, hint, pageTitle } from '../lib/ui'

export function People() {
  const { t } = useI18n()
  const [params, setParams] = useSearchParams()
  const scope: Scope = params.get('scope') === 'family' ? 'family' : 'mine'
  const list = useQuery({
    queryKey: ['persons', scope],
    queryFn: ({ signal }) => api.persons(scope, signal),
  })

  return (
    <section className="space-y-4">
      <JournalTabs scope={scope} current="people" />
      <h1 className={pageTitle}>{t.people.heading}</h1>
      <fieldset className="flex gap-2 lg:max-w-md">
        <legend className="sr-only">{t.people.scope}</legend>
        {(['mine', 'family'] as const).map((s) => (
          <button
            key={s}
            type="button"
            aria-pressed={scope === s}
            className={`${chip(scope === s)} flex-1 justify-center`}
            onClick={() => setParams(s === 'family' ? { scope: s } : {}, { replace: true })}
          >
            {t.people[s]}
          </button>
        ))}
      </fieldset>
      <p className={hint}>{t.people.hint}</p>
      {list.isError && <p role="alert">{t.common.loadFailed(errorText(t, list.error))}</p>}
      {list.isSuccess && list.data.length === 0 && <p className="text-muted">{t.people.none}</p>}
      {list.isSuccess && list.data.length > 0 && (
        <ul
          className={`${card} divide-y divide-line overflow-hidden lg:grid lg:grid-cols-2 lg:gap-3 lg:divide-y-0 lg:overflow-visible lg:rounded-none lg:border-0 lg:bg-transparent lg:shadow-none xl:grid-cols-3`}
        >
          {list.data.map((p) => (
            <li
              key={`${p.name.toLowerCase()}/${p.relation}`}
              className="lg:overflow-hidden lg:rounded-2xl lg:border lg:border-line lg:bg-surface lg:shadow-sm lg:shadow-slate-900/5"
            >
              <Link
                to={personPage(scope, p.name, p.relation)}
                className="flex min-h-16 items-center justify-between gap-3 px-4 py-3 hover:bg-surface-2"
              >
                <span>
                  <span className="font-medium">{p.name}</span>
                  <span className="block text-sm text-muted">{relationLabel(t, p.relation)}</span>
                </span>
                <span className="text-right text-sm">
                  {t.people.count(p.count)}
                  <span className="block text-muted">{t.people.latest(formatDay(p.latest, t.locale))}</span>
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
