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
