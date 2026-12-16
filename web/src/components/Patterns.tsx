import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from 'react-router'
import { api, type Pattern } from '../api/client'
import { useI18n } from '../i18n'
import type { Messages } from '../i18n/en'
import { errorText } from '../lib/errors'
import { card, hint, sectionLabel, textButton } from '../lib/ui'

function weekday(day: number, locale: string) {
  // 4 January 2026 was a Sunday, day 0.
  return new Date(2026, 0, 4 + day).toLocaleDateString(locale, { weekday: 'long' })
}

/** The text of a hint and where it leads: entries to read, or a question to tell about. */
export function describe(p: Pattern, t: Messages): { text: string; link?: string; tell?: string } {
  const v = p.params
  const mood = t.patterns.mood[String(v.mood)] ?? String(v.mood)
  const n = (k: string) => Number(v[k])
  const s = (k: string) => String(v[k])
  const journal = (q: Record<string, string>) => `/journal?${new URLSearchParams(q)}`
  switch (p.kind) {
    case 'decade_gap':
      return { text: t.patterns.decadeGap(n('decade')), tell: t.patterns.decadePrompt(n('decade')) }
    case 'person_mood':
      return {
        text: t.patterns.personMood(s('name'), n('percent'), mood, n('count')),
        link: journal({ person: s('name'), mood: s('mood') }),
      }
    case 'topic_mood':
      return {
        text: t.patterns.topicMood(t.topics[s('topic')] ?? s('topic'), n('percent'), mood, n('count')),
        link: journal({ topic: s('topic'), mood: s('mood') }),
      }
    case 'weekday_mood':
      return { text: t.patterns.weekdayMood(weekday(n('weekday'), t.locale), n('percent'), mood, n('count')) }
    case 'mood_change':
      return { text: t.patterns.moodChange(n('recent'), n('before'), mood) }
    case 'time_of_day':
      return { text: t.patterns.timeOfDay(t.patterns.part[s('part')] ?? s('part'), n('percent')) }
    case 'absent':
      return { text: t.patterns.absent(s('name'), n('weeks')), link: journal({ person: s('name') }) }
  }
}

/** Hints the server counted in the user's confirmed entries, each with a way to hide it. */
export function Patterns() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const list = useQuery({ queryKey: ['patterns'], queryFn: ({ signal }) => api.patterns(signal) })
  const refresh = () => qc.invalidateQueries({ queryKey: ['patterns'] })
  const dismiss = useMutation({ mutationFn: api.dismissPattern, onSuccess: refresh })
  const restore = useMutation({ mutationFn: api.restorePatterns, onSuccess: refresh })
  const patterns = list.data?.patterns ?? []
  const dismissed = list.data?.dismissed ?? 0
  if (patterns.length === 0 && dismissed === 0) return null
  return (
    <section aria-labelledby="patterns" className="space-y-3">
      <h2 id="patterns" className={sectionLabel}>
        {t.patterns.heading}
      </h2>
      <p className={hint}>{t.patterns.hint}</p>
      {(dismiss.error ?? restore.error) && <p role="alert">{errorText(t, dismiss.error ?? restore.error)}</p>}
      {patterns.map((p) => {
        const d = describe(p, t)
        return (
          <article key={p.key} className={`${card} space-y-2 p-4`}>
            <p className="text-lg leading-snug">{d.text}</p>
            <div className="-ml-2 flex flex-wrap items-center gap-x-2">
              {d.link && (
                <Link to={d.link} className={`${textButton} text-accent`}>
                  {t.patterns.show}
                </Link>
              )}
              {d.tell && (
                <Link to={`/?${new URLSearchParams({ prompt: d.tell })}`} className={`${textButton} text-accent`}>
                  {t.patterns.tell}
                </Link>
              )}
              <button type="button" className={`${textButton} text-muted`} onClick={() => dismiss.mutate(p.key)}>
                {t.patterns.dismiss}
              </button>
              {p.kind === 'absent' && (
                <button
                  type="button"
                  className={`${textButton} text-muted`}
                  onClick={() => dismiss.mutate(`kind:${p.kind}`)}
                >
                  {t.patterns.noMore}
                </button>
              )}
            </div>
          </article>
        )
      })}
      {dismissed > 0 && (
        <button type="button" className={`${textButton} -ml-2 text-muted`} onClick={() => restore.mutate()}>
          {t.patterns.restore(dismissed)}
        </button>
      )}
    </section>
  )
}
