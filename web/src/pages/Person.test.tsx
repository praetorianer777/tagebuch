import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Entry, Person as EntryPerson, User } from '../api/client'
import { I18nProvider } from '../i18n'
import { MeContext } from '../lib/me'
import { Person } from './Person'

const me: User = { id: 1, username: 'anna', displayName: 'Anna', isAdmin: false, createdAt: '', entries: 0 }

function entry(id: number, over: Partial<Entry> & { persons: EntryPerson[] }): Entry {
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

const paul = { mention: 'Paul', name: 'Paul', relation: 'son' }
const greta = { mention: 'Greta', name: 'Greta', relation: 'daughter' }
const own = [
  entry(3, { persons: [paul, greta], places: ['Bremen'], mood: 'negative' }),
  entry(2, { persons: [paul, greta], places: ['Bremen'] }),
  entry(1, { persons: [paul], kind: 'memory', period: 'ABT 1995', title: 'Pauls erster Schultag' }),
]
const omas = entry(4, { userId: 2, author: 'Oma', shared: true, persons: [paul], title: 'Paul bei Oma' })

function Where() {
  const l = useLocation()
  return <output data-testid="where">{l.pathname + l.search}</output>
}

describe('Person', () => {
  let requests: { method: string; path: string; body?: unknown }[]
  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('tagebuch.language', 'en')
    requests = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (path: string, init?: RequestInit) => {
        const method = init?.method ?? 'GET'
        requests.push({ method, path, body: init?.body ? JSON.parse(String(init.body)) : undefined })
        let body: unknown = []
        if (method === 'PUT') body = { changed: 3 }
        else if (path.startsWith('/api/members')) body = [{ id: 7, displayName: 'Paul' }]
        else if (path.includes('scope=family')) body = [omas, own[0]]
        else if (path.startsWith('/api/entries')) body = own
        return new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } })
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  function renderAt(path: string) {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    return render(
      <QueryClientProvider client={qc}>
        <I18nProvider>
          <MeContext.Provider value={me}>
            <MemoryRouter initialEntries={[path]}>
              <Routes>
                <Route path="/person" element={<Person />} />
              </Routes>
              <Where />
            </MemoryRouter>
          </MeContext.Provider>
        </I18nProvider>
      </QueryClientProvider>,
    )
  }

  it('gathers what the entries say about the person', async () => {
    renderAt('/person?name=Paul&relation=son')
    expect(await screen.findByRole('heading', { level: 1, name: 'Paul' })).toBeInTheDocument()
    expect(requests[0]?.path).toBe('/api/entries?status=confirmed&person=Paul&relation=son')
    expect(await screen.findByText('3 entries, from 10 Jan 2026 to 10 Mar 2026')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Greta · 2' })).toHaveAttribute(
      'href',
      '/person?name=Greta&relation=daughter',
    )
    expect(screen.getByRole('link', { name: 'Bremen · 2' })).toBeInTheDocument()
    expect(screen.getByText('Positive · 2')).toBeInTheDocument()
    // The newest entry is negative, but the order is always positive, neutral, negative.
    expect(screen.getAllByText(/^(Positive|Neutral|Negative) · \d+$/).map((e) => e.textContent)).toEqual([
      'Positive · 2',
      'Negative · 1',
    ])
    expect(
      within(screen.getByRole('region', { name: 'Memories' })).getByText('Pauls erster Schultag'),
    ).toBeInTheDocument()
    expect(within(screen.getByRole('region', { name: 'Diary' })).getAllByRole('heading', { level: 3 })).toHaveLength(2)
    const shared = await screen.findByRole('region', { name: 'What the family tells about Paul' })
    expect(within(shared).getByText('Paul bei Oma')).toBeInTheDocument()
    expect(within(shared).queryByText('Eintrag 3')).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Tell about Paul' }).getAttribute('href')).toMatch(/^\/\?prompt=/)
    expect(await screen.findByRole('link', { name: 'Ask Paul a question' })).toHaveAttribute('href', '/questions?to=7')
  })

  it('corrects the person in all entries and opens the corrected page', async () => {
    renderAt('/person?name=Paul&relation=son')
    fireEvent.click(await screen.findByText('Correct name or relation'))
    const apply = screen.getByRole('button', { name: 'Change in all entries' })
    expect(apply).toBeDisabled()
    fireEvent.change(screen.getByRole('textbox', { name: 'Name' }), { target: { value: ' Paulchen ' } })
    fireEvent.click(apply)
    await waitFor(() => expect(screen.getByTestId('where')).toHaveTextContent('/person?name=Paulchen&relation=son'))
    expect(requests.find((r) => r.method === 'PUT')).toEqual({
      method: 'PUT',
      path: '/api/persons',
      body: { name: 'Paul', relation: 'son', newName: 'Paulchen', newRelation: 'son' },
    })
    expect(await screen.findByText('Changed in 3 entries.')).toBeInTheDocument()
  })

  it('shows the family view without correcting or telling', async () => {
    renderAt('/person?name=Paul&relation=son&scope=family')
    expect(await screen.findByText('Paul bei Oma')).toBeInTheDocument()
    expect(requests[0]?.path).toBe('/api/entries?scope=family&person=Paul&relation=son')
    expect(screen.queryByText('Correct name or relation')).not.toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Tell about Paul' })).not.toBeInTheDocument()
    expect(screen.queryByRole('region', { name: /What the family tells/ })).not.toBeInTheDocument()
  })

  it('does not keep the previous person in the correction form', async () => {
    renderAt('/person?name=Paul&relation=son')
    fireEvent.click(await screen.findByRole('link', { name: 'Greta · 2' }))
    expect(await screen.findByRole('heading', { level: 1, name: 'Greta' })).toBeInTheDocument()
    fireEvent.click(await screen.findByText('Correct name or relation'))
    expect(screen.getByRole('textbox', { name: 'Name' })).toHaveValue('Greta')
    // Paul's entries are cached, so the page does not pass through loading.
    fireEvent.click(screen.getByRole('link', { name: 'Paul · 3' }))
    expect(await screen.findByRole('heading', { level: 1, name: 'Paul' })).toBeInTheDocument()
    fireEvent.click(screen.getByText('Correct name or relation'))
    expect(screen.getByRole('textbox', { name: 'Name' })).toHaveValue('Paul')
    expect(screen.getByRole('combobox', { name: 'Relation' })).toHaveValue('son')
  })
})
