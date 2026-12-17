import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { I18nProvider } from '../i18n'
import { entry } from '../test/entry'
import { Journal } from './Journal'

const all = Array.from({ length: 250 }, (_, i) =>
  entry(i + 1, {
    persons: [],
    title: `Eintrag ${i + 1}`,
    recordedAt: new Date(Date.UTC(2026, 0, 1) - i * 86_400_000).toISOString(),
  }),
)

/** Stands in for the browser's observer; reach() scrolls the list's end into view. */
class Observer {
  static current: Observer[] = []
  constructor(private readonly callback: IntersectionObserverCallback) {}
  observe() {
    Observer.current.push(this)
    this.callback([{ isIntersecting: false } as IntersectionObserverEntry], this as unknown as IntersectionObserver)
  }
  disconnect() {
    Observer.current = Observer.current.filter((o) => o !== this)
  }
  static reach() {
    for (const o of Observer.current)
      o.callback([{ isIntersecting: true } as IntersectionObserverEntry], o as unknown as IntersectionObserver)
  }
}

describe('Journal', () => {
  let offsets: string[]
  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('tagebuch.language', 'en')
    offsets = []
    Observer.current = []
    vi.stubGlobal('IntersectionObserver', Observer)
    vi.stubGlobal(
      'fetch',
      vi.fn(async (path: string) => {
        const url = new URL(path, 'http://x')
        let body: unknown = []
        if (url.pathname === '/api/entries') {
          const offset = Number(url.searchParams.get('offset'))
          const limit = Number(url.searchParams.get('limit'))
          offsets.push(String(offset))
          body = all.slice(offset, offset + limit)
        }
        return new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } })
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  it('loads older entries when the end of the list comes into view', async () => {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={qc}>
        <I18nProvider>
          <MemoryRouter initialEntries={['/journal']}>
            <Journal scope="mine" />
          </MemoryRouter>
        </I18nProvider>
      </QueryClientProvider>,
    )
    expect(await screen.findByText('Eintrag 1')).toBeInTheDocument()
    expect(screen.getAllByRole('heading', { level: 2 })).toHaveLength(100)
    expect(screen.queryByText('Eintrag 101')).not.toBeInTheDocument()

    act(() => Observer.reach())
    expect(await screen.findByText('Eintrag 200')).toBeInTheDocument()
    act(() => Observer.reach())
    expect(await screen.findByText('Eintrag 250')).toBeInTheDocument()
    expect(screen.getAllByRole('heading', { level: 2 })).toHaveLength(250)

    // The last page was short: nothing more to load.
    await waitFor(() => expect(Observer.current).toHaveLength(0))
    expect(offsets).toEqual(['0', '100', '200'])
  })
})
