import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { api, type GroupMember } from '../api/client'
import { useI18n } from '../i18n'
import type { Messages } from '../i18n/en'
import { groupKey, namedPeople } from '../lib/groups'
import { relationLabel, relations } from '../lib/labels'
import { chip, field, hint, primary, secondary, textButton } from '../lib/ui'
import { Icon } from './Icon'

/** “Greta (Daughter)”, or only the relation for a member without a name. */
export function memberLabel(t: Messages, m: GroupMember) {
  return m.name ? `${m.name} (${relationLabel(t, m.relation)})` : relationLabel(t, m.relation)
}

/** Picks the people a mention such as “die Kinder” stands for: known people as toggles, others by name and relation. */
export function SplitEditor({
  mention,
  onApply,
  onCancel,
}: {
  mention: string
  onApply: (members: GroupMember[]) => void
  onCancel: () => void
}) {
  const { t } = useI18n()
  const people = useQuery({ queryKey: ['known-people'], queryFn: ({ signal }) => api.knownPeople(signal) })
  const [members, setMembers] = useState<GroupMember[]>([])
  const [name, setName] = useState('')
  const [relation, setRelation] = useState('unknown')
  const known = namedPeople(people.data ?? [])
  const chosen = (n: string) => members.some((m) => groupKey(m.name) === groupKey(n))
  const toggle = (p: GroupMember) =>
    setMembers((list) => (chosen(p.name) ? list.filter((m) => groupKey(m.name) !== groupKey(p.name)) : [...list, p]))
  const draft = name.trim().replace(/\s+/g, ' ')
  const add = () => {
    if (!draft && relation === 'unknown') return
    if (!draft || !chosen(draft)) setMembers((list) => [...list, { name: draft, relation }])
    setName('')
    setRelation('unknown')
  }
  return (
    <section
      aria-label={t.entry.splitHeading(mention)}
      className="space-y-3 rounded-xl border border-line-strong bg-surface-2 p-3"
    >
      <h3 className="font-semibold">{t.entry.splitHeading(mention)}</h3>
      {known.length > 0 && (
        <div>
          <p className="mb-1 text-sm font-medium">{t.entry.splitKnown}</p>
          <div className="flex flex-wrap gap-2">
            {known.map((p) => (
              <button
                key={p.name}
                type="button"
                aria-pressed={chosen(p.name)}
                className={chip(chosen(p.name))}
                onClick={() => toggle(p)}
              >
                {memberLabel(t, p)}
              </button>
            ))}
          </div>
        </div>
      )}
      <div>
        <p className="mb-1 text-sm font-medium">{t.entry.splitOther}</p>
        <div className="grid gap-2 sm:grid-cols-[1fr_1fr_auto]">
          <input
            aria-label={t.entry.name}
            placeholder={t.entry.name}
            autoComplete="off"
            className={field}
            value={name}
            onChange={(e) => setName(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault()
                add()
              }
            }}
          />
          <select
            aria-label={t.entry.relation}
            className={field}
            value={relation}
            onChange={(e) => setRelation(e.target.value)}
          >
            {relations.map((r) => (
              <option key={r} value={r}>
                {t.relations[r]}
              </option>
            ))}
          </select>
          <button type="button" className={secondary} disabled={!draft && relation === 'unknown'} onClick={add}>
            {t.entry.splitAdd}
          </button>
        </div>
      </div>
      <div>
        <p className="mb-1 text-sm font-medium">{t.entry.splitInto}</p>
        {members.length === 0 ? (
          <p className={hint}>{t.entry.splitNobody}</p>
        ) : (
          <ul className="flex flex-wrap gap-2">
            {members.map((m, i) => (
              <li
                // biome-ignore lint/suspicious/noArrayIndexKey: unnamed members may repeat and keep their order
                key={i}
                className="inline-flex min-h-11 items-center rounded-full border border-line-strong bg-surface pl-4"
              >
                {memberLabel(t, m)}
                <button
                  type="button"
                  aria-label={t.entry.remove(memberLabel(t, m))}
                  className="ml-1 flex h-11 w-11 items-center justify-center rounded-full text-muted hover:bg-surface-2 hover:text-ink"
                  onClick={() => setMembers((list) => list.filter((_, j) => j !== i))}
                >
                  <Icon name="close" size={18} />
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>
      <div className="flex flex-wrap items-center gap-3">
        <button type="button" className={primary} disabled={members.length === 0} onClick={() => onApply(members)}>
          {t.entry.splitApply}
        </button>
        <button type="button" className={textButton} onClick={onCancel}>
          {t.common.cancel}
        </button>
      </div>
    </section>
  )
}
