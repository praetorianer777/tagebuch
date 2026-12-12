import { describe, expect, it } from 'vitest'
import { de } from '../i18n/de'
import { en } from '../i18n/en'
import { formatDuration, formatPeriod, moodOf, moods, relations, topics } from './labels'
import { extensionFor } from './uploads'

describe('labels', () => {
  it('has every relation and mood in both languages', () => {
    for (const r of relations) {
      expect(en.relations[r], r).toBeTruthy()
      expect(de.relations[r], r).toBeTruthy()
    }
    for (const m of moods) {
      expect(en.moods[m.value]).toBeTruthy()
      expect(de.moods[m.value]).toBeTruthy()
    }
    for (const topic of topics) {
      expect(en.topics[topic], topic).toBeTruthy()
      expect(de.topics[topic], topic).toBeTruthy()
    }
  })

  it('reads GEDCOM periods in English', () => {
    const en = (p: string) => formatPeriod(p, 'en-GB')
    expect(en('')).toBe('')
    expect(en('1944')).toBe('1944')
    expect(en('ABT 1940')).toBe('about 1940')
    expect(en('abt  1940')).toBe('about 1940')
    expect(en('CAL 1940')).toBe('about 1940')
    expect(en('EST 1940')).toBe('about 1940')
    expect(en('BEF 1950')).toBe('before 1950')
    expect(en('AFT 1950')).toBe('after 1950')
    expect(en('BET 1960 AND 1969')).toBe('1960–1969')
    expect(en('FROM 1950 TO 1990')).toBe('from 1950 to 1990')
    expect(en('FROM 1950')).toBe('from 1950')
    expect(en('TO 1950')).toBe('until 1950')
    expect(en('MAY 1985')).toBe('May 1985')
    expect(en('12 MAY 1985')).toBe('12 May 1985')
    expect(en('BET MAY 1960 AND 1969')).toBe('May 1960 – 1969')
    expect(en('850')).toBe('850')
  })

  it('reads GEDCOM periods in German', () => {
    const de = (p: string) => formatPeriod(p, 'de-DE')
    expect(de('ABT 1940')).toBe('um 1940')
    expect(de('BET 1960 AND 1969')).toBe('1960–1969')
    expect(de('MAY 1985')).toBe('Mai 1985')
    expect(de('12 MAY 1985')).toBe('12. Mai 1985')
    expect(de('BEF 1950')).toBe('vor 1950')
    expect(de('AFT 1950')).toBe('nach 1950')
    expect(de('FROM 1950 TO 1990')).toBe('von 1950 bis 1990')
  })

  it('rejects what is not a GEDCOM date', () => {
    for (const p of ['1960-1969', 'around 1940', 'BET 1960', '31 FEB 1985', 'MAI 1985', '0', 'ABT', '1 2 MAY 1985']) {
      expect(formatPeriod(p, 'en-GB'), p).toBeNull()
    }
  })

  it('formats durations as m:ss', () => {
    expect(formatDuration(0)).toBe('0:00')
    expect(formatDuration(65.4)).toBe('1:05')
    expect(formatDuration(600)).toBe('10:00')
  })

  it('knows the moods GoTree uses', () => {
    expect(moodOf('positive')?.value).toBe('positive')
    expect(moodOf('')).toBeUndefined()
  })

  it('names uploads after the recorder format', () => {
    expect(extensionFor('audio/webm;codecs=opus')).toBe('webm')
    expect(extensionFor('audio/mp4')).toBe('m4a')
    expect(extensionFor('audio/mpeg')).toBe('mp3')
    // What Safari reports for its recordings and for picked Voice Memos.
    expect(extensionFor('audio/mp4;codecs=mp4a.40.2')).toBe('m4a')
    expect(extensionFor('audio/x-m4a')).toBe('m4a')
    expect(extensionFor('')).toBe('bin')
  })
})
