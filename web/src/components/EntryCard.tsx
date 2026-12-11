import { Link } from 'react-router'
import type { Entry } from '../api/client'
import { useI18n } from '../i18n'
import { formatDate, formatDuration, moodOf } from '../lib/labels'
import { card } from '../lib/ui'

export function MoodBadge({ mood }: { mood: string }) {
  const { t } = useI18n()
  const m = moodOf(mood)
  if (!m) return null
  return <span className={`rounded-full px-2 py-0.5 text-xs font-medium ${m.className}`}>{t.moods[m.value]}</span>
}

/** `level` is the heading level of the title, one below the heading of the list. */
export function EntryCard({
  entry,
  showAuthor = false,
  level = 3,
}: {
  entry: Entry
  showAuthor?: boolean
  level?: 2 | 3
}) {
  const { t } = useI18n()
  const Heading = level === 2 ? 'h2' : 'h3'
  const busy = entry.status === 'queued' || entry.status === 'transcribed'
  const statusText: Record<string, string> = {
    queued: t.card.queued,
    transcribed: t.card.transcribed,
    failed: t.card.failed,
  }
  const body = (
    <>
      <div className="flex items-center justify-between gap-2 text-sm text-muted">
        <span>
          {showAuthor && <span className="font-medium text-ink">{entry.author} · </span>}
          <time dateTime={entry.recordedAt}>{formatDate(entry.recordedAt, t.locale)}</time>
        </span>
        <span className="tabular-nums">{formatDuration(entry.durationSeconds)}</span>
      </div>
      <div className="mt-1 flex flex-wrap items-center gap-2">
        <Heading className="text-lg leading-snug font-semibold">
          {entry.title || (busy ? t.common.newRecording : t.common.untitled)}
        </Heading>
        <MoodBadge mood={entry.mood} />
        {entry.shared && !showAuthor && (
          <span className="rounded-full bg-violet-100 px-2 py-0.5 text-xs font-medium text-violet-900 dark:bg-violet-900/50 dark:text-violet-100">
            {t.card.shared}
          </span>
        )}
        {entry.family && (
          <span className="rounded-full bg-amber-100 px-2 py-0.5 text-xs font-medium text-amber-900 dark:bg-amber-900/50 dark:text-amber-100">
            {t.card.family}
          </span>
        )}
      </div>
      {statusText[entry.status] && (
        <p className={`mt-1 text-sm ${entry.status === 'failed' ? 'text-danger' : 'text-muted'}`}>
          {statusText[entry.status]}
          {entry.status === 'failed' && entry.error && `: ${entry.error}`}
        </p>
      )}
      {entry.text && <p className="mt-1.5 line-clamp-2 text-muted">{entry.text}</p>}
    </>
  )
  if (busy) return <div className="rounded-2xl border border-dashed border-line-strong p-4">{body}</div>
  return (
    <Link to={`/entry/${entry.id}`} className={`${card} block p-4 transition-colors hover:border-line-strong`}>
      {body}
    </Link>
  )
}
