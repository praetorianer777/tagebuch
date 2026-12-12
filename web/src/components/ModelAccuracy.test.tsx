import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { CorrectionStats } from '../api/client'
import { I18nProvider } from '../i18n'
import { ModelAccuracy } from './ModelAccuracy'

function wrapper({ children }: { children: ReactNode }) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return (
    <I18nProvider>
      <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    </I18nProvider>
  )
}

const stats: CorrectionStats = {
  since: '',
  mood: {
    total: 41,
    changed: 5,
    changes: [
      { from: 'informative', to: 'positive', count: 3 },
      { from: 'positive', to: 'negative', count: 2 },
    ],
  },
  family: { total: 41, changed: 1, changes: [{ from: 'yes', to: 'no', count: 1 }] },
  kind: { total: 0, changed: 0, changes: [] },
  period: { total: 20, changed: 3, changes: [], modified: 1, cleared: 0, added: 2 },
  places: { total: 20, changed: 4, changes: [], entriesRemoved: 3, entriesAdded: 1, removed: 5, added: 1 },
  topics: {
    total: 20,
    changed: 2,
    changes: [],
    removed: [{ topic: 'history', count: 2 }],
    added: [{ topic: 'travel', count: 1 }],
  },
  persons: {
    total: 10,
    changed: 3,
    changes: [{ from: 'unknown', to: 'daughter', count: 2 }],
    entriesAdded: 1,
    entriesRemoved: 0,
    relationChanged: 2,
    nameChanged: 0,
  },
}

describe('ModelAccuracy', () => {
  let requested: string[]
  beforeEach(() => {
    localStorage.clear()
    requested = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (path: string) => {
        requested.push(path)
        return new Response(JSON.stringify(stats), { headers: { 'Content-Type': 'application/json' } })
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  const row = (term: string) => screen.getByText(`${term}:`, { exact: false }).parentElement as HTMLElement

  it('shows one line per field in words', async () => {
    render(<ModelAccuracy />, { wrapper })
    await screen.findByText(/12% corrected \(5 of 41\)/)
    expect(row('Mood')).toHaveTextContent('Mood: 12% corrected (5 of 41) · most often Informative → Positive')
    expect(row('Family')).toHaveTextContent('2% corrected (1 of 41) · most often yes → no')
    expect(row('Kind')).toHaveTextContent('no confirmed entries with a suggestion yet')
    expect(row('Period')).toHaveTextContent('15% corrected (3 of 20) · 1 changed · 2 added')
    expect(row('Places')).toHaveTextContent('20% corrected (4 of 20) · 5 removed · 1 added')
    expect(row('Topics')).toHaveTextContent('most often removed: History · most often added: Travel')
    expect(row('People')).toHaveTextContent(
      '30% corrected (3 of 10) · most often Relation unknown → Daughter · people added in 1 entry',
    )
    expect(screen.getByText(/nothing of what the entries say/)).toBeInTheDocument()
    expect(requested).toEqual(['/api/stats/corrections'])
  })

  it('limits the statistics to a start date', async () => {
    render(<ModelAccuracy />, { wrapper })
    await screen.findByText(/12% corrected/)
    fireEvent.change(screen.getByLabelText('Confirmed since (optional)'), { target: { value: '2026-12-01' } })
    await waitFor(() => expect(requested).toContain('/api/stats/corrections?since=2026-12-01'))
  })

  it('speaks German', async () => {
    localStorage.setItem('tagebuch.language', 'de')
    render(<ModelAccuracy />, { wrapper })
    const heading = await screen.findByRole('heading', { name: 'Genauigkeit des Modells' })
    const box = heading.parentElement as HTMLElement
    expect(
      await within(box).findByText(/12 % korrigiert \(5 von 41\) · am häufigsten Informativ → Positiv/),
    ).toBeTruthy()
  })
})
