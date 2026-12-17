import { Link } from 'react-router'
import { api, type Entry } from '../api/client'
import { useI18n } from '../i18n'
import { formatDate, formatDuration, formatPeriod, moodOf } from '../lib/labels'
import { card } from '../lib/ui'

export function MoodBadge({ mood }: { mood: string }) {
  const { t } = useI18n()
  const m = moodOf(mood)
  if (!m) return null
  return <span className={`rounded-full px-2 py-0.5 text-badge font-medium ${m.className}`}>{t.moods[m.value]}</span>
}

/** "Memory · about 1940" for memories; nothing for diary entries. */
export function MemoryBadge({ kind, period }: { kind: string; period: string }) {
  const { t } = useI18n()
  if (kind !== 'memory') return null
  const when = formatPeriod(period, t.locale) || period
  return (
    <span className="rounded-full bg-accent-soft px-2 py-0.5 text-badge font-medium text-accent-strong">
      {when ? `${t.kinds.memory} · ${when}` : t.kinds.memory}
    </span>
  )
}

const topicBadge = 'rounded-full border border-line px-2 py-0.5 text-badge font-medium text-muted'

/** The first two topics and how many more there are, to keep cards calm. */
export function TopicBadges({ topics }: { topics: string[] }) {
  const { t } = useI18n()
  const shown = topics.slice(0, 2)
  const more = topics.length - shown.length
  return (
    <>
      {shown.map((topic) => (
        <span key={topic} className={topicBadge}>
          {t.topics[topic] ?? topic}
        </span>
      ))}
      {more > 0 && (
        <span className={topicBadge} title={t.card.moreTopicsLabel(more)}>
          <span aria-hidden="true">{t.card.moreTopics(more)}</span>
          <span className="sr-only">{t.card.moreTopicsLabel(more)}</span>
        </span>
      )}
    </>
  )
}

/** Search context with the matched words marked; the server puts them between U+E000 and U+E001. */
export function Snippet({ text }: { text: string }) {
  const parts = text.split(/\uE000|\uE001/)
  return (
    <>
      {parts.map((part, i) =>
        i % 2 === 1 ? (
          // biome-ignore lint/suspicious/noArrayIndexKey: the parts of one fixed string never reorder
          <mark key={i} className="rounded bg-amber-200 px-0.5 text-ink dark:bg-amber-700/60">
            {part}
          </mark>
        ) : (
          part
        ),
      )}
    </>
  )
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
  // Entries kept offline by an older version have no photos field.
  const photos = entry.photos ?? []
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
          <span className="rounded-full bg-violet-100 px-2 py-0.5 text-badge font-medium text-violet-900 dark:bg-violet-900/50 dark:text-violet-100">
            {t.card.shared}
          </span>
        )}
        {entry.family && (
          <span className="rounded-full bg-amber-100 px-2 py-0.5 text-badge font-medium text-amber-900 dark:bg-amber-900/50 dark:text-amber-100">
            {t.card.family}
          </span>
        )}
        <MemoryBadge kind={entry.kind} period={entry.period} />
        {entry.gotree && (
          <span
            className={`rounded-full px-2 py-0.5 text-badge font-medium ${
              entry.gotree.changed
                ? 'border border-amber-500 text-amber-900 dark:text-amber-100'
                : 'bg-emerald-100 text-emerald-900 dark:bg-emerald-900/50 dark:text-emerald-100'
            }`}
          >
            {entry.gotree.changed ? t.card.changedSinceSent : t.card.inGoTree}
          </span>
        )}
        <TopicBadges topics={entry.topics} />
      </div>
      {statusText[entry.status] && (
        <p className={`mt-1 text-sm ${entry.status === 'failed' ? 'text-danger' : 'text-muted'}`}>
          {statusText[entry.status]}
          {entry.status === 'failed' && entry.error && `: ${entry.error}`}
        </p>
      )}
      {entry.snippet ? (
        <p className="mt-1.5 line-clamp-3 text-muted">
          <Snippet text={entry.snippet} />
        </p>
      ) : (
        entry.text && <p className="mt-1.5 line-clamp-2 text-muted">{entry.text}</p>
      )}
      {photos.length > 0 && (
        <div className="mt-2 flex gap-1.5">
          {photos.slice(0, 4).map((asset) => (
            <img
              key={asset}
              src={api.photoUrl(entry.id, asset)}
              alt=""
              loading="lazy"
              className="h-14 w-14 rounded-md bg-surface-2 object-cover"
            />
          ))}
          {photos.length > 4 && (
            <span className="flex h-14 w-14 items-center justify-center rounded-md bg-surface-2 text-sm text-muted">
              +{photos.length - 4}
            </span>
          )}
        </div>
      )}
    </>
  )
  if (busy) return <div className="rounded-2xl border border-dashed border-line-strong p-4">{body}</div>
  return (
    <Link to={`/entry/${entry.id}`} className={`${card} block p-4 transition-colors hover:border-line-strong`}>
      {body}
    </Link>
  )
}
