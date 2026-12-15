import { describe, expect, it } from 'vitest'
import { dateHint, onDay } from './dateHint'

// Tuesday, 15 December 2026, 9:00.
const spoken = new Date(2026, 11, 15, 9, 0)
const ymd = (text: string) => {
  const h = dateHint(text, spoken)
  return h && `${h.day.getFullYear()}-${h.day.getMonth() + 1}-${h.day.getDate()} ${h.words}`
}

describe('dateHint', () => {
  it('reads days relative to when the entry was spoken', () => {
    expect(ymd('Gestern habe ich Jürgen getroffen.')).toBe('2026-12-14 Gestern')
    expect(ymd('Vorgestern war Greta krank.')).toBe('2026-12-13 Vorgestern')
    expect(ymd('Yesterday we went to the zoo.')).toBe('2026-12-14 Yesterday')
    expect(ymd('Letzten Dienstag war ich beim Arzt.')).toBe('2026-12-8 Letzten Dienstag')
    expect(ymd('Am Sonntag waren wir im Kino.')).toBe('2026-12-13 Am Sonntag')
    expect(ymd('last Friday was great')).toBe('2026-12-11 last Friday')
  })

  it('reads calendar dates, the last one before when it was spoken', () => {
    expect(ymd('Am 3. Dezember hat es geschneit.')).toBe('2026-12-3 3. Dezember')
    expect(ymd('Am 24. Dezember gab es Geschenke.')).toBe('2025-12-24 24. Dezember')
    expect(ymd('Am 3.12. war Jürgen da.')).toBe('2026-12-3 Am 3.12.')
    expect(ymd('On December 1st we moved.')).toBe('2026-12-1 December 1st')
    expect(ymd('Am 31. Februar')).toBeNull()
  })

  it('takes the first day named and ignores vague words', () => {
    expect(ymd('Gestern … und vorgestern auch.')).toBe('2026-12-14 Gestern')
    expect(ymd('Heute war ein schöner Tag.')).toBeNull()
    expect(ymd('Neulich, letzte Woche, war was.')).toBeNull()
    expect(ymd('Am Dienstag ist Sport.')).toBeNull()
    expect(ymd('Das kostet 3.50 Euro.')).toBeNull()
  })

  it('keeps the time of day when moving', () => {
    const moved = onDay(new Date(2026, 11, 15, 21, 30), new Date(2026, 11, 14))
    expect(moved).toEqual(new Date(2026, 11, 14, 21, 30))
  })
})
