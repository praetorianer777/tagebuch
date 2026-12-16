import type { Entry } from '../api/client'

export interface Decade {
  /** The first year of the decade, or null for memories without a year. */
  decade: number | null
  entries: Entry[]
}

/** The years a GEDCOM period names, as written: "ABT 1940" is 1940, not the wider range of periodRange. */
function years(period: string): [number, number] | null {
  const ys = (period.match(/\d{3,4}/g) ?? []).map(Number)
  return ys.length === 0 ? null : [Math.min(...ys), Math.max(...ys)]
}

/** Memories in the order of the years they tell about, grouped by decade; those without a year come last. */
export function timeline(entries: Entry[]): Decade[] {
  const dated = entries
    .map((e) => ({ e, y: years(e.period) }))
    .filter((x): x is { e: Entry; y: [number, number] } => x.y !== null)
    .sort((a, b) => a.y[0] - b.y[0] || a.y[1] - b.y[1] || a.e.recordedAt.localeCompare(b.e.recordedAt))
  const out: Decade[] = []
  for (const { e, y } of dated) {
    const decade = Math.floor(y[0] / 10) * 10
    const last = out.at(-1)
    if (last?.decade === decade) last.entries.push(e)
    else out.push({ decade, entries: [e] })
  }
  const undated = entries.filter((e) => years(e.period) === null)
  if (undated.length > 0) out.push({ decade: null, entries: undated })
  return out
}
