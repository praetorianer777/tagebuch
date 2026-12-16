import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import type { ReactNode } from 'react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Entry, KnownPerson, Questions } from '../api/client'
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

const asked: Questions = {
  received: [
    {
      id: 4,
      from: { id: 2, displayName: 'Oma Hilde' },
      to: { id: 1, displayName: 'Theo' },
      text: 'Wie war dein erster Schultag?',
      createdAt: '2026-12-14T09:00:00Z',
      declined: false,
      answered: false,
      answers: [],
    },
  ],
  asked: [],
}

function renderRecord(path = '/') {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const wrapper = ({ children }: { children: ReactNode }) => (
    <I18nProvider>
      <QueryClientProvider client={qc}>
        <MeContext.Provider value={me}>
          <MemoryRouter initialEntries={[path]}>{children}</MemoryRouter>
        </MeContext.Provider>
      </QueryClientProvider>
    </I18nProvider>
  )
  return render(<Record />, { wrapper })
}

describe('Record', () => {
  let requested: string[]
  let questions: Questions
  beforeEach(() => {
    questions = { received: [], asked: [] }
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
            : path === '/api/questions'
              ? questions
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

  it('offers a question from the family and answers it', async () => {
    questions = asked
    renderRecord()
    expect(await screen.findByText('Oma Hilde asks')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Answer' }))
    expect(screen.getByRole('heading', { name: 'Wie war dein erster Schultag?' })).toBeInTheDocument()
    expect(screen.getByText('You are answering Oma Hilde’s question:')).toBeInTheDocument()
  })

  it('starts answering the question the questions page links to', async () => {
    questions = asked
    renderRecord('/?question=4')
    expect(await screen.findByRole('heading', { name: 'Wie war dein erster Schultag?' })).toBeInTheDocument()
  })

  it('leaves answered and declined questions out', async () => {
    const [q] = asked.received
    if (!q) throw new Error('fixture')
    questions = {
      received: [
        { ...q, answered: true },
        { ...q, id: 5, declined: true },
      ],
      asked: [],
    }
    renderRecord()
    expect(await screen.findByText(/No idea what to say/)).toBeInTheDocument()
    expect(screen.queryByText('Oma Hilde asks')).not.toBeInTheDocument()
  })

  it('starts telling about a hint from the review', async () => {
    renderRecord('/?prompt=What+did+you+experience+in+the+1970s%3F')
    expect(await screen.findByRole('heading', { name: 'What did you experience in the 1970s?' })).toBeInTheDocument()
  })
})
