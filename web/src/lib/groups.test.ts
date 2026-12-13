import { describe, expect, it } from 'vitest'
import type { Person } from '../api/client'
import { firstOfGroup, groupsOf, namedPeople, splitPerson, undoSplit } from './groups'

const kids: Person = { mention: 'die Kinder', name: '', relation: 'child' }
const greta: Person = { mention: 'die Kleine', name: 'Greta', relation: 'daughter' }

describe('groups', () => {
  it('splits a person, leaving out names the entry has already', () => {
    const split = splitPerson([greta, kids], 1, [
      { name: 'greta ', relation: 'daughter' },
      { name: ' Max', relation: 'son' },
      { name: '', relation: 'grandmother' },
    ])
    expect(split).toEqual([
      greta,
      { mention: 'die Kinder', name: 'Max', relation: 'son', group: 'die Kinder' },
      { mention: 'die Kinder', name: '', relation: 'grandmother', group: 'die Kinder' },
    ])
    expect(firstOfGroup(split, 1)).toBe(true)
    expect(firstOfGroup(split, 2)).toBe(false)
    expect(undoSplit(split, 'Die  Kinder', kids)).toEqual([greta, kids])
  })

  it('collects the splits for the update', () => {
    const persons: Person[] = [
      { mention: 'die Kinder', name: 'Greta', relation: 'daughter', group: 'die Kinder' },
      greta,
      { mention: 'die Kinder', name: ' ', relation: 'unknown', group: 'die Kinder' },
      { mention: 'Oma und Opa', name: '', relation: 'grandfather', group: 'Oma und Opa' },
      { mention: 'DIE KINDER', name: 'Max', relation: 'son', group: 'DIE KINDER' },
    ]
    expect(groupsOf(persons, new Set(['oma und opa']))).toEqual([
      {
        mention: 'die Kinder',
        members: [
          { name: 'Greta', relation: 'daughter' },
          { name: 'Max', relation: 'son' },
        ],
      },
      { mention: 'Oma und Opa', members: [{ name: '', relation: 'grandfather' }], source: 'split' },
    ])
  })

  it('offers each named known person once', () => {
    expect(
      namedPeople([
        { key: 'papa', name: '', relation: 'father', count: 1, updatedAt: '' },
        { key: 'max', name: 'Max', relation: 'son', count: 1, updatedAt: '' },
        { key: 'die kleine', name: 'Greta', relation: 'daughter', count: 1, updatedAt: '' },
        { key: 'greta', name: 'Greta', relation: 'niece', count: 1, updatedAt: '' },
      ]),
    ).toEqual([
      { name: 'Greta', relation: 'daughter' },
      { name: 'Max', relation: 'son' },
    ])
  })
})
