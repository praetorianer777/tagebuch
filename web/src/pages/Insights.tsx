import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { api, type MoodCounts, type MoodStats, type WeeklyReview } from '../api/client'
import { JournalTabs } from '../components/JournalTabs'
import { type Bucket, MoodChart, MoodRows } from '../components/MoodChart'
import { Patterns } from '../components/Patterns'
import { useI18n } from '../i18n'
import { addDays, localDate, mondayOf, parseDate } from '../lib/dates'
import { errorText } from '../lib/errors'
import { card, chip, hint, pageTitle, secondary, sectionLabel, textButton } from '../lib/ui'

type Range = 3 | 12

export function Insights() {
  const { t } = useI18n()
  return (
    <section className="space-y-6">
      <JournalTabs scope="mine" current="insights" />
      <h1 className={pageTitle}>{t.insights.heading}</h1>
      <Patterns />
      <div className="space-y-8 lg:grid lg:grid-cols-2 lg:items-start lg:gap-10 lg:space-y-0">
        <Reviews />
        <Moods />
      </div>
    </section>
  )
}

function weekLabel(week: string, locale: string) {
  const from = parseDate(week)
  const to = addDays(from, 6)
  const f = (d: Date) => d.toLocaleDateString(locale, { day: 'numeric', month: 'short' })
  return `${f(from)} – ${to.toLocaleDateString(locale, { day: 'numeric', month: 'short', year: 'numeric' })}`
}

function Reviews() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const list = useQuery({
    queryKey: ['reviews'],
    queryFn: ({ signal }) => api.reviews(signal),
    refetchInterval: (q) => (q.state.data?.reviews.some((r) => r.status === 'pending') ? 5000 : false),
  })
  const request = useMutation({
    mutationFn: api.requestReview,
    onSuccess: () => qc.invalidateQueries({ queryKey: ['reviews'] }),
  })
  const reviews = list.data?.reviews ?? []
  const thisWeek = list.data?.thisWeek
  const [latest, ...older] = reviews
  const hasThisWeek = reviews.some((r) => r.week === thisWeek)
  return (
    <section className="space-y-3">
      <h2 className={sectionLabel}>{t.insights.weekly}</h2>
      <p className={hint}>{t.insights.weeklyHint}</p>
      {list.isError && <p role="alert">{t.common.loadFailed(errorText(t, list.error))}</p>}
      {request.isError && <p role="alert">{errorText(t, request.error)}</p>}
      {list.isSuccess && reviews.length === 0 && <p className="text-muted">{t.insights.noReviews}</p>}
      {latest && <ReviewCard review={latest} onRewrite={() => request.mutate(latest.week)} />}
      {thisWeek && !hasThisWeek && (
        <button
          type="button"
          className={secondary}
          disabled={request.isPending}
          onClick={() => request.mutate(thisWeek)}
        >
          {t.insights.thisWeek}
        </button>
      )}
      {older.length > 0 && (
        <details>
          <summary className="inline-flex min-h-11 cursor-pointer items-center font-medium text-accent">
            {t.insights.older}
          </summary>
          <div className="mt-2 space-y-3">
            {older.map((r) => (
              <ReviewCard key={r.week} review={r} onRewrite={() => request.mutate(r.week)} />
            ))}
          </div>
        </details>
      )}
    </section>
  )
}

function ReviewCard({ review, onRewrite }: { review: WeeklyReview; onRewrite: () => void }) {
  const { t } = useI18n()
  return (
    <article className={`${card} space-y-2 p-4`}>
      <header className="flex flex-wrap items-baseline justify-between gap-x-3">
        <h3 className="font-semibold">{weekLabel(review.week, t.locale)}</h3>
        {review.entries > 0 && <span className={hint}>{t.insights.entries(review.entries)}</span>}
      </header>
      {review.text && (
        <p className={`leading-relaxed whitespace-pre-wrap ${review.status === 'pending' ? 'text-muted' : ''}`}>
          {review.text}
        </p>
      )}
      {review.status === 'pending' && (
        <p role="status" className={hint}>
          {t.insights.pending}
        </p>
      )}
      {review.status === 'failed' && <p className="text-sm text-danger">{t.insights.failed(review.error)}</p>}
      {review.status !== 'pending' && (
        <button type="button" className={`${textButton} -ml-2 text-accent`} onClick={onRewrite}>
          {t.insights.rewrite}
        </button>
      )}
    </article>
  )
}

