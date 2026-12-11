import type { Mood } from '../api/client'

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
