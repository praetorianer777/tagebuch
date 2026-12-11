import { useQuery } from '@tanstack/react-query'
import { api } from '../api/client'
import { EntryCard } from '../components/EntryCard'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'

export function Review() {
  const { t } = useI18n()
  const list = useQuery({
    queryKey: ['entries', 'open'],
    queryFn: ({ signal }) => api.entries({ status: 'queued,transcribed,review,failed' }, signal),
    refetchInterval: (q) =>
      q.state.data?.some((e) => e.status === 'queued' || e.status === 'transcribed') ? 5000 : 30000,
  })
  const entries = list.data ?? []
  const busy = entries.filter((e) => e.status === 'queued' || e.status === 'transcribed')
  const open = entries.filter((e) => e.status === 'review' || e.status === 'failed')

  return (
    <section className="space-y-6">
      <h1 className="text-2xl font-semibold">{t.review.heading}</h1>
      {list.isError && <p role="alert">{t.common.loadFailed(errorText(t, list.error))}</p>}
      {list.isSuccess && entries.length === 0 && (
        <p className="text-stone-600 dark:text-stone-400">{t.review.allDone}</p>
      )}
      {open.length > 0 && (
        <div className="space-y-3">
          <h2 className="text-sm font-semibold tracking-wide text-stone-500 uppercase">{t.review.toConfirm}</h2>
          {open.map((e) => (
            <EntryCard key={e.id} entry={e} />
          ))}
        </div>
      )}
      {busy.length > 0 && (
        <div className="space-y-3">
          <h2 className="text-sm font-semibold tracking-wide text-stone-500 uppercase">{t.review.inProgress}</h2>
          <p className="text-sm text-stone-500">{t.review.slow}</p>
          {busy.map((e) => (
            <EntryCard key={e.id} entry={e} />
          ))}
        </div>
      )}
    </section>
  )
}
