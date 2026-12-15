import type { KnownPerson } from '../api/client'
import type { Messages } from '../i18n/en'

type Group = 'partner' | 'parent' | 'grandparent' | 'child' | 'sibling' | 'relative' | 'pet'

const groups: Record<string, Group> = {
  partner: 'partner',
  father: 'parent',
  mother: 'parent',
  grandfather: 'grandparent',
  grandmother: 'grandparent',
  'great-grandfather': 'grandparent',
  'great-grandmother': 'grandparent',
  'great-great-grandfather': 'grandparent',
  'great-great-grandmother': 'grandparent',
  son: 'child',
  daughter: 'child',
  child: 'child',
  grandson: 'child',
  granddaughter: 'child',
  brother: 'sibling',
  sister: 'sibling',
  cousin: 'sibling',
  uncle: 'relative',
  aunt: 'relative',
  nephew: 'relative',
  niece: 'relative',
  'father-in-law': 'relative',
  'mother-in-law': 'relative',
  'brother-in-law': 'relative',
  'sister-in-law': 'relative',
  pet: 'pet',
}

export interface Prompts {
  /** Questions about the author's known people, by how they are related. */
  personal: string[]
  general: string[]
}

/** Questions to tell about: the general ones, and for each known person with a name the ones that fit them. */
export function prompts(t: Messages, people: KnownPerson[]): Prompts {
  const seen = new Set<string>()
  const personal: string[] = []
  for (const p of people) {
    const group = groups[p.relation]
    const name = p.name.trim()
    if (!group || !name || seen.has(name.toLowerCase())) continue
    seen.add(name.toLowerCase())
    personal.push(...t.prompts[group](name))
  }
  return { personal, general: [...t.prompts.general] }
}

/**
 * A question other than the current one, one about the author's people half
 * of the time. Questions not answered yet come first; once every one is
 * answered, the one answered longest ago comes back.
 */
export function pick(
  p: Prompts,
  current?: string,
  random = Math.random,
  answered: ReadonlyMap<string, string> = new Map(),
): string | undefined {
  const fresh = (q: string) => q !== current && !answered.has(q)
  const personal = p.personal.filter(fresh)
  const general = p.general.filter(fresh)
  if (personal.length === 0 && general.length === 0) {
    const all = [...p.personal, ...p.general].filter((q) => q !== current)
    all.sort((a, b) => (answered.get(a) ?? '').localeCompare(answered.get(b) ?? ''))
    return all[0] ?? current
  }
  const from = personal.length > 0 && (general.length === 0 || random() < 0.5) ? personal : general
  return from[Math.floor(random() * from.length)]
}
