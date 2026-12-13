import type { GroupMember, GroupSplit, KnownPerson, Person } from '../api/client'

/** Normalised like the server's memory keys, so “Die  Kinder” and “die kinder” are one group. */
export function groupKey(s: string) {
  return s.trim().split(/\s+/).join(' ').toLowerCase()
}

const inGroup = (p: Person, key: string) => !!p.group && groupKey(p.group) === key

/**
 * Replaces persons[i] by one person per member. The members keep the mention, as the entry names them by it,
 * and carry it as group; a member whose name another person already has is left out.
 */
export function splitPerson(persons: Person[], i: number, members: GroupMember[]): Person[] {
  const p = persons[i]
  if (!p) return persons
  const names = new Set(persons.filter((x, j) => j !== i && x.name.trim()).map((x) => groupKey(x.name)))
  const rows: Person[] = []
  for (const m of members) {
    const name = m.name.trim()
    if (name) {
      if (names.has(groupKey(name))) continue
      names.add(groupKey(name))
    }
    rows.push({ mention: p.mention, name, relation: m.relation, group: p.mention })
  }
  return [...persons.slice(0, i), ...rows, ...persons.slice(i + 1)]
}

/** Whether persons[i] is the first of those split from its group, which carries the undo button. */
export function firstOfGroup(persons: Person[], i: number) {
  const group = persons[i]?.group
  return !!group && persons.findIndex((p) => inGroup(p, groupKey(group))) === i
}

/** Puts original back in place of the persons split from group. */
export function undoSplit(persons: Person[], group: string, original: Person): Person[] {
  const key = groupKey(group)
  const first = persons.findIndex((p) => inGroup(p, key))
  if (first < 0) return persons
  const rest = persons.filter((p) => !inGroup(p, key))
  rest.splice(first, 0, original)
  return rest
}

/**
 * The splits the persons show, for the entry update; persons with neither name nor relation are left out. Groups
 * whose key is in splitNow were split by the user in this edit and replace the remembered group when confirmed.
 */
export function groupsOf(persons: Person[], splitNow: ReadonlySet<string> = new Set()): GroupSplit[] {
  const out = new Map<string, GroupSplit>()
  for (const p of persons) {
    if (!p.group || (!p.name.trim() && p.relation === 'unknown')) continue
    const key = groupKey(p.group)
    const g: GroupSplit = out.get(key) ?? { mention: p.group, members: [] }
    if (splitNow.has(key)) g.source = 'split'
    g.members.push({ name: p.name.trim(), relation: p.relation })
    out.set(key, g)
  }
  return [...out.values()]
}

/** The named people of the person memory, once per name, for picking group members. */
export function namedPeople(people: KnownPerson[]): GroupMember[] {
  const seen = new Set<string>()
  const out: GroupMember[] = []
  for (const p of people) {
    if (!p.name || seen.has(groupKey(p.name))) continue
    seen.add(groupKey(p.name))
    out.push({ name: p.name, relation: p.relation })
  }
  return out.sort((a, b) => a.name.localeCompare(b.name))
}
