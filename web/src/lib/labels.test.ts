import { describe, expect, it } from 'vitest'
import { de } from '../i18n/de'
import { en } from '../i18n/en'
import { formatDuration, moodOf, moods, relations } from './labels'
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
