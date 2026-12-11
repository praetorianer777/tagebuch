import type { Mood } from '../api/client'

export const moods: { value: Mood; label: string; className: string }[] = [
  {
    value: 'positive',
    label: 'Positiv',
    className: 'bg-emerald-100 text-emerald-900 dark:bg-emerald-900/50 dark:text-emerald-100',
  },
  {
    value: 'negative',
    label: 'Negativ',
    className: 'bg-rose-100 text-rose-900 dark:bg-rose-900/50 dark:text-rose-100',
  },
  {
    value: 'informative',
    label: 'Informativ',
    className: 'bg-sky-100 text-sky-900 dark:bg-sky-900/50 dark:text-sky-100',
  },
]

export function moodOf(value: string) {
  return moods.find((m) => m.value === value)
}

/** Same values and order as internal/kin.Relations on the server. */
export const relations: { value: string; label: string }[] = [
  { value: 'vater', label: 'Vater' },
  { value: 'mutter', label: 'Mutter' },
  { value: 'partner', label: 'Partner/in' },
  { value: 'sohn', label: 'Sohn' },
  { value: 'tochter', label: 'Tochter' },
  { value: 'kind', label: 'Kind' },
  { value: 'bruder', label: 'Bruder' },
  { value: 'schwester', label: 'Schwester' },
  { value: 'grossvater', label: 'Großvater' },
  { value: 'grossmutter', label: 'Großmutter' },
  { value: 'urgrossvater', label: 'Urgroßvater' },
  { value: 'urgrossmutter', label: 'Urgroßmutter' },
  { value: 'ururgrossvater', label: 'Ururgroßvater' },
  { value: 'ururgrossmutter', label: 'Ururgroßmutter' },
  { value: 'enkel', label: 'Enkel' },
  { value: 'enkelin', label: 'Enkelin' },
  { value: 'onkel', label: 'Onkel' },
  { value: 'tante', label: 'Tante' },
  { value: 'cousin', label: 'Cousin' },
  { value: 'cousine', label: 'Cousine' },
  { value: 'neffe', label: 'Neffe' },
  { value: 'nichte', label: 'Nichte' },
  { value: 'schwiegervater', label: 'Schwiegervater' },
  { value: 'schwiegermutter', label: 'Schwiegermutter' },
  { value: 'schwager', label: 'Schwager' },
  { value: 'schwaegerin', label: 'Schwägerin' },
  { value: 'haustier', label: 'Haustier' },
  { value: 'sonstige', label: 'Sonstige' },
  { value: 'unbekannt', label: 'Unbekannt – bitte wählen' },
]

export function relationLabel(value: string) {
  return value === 'unbekannt' ? 'Beziehung unbekannt' : (relations.find((r) => r.value === value)?.label ?? value)
}

export function formatDate(iso: string) {
  return new Date(iso).toLocaleString('de-DE', {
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
