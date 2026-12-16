import type { Mood, Person, Scope } from '../api/client'
import type { Messages } from '../i18n/en'

export const moods: { value: Mood; className: string }[] = [
  { value: 'positive', className: 'bg-emerald-100 text-emerald-900 dark:bg-emerald-900/50 dark:text-emerald-100' },
  { value: 'negative', className: 'bg-rose-100 text-rose-900 dark:bg-rose-900/50 dark:text-rose-100' },
  { value: 'informative', className: 'bg-sky-100 text-sky-900 dark:bg-sky-900/50 dark:text-sky-100' },
]

export function moodOf(value: string) {
  return moods.find((m) => m.value === value)
}

/** Same values and order as internal/kin.Relations on the server. */
export const relations = [
  'father',
  'mother',
  'partner',
  'son',
  'daughter',
  'child',
  'brother',
  'sister',
  'grandfather',
  'grandmother',
  'great-grandfather',
  'great-grandmother',
  'great-great-grandfather',
  'great-great-grandmother',
  'grandson',
  'granddaughter',
  'uncle',
  'aunt',
  'cousin',
  'nephew',
  'niece',
  'father-in-law',
  'mother-in-law',
  'brother-in-law',
  'sister-in-law',
  'pet',
  'other',
  'unknown',
]

export function formatDate(iso: string, locale: string) {
  return new Date(iso).toLocaleString(locale, {
    weekday: 'short',
    day: 'numeric',
    month: 'long',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

export function formatDuration(seconds: number) {
  const s = Math.round(seconds)
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
}

export function relationLabel(t: Messages, relation: string) {
  return relation === 'unknown' ? t.relationUnknown : (t.relations[relation] ?? relation)
}

/** The name the people page groups by: the name if known, else the mention. */
export function personName(p: Person) {
  return p.name || p.mention
}

/** The journal of the scope, filtered to entries mentioning the person. */
/** The page of a person as the people list groups them: by name and relation. */
export function personPage(scope: Scope, name: string, relation: string) {
  const q = new URLSearchParams({ name, relation })
  if (scope === 'family') q.set('scope', 'family')
  return `/person?${q}`
}

/** The journal of the scope, filtered to entries naming the place. */
export function placeLink(scope: Scope, name: string) {
  return `${scope === 'family' ? '/family' : '/journal'}?${new URLSearchParams({ place: name })}`
}

/** Same values and order as internal/category.Topics on the server. */
export const topics = [
  'children',
  'family',
  'work',
  'health',
  'school',
  'travel',
  'celebration',
  'home',
  'friends',
  'hobby',
  'history',
  'everyday',
]

/** The server's limits, internal/category.MaxTopics, MaxPlaces and MaxPlaceLength. */
export const maxTopics = 3
export const maxPlaces = 5
export const maxPlaceLength = 100

const months = ['JAN', 'FEB', 'MAR', 'APR', 'MAY', 'JUN', 'JUL', 'AUG', 'SEP', 'OCT', 'NOV', 'DEC']

const periodWords = {
  en: {
    about: (d: string) => `about ${d}`,
    before: (d: string) => `before ${d}`,
    after: (d: string) => `after ${d}`,
    from: (d: string) => `from ${d}`,
    until: (d: string) => `until ${d}`,
    fromTo: (a: string, b: string) => `from ${a} to ${b}`,
  },
  de: {
    about: (d: string) => `um ${d}`,
    before: (d: string) => `vor ${d}`,
    after: (d: string) => `nach ${d}`,
    from: (d: string) => `ab ${d}`,
    until: (d: string) => `bis ${d}`,
    fromTo: (a: string, b: string) => `von ${a} bis ${b}`,
  },
}

function formatGedcomDate(tok: string[], locale: string): string | null {
  if (tok.length === 0 || tok.length > 3) return null
  const yearText = tok.at(-1) ?? ''
  if (!/^\d{1,4}$/.test(yearText) || Number(yearText) === 0) return null
  const year = Number(yearText)
  if (tok.length === 1) return String(year)
  const month = months.indexOf(tok.at(-2) ?? '')
  if (month < 0) return null
  const day = tok.length === 3 ? (tok[0] ?? '') : ''
  if (day && !/^\d{1,2}$/.test(day)) return null
  const date = new Date(Date.UTC(2000, month, day ? Number(day) : 1))
  date.setUTCFullYear(year)
  if (day && date.getUTCDate() !== Number(day)) return null
  return date.toLocaleDateString(locale, {
    timeZone: 'UTC',
    year: 'numeric',
    month: 'long',
    ...(day ? { day: 'numeric' } : {}),
  })
}

/**
 * Turns the GEDCOM date of a memory's period into text for people: "ABT 1940" → "about 1940" (en) or
 * "um 1940" (de), "BET 1960 AND 1969" → "1960–1969", "12 MAY 1985" → a localised date. Returns null for
 * text that is not such a date and '' for an empty period.
 */
export function formatPeriod(period: string, locale: string): string | null {
  const tok = period.trim().toUpperCase().split(/\s+/).filter(Boolean)
  if (tok.length === 0) return ''
  const words = locale.startsWith('de') ? periodWords.de : periodWords.en
  const one = (rest: string[]) => formatGedcomDate(rest, locale)
  const two = (rest: string[], sep: string): [string, string] | null => {
    const i = rest.indexOf(sep)
    if (i < 0) return null
    const a = one(rest.slice(0, i))
    const b = one(rest.slice(i + 1))
    return a && b ? [a, b] : null
  }
  const wrap = (f: (d: string) => string, d: string | null) => (d ? f(d) : null)
  switch (tok[0]) {
    case 'ABT':
    case 'CAL':
    case 'EST':
      return wrap(words.about, one(tok.slice(1)))
    case 'BEF':
      return wrap(words.before, one(tok.slice(1)))
    case 'AFT':
      return wrap(words.after, one(tok.slice(1)))
    case 'TO':
      return wrap(words.until, one(tok.slice(1)))
    case 'BET': {
      const r = two(tok.slice(1), 'AND')
      if (!r) return null
      return r[0].includes(' ') || r[1].includes(' ') ? `${r[0]} – ${r[1]}` : `${r[0]}–${r[1]}`
    }
    case 'FROM': {
      if (!tok.includes('TO')) return wrap(words.from, one(tok.slice(1)))
      const r = two(tok.slice(1), 'TO')
      return r && words.fromTo(r[0], r[1])
    }
  }
  return one(tok)
}

export function formatDay(iso: string, locale: string) {
  return new Date(iso).toLocaleDateString(locale, { day: 'numeric', month: 'short', year: 'numeric' })
}
