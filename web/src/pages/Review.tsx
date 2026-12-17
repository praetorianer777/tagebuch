import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '../api/client'
import { EntryCard } from '../components/EntryCard'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { hint, pageTitle, secondary, sectionLabel, twoColumns } from '../lib/ui'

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
  const failed = entries.filter((e) => e.status === 'failed').length
  const qc = useQueryClient()
  const retry = useMutation({
    mutationFn: api.retryFailed,
    onSettled: () => void qc.invalidateQueries({ queryKey: ['entries'] }),
  })

  return (
    <section className="space-y-6">
      <h1 className={pageTitle}>{t.review.heading}</h1>
      {list.isError && <p role="alert">{t.common.loadFailed(errorText(t, list.error))}</p>}
      {list.isSuccess && entries.length === 0 && <p className="text-muted">{t.review.allDone}</p>}
      <div className={twoColumns}>
        {open.length > 0 && (
          <div className="space-y-3">
            <h2 className={sectionLabel}>{t.review.toConfirm}</h2>
            {failed > 0 && (
              <button type="button" className={secondary} disabled={retry.isPending} onClick={() => retry.mutate()}>
                {t.review.retryFailed(failed)}
              </button>
            )}
            {retry.isError && <p role="alert">{errorText(t, retry.error)}</p>}
            {open.map((e) => (
              <EntryCard key={e.id} entry={e} />
            ))}
          </div>
        )}
        {busy.length > 0 && (
          <div className="space-y-3">
            <h2 className={sectionLabel}>{t.review.inProgress}</h2>
            <p className={hint}>{t.review.slow}</p>
            {busy.map((e) => (
              <EntryCard key={e.id} entry={e} />
            ))}
          </div>
        )}
      </div>
    </section>
  )
}
