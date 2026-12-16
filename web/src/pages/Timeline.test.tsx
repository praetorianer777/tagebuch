import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Entry } from '../api/client'
import { I18nProvider } from '../i18n'
import { timeline } from '../lib/timeline'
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
        return new Response(JSON.stringify(entries), { status: 200 })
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
    expect(urls[0]).toContain('status=confirmed')
    expect(urls[0]).toContain('kind=memory')
    expect(screen.queryByText('Oma Hilde ·', { exact: false })).not.toBeInTheDocument()
  })

  it('shows the family memories with their authors', async () => {
    renderAt('/timeline?scope=family')
    expect(await screen.findAllByText('Oma Hilde ·', { exact: false })).toHaveLength(5)
    expect(urls[0]).toContain('scope=family')
    expect(screen.getByRole('link', { name: 'Timeline' })).toHaveAttribute('aria-current', 'page')
  })
})
