import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import type { ReactNode } from 'react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { User } from '../api/client'
import { I18nProvider } from '../i18n'
import { MeContext } from '../lib/me'
import { Account } from './Account'

const user = (isAdmin: boolean): User => ({
  id: 1,
  username: 'oma',
  displayName: 'Oma Hilde',
  isAdmin,
  createdAt: '2026-12-01T00:00:00Z',
  entries: 3,
})

function renderAs(me: User, url = '/account') {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const wrapper = ({ children }: { children: ReactNode }) => (
    <I18nProvider>
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={[url]}>
          <MeContext.Provider value={me}>{children}</MeContext.Provider>
        </MemoryRouter>
      </QueryClientProvider>
    </I18nProvider>
  )
  return render(<Account />, { wrapper })
}

describe('Account', () => {
  let requested: string[]
  beforeEach(() => {
    localStorage.clear()
    requested = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (path: string) => {
        requested.push(path)
        return new Response('{}', { status: 404, headers: { 'Content-Type': 'application/json' } })
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  it('opens on the personal settings with a tab per area', async () => {
    renderAs(user(false))
    expect(await screen.findByRole('heading', { name: 'Change password' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Me' })).toHaveAttribute('aria-current', 'page')
    expect(screen.getByRole('link', { name: 'People' })).toHaveAttribute('href', '/account?tab=people')
    expect(screen.queryByRole('heading', { name: 'Known people' })).not.toBeInTheDocument()
  })

  it('shows known people to everyone but the admin tab only to admins', async () => {
    renderAs(user(false), '/account?tab=people')
    expect(await screen.findByRole('heading', { name: 'Known people' })).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Admin' })).not.toBeInTheDocument()

    renderAs(user(false), '/account?tab=admin')
    expect(await screen.findAllByRole('heading', { name: 'Change password' })).toHaveLength(1)
    expect(screen.queryByRole('heading', { name: 'Model accuracy' })).not.toBeInTheDocument()
    expect(requested).not.toContain('/api/stats/corrections')
  })

  it('shows accounts, services and model accuracy to admins under Admin', async () => {
    renderAs(user(true), '/account?tab=admin')
    expect(await screen.findByRole('heading', { name: 'Model accuracy' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Services' })).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Change password' })).not.toBeInTheDocument()
  })
})
