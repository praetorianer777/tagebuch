import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Entry, EntryInput } from '../api/client'
import { I18nProvider } from '../i18n'
import { MeContext } from '../lib/me'
import { EntryPage } from './EntryPage'

const memory: Entry = {
  id: 7,
  userId: 1,
  author: 'Oma Hilde',
  shared: false,
  recordedAt: '2026-12-11T12:42:05Z',
  createdAt: '2026-12-11T12:42:10Z',
  updatedAt: '2026-12-11T12:43:00Z',
  status: 'review',
  error: '',
  audioMime: 'audio/webm',
  durationSeconds: 75,
  transcript: 'Als Kind in Breslau …',
  title: 'Kindheit in Breslau',
  text: 'Als Kind in Breslau …',
  mood: 'positive',
  family: true,
  suggestedMood: 'positive',
  suggestedFamily: true,
  confirmedAt: null,
  persons: [],
  kind: 'memory',
  period: 'ABT 1940',
  places: ['Breslau'],
  topics: ['children', 'family', 'history'],
  suggestedKind: 'memory',
  suggestedPeriod: 'ABT 1940',
  suggestedPlaces: ['Breslau'],
  suggestedTopics: ['children', 'family', 'history'],
  suggestedPersons: null,
}

const me = { id: 1, username: 'oma', displayName: 'Oma Hilde', isAdmin: false, createdAt: '', entries: 1 }

function renderEntry(entry: Entry) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const wrapper = ({ children }: { children: ReactNode }) => (
    <I18nProvider>
      <QueryClientProvider client={qc}>
        <MeContext.Provider value={me}>
          <MemoryRouter initialEntries={[`/entry/${entry.id}`]}>{children}</MemoryRouter>
        </MeContext.Provider>
      </QueryClientProvider>
    </I18nProvider>
  )
  return render(
    <Routes>
      <Route path="/entry/:id" element={<EntryPage />} />
    </Routes>,
    { wrapper },
  )
}

describe('EntryPage', () => {
  let sent: EntryInput[]
  let current: Entry
  beforeEach(() => {
    localStorage.clear()
    sent = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (path: string, init?: RequestInit) => {
        if (init?.method === 'PUT') {
          const input = JSON.parse(String(init.body)) as EntryInput
          sent.push(input)
          current = { ...current, ...input, updatedAt: `${current.updatedAt}+` }
        }
        const body = path === `/api/entries/${current.id}` ? current : []
        return new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } })
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  it('edits kind, period, places and topics', async () => {
    current = memory
    renderEntry(memory)
    const memoryButton = await screen.findByRole('button', { name: 'Memory' })
    expect(memoryButton).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByText('Reads as: about 1940')).toBeInTheDocument()
    expect(screen.queryByText(/Suggestion: Diary/)).toBeNull()

    const period = screen.getByRole('textbox', { name: /When did it happen/ })
    fireEvent.change(period, { target: { value: 'BET 1960 AND 1969' } })
    expect(screen.getByText('Reads as: 1960–1969')).toBeInTheDocument()
    expect(screen.getByText(/Suggestion: about 1940/)).toBeInTheDocument()
    fireEvent.change(period, { target: { value: '1960-1969' } })
    expect(screen.getByText(/Not understood yet/)).toBeInTheDocument()
    fireEvent.change(period, { target: { value: 'bet 1960 and 1969' } })

    // Three topics are the most, so the others are disabled until one is taken off.
    expect(screen.getByRole('button', { name: 'Work' })).toBeDisabled()
    fireEvent.click(screen.getByRole('button', { name: 'Children' }))
    expect(screen.getByRole('button', { name: 'Children' })).toHaveAttribute('aria-pressed', 'false')
    fireEvent.click(screen.getByRole('button', { name: 'Travel' }))
    expect(screen.getByText(/Suggestion: Children, Family life, History/)).toBeInTheDocument()

    const newPlace = screen.getByRole('textbox', { name: 'New place' })
    fireEvent.change(newPlace, { target: { value: '  Riesen  gebirge ' } })
    fireEvent.keyDown(newPlace, { key: 'Enter' })
    expect(newPlace).toHaveValue('')
    fireEvent.change(newPlace, { target: { value: 'breslau' } })
    fireEvent.keyDown(newPlace, { key: 'Enter' })
    fireEvent.click(screen.getByRole('button', { name: 'Remove Breslau' }))
    expect(screen.getByText('Riesen gebirge')).toBeInTheDocument()
    expect(screen.getByText(/Suggestion: Breslau/)).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(sent).toHaveLength(1))
    expect(sent[0]).toMatchObject({
      kind: 'memory',
      period: 'bet 1960 and 1969',
      places: ['Riesen gebirge'],
      topics: ['family', 'travel', 'history'],
    })
  })

  it('hides the period for diary entries and shows the suggested kind', async () => {
    current = memory
    renderEntry(memory)
    fireEvent.click(await screen.findByRole('button', { name: 'Diary' }))
    expect(screen.queryByRole('textbox', { name: /When did it happen/ })).toBeNull()
    expect(screen.getByText(/Suggestion: Memory/)).toBeInTheDocument()
  })

  it('links the places of a confirmed entry to the journal', async () => {
    current = { ...memory, status: 'confirmed' }
    renderEntry(current)
    expect(await screen.findByRole('link', { name: 'Breslau' })).toHaveAttribute('href', '/journal?place=Breslau')
    fireEvent.click(screen.getByRole('button', { name: 'Children' }))
    expect(screen.queryByRole('link', { name: 'Breslau' })).toBeNull()
  })
})