const sum = (a: MoodCounts, b: MoodCounts): MoodCounts => ({
  positive: a.positive + b.positive,
  negative: a.negative + b.negative,
  informative: a.informative + b.informative,
})

const zero: MoodCounts = { positive: 0, negative: 0, informative: 0 }

/** Weeks for three months, months for a year, each period present even without entries. */
export function buckets(stats: MoodStats, range: Range, today: Date, locale: string): Bucket[] {
  const byDay = new Map(stats.days.map((d) => [d.day, d]))
  const out: Bucket[] = []
  if (range === 3) {
    const last = mondayOf(today)
    for (let i = 12; i >= 0; i--) {
      const from = addDays(last, -7 * i)
      let c = zero
      for (let d = 0; d < 7; d++) c = sum(c, byDay.get(localDate(addDays(from, d))) ?? zero)
      const short = from.toLocaleDateString(locale, { day: 'numeric', month: 'numeric' })
      out.push({ ...c, label: i % 2 === 0 ? short : '', title: weekLabel(localDate(from), locale) })
    }
    return out
  }
  for (let i = 11; i >= 0; i--) {
    const month = new Date(today.getFullYear(), today.getMonth() - i, 1)
    const prefix = localDate(month).slice(0, 7)
    const c = stats.days.filter((d) => d.day.startsWith(prefix)).reduce(sum, zero)
    out.push({
      ...c,
      label: month.toLocaleDateString(locale, { month: 'narrow' }),
      title: month.toLocaleDateString(locale, { month: 'long', year: 'numeric' }),
    })
  }
  return out
}

function rangeStart(range: Range, today: Date) {
  return range === 3 ? addDays(mondayOf(today), -7 * 12) : new Date(today.getFullYear(), today.getMonth() - 11, 1)
}

function Moods() {
  const { t } = useI18n()
  const [range, setRange] = useState<Range>(3)
  const today = new Date()
  const from = localDate(rangeStart(range, today))
  const to = localDate(today)
  const stats = useQuery({
    queryKey: ['moods', from, to],
    queryFn: ({ signal }) => api.moods(from, to, signal),
    placeholderData: (prev) => prev,
  })
  const empty = stats.isSuccess && stats.data.days.length === 0
  return (
    <div className="space-y-8">
      <section className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className={sectionLabel}>{t.insights.moods}</h2>
          <fieldset className="flex gap-2">
            <legend className="sr-only">{t.insights.rangeLabel}</legend>
            {([3, 12] as const).map((r) => (
              <button
                key={r}
                type="button"
                aria-pressed={range === r}
                className={chip(range === r)}
                onClick={() => setRange(r)}
              >
                {r === 3 ? t.insights.range3 : t.insights.range12}
              </button>
            ))}
          </fieldset>
        </div>
        {stats.isError && <p role="alert">{t.common.loadFailed(errorText(t, stats.error))}</p>}
        {empty && <p className="text-muted">{t.insights.noMoods}</p>}
        {stats.data && !empty && <MoodChart buckets={buckets(stats.data, range, today, t.locale)} />}
      </section>
      {stats.data && stats.data.topics.length > 0 && (
        <section className="space-y-3">
          <h2 className={sectionLabel}>{t.insights.byTopic}</h2>
          <MoodRows
            label={t.insights.byTopic}
            rows={stats.data.topics.map((x) => ({ ...x, name: t.topics[x.key] ?? x.key }))}
          />
        </section>
      )}
      {stats.data && stats.data.persons.length > 0 && (
        <section className="space-y-3">
          <h2 className={sectionLabel}>{t.insights.byPerson}</h2>
          <MoodRows label={t.insights.byPerson} rows={stats.data.persons.map((x) => ({ ...x, name: x.key }))} />
        </section>
      )}
    </div>
  )
}
