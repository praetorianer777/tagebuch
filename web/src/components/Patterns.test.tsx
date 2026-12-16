import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, expect, describe as group, it, vi } from 'vitest'
import type { Pattern, Patterns as PatternList } from '../api/client'
import { I18nProvider } from '../i18n'
import { de } from '../i18n/de'
import { en } from '../i18n/en'
import { describe, Patterns } from './Patterns'

const absent: Pattern = {
  key: 'absent:greta:2026-10-20',
  kind: 'absent',
  params: { name: 'Greta', weeks: 8, count: 6 },
}
const gap: Pattern = { key: 'decade_gap:1970', kind: 'decade_gap', params: { decade: 1970 } }

group('describe', () => {
  it('words each kind and links it', () => {
    expect(
      describe(
        { key: 'k', kind: 'person_mood', params: { name: 'Marie', mood: 'positive', percent: 85, count: 12 } },
        de,
      ),
    ).toEqual({
      text: 'Einträge mit Marie sind zu 85 % positiv (12 Einträge).',
      link: '/journal?person=Marie&mood=positive',
    })
    expect(
      describe({ key: 'k', kind: 'topic_mood', params: { topic: 'work', mood: 'negative', percent: 70, count: 9 } }, de)
        .text,
    ).toBe('Einträge zum Thema „Arbeit“ sind zu 70 % negativ (9 Einträge).')
    expect(
      describe({ key: 'k', kind: 'weekday_mood', params: { weekday: 1, mood: 'negative', percent: 66, count: 9 } }, en)
        .text,
    ).toBe('Your entries on Monday are 66 % negative (9 entries).')
    expect(describe({ key: 'k', kind: 'time_of_day', params: { part: 'evening', percent: 72 } }, de).text).toBe(
      'Du nimmst meist abends auf (72 %).',
    )
    expect(
      describe({ key: 'k', kind: 'mood_change', params: { mood: 'positive', recent: 30, before: 60 } }, en).text,
    ).toBe('In the last 30 days 30 % of your entries were positive, in the three months before 60 %.')
    expect(describe(gap, de)).toEqual({
      text: 'Aus den 1970ern hast du noch nichts erzählt.',
      tell: 'Was hast du in den 1970ern erlebt?',
    })
    expect(describe(absent, en).link).toBe('/journal?person=Greta')
  })
})

group('Patterns', () => {
  let calls: { method: string; url: string; body?: unknown }[]
  let list: PatternList
  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('tagebuch.language', 'en')
    calls = []
    list = { patterns: [gap, absent], dismissed: 2 }
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        const method = init?.method ?? 'GET'
        calls.push({ method, url, body: init?.body ? JSON.parse(String(init.body)) : undefined })
        return new Response(JSON.stringify(method === 'GET' ? list : {}), { status: 200 })
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  function renderIt() {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    return render(
      <QueryClientProvider client={qc}>
        <I18nProvider>
          <MemoryRouter>
            <Patterns />
          </MemoryRouter>
        </I18nProvider>
      </QueryClientProvider>,
    )
  }

  it('shows hints with their actions', async () => {
    renderIt()
    expect(await screen.findByText('You have not told anything about the 1970s yet.')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Tell about it' })).toHaveAttribute(
      'href',
      '/?prompt=What+did+you+experience+in+the+1970s%3F',
    )
    expect(calls[0]?.url).toMatch(/^\/api\/me\/patterns\?offset=-?\d+$/)
    fireEvent.click(screen.getByRole('button', { name: 'No more hints like this' }))
    fireEvent.click(screen.getAllByRole('button', { name: 'Hide' })[0] as HTMLElement)
    fireEvent.click(screen.getByRole('button', { name: 'Show 2 hidden hints again' }))
    await waitFor(() => {
      expect(calls).toContainEqual({ method: 'POST', url: '/api/me/patterns/dismissed', body: { key: 'kind:absent' } })
      expect(calls).toContainEqual({
        method: 'POST',
        url: '/api/me/patterns/dismissed',
        body: { key: 'decade_gap:1970' },
      })
      expect(calls).toContainEqual({ method: 'DELETE', url: '/api/me/patterns/dismissed', body: undefined })
    })
  })

  it('shows nothing without hints', async () => {
    list = { patterns: [], dismissed: 0 }
    const { container } = renderIt()
    await waitFor(() => expect(calls).toHaveLength(1))
    expect(container).toBeEmptyDOMElement()
  })
})
