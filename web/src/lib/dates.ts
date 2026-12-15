/** The local calendar date of d as YYYY-MM-DD. */
export function localDate(d: Date) {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

/** A YYYY-MM-DD date as local midnight. */
export function parseDate(day: string) {
  const [y = 1970, m = 1, d = 1] = day.split('-').map(Number)
  return new Date(y, m - 1, d)
}

export function addDays(d: Date, n: number) {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate() + n)
}

/** The Monday of the week d falls in, at local midnight. */
export function mondayOf(d: Date) {
  return addDays(d, -((d.getDay() + 6) % 7))
}

/**
 * The years a memory's GEDCOM period stands for, widened where it is vague:
 * "ABT 1940" is 1938 to 1942, "BEF 1950" the ten years before.
 */
export function periodRange(period: string): { from: Date; to: Date } | null {
  const years = (period.match(/\d{3,4}/g) ?? []).map(Number)
  if (years.length === 0) return null
  let first = Math.min(...years)
  let last = Math.max(...years)
  const p = period.trim().toUpperCase()
  if (/^(ABT|CAL|EST) /.test(p)) {
    first -= 2
    last += 2
  } else if (p.startsWith('BEF ')) {
    first -= 10
  } else if (p.startsWith('AFT ')) {
    last += 10
  }
  return { from: new Date(first, 0, 1), to: new Date(last + 1, 0, 1) }
}
