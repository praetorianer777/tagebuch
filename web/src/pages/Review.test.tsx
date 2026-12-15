import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Entry } from '../api/client'
import { I18nProvider } from '../i18n'
import { Review } from './Review'

const entry = (id: number, status: Entry['status']): Entry => ({
  id,
  userId: 1,
  author: 'Anna',
  shared: false,
  recordedAt: '2026-12-11T12:42:05Z',
  spokenAt: '2026-12-11T12:42:05Z',
  createdAt: '2026-12-11T12:42:10Z',
  updatedAt: '2026-12-11T12:43:00Z',
  status,
  error: status === 'failed' ? 'model not found' : '',
  audioMime: 'audio/webm',
  durationSeconds: 75,
  transcript: '',
  prompt: '',
  title: `Entry ${id}`,
  text: '',
  mood: '',
  family: false,
  suggestedMood: '',
  suggestedFamily: null,
  confirmedAt: null,
  persons: [],
  kind: 'diary',
  period: '',
  places: [],
  topics: [],
  photos: [],
  suggestedKind: '',
  suggestedPeriod: '',
  suggestedPlaces: null,
  suggestedTopics: null,
  suggestedPersons: null,
})

function wrapper({ children }: { children: ReactNode }) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return (
    <I18nProvider>
      <QueryClientProvider client={qc}>
        <MemoryRouter>{children}</MemoryRouter>
      </QueryClientProvider>
    </I18nProvider>
  )
}

describe('Review', () => {
  let list: Entry[]
  let calls: string[]
  beforeEach(() => {
    localStorage.clear()
    calls = []
    list = [entry(1, 'failed'), entry(2, 'failed'), entry(3, 'review')]
    vi.stubGlobal(
      'fetch',
      vi.fn(async (path: string, init?: RequestInit) => {
        calls.push(`${init?.method ?? 'GET'} ${path}`)
        if (path === '/api/entries/retry-failed') {
          list = list.map((e) => (e.status === 'failed' ? { ...e, status: 'queued', error: '' } : e))
          return Response.json({ requeued: 2 })
        }
        return Response.json(list)
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  it('retries all failed entries at once', async () => {
    render(<Review />, { wrapper })
    fireEvent.click(await screen.findByRole('button', { name: 'Try all 2 failed entries again' }))
    await waitFor(() => expect(calls).toContain('POST /api/entries/retry-failed'))
    await waitFor(() => expect(screen.queryByRole('button', { name: /failed entr/ })).not.toBeInTheDocument())
  })

  it('offers no retry without failed entries', async () => {
    list = [entry(3, 'review')]
    render(<Review />, { wrapper })
    await screen.findByText('Entry 3')
    expect(screen.queryByRole('button', { name: /failed entr/ })).not.toBeInTheDocument()
  })
})
