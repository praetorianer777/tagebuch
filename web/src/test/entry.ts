import type { Entry, Person } from '../api/client'

/** A confirmed diary entry with the given persons; id 1–9 sets the month of 2026. */
export function entry(id: number, over: Partial<Entry> & { persons: Person[] }): Entry {
  return {
    id,
    userId: 1,
    author: 'Anna',
    shared: false,
    recordedAt: `2026-0${id}-10T12:00:00Z`,
    spokenAt: '2026-01-10T12:00:00Z',
    createdAt: '2026-01-10T12:00:00Z',
    updatedAt: '2026-01-10T12:00:00Z',
    status: 'confirmed',
    error: '',
    audioMime: 'audio/webm',
    durationSeconds: 60,
    transcript: '',
    prompt: '',
    title: `Eintrag ${id}`,
    text: '',
    mood: 'positive',
    family: false,
    suggestedMood: 'positive',
    suggestedFamily: false,
    confirmedAt: '2026-01-10T12:00:00Z',
    kind: 'diary',
    period: '',
    places: [],
    topics: [],
    photos: [],
    suggestedKind: 'diary',
    suggestedPeriod: '',
    suggestedPlaces: [],
    suggestedTopics: [],
    suggestedPersons: null,
    ...over,
  }
}
