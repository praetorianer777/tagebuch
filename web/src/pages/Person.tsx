import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, type ReactNode, useContext, useState } from 'react'
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router'
import { api, type Entry, type Scope } from '../api/client'
import { EntryCard } from '../components/EntryCard'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { formatDay, moodOf, personPage, placeLink, relationLabel, relations } from '../lib/labels'
import { MeContext } from '../lib/me'
import { prompts } from '../lib/prompts'
import { timeline } from '../lib/timeline'
import { card, chip, field, hint, pageTitle, primary, secondary, sidebarGrid, textButton } from '../lib/ui'

const DIARY_SHOWN = 20

/** As in the mood charts. */
const moodOrder = ['positive', 'informative', 'negative']

interface Tally {
  key: string
  label: string
  count: number
  to: string
}

function top(counts: Map<string, Tally>, n = 5): Tally[] {
  return [...counts.values()].sort((a, b) => b.count - a.count || a.label.localeCompare(b.label)).slice(0, n)
}

function bump(counts: Map<string, Tally>, key: string, make: () => Omit<Tally, 'count'>) {
  const found = counts.get(key)
  if (found) found.count++
  else counts.set(key, { ...make(), count: 1 })
}

/** Everything about one person as the people list groups them: by name and relation. */
export function Person() {
  const { t } = useI18n()
  const [params] = useSearchParams()
  const name = params.get('name') ?? ''
  const relation = params.get('relation') ?? 'unknown'
  const scope: Scope = params.get('scope') === 'family' ? 'family' : 'mine'
  const me = useContext(MeContext)
  const changed = (useLocation().state as { changed?: number } | null)?.changed

  const filter: Record<string, string> =
    scope === 'family' ? { scope: 'family', person: name, relation } : { status: 'confirmed', person: name, relation }
  const list = useQuery({
    queryKey: ['entries', 'person', filter],
    queryFn: ({ signal }) => api.allEntries(filter, signal),
  })
  // In the family's entries the relation is each author's own, so only the
  // name can find what others told about the person.
  const shared = useQuery({
    queryKey: ['entries', 'person', 'shared', name],
    queryFn: ({ signal }) => api.allEntries({ scope: 'family', person: name }, signal),
    enabled: scope === 'mine',
  })
  const members = useQuery({ queryKey: ['members'], queryFn: ({ signal }) => api.members(signal) })
  const member = members.data?.find((m) => m.displayName.trim().toLowerCase() === name.trim().toLowerCase())

  const entries = list.data ?? []
  const memories = entries.filter((e) => e.kind === 'memory')
  const diary = entries.filter((e) => e.kind !== 'memory')
  const others = (shared.data ?? []).filter((e) => e.userId !== me?.id)
  const first = entries.at(-1)
  const latest = entries.at(0)
  const tellAbout =
    prompts(t, [{ key: '', name, relation, count: 0, updatedAt: '' }]).personal[0] ?? t.person.tellPrompt(name)

  const moodCounts = new Map<string, number>()
  const places = new Map<string, Tally>()
  const topics = new Map<string, Tally>()
  const together = new Map<string, Tally>()
  for (const e of entries) {
    if (e.mood) moodCounts.set(e.mood, (moodCounts.get(e.mood) ?? 0) + 1)
    for (const p of e.places) {
      bump(places, p.toLowerCase(), () => ({ key: p.toLowerCase(), label: p, to: placeLink(scope, p) }))
    }
    for (const topic of e.topics) {
      bump(topics, topic, () => ({
        key: topic,
        label: t.topics[topic] ?? topic,
        to: `${scope === 'family' ? '/family' : '/journal'}?${new URLSearchParams({ topic })}`,
      }))
    }
    const seen = new Set<string>()
    for (const p of e.persons) {
      const who = p.name || p.mention
      const key = `${who.toLowerCase()}/${p.relation}`
      if (who.toLowerCase() === name.toLowerCase() || seen.has(key)) continue
      seen.add(key)
      bump(together, key, () => ({
        key,
        label: who,
        to: personPage(scope, who, p.relation),
      }))
    }
  }

  return (
    <section className={`space-y-6 lg:space-y-0 ${sidebarGrid}`}>
      <div className="space-y-6">
        <Link
          to={scope === 'family' ? '/people?scope=family' : '/people'}
          className={`${textButton} -ml-2 text-accent`}
        >
          {t.person.back}
        </Link>
        <div className="space-y-1">
          <h1 className={pageTitle}>{name}</h1>
          <p className="text-muted">{relationLabel(t, relation)}</p>
          {first && latest && (
            <p className={hint}>
              {t.person.summary(
                entries.length,
                formatDay(first.recordedAt, t.locale),
                formatDay(latest.recordedAt, t.locale),
              )}
            </p>
          )}
        </div>

        <div className="flex flex-wrap gap-2">
          {scope === 'mine' && (
            <Link to={`/?${new URLSearchParams({ prompt: tellAbout })}`} className={primary}>
              {t.person.tell(name)}
            </Link>
          )}
          {member && member.id !== me?.id && (
            <Link to={`/questions?to=${member.id}`} className={secondary}>
              {t.person.ask(name)}
            </Link>
          )}
        </div>

        {changed !== undefined && <p role="status">{t.person.changed(changed)}</p>}

        {entries.length > 0 && (
          <div className={`${card} space-y-3 p-4`}>
            {moodCounts.size > 0 && (
              <Row label={t.person.moods}>
                {moodOrder
                  .filter((mood) => moodCounts.has(mood))
                  .map((mood) => [mood, moodCounts.get(mood) ?? 0] as const)
                  .map(([mood, n]) => (
                    <span key={mood} className={`rounded-full px-3 py-1 text-sm ${moodOf(mood)?.className ?? ''}`}>
                      {t.moods[mood as keyof typeof t.moods] ?? mood} · {n}
                    </span>
                  ))}
              </Row>
            )}
            <Tallies label={t.person.together} list={top(together)} />
            <Tallies label={t.person.places} list={top(places)} />
            <Tallies label={t.person.topics} list={top(topics)} />
          </div>
        )}

        {/* Keyed by the person: the page stays mounted when a link opens another person, and the form must not keep the previous one's name. */}
        {scope === 'mine' && entries.length > 0 && (
          <Correct key={`${name}/${relation}`} name={name} relation={relation} />
        )}
      </div>

      <div className="space-y-6 lg:max-w-2xl">
        {list.isError && <p role="alert">{t.common.loadFailed(errorText(t, list.error))}</p>}
        {list.isSuccess && entries.length === 0 && <p className="text-muted">{t.person.none}</p>}

        {memories.length > 0 && (
          <section aria-labelledby="person-memories" className="space-y-3">
            <h2 id="person-memories" className="text-lg font-semibold">
              {t.person.memories}
            </h2>
            {timeline(memories).map((d) => (
              <div key={d.decade ?? 'undated'} className="space-y-3">
                <p className="text-sm font-medium text-muted">
                  {d.decade === null ? t.timeline.undated : t.timeline.decade(d.decade)}
                </p>
                {d.entries.map((e) => (
                  <EntryCard key={e.id} entry={e} showAuthor={scope === 'family'} />
                ))}
              </div>
            ))}
          </section>
        )}

        {diary.length > 0 && (
          <section aria-labelledby="person-diary" className="space-y-3">
            <h2 id="person-diary" className="text-lg font-semibold">
              {t.person.diary}
            </h2>
            {diary.slice(0, DIARY_SHOWN).map((e) => (
              <EntryCard key={e.id} entry={e} showAuthor={scope === 'family'} />
            ))}
            {diary.length > DIARY_SHOWN && (
              <Link
                to={`${scope === 'family' ? '/family' : '/journal'}?${new URLSearchParams({ person: name })}`}
                className={`${textButton} -ml-2 text-accent`}
              >
                {t.person.allDiary(diary.length)}
              </Link>
            )}
          </section>
        )}

        {others.length > 0 && <Shared name={name} entries={others} />}
      </div>
    </section>
  )
}

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="space-y-1">
      <p className="text-sm font-medium text-muted">{label}</p>
      <div className="flex flex-wrap gap-2">{children}</div>
    </div>
  )
}

