import type { Entry, YearCount } from '../api/client'

export interface Decade {
  /** The first year of the decade, or null for memories without a year. */
  decade: number | null
  entries: Entry[]
  /** Diary entries recorded per year of the decade. */
  diary: YearCount[]
}

/** One row of a decade: a memory, or how many diary entries a year has. */
export type Item = { kind: 'memory'; entry: Entry } | { kind: 'diary'; year: number; entries: number }

/** The years a GEDCOM period names, as written: "ABT 1940" is 1940, not the wider range of periodRange. */
function years(period: string): [number, number] | null {
  const ys = (period.match(/\d{3,4}/g) ?? []).map(Number)
  return ys.length === 0 ? null : [Math.min(...ys), Math.max(...ys)]
}

const decadeOf = (year: number) => Math.floor(year / 10) * 10

/**
 * Memories in the order of the years they tell about, grouped by decade;
 * those without a year come last. Diary years open their decade too, so a
 * decade told only by the diary is not missing.
 */
export function timeline(entries: Entry[], diary: YearCount[] = []): Decade[] {
  const dated = entries
    .map((e) => ({ e, y: years(e.period) }))
    .filter((x): x is { e: Entry; y: [number, number] } => x.y !== null)
    .sort((a, b) => a.y[0] - b.y[0] || a.y[1] - b.y[1] || a.e.recordedAt.localeCompare(b.e.recordedAt))
  const byDecade = new Map<number, Decade>()
  const decade = (year: number) => {
    const d = decadeOf(year)
    let found = byDecade.get(d)
    if (!found) {
      found = { decade: d, entries: [], diary: [] }
      byDecade.set(d, found)
    }
    return found
  }
  for (const { e, y } of dated) decade(y[0]).entries.push(e)
  for (const y of diary) if (y.entries > 0) decade(y.year).diary.push(y)
  const out = [...byDecade.values()].sort((a, b) => (a.decade ?? 0) - (b.decade ?? 0))
  const undated = entries.filter((e) => years(e.period) === null)
  if (undated.length > 0) out.push({ decade: null, entries: undated, diary: [] })
  return out
}

/** The rows of a decade by year; a diary year follows the memories of that year. */
export function items(d: Decade): Item[] {
  const out: Item[] = []
  const diary = [...d.diary].sort((a, b) => a.year - b.year)
  for (const entry of d.entries) {
    const y = years(entry.period)?.[0] ?? Number.NEGATIVE_INFINITY
    while (diary.length > 0 && (diary[0]?.year ?? 0) < y) {
      const next = diary.shift()
      if (next) out.push({ kind: 'diary', year: next.year, entries: next.entries })
    }
    out.push({ kind: 'memory', entry })
  }
  for (const next of diary) out.push({ kind: 'diary', year: next.year, entries: next.entries })
  return out
}

/**
 * How old someone born in born was in the year a memory tells about;
 * approx when the memory only names a rough time. Null when the year or
 * the birth year is unknown, or the memory is from before the birth.
 */
export function ageAt(period: string, born: number | undefined): { age: number; approx: boolean } | null {
  const y = years(period)
  if (!y || !born) return null
  const age = y[0] - born
  if (age < 0) return null
  return { age, approx: y[0] !== y[1] || /\b(ABT|EST|CAL|BEF|AFT|BET|FROM)\b/.test(period) }
}

/** The ages someone born in born had during a decade; null when they were not born before its end. */
export function agesIn(decade: number, born: number | undefined): [number, number] | null {
  if (!born || born > decade + 9) return null
  return [Math.max(0, decade - born), decade + 9 - born]
}
