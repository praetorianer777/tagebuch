/**
 * Finds the day an entry is about from words such as "gestern", "letzten
 * Montag" or "am 3. Dezember", counted from when it was spoken. Only words
 * that name one day count: "neulich" or "letzte Woche" do not. The first
 * such word in the text wins, as an entry usually starts with when it
 * happened.
 */

export interface DateHint {
  /** The words as they stand in the text. */
  words: string
  /** Local midnight of the day they name. */
  day: Date
}

const weekdays: Record<string, number> = {
  sonntag: 0,
  montag: 1,
  dienstag: 2,
  mittwoch: 3,
  donnerstag: 4,
  freitag: 5,
  samstag: 6,
  sonnabend: 6,
  sunday: 0,
  monday: 1,
  tuesday: 2,
  wednesday: 3,
  thursday: 4,
  friday: 5,
  saturday: 6,
}

const months: Record<string, number> = {
  januar: 0,
  jänner: 0,
  februar: 1,
  märz: 2,
  april: 3,
  mai: 4,
  juni: 5,
  juli: 6,
  august: 7,
  september: 8,
  oktober: 9,
  november: 10,
  dezember: 11,
  january: 0,
  february: 1,
  march: 2,
  may: 4,
  june: 5,
  july: 6,
  october: 9,
  december: 11,
}

/** The regular expressions only match keys of table, so the fallback never applies. */
const lookup = (table: Record<string, number>, word = '') => table[word.toLowerCase()] ?? 0

const day = (d: Date, offset = 0) => new Date(d.getFullYear(), d.getMonth(), d.getDate() + offset)

const weekday = Object.keys(weekdays).join('|')
const month = Object.keys(months).join('|')

const patterns: { re: RegExp; day: (m: RegExpExecArray, spoken: Date) => Date | null }[] = [
  { re: /\b(vorgestern|day before yesterday)\b/i, day: (_, s) => day(s, -2) },
  { re: /\b(gestern|yesterday|last night)\b/i, day: (_, s) => day(s, -1) },
  {
    // "letzten Montag", "vergangenen Freitag", "last Monday": the one before today.
    re: new RegExp(`\\b(?:letzten|vergangenen|last)\\s+(${weekday})\\b`, 'i'),
    day: (m, s) => {
      const back = (s.getDay() - lookup(weekdays, m[1]) + 7) % 7 || 7
      return day(s, -back)
    },
  },
  {
    // "am Montag", "on Monday": the last one, but not today.
    re: new RegExp(`\\b(?:am|on)\\s+(${weekday})\\b`, 'i'),
    day: (m, s) => {
      const back = (s.getDay() - lookup(weekdays, m[1]) + 7) % 7
      return back === 0 ? null : day(s, -back)
    },
  },
  {
    // "am 3. Dezember", "3. Dezember 2025", "on 3 December".
    re: new RegExp(`\\b(\\d{1,2})\\.?\\s+(${month})(?:\\s+(\\d{4}))?\\b`, 'i'),
    day: (m, s) => calendar(s, Number(m[1]), lookup(months, m[2]), m[3]),
  },
  {
    // "December 3".
    re: new RegExp(`\\b(${month})\\s+(\\d{1,2})(?:st|nd|rd|th)?\\b(?:,?\\s+(\\d{4}))?`, 'i'),
    day: (m, s) => calendar(s, Number(m[2]), lookup(months, m[1]), m[3]),
  },
  {
    // "am 3.12." or "am 3.12.2025"; the "am" keeps out decimals and times.
    re: /\bam\s+(\d{1,2})\.(\d{1,2})\.(\d{4})?/i,
    day: (m, s) => calendar(s, Number(m[1]), Number(m[2]) - 1, m[3]),
  },
]

/** The date without a year is the last one up to the day it was spoken. */
function calendar(spoken: Date, date: number, monthIndex: number, year?: string): Date | null {
  const y = year ? Number(year) : spoken.getFullYear()
  let d = new Date(y, monthIndex, date)
  if (d.getMonth() !== monthIndex || d.getDate() !== date) return null
  if (!year && d > day(spoken)) d = new Date(y - 1, monthIndex, date)
  return d
}

export function dateHint(text: string, spokenAt: Date): DateHint | null {
  let best: (DateHint & { at: number }) | null = null
  for (const p of patterns) {
    const m = p.re.exec(text)
    if (!m || (best && m.index >= best.at)) continue
    const d = p.day(m, spokenAt)
    if (d) best = { words: m[0], day: d, at: m.index }
  }
  return best && { words: best.words, day: best.day }
}

/** The day of hint at the time of day of at, so that a moved entry keeps its hour. */
export function onDay(at: Date, target: Date) {
  return new Date(target.getFullYear(), target.getMonth(), target.getDate(), at.getHours(), at.getMinutes())
}