function Tallies({ label, list }: { label: string; list: Tally[] }) {
  if (list.length === 0) return null
  return (
    <Row label={label}>
      {list.map((x) => (
        <Link key={x.key} to={x.to} className={chip(false)}>
          {x.label} · {x.count}
        </Link>
      ))}
    </Row>
  )
}

function Shared({ name, entries }: { name: string; entries: Entry[] }) {
  const { t } = useI18n()
  return (
    <section aria-labelledby="person-shared" className="space-y-3">
      <h2 id="person-shared" className="text-lg font-semibold">
        {t.person.shared(name)}
      </h2>
      {entries.map((e) => (
        <EntryCard key={e.id} entry={e} showAuthor />
      ))}
    </section>
  )
}

function Correct({ name, relation }: { name: string; relation: string }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [newName, setNewName] = useState(name)
  const [newRelation, setNewRelation] = useState(relation)
  const correct = useMutation({
    mutationFn: () => api.correctPerson({ name, relation, newName: newName.trim(), newRelation }),
    onSuccess: async (res) => {
      await Promise.all([
        qc.invalidateQueries({ queryKey: ['entries'] }),
        qc.invalidateQueries({ queryKey: ['persons'] }),
        qc.invalidateQueries({ queryKey: ['known-people'] }),
      ])
      navigate(personPage('mine', newName.trim(), newRelation), {
        replace: true,
        state: { changed: res.changed },
      })
    },
  })
  const unchanged = newName.trim() === name && newRelation === relation
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (!unchanged && newName.trim()) correct.mutate()
  }
  return (
    <details className={`${card} p-4`}>
      <summary className="flex min-h-11 cursor-pointer items-center font-medium">{t.person.correct}</summary>
      <form onSubmit={submit} className="mt-3 space-y-3">
        <p className={hint}>{t.person.correctHint}</p>
        <label className="block space-y-1">
          <span className="text-sm font-medium">{t.entry.name}</span>
          <input className={field} value={newName} onChange={(e) => setNewName(e.target.value)} />
        </label>
        <label className="block space-y-1">
          <span className="text-sm font-medium">{t.entry.relation}</span>
          <select className={field} value={newRelation} onChange={(e) => setNewRelation(e.target.value)}>
            {relations.map((r) => (
              <option key={r} value={r}>
                {relationLabel(t, r)}
              </option>
            ))}
          </select>
        </label>
        <button type="submit" className={primary} disabled={unchanged || !newName.trim() || correct.isPending}>
          {t.person.apply}
        </button>
        {correct.isError && <p role="alert">{errorText(t, correct.error)}</p>}
      </form>
    </details>
  )
}
