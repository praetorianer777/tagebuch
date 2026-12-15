import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { api, type GroupMember, type KnownPerson, type PersonGroup } from '../api/client'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { relationLabel, relations } from '../lib/labels'
import { card, field, hint, primary, textButton } from '../lib/ui'
import { Icon } from './Icon'
import { memberLabel } from './SplitEditor'

const removeButton =
  'flex h-11 w-11 shrink-0 items-center justify-center rounded-lg text-muted hover:bg-surface-2 hover:text-ink disabled:opacity-40'

/** The mention or name the person is remembered by, with the name when it says more. */
function label(p: KnownPerson) {
  if (!p.name) return p.key
  return p.name.toLowerCase() === p.key ? p.name : `${p.key} → ${p.name}`
}

/** The own person and group memory: who the app pre-fills in new entries, each removable. */
export function KnownPeople() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const people = useQuery({ queryKey: ['known-people'], queryFn: ({ signal }) => api.knownPeople(signal) })
  const groups = useQuery({ queryKey: ['known-groups'], queryFn: ({ signal }) => api.knownGroups(signal) })
  const forget = useMutation({
    mutationFn: api.forgetPerson,
    onSettled: () => qc.invalidateQueries({ queryKey: ['known-people'] }),
  })
  return (
    <div className={`${card} space-y-3 p-4`}>
      <h2 className="text-lg font-semibold">{t.knownPeople.heading}</h2>
      <p className={hint}>{t.knownPeople.hint}</p>
      {people.isError && <p role="alert">{t.common.loadFailed(errorText(t, people.error))}</p>}
      {people.data?.length === 0 && groups.data?.length === 0 && <p className={hint}>{t.knownPeople.none}</p>}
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
                className={removeButton}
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
      {groups.isError && <p role="alert">{t.common.loadFailed(errorText(t, groups.error))}</p>}
      {!!groups.data?.length && <KnownGroups groups={groups.data} />}
    </div>
  )
}

function KnownGroups({ groups }: { groups: PersonGroup[] }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [editing, setEditing] = useState<string | null>(null)
  const forget = useMutation({
    mutationFn: api.forgetGroup,
    onSettled: () => qc.invalidateQueries({ queryKey: ['known-groups'] }),
  })
  return (
    <section className="space-y-2 border-t border-line pt-3">
      <h3 className="font-semibold">{t.knownPeople.groups}</h3>
      <p className={hint}>{t.knownPeople.groupsHint}</p>
      {forget.isError && (
        <p role="alert" className="text-danger">
          {errorText(t, forget.error)}
        </p>
      )}
      <ul className="divide-y divide-line">
        {groups.map((g) => (
          <li key={g.key} className="py-1">
            {editing === g.key ? (
              <GroupEditor group={g} onDone={() => setEditing(null)} />
            ) : (
              <div className="flex items-center justify-between gap-3">
                <div>
                  <div className="font-medium">
                    {g.key} → {g.members.map((m) => memberLabel(t, m)).join(', ')}
                  </div>
                  <div className="text-sm text-muted">{t.knownPeople.times(g.count)}</div>
                </div>
                <div className="flex shrink-0 items-center">
                  <button
                    type="button"
                    className={textButton}
                    aria-label={t.knownPeople.editGroup(g.key)}
                    onClick={() => setEditing(g.key)}
                  >
                    {t.knownPeople.edit}
                  </button>
                  <button
                    type="button"
                    className={removeButton}
                    aria-label={t.knownPeople.removeGroup(g.key)}
                    disabled={forget.isPending}
                    onClick={() => forget.mutate(g.key)}
                  >
                    <Icon name="close" size={20} />
                  </button>
                </div>
              </div>
            )}
          </li>
        ))}
      </ul>
    </section>
  )
}

/** Changes who a remembered group stands for: names and relations, people added or taken out. */
function GroupEditor({ group, onDone }: { group: PersonGroup; onDone: () => void }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [members, setMembers] = useState<GroupMember[]>(group.members)
  const save = useMutation({
    mutationFn: () => api.updateGroup(group.key, members),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['known-groups'] })
      onDone()
    },
  })
  const set = (i: number, m: Partial<GroupMember>) =>
    setMembers((list) => list.map((x, j) => (j === i ? { ...x, ...m } : x)))
  return (
    <form
      className="space-y-2 py-2"
      onSubmit={(e) => {
        e.preventDefault()
        save.mutate()
      }}
    >
      <div className="font-medium">{group.key}</div>
      {members.map((m, i) => (
        <div
          // biome-ignore lint/suspicious/noArrayIndexKey: members have no id and keep their order while editing
          key={i}
          className="grid grid-cols-[1fr_auto] gap-2"
        >
          <div className="grid gap-2 sm:grid-cols-2">
            <input
              aria-label={t.entry.name}
              placeholder={t.entry.name}
              autoComplete="off"
              className={field}
              value={m.name}
              onChange={(e) => set(i, { name: e.target.value })}
            />
            <select
              aria-label={t.entry.relation}
              className={field}
              value={m.relation}
              onChange={(e) => set(i, { relation: e.target.value })}
            >
              {relations.map((r) => (
                <option key={r} value={r}>
                  {t.relations[r]}
                </option>
              ))}
            </select>
          </div>
          <button
            type="button"
            className={removeButton}
            aria-label={t.knownPeople.removeMember(i + 1)}
            onClick={() => setMembers((list) => list.filter((_, j) => j !== i))}
          >
            <Icon name="close" size={20} />
          </button>
        </div>
      ))}
      <button
        type="button"
        className={`${textButton} -ml-2 text-accent`}
        onClick={() => setMembers((list) => [...list, { name: '', relation: 'unknown' }])}
      >
        {t.knownPeople.addMember}
      </button>
      {save.isError && (
        <p role="alert" className="text-danger">
          {errorText(t, save.error)}
        </p>
      )}
      <div className="flex flex-wrap items-center gap-3">
        <button type="submit" className={primary} disabled={save.isPending}>
          {t.knownPeople.save}
        </button>
        <button type="button" className={textButton} onClick={onDone}>
          {t.common.cancel}
        </button>
      </div>
    </form>
  )
}
