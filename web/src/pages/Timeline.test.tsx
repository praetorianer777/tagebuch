import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Entry } from '../api/client'
import { I18nProvider } from '../i18n'
import { ageAt, agesIn, items, timeline } from '../lib/timeline'
import { Timeline } from './Timeline'

function memory(id: number, period: string, title: string): Entry {
  return {
    id,
    userId: 1,
    author: 'Oma Hilde',
    shared: true,
    recordedAt: `2026-12-${String(10 + id).padStart(2, '0')}T12:00:00Z`,
    spokenAt: '2026-12-10T12:00:00Z',
    createdAt: '2026-12-10T12:00:00Z',
    updatedAt: '2026-12-10T12:00:00Z',
    status: 'confirmed',
    error: '',
    audioMime: 'audio/webm',
    durationSeconds: 60,
    transcript: '',
    prompt: '',
    title,
    text: '',
    mood: 'positive',
    family: true,
    suggestedMood: 'positive',
    suggestedFamily: true,
    confirmedAt: '2026-12-10T12:00:00Z',
    persons: [],
    kind: 'memory',
    period,
    places: [],
    topics: [],
    photos: [],
    suggestedKind: 'memory',
    suggestedPeriod: period,
    suggestedPlaces: [],
    suggestedTopics: [],
    suggestedPersons: null,
  }
}

const entries = [
  memory(1, 'ABT 1985', 'Der erste Schultag'),
  memory(2, '', 'Ein Sommer am See'),
  memory(3, 'BET 1962 AND 1964', 'Der Umzug nach Bremen'),
  memory(4, '1981', 'Das Fahrrad'),
  memory(5, 'MAY 1960', 'Die Hochzeit'),
]

describe('timeline', () => {
  it('orders memories by the years they name and groups them by decade', () => {
    const d = timeline(entries)
    expect(d.map((x) => x.decade)).toEqual([1960, 1980, null])
    expect(d[0]?.entries.map((e) => e.title)).toEqual(['Die Hochzeit', 'Der Umzug nach Bremen'])
    expect(d[1]?.entries.map((e) => e.title)).toEqual(['Das Fahrrad', 'Der erste Schultag'])
    expect(d[2]?.entries.map((e) => e.title)).toEqual(['Ein Sommer am See'])
  })
  it('keeps an approximate year in the decade it names', () => {
    expect(timeline([memory(1, 'ABT 1940', 'x')])[0]?.decade).toBe(1940)
  })
  it('places diary years among the memories, also in decades without one', () => {
    const d = timeline(entries, [
      { year: 2026, entries: 3 },
      { year: 1981, entries: 1 },
      { year: 1980, entries: 2 },
    ])
    expect(d.map((x) => x.decade)).toEqual([1960, 1980, 2020, null])
    expect(items(d[1] as (typeof d)[number]).map((i) => (i.kind === 'diary' ? i.year : i.entry.title))).toEqual([
      1980,
      'Das Fahrrad',
      1981,
      'Der erste Schultag',
    ])
    expect(items(d[2] as (typeof d)[number])).toEqual([{ kind: 'diary', year: 2026, entries: 3 }])
  })
  it('tells the age in the year a memory names', () => {
    expect(ageAt('MAY 1960', 1950)).toEqual({ age: 10, approx: false })
    expect(ageAt('ABT 1960', 1950)).toEqual({ age: 10, approx: true })
    expect(ageAt('BET 1962 AND 1964', 1950)).toEqual({ age: 12, approx: true })
    expect(ageAt('1940', 1950)).toBeNull()
    expect(ageAt('', 1950)).toBeNull()
    expect(ageAt('1960', undefined)).toBeNull()
    expect(agesIn(1960, 1950)).toEqual([10, 19])
    expect(agesIn(1950, 1955)).toEqual([0, 4])
    expect(agesIn(1940, 1955)).toBeNull()
  })
})

describe('Timeline', () => {
  let urls: string[]
  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('tagebuch.language', 'en')
    urls = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        urls.push(url)
        const body = url.startsWith('/api/me/gotree')
          ? { configured: true, person: { id: 4, name: 'Hilde', birthYear: 1950 } }
          : url.startsWith('/api/me/years')
            ? [{ year: 2026, entries: 3 }]
            : url.startsWith('/api/members')
              ? [{ id: 1, displayName: 'Oma Hilde', birthYear: 1930 }]
              : entries
        return new Response(JSON.stringify(body), { status: 200 })
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  function renderAt(path: string) {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    return render(
      <QueryClientProvider client={qc}>
        <I18nProvider>
          <MemoryRouter initialEntries={[path]}>
            <Timeline />
          </MemoryRouter>
        </I18nProvider>
      </QueryClientProvider>,
    )
  }

  it('shows the own confirmed memories by decade', async () => {
    renderAt('/timeline')
    const sixties = await screen.findByRole('region', { name: '1960s' })
    expect(
      within(sixties)
        .getAllByRole('heading', { level: 3 })
        .map((h) => h.textContent),
    ).toEqual(['Die Hochzeit', 'Der Umzug nach Bremen'])
    expect(screen.getByRole('region', { name: 'Without a year' })).toBeInTheDocument()
    const list = urls.find((u) => u.startsWith('/api/entries')) ?? ''
    expect(list).toContain('status=confirmed')
    expect(list).toContain('kind=memory')
    expect(screen.queryByText('Oma Hilde ·', { exact: false })).not.toBeInTheDocument()
  })

  it('shows the family memories with their authors', async () => {
    renderAt('/timeline?scope=family')
    expect(await screen.findAllByText('Oma Hilde ·', { exact: false })).toHaveLength(5)
    expect(urls.find((u) => u.startsWith('/api/entries'))).toContain('scope=family')
    expect(urls.some((u) => u.startsWith('/api/me/years'))).toBe(false)
    expect(screen.getByRole('link', { name: 'Timeline' })).toHaveAttribute('aria-current', 'page')
  })

  it('tells the own age from the GoTree birth year and counts diary entries per year', async () => {
    renderAt('/timeline')
    expect(await screen.findByText('You were 10 to 19')).toBeInTheDocument()
    const sixties = screen.getByRole('region', { name: '1960s' })
    expect(within(sixties).getByText('You were 10')).toBeInTheDocument()
    expect(within(sixties).getByText('You were about 12')).toBeInTheDocument()
    expect(
      within(await screen.findByRole('region', { name: '2020s' })).getByText('2026: 3 diary entries recorded'),
    ).toBeInTheDocument()
  })

  it('tells how old the author was in family memories', async () => {
    renderAt('/timeline?scope=family')
    expect(await screen.findByText('Oma Hilde was 30')).toBeInTheDocument()
    expect(screen.queryByText(/You were/)).not.toBeInTheDocument()
  })
})
