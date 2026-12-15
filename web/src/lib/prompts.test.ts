import { describe, expect, it } from 'vitest'
import type { KnownPerson } from '../api/client'
import { de } from '../i18n/de'
import { pick, prompts } from './prompts'

const person = (name: string, relation: string): KnownPerson => ({
  key: name.toLowerCase(),
  name,
  relation,
  count: 1,
  updatedAt: '',
})

describe('prompts', () => {
  it('asks about known people by how they are related', () => {
    const p = prompts(de, [
      person('Marie', 'partner'),
      person('marie', 'partner'),
      person('', 'grandfather'),
      person('Gertrud', 'great-grandmother'),
      person('Kollege', 'other'),
    ])
    expect(p.personal).toContain('Wie hast du Marie kennengelernt?')
    expect(p.personal).toContain('Was weißt du noch über Gertrud?')
    expect(p.personal.filter((q) => q.includes('Marie'))).toHaveLength(3)
    expect(p.personal.some((q) => q.includes('Kollege'))).toBe(false)
    expect(p.general).toContain('Wie war dein erster Schultag?')
  })

  it('picks another question, half of the time a personal one', () => {
    const p = { personal: ['A'], general: ['B', 'C'] }
    expect(pick(p, undefined, () => 0.1)).toBe('A')
    expect(pick(p, undefined, () => 0.9)).toBe('C')
    expect(pick(p, 'A', () => 0.1)).toBe('B')
    expect(pick({ personal: [], general: ['B'] }, 'B')).toBe('B')
  })

  it('skips answered questions and brings back the one answered longest ago', () => {
    const p = { personal: ['A'], general: ['B', 'C'] }
    const answered = new Map([
      ['A', '2026-12-10T10:00:00Z'],
      ['B', '2026-12-12T10:00:00Z'],
    ])
    expect(pick(p, undefined, () => 0.1, answered)).toBe('C')
    expect(pick(p, undefined, () => 0.9, answered)).toBe('C')
    answered.set('C', '2026-12-14T10:00:00Z')
    expect(pick(p, undefined, () => 0.5, answered)).toBe('A')
    expect(pick(p, 'A', () => 0.5, answered)).toBe('B')
  })
})
