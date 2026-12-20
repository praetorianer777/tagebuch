import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { App } from './App'
import { I18nProvider } from './i18n'
import * as timeout from './lib/timeout'

const realWithTimeout = timeout.withTimeout

vi.mock('virtual:pwa-register/react', () => ({
  useRegisterSW: () => ({ needRefresh: [false, () => {}], updateServiceWorker: vi.fn() }),
}))

vi.mock('./lib/uploads', () => ({
  UPLOADS_CHANGED: 'tagebuch:uploads-changed',
  addPending: vi.fn(),
  listPending: vi.fn(async () => []),
  flushPending: vi.fn(async () => ({ uploaded: 0, left: 0, error: new TypeError('Failed to fetch') })),
  extensionFor: () => 'webm',
}))

const user = { id: 7, username: 'oma', displayName: 'Oma Hilde', isAdmin: false }

function renderApp(path = '/') {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <I18nProvider>
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={[path]}>
          <App />
        </MemoryRouter>
      </QueryClientProvider>
    </I18nProvider>,
  )
}

describe('App without a server', () => {
  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('tagebuch.language', 'en')
  })
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('opens the recorder for the remembered account when the network is down', async () => {
    localStorage.setItem('tagebuch.lastUser', JSON.stringify(user))
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => {
        throw new TypeError('Failed to fetch')
      }),
    )
    renderApp()
    expect(await screen.findByText(/Offline – recordings are kept on this phone/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /Oma Hilde/ })).toBeInTheDocument()
    expect(screen.getByText('What happened today?')).toBeInTheDocument()
    // Two copies: in the header on large screens, at the bottom on phones.
    expect(screen.getAllByRole('navigation', { name: 'Main navigation' })).toHaveLength(2)
    expect(screen.queryByText(/The server cannot be reached/)).not.toBeInTheDocument()
  })

  it('stays usable offline when a proxy outside the home network answers 403', async () => {
    localStorage.setItem('tagebuch.lastUser', JSON.stringify(user))
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('<html><h1>403 Forbidden</h1></html>', { status: 403 })),
    )
    renderApp()
    expect(await screen.findByText(/Offline – recordings are kept on this phone/)).toBeInTheDocument()
    expect(screen.getByText('What happened today?')).toBeInTheDocument()
    expect(localStorage.getItem('tagebuch.lastUser')).not.toBeNull()
  })

  it('names the answer that made the app go offline', async () => {
    localStorage.setItem('tagebuch.lastUser', JSON.stringify(user))
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('forbidden', { status: 403 })),
    )
    renderApp()
    expect(await screen.findByText(/recordings are kept on this phone.*\(answer 403\)/)).toBeInTheDocument()
  })

  it('leaves the offline mode as soon as the server answers again', async () => {
    localStorage.setItem('tagebuch.lastUser', JSON.stringify(user))
    let up = false
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        if (!up) throw new TypeError('Failed to fetch')
        return server(url, { loggedIn: true, user: { ...user, createdAt: '', entries: 0 } } as never)
      }),
    )
    renderApp()
    expect(await screen.findByText(/\(no connection\)/)).toBeInTheDocument()
    up = true
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
    await waitFor(() => expect(screen.queryByText(/recordings are kept on this phone/)).not.toBeInTheDocument())
  })

  it('logs out without the server and ends the session once it answers', async () => {
    localStorage.setItem('tagebuch.lastUser', JSON.stringify(user))
    const calls: string[] = []
    let up = false
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        calls.push(`${init?.method ?? 'GET'} ${url}`)
        if (!up) throw new TypeError('Failed to fetch')
        return server(url, { loggedIn: false })
      }),
    )
    const { unmount } = renderApp('/account')
    await screen.findByText(/\(no connection\)/)
    fireEvent.click(await screen.findByRole('button', { name: 'Log out' }))
    expect(await screen.findByLabelText('Password')).toBeInTheDocument()
    expect(localStorage.getItem('tagebuch.lastUser')).toBeNull()
    unmount()

    up = true
    calls.length = 0
    renderApp()
    expect(await screen.findByLabelText('Password')).toBeInTheDocument()
    expect(calls.slice(0, 2)).toEqual(['POST /api/auth/logout', 'GET /api/auth/state'])
    expect(localStorage.getItem('tagebuch.logoutPending')).toBeNull()
  })

  it('shows the app and server versions on the login when they differ', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => server(url, { loggedIn: false, version: '0.6.1' })),
    )
    renderApp()
    expect(await screen.findByText('Tagebuch dev · server 0.6.1')).toBeInTheDocument()
  })

  it('shows the unreachable screen when no account is remembered', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => {
        throw new TypeError('Failed to fetch')
      }),
    )
    renderApp()
    expect(await screen.findByText(/The server cannot be reached/)).toBeInTheDocument()
    expect(screen.queryByRole('navigation')).not.toBeInTheDocument()
  })

  it('forgets the remembered account on 401', async () => {
    localStorage.setItem('tagebuch.lastUser', JSON.stringify(user))
    vi.stubGlobal(
      'fetch',
      vi.fn(
        async () => new Response(JSON.stringify({ error: 'login required', code: 'login_required' }), { status: 401 }),
      ),
    )
    renderApp()
    await waitFor(() => expect(localStorage.getItem('tagebuch.lastUser')).toBeNull())
    expect(await screen.findByLabelText('Password')).toBeInTheDocument()
  })

  it('remembers the account after a successful check and forgets it when logged out', async () => {
    let state: { loggedIn: boolean; user?: object } = {
      loggedIn: true,
      user: { ...user, createdAt: '2026-01-01T00:00:00Z', entries: 3 },
    }
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => server(url, state)),
    )
    const { unmount } = renderApp()
    await waitFor(() => expect(JSON.parse(localStorage.getItem('tagebuch.lastUser') ?? 'null')).toEqual(user))
    unmount()
    state = { loggedIn: false }
    renderApp()
    await waitFor(() => expect(localStorage.getItem('tagebuch.lastUser')).toBeNull())
  })

  it('opens the recorder at once and goes offline when the server never answers', async () => {
    localStorage.setItem('tagebuch.lastUser', JSON.stringify(user))
    vi.stubGlobal('fetch', vi.fn(silentServer))
    vi.spyOn(timeout, 'withTimeout').mockImplementation(abortSoon)
    renderApp()
    expect(screen.getByText('What happened today?')).toBeInTheDocument()
    expect(screen.queryByText(/Offline – recordings are kept on this phone/)).not.toBeInTheDocument()
    expect(await screen.findByText(/Offline – recordings are kept on this phone/)).toBeInTheDocument()
    expect(screen.getByText('What happened today?')).toBeInTheDocument()
  })

  it('shows the unreachable screen when the server never answers and no account is remembered', async () => {
    vi.stubGlobal('fetch', vi.fn(silentServer))
    vi.spyOn(timeout, 'withTimeout').mockImplementation(abortSoon)
    renderApp()
    expect(await screen.findByText(/The server cannot be reached/)).toBeInTheDocument()
  })

  it('switches from the remembered account to the login when the server says logged out', async () => {
    localStorage.setItem('tagebuch.lastUser', JSON.stringify(user))
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => server(url, { loggedIn: false })),
    )
    renderApp()
    expect(await screen.findByLabelText('Password')).toBeInTheDocument()
    expect(localStorage.getItem('tagebuch.lastUser')).toBeNull()
  })
})

function silentServer(_url: string, init?: RequestInit) {
  return new Promise<Response>((_, reject) => {
    init?.signal?.addEventListener('abort', () => reject(init.signal?.reason))
  })
}

function abortSoon(signal: AbortSignal) {
  return realWithTimeout(signal, 20)
}

function server(url: string, state: { loggedIn: boolean; version?: string }) {
  if (url === '/api/auth/state') return new Response(JSON.stringify(state), { status: 200 })
  if (url === '/api/auth/logout') return new Response(JSON.stringify({ loggedIn: false }), { status: 200 })
  if (!state.loggedIn) return new Response(JSON.stringify({ code: 'login_required' }), { status: 401 })
  return new Response(JSON.stringify(url === '/api/status' ? { counts: {} } : []), { status: 200 })
}
