import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import type { ReactNode } from 'react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Entry, KnownPerson } from '../api/client'
import { I18nProvider } from '../i18n'
import { MeContext } from '../lib/me'
import { Record } from './Record'

vi.mock('../lib/uploads', () => ({
  addPending: vi.fn(),
  flushPending: vi.fn(async () => ({ uploaded: 0, left: 0 })),
  listPending: vi.fn(async () => []),
  UPLOADS_CHANGED: 'uploads-changed',
}))

const me = { id: 1, username: 'theo', displayName: 'Theo', isAdmin: false, createdAt: '', entries: 0 }
const marie: KnownPerson = { key: 'marie', name: 'Marie', relation: 'partner', count: 2, updatedAt: '' }
const lastYear = {
  id: 3,
  status: 'confirmed',
  title: 'Marie ist umgezogen',
  text: 'Heute haben wir es erfahren.',
  recordedAt: '2025-12-15T09:00:00Z',
  spokenAt: '2025-12-15T09:00:00Z',
  mood: 'positive',
  topics: [],
  persons: [],
  places: [],
  kind: 'diary',
  period: '',
} as unknown as Entry

function renderRecord() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const wrapper = ({ children }: { children: ReactNode }) => (
    <I18nProvider>
      <QueryClientProvider client={qc}>
        <MeContext.Provider value={me}>
          <MemoryRouter>{children}</MemoryRouter>
        </MeContext.Provider>
      </QueryClientProvider>
    </I18nProvider>
  )
  return render(<Record />, { wrapper })
}

describe('Record', () => {
  let requested: string[]
  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('tagebuch.language', 'en')
    requested = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (path: string) => {
        requested.push(path)
        const body = path.startsWith('/api/me/people')
          ? [marie]
          : path.startsWith('/api/entries/on-this-day')
            ? [lastYear]
            : []
        return new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } })
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  it('shows entries from this day in earlier years', async () => {
    renderRecord()
    expect(await screen.findByText('Marie ist umgezogen')).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: /years? ago/ })).toBeInTheDocument()
    expect(requested.some((p) => /on-this-day\?day=\d\d-\d\d&year=\d{4}&offset=-?\d+/.test(p))).toBe(true)
  })

  it('suggests a question and makes it the heading when answered', async () => {
    renderRecord()
    expect(screen.getByRole('heading', { name: 'What happened today?' })).toBeInTheDocument()
    expect(await screen.findByText(/No idea what to say/)).toBeInTheDocument()
    let question = ''
    for (let i = 0; i < 30 && !question.includes('Marie'); i++) {
      fireEvent.click(screen.getByRole('button', { name: 'Another question' }))
      question = screen.getByText(/No idea what to say/).nextElementSibling?.textContent ?? ''
    }
    expect(question).toContain('Marie')
    fireEvent.click(screen.getByRole('button', { name: 'Answer this question' }))
    expect(screen.getByRole('heading', { name: question })).toBeInTheDocument()
    expect(screen.getByText('You are answering:')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Without a question' }))
    expect(screen.getByRole('heading', { name: 'What happened today?' })).toBeInTheDocument()
  })
})
