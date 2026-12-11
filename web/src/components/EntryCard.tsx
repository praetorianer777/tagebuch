import { Link } from 'react-router'
import type { Entry } from '../api/client'
import { formatDate, formatDuration, moodOf } from '../lib/labels'

export function MoodBadge({ mood }: { mood: string }) {
  const m = moodOf(mood)
  if (!m) return null
  return <span className={`rounded-full px-2 py-0.5 text-xs font-medium ${m.className}`}>{m.label}</span>
}

const statusText: Record<string, string> = {
  queued: 'Wird abgeschrieben …',
  transcribed: 'Wird eingeordnet …',
  failed: 'Fehlgeschlagen',
}

export function EntryCard({ entry, showAuthor = false }: { entry: Entry; showAuthor?: boolean }) {
  const busy = entry.status === 'queued' || entry.status === 'transcribed'
  const body = (
    <>
      <div className="flex items-center justify-between gap-2 text-sm text-stone-500">
        <span>
          {showAuthor && <span className="font-medium text-stone-700 dark:text-stone-300">{entry.author} · </span>}
          <time dateTime={entry.recordedAt}>{formatDate(entry.recordedAt)}</time>
        </span>
        <span>{formatDuration(entry.durationSeconds)}</span>
      </div>
      <div className="mt-1 flex flex-wrap items-center gap-2">
        <h3 className="font-semibold">{entry.title || (busy ? 'Neue Aufnahme' : 'Ohne Titel')}</h3>
        <MoodBadge mood={entry.mood} />
        {entry.shared && !showAuthor && (
          <span className="rounded-full bg-violet-100 px-2 py-0.5 text-xs font-medium text-violet-900 dark:bg-violet-900/50 dark:text-violet-100">
            Geteilt
          </span>
        )}
        {entry.family && (
          <span className="rounded-full bg-amber-100 px-2 py-0.5 text-xs font-medium text-amber-900 dark:bg-amber-900/50 dark:text-amber-100">
            Familie
          </span>
        )}
      </div>
      {statusText[entry.status] && (
        <p
          className={`mt-1 text-sm ${entry.status === 'failed' ? 'text-rose-700 dark:text-rose-400' : 'text-stone-500'}`}
        >
          {statusText[entry.status]}
          {entry.status === 'failed' && entry.error && `: ${entry.error}`}
        </p>
      )}
      {entry.text && <p className="mt-1 line-clamp-2 text-stone-700 dark:text-stone-300">{entry.text}</p>}
    </>
  )
  const cls = 'block rounded-xl border border-stone-200 bg-white p-4 dark:border-stone-800 dark:bg-stone-900'
  if (busy) return <div className={`${cls} opacity-70`}>{body}</div>
  return (
    <Link to={`/eintrag/${entry.id}`} className={`${cls} hover:border-stone-400 dark:hover:border-stone-600`}>
      {body}
    </Link>
  )
}
