import { describe, expect, it } from 'vitest'
import { formatDuration, moodOf } from './labels'
import { extensionFor } from './uploads'

describe('labels', () => {
  it('formats durations as m:ss', () => {
    expect(formatDuration(0)).toBe('0:00')
    expect(formatDuration(65.4)).toBe('1:05')
    expect(formatDuration(600)).toBe('10:00')
  })

  it('knows the moods GoTree uses', () => {
    expect(moodOf('positive')?.label).toBe('Positiv')
    expect(moodOf('')).toBeUndefined()
  })

  it('names uploads after the recorder format', () => {
    expect(extensionFor('audio/webm;codecs=opus')).toBe('webm')
    expect(extensionFor('audio/mp4')).toBe('m4a')
    expect(extensionFor('audio/mpeg')).toBe('mp3')
  })
})
