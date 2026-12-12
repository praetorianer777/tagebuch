import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type KnownPerson } from '../api/client'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { relationLabel } from '../lib/labels'
import { card, hint } from '../lib/ui'
import { Icon } from './Icon'

/** The mention or name the person is remembered by, with the name when it says more. */
function label(p: KnownPerson) {
  if (!p.name) return p.key
  return p.name.toLowerCase() === p.key ? p.name : `${p.key} → ${p.name}`
}

/** The own person memory: who the app pre-fills in new entries, each removable. */
export function KnownPeople() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const people = useQuery({ queryKey: ['known-people'], queryFn: ({ signal }) => api.knownPeople(signal) })
  const forget = useMutation({
    mutationFn: api.forgetPerson,
    onSettled: () => qc.invalidateQueries({ queryKey: ['known-people'] }),
  })
  return (
    <div className={`${card} space-y-3 p-4`}>
      <h2 className="text-lg font-semibold">{t.knownPeople.heading}</h2>
      <p className={hint}>{t.knownPeople.hint}</p>
      {people.isError && <p role="alert">{t.common.loadFailed(errorText(t, people.error))}</p>}
      {people.data?.length === 0 && <p className={hint}>{t.knownPeople.none}</p>}
      {forget.isError && (
        <p role="alert" className="text-danger">
          {errorText(t, forget.error)}
        </p>
      )}
      {!!people.data?.length && (
        <ul className="divide-y divide-line">
          {people.data.map((p) => (
            <li key={p.key} className="flex items-center justify-between gap-3 py-1">
              <div>
                <div className="font-medium">
                  {label(p)}: {relationLabel(t, p.relation)}
                </div>
                <div className="text-sm text-muted">{t.knownPeople.times(p.count)}</div>
              </div>
              <button
                type="button"
                className="flex h-11 w-11 shrink-0 items-center justify-center rounded-lg text-muted hover:bg-surface-2 hover:text-ink disabled:opacity-40"
                aria-label={t.knownPeople.remove(label(p))}
                disabled={forget.isPending}
                onClick={() => forget.mutate(p.key)}
              >
                <Icon name="close" size={20} />
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
