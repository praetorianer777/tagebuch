import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { MoodStats, Reviews } from '../api/client'
import { I18nProvider } from '../i18n'
import { buckets, Insights } from './Insights'

const stats: MoodStats = {
  days: [
    { day: '2026-12-14', positive: 1, negative: 0, informative: 1 },
    { day: '2026-12-15', positive: 0, negative: 2, informative: 0 },
    { day: '2026-11-02', positive: 1, negative: 0, informative: 0 },
  ],
  topics: [
    { key: 'work', positive: 0, negative: 2, informative: 0 },
    { key: 'family', positive: 2, negative: 0, informative: 1 },
  ],
  persons: [{ key: 'Marie', positive: 2, negative: 0, informative: 0 }],
}

describe('buckets', () => {
  const today = new Date(2026, 11, 15)
  it('sums days into thirteen weeks ending with this one', () => {
    const b = buckets(stats, 3, today, 'en')
    expect(b).toHaveLength(13)
    expect(b[12]).toMatchObject({ positive: 1, negative: 2, informative: 1 })
    expect(b[6]).toMatchObject({ positive: 1, negative: 0 })
    expect(b.filter((x) => x.label).length).toBe(7)
  })
  it('sums days into twelve months ending with this one', () => {
    const b = buckets(stats, 12, today, 'en')
    expect(b).toHaveLength(12)
    expect(b[11]).toMatchObject({ positive: 1, negative: 2, informative: 1, title: 'December 2026' })
    expect(b[10]).toMatchObject({ positive: 1, title: 'November 2026' })
  })
})

describe('Insights', () => {
  let reviews: Reviews
  let posted: string[]
  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('tagebuch.language', 'en')
    posted = []
    reviews = {
      thisWeek: '2026-12-14',
      reviews: [
        {
          week: '2026-12-07',
          status: 'done',
          text: 'A good week with Marie.',
          entries: 3,
          error: '',
          updatedAt: '',
        },
      ],
    }
    vi.stubGlobal(
      'fetch',
      vi.fn(async (path: string, init?: RequestInit) => {
        if (init?.method === 'POST') {
          posted.push(path)
          return new Response(JSON.stringify({ week: '2026-12-14', status: 'pending', text: '', entries: 0 }))
        }
        const body = path.startsWith('/api/me/reviews') ? reviews : stats
        return new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } })
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  function renderPage() {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const wrapper = ({ children }: { children: ReactNode }) => (
      <I18nProvider>
        <QueryClientProvider client={qc}>
          <MemoryRouter>{children}</MemoryRouter>
        </QueryClientProvider>
      </I18nProvider>
    )
    return render(<Insights />, { wrapper })
  }

  it('shows the weekly review and moods by topic and person', async () => {
    renderPage()
    expect(await screen.findByText('A good week with Marie.')).toBeInTheDocument()
    expect(screen.getByText('3 entries')).toBeInTheDocument()
    expect(await screen.findByRole('list', { name: 'Moods by topic' })).toBeInTheDocument()
    expect(screen.getByRole('list', { name: 'Moods by topic' })).toHaveTextContent('Work')
    expect(screen.getByRole('list', { name: 'Moods by person' })).toHaveTextContent('Marie')
  })

  it('asks for this week and for a review again', async () => {
    renderPage()
    fireEvent.click(await screen.findByRole('button', { name: 'Sum up this week so far' }))
    fireEvent.click(screen.getByRole('button', { name: 'Write again' }))
    await waitFor(() => expect(posted).toEqual(['/api/me/reviews/2026-12-14', '/api/me/reviews/2026-12-07']))
  })
})
