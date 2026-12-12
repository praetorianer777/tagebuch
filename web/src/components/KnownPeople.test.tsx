import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { KnownPerson } from '../api/client'
import { I18nProvider } from '../i18n'
import { KnownPeople } from './KnownPeople'

function wrapper({ children }: { children: ReactNode }) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return (
    <I18nProvider>
      <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    </I18nProvider>
  )
}

const json = (v: unknown, status = 200) =>
  new Response(JSON.stringify(v), { status, headers: { 'Content-Type': 'application/json' } })

const at = '2026-12-12T10:00:00Z'

describe('KnownPeople', () => {
  let people: KnownPerson[]
  let calls: string[]
  beforeEach(() => {
    localStorage.clear()
    calls = []
    people = [
      { key: 'greta', name: 'Greta', relation: 'daughter', count: 3, updatedAt: at },
      { key: 'oma gertrud', name: 'Gertrud', relation: 'great-grandmother', count: 1, updatedAt: at },
      { key: 'papa', name: '', relation: 'father', count: 2, updatedAt: at },
    ]
    vi.stubGlobal(
      'fetch',
      vi.fn(async (path: string, init?: RequestInit) => {
        calls.push(`${init?.method ?? 'GET'} ${path}`)
        if (init?.method === 'DELETE') {
          const key = decodeURIComponent(path.split('/').pop() ?? '')
          if (!people.some((p) => p.key === key)) {
            return json({ error: 'no such remembered person', code: 'unknown_person_memory', params: { key } }, 404)
          }
          people = people.filter((p) => p.key !== key)
          return json({ deleted: true })
        }
        return json(people)
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  it('lists the remembered people with relation and count', async () => {
    render(<KnownPeople />, { wrapper })
    expect(await screen.findByText('Greta: Daughter')).toBeInTheDocument()
    expect(screen.getByText('oma gertrud → Gertrud: Great-grandmother')).toBeInTheDocument()
    expect(screen.getByText('papa: Father')).toBeInTheDocument()
    expect(screen.getByText('confirmed 3 times')).toBeInTheDocument()
    expect(screen.getByText('confirmed once')).toBeInTheDocument()
  })

  it('forgets a person', async () => {
    render(<KnownPeople />, { wrapper })
    fireEvent.click(await screen.findByRole('button', { name: 'Forget oma gertrud → Gertrud' }))
    await waitFor(() => expect(screen.queryByText(/Gertrud/)).not.toBeInTheDocument())
    expect(calls).toContain('DELETE /api/me/people/oma%20gertrud')
    expect(screen.getByText('Greta: Daughter')).toBeInTheDocument()
  })

  it('shows a translated error', async () => {
    localStorage.setItem('tagebuch.language', 'de')
    render(<KnownPeople />, { wrapper })
    const button = await screen.findByRole('button', { name: 'papa vergessen' })
    people = people.filter((p) => p.key !== 'papa')
    fireEvent.click(button)
    expect(await screen.findByRole('alert')).toHaveTextContent('„papa“ ist nicht (mehr) gemerkt.')
  })

  it('says when nothing is remembered', async () => {
    people = []
    render(<KnownPeople />, { wrapper })
    expect(await screen.findByText(/Nothing remembered yet/)).toBeInTheDocument()
  })
})
