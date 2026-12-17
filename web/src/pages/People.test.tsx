import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { PersonCount } from '../api/client'
import { I18nProvider } from '../i18n'
import { Journal } from './Journal'
import { People } from './People'
import { Person } from './Person'

const persons: PersonCount[] = [
  { name: 'Gertrud', relation: 'great-grandmother', count: 3, latest: '2026-12-11T12:42:05Z' },
  { name: 'Greta', relation: 'unknown', count: 1, latest: '2026-11-02T08:00:00Z' },
]

function Where() {
  const l = useLocation()
  return <output data-testid="where">{l.pathname + l.search}</output>
}

function app(path: string) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const wrapper = ({ children }: { children: ReactNode }) => (
    <I18nProvider>
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={[path]}>{children}</MemoryRouter>
      </QueryClientProvider>
    </I18nProvider>
  )
  return render(
    <>
      <Routes>
        <Route path="/people" element={<People />} />
        <Route path="/person" element={<Person />} />
        <Route path="/journal" element={<Journal scope="mine" />} />
        <Route path="/family" element={<Journal scope="family" />} />
      </Routes>
      <Where />
    </>,
    { wrapper },
  )
}

describe('People', () => {
  let requested: string[]
  beforeEach(() => {
    localStorage.clear()
    requested = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (path: string) => {
        requested.push(path)
        const body = path.startsWith('/api/persons') ? persons : []
        return new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } })
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  it('lists people of the family and opens their page', async () => {
    app('/people?scope=family')
    const gertrud = await screen.findByRole('link', { name: /Gertrud/ })
    expect(requested).toContain('/api/persons?scope=family')
    expect(gertrud).toHaveTextContent('Great-grandmother')
    expect(gertrud).toHaveTextContent('3 entries')
    expect(screen.getByRole('link', { name: /Greta/ })).toHaveTextContent('Relation unknown')
    expect(screen.getByRole('button', { name: 'Family' })).toHaveAttribute('aria-pressed', 'true')

    fireEvent.click(gertrud)
    expect(screen.getByTestId('where')).toHaveTextContent(
      '/person?name=Gertrud&relation=great-grandmother&scope=family',
    )
    await waitFor(() =>
      expect(requested).toContain('/api/entries?scope=family&person=Gertrud&relation=great-grandmother&limit=500&offset=0'),
    )
  })

  it('switches to the own diary', async () => {
    app('/people?scope=family')
    await screen.findByRole('link', { name: /Gertrud/ })
    fireEvent.click(screen.getByRole('button', { name: 'My diary' }))
    await waitFor(() => expect(requested).toContain('/api/persons?scope=mine'))
    expect(await screen.findByRole('link', { name: /Gertrud/ })).toHaveAttribute(
      'href',
      '/person?name=Gertrud&relation=great-grandmother',
    )
  })

  it('shows the person filter in the journal as a removable chip', async () => {
    app('/journal?person=Gertrud')
    const chip = screen.getByRole('button', { name: 'Remove the filter for Gertrud' })
    expect(chip).toHaveTextContent('Person: Gertrud')
    await waitFor(() => expect(requested).toContain('/api/entries?status=confirmed&person=Gertrud&limit=100&offset=0'))
    expect(await screen.findByText('No matching entries.')).toBeInTheDocument()

    fireEvent.click(chip)
    expect(screen.queryByRole('button', { name: /Remove the filter/ })).toBeNull()
    expect(screen.getByTestId('where')).toHaveTextContent(/^\/journal$/)
    expect(screen.getByRole('link', { name: 'People' })).toHaveAttribute('href', '/people')
  })

  it('shows the place filter in the journal as a removable chip', async () => {
    app('/journal?place=Breslau')
    const chip = screen.getByRole('button', { name: 'Remove the filter for Breslau' })
    expect(chip).toHaveTextContent('Place: Breslau')
    await waitFor(() => expect(requested).toContain('/api/entries?status=confirmed&place=Breslau&limit=100&offset=0'))

    fireEvent.click(chip)
    expect(screen.queryByRole('button', { name: /Remove the filter/ })).toBeNull()
    expect(screen.getByTestId('where')).toHaveTextContent(/^\/journal$/)
  })

  it('filters the family view by memories and topic', async () => {
    app('/family')
    fireEvent.click(screen.getByRole('button', { name: 'Memories' }))
    fireEvent.change(screen.getByRole('combobox', { name: 'Topic' }), { target: { value: 'history' } })
    expect(screen.getByTestId('where')).toHaveTextContent('/family?kind=memory&topic=history')
    await waitFor(() => expect(requested).toContain('/api/entries?scope=family&kind=memory&topic=history&limit=100&offset=0'))
    expect(screen.getByRole('button', { name: 'Memories' })).toHaveAttribute('aria-pressed', 'true')
  })
})
