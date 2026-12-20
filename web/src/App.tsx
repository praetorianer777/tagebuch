import { useRegisterSW } from 'virtual:pwa-register/react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'
import { Link, Navigate, NavLink, Route, Routes, useLocation } from 'react-router'
import { ApiError, api, UNAUTHORIZED_EVENT, type User } from './api/client'
import { Icon, type IconName } from './components/Icon'
import { Version } from './components/Version'
import { useI18n } from './i18n'
import type { Messages } from './i18n/en'
import { clearLogoutPending, forgetUser, logoutPending, rememberedUser, rememberUser } from './lib/lastUser'
import { MeContext } from './lib/me'
import { withTimeout } from './lib/timeout'
import { pageTitle, primary } from './lib/ui'
import { flushPending } from './lib/uploads'
import { Account } from './pages/Account'
import { EntryPage } from './pages/EntryPage'
import { Insights } from './pages/Insights'
import { Journal } from './pages/Journal'
import { Login } from './pages/Login'
import { People } from './pages/People'
import { Person } from './pages/Person'
import { Questions } from './pages/Questions'
import { Record } from './pages/Record'
import { Review } from './pages/Review'
import { Timeline } from './pages/Timeline'

const AUTH_TIMEOUT_MS = 8000

export function App() {
  const { t } = useI18n()
  const qc = useQueryClient()
  // No retries: without a network the app has to open at once, and the
  // effect below tries again when the connection is back. The timeout covers
  // a server that never answers, such as a home address reached over mobile
  // data, where the request would otherwise hang for minutes.
  const auth = useQuery({
    queryKey: ['auth'],
    queryFn: async ({ signal }) => {
      const s = withTimeout(signal, AUTH_TIMEOUT_MS)
      if (logoutPending()) {
        await api.logout(s)
        clearLogoutPending()
      }
      return api.authState(s)
    },
    staleTime: Number.POSITIVE_INFINITY,
    retry: false,
  })

  useEffect(() => {
    const onUnauthorized = () => {
      forgetUser()
      qc.setQueryData(['auth'], { loggedIn: false })
    }
    window.addEventListener(UNAUTHORIZED_EVENT, onUnauthorized)
    return () => window.removeEventListener(UNAUTHORIZED_EVENT, onUnauthorized)
  }, [qc])

  useEffect(() => {
    if (auth.data?.loggedIn && auth.data.user) rememberUser(auth.data.user)
    else if (auth.data) forgetUser()
  }, [auth.data])

  const unauthorized = auth.error instanceof ApiError && auth.error.status === 401
  useEffect(() => {
    if (unauthorized) forgetUser()
  }, [unauthorized])

  const { isError, refetch } = auth
  useEffect(() => {
    if (!isError) return
    const retry = () => void refetch()
    window.addEventListener('online', retry)
    const timer = setInterval(retry, 30000)
    return () => {
      window.removeEventListener('online', retry)
      clearInterval(timer)
    }
  }, [isError, refetch])

  // While the check runs, the remembered account can already record; a
  // server that answers "logged out" still switches to the login.
  if (auth.isPending) {
    const remembered = rememberedUser()
    if (!remembered) return null
    return (
      <MeContext.Provider value={remembered}>
        <Shell me={remembered} />
      </MeContext.Provider>
    )
  }
  // Only our server's own 401 means logged out. Anything else, also a
  // proxy's 403 page from outside the home network or a 502 while the
  // server is down, leaves the remembered account usable offline.
  const unreachable = auth.isError && !unauthorized
  const me = auth.isError ? (unreachable ? rememberedUser() : null) : auth.data.loggedIn ? auth.data.user : undefined
  if (unauthorized || (!auth.isError && !me)) return <Login />
  if (!me) {
    return (
      <main className="mx-auto max-w-md space-y-4 p-6">
        <h1 className={pageTitle}>Tagebuch</h1>
        <p role="alert">{t.app.offline}</p>
        <p className="text-sm text-muted">{offlineReason(t, auth.error)}</p>
        <button type="button" className={primary} onClick={() => auth.refetch()}>
          {t.app.retry}
        </button>
        <Version />
      </main>
    )
  }
  return (
    <MeContext.Provider value={me}>
      <Shell me={me} offline={auth.isError ? offlineReason(t, auth.error) : undefined} />
    </MeContext.Provider>
  )
}

/** Why the auth check failed, so a "server offline" that is wrong can be told apart. */
function offlineReason(t: Messages, error: unknown): string {
  if (error instanceof ApiError) return t.app.reasonStatus(error.status)
  if (error instanceof DOMException && error.name === 'TimeoutError') return t.app.reasonTimeout
  return t.app.reasonNetwork
}

function Shell({ me, offline }: { me: User; offline?: string }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const status = useQuery({
    queryKey: ['status'],
    queryFn: ({ signal }) => api.status(signal),
    refetchInterval: 15000,
  })
  // Any answer from the server proves it is back, sooner than the retry timer.
  const answeredAt = status.dataUpdatedAt
  useEffect(() => {
    if (offline && answeredAt > 0) void qc.refetchQueries({ queryKey: ['auth'] })
  }, [offline, answeredAt, qc])
  const toReview = (status.data?.counts.review ?? 0) + (status.data?.counts.failed ?? 0)
  const {
    needRefresh: [needRefresh],
    updateServiceWorker,
  } = useRegisterSW()

  useEffect(() => {
    const flush = () =>
      void flushPending(me.id)
        .then((r) => {
          if (r.uploaded > 0) void qc.invalidateQueries()
        })
        .catch(() => undefined)
    flush()
    window.addEventListener('online', flush)
    const t = setInterval(flush, 60000)
    return () => {
      window.removeEventListener('online', flush)
      clearInterval(t)
    }
  }, [qc, me.id])

  const location = useLocation()
  const tab = ['/people', '/person', '/timeline'].includes(location.pathname)
  const familyTab = tab && new URLSearchParams(location.search).get('scope') === 'family'
  const journalActive = (tab && !familyTab) || location.pathname === '/insights'
  // Recording and the account are single forms; every other page uses the
  // width of a large screen.
  const narrow = ['/', '/account'].includes(location.pathname)
  const nav = (layout: 'bar' | 'top') => (
    <>
      <NavItem layout={layout} to="/" end icon="mic" label={t.app.record} />
      <NavItem
        layout={layout}
        to="/review"
        icon="check"
        label={t.app.review}
        badge={toReview > 0 ? toReview : undefined}
        extra={toReview > 0 ? t.app.open(toReview) : undefined}
      />
      <NavItem layout={layout} to="/journal" icon="book" label={t.app.journal} alsoActive={journalActive} />
      <NavItem
        layout={layout}
        to="/family"
        icon="family"
        label={t.app.family}
        alsoActive={familyTab || location.pathname === '/questions'}
      />
    </>
  )

  return (
    <div className="flex min-h-dvh flex-col">
      {offline && (
        <div
          role="status"
          className="flex flex-wrap items-center justify-center gap-x-3 bg-surface-2 px-4 text-sm text-ink"
        >
          <span className="py-2">
            {t.app.offlineMode} ({offline})
          </span>
          <button
            type="button"
            className="inline-flex min-h-11 items-center px-2 font-semibold underline underline-offset-4"
            onClick={() => void qc.refetchQueries({ queryKey: ['auth'] })}
          >
            {t.app.retry}
          </button>
        </div>
      )}
      {needRefresh && (
        <div className="flex items-center justify-center gap-3 bg-amber-100 px-4 text-sm text-amber-950">
          {t.app.update}
          <button
            type="button"
            className="inline-flex min-h-11 items-center px-2 font-semibold underline underline-offset-4"
            onClick={() => updateServiceWorker(true)}
          >
            {t.app.reload}
          </button>
        </div>
      )}
      <header className="sticky top-0 z-10 border-b border-line bg-canvas/90 pt-[env(safe-area-inset-top)] backdrop-blur">
        <div className={`mx-auto flex h-14 items-center justify-between gap-3 px-4 ${frame}`}>
          <span className="font-display text-xl font-semibold text-ink">Tagebuch</span>
          <nav aria-label={t.app.nav} className="hidden h-full flex-1 items-stretch gap-1 pl-6 lg:flex">
            {nav('top')}
          </nav>
          <Link
            to="/account"
            aria-label={t.app.account(me.displayName)}
            className="-mr-1.5 flex min-h-11 min-w-11 items-center justify-center gap-2 rounded-full p-1 hover:bg-surface-2 sm:pl-3"
          >
            <span className="hidden text-sm text-muted sm:inline">{me.displayName}</span>
            <span
              aria-hidden="true"
              className="flex h-9 w-9 items-center justify-center rounded-full bg-accent-soft font-semibold text-accent"
            >
              {initial(me.displayName || me.username)}
            </span>
          </Link>
        </div>
      </header>
      <main
        className={`mx-auto w-full flex-1 px-4 pt-5 pb-[calc(6rem+env(safe-area-inset-bottom))] lg:pb-12 ${
          narrow ? 'max-w-xl' : frame
        }`}
      >
        <Routes>
          <Route path="/" element={<Record />} />
          <Route path="/review" element={<Review />} />
          <Route path="/journal" element={<Journal scope="mine" />} />
          <Route path="/family" element={<Journal scope="family" />} />
          <Route path="/people" element={<People />} />
          <Route path="/person" element={<Person />} />
          <Route path="/timeline" element={<Timeline />} />
          <Route path="/insights" element={<Insights />} />
          <Route path="/questions" element={<Questions />} />
          <Route path="/entry/:id" element={<EntryPage />} />
          <Route path="/account" element={<Account />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </main>
      <nav
        aria-label={t.app.nav}
        className="fixed inset-x-0 bottom-0 z-10 border-t border-line bg-surface/95 pb-[env(safe-area-inset-bottom)] backdrop-blur lg:hidden"
      >
        <div className="mx-auto flex max-w-xl">{nav('bar')}</div>
      </nav>
    </div>
  )
}

function initial(name: string) {
  return Array.from(name.trim())[0]?.toUpperCase() ?? '?'
}

/** The width of header and pages on a large screen. */
const frame = 'max-w-xl lg:max-w-6xl'

function NavItem(props: {
  layout: 'bar' | 'top'
  to: string
  end?: boolean
  icon: IconName
  label: string
  alsoActive?: boolean
  badge?: number
  extra?: string
}) {
  return (
    <NavLink
      to={props.to}
      end={props.end}
      className={({ isActive }) =>
        `${
          props.layout === 'bar'
            ? 'flex min-h-16 flex-1 flex-col items-center justify-center gap-1 pt-2 pb-1.5 text-sm'
            : 'flex items-center gap-1 pr-3 text-base'
        } ${isActive || props.alsoActive ? 'font-semibold text-accent' : 'font-medium text-muted hover:text-ink'}`
      }
    >
      {({ isActive }) => (
        <>
          <span
            className={`relative flex h-8 items-center justify-center rounded-full transition-colors ${
              props.layout === 'bar' ? 'w-16' : 'w-11'
            } ${isActive || props.alsoActive ? 'bg-accent-soft' : ''}`}
          >
            <Icon name={props.icon} />
            {props.badge !== undefined && (
              <span
                aria-hidden="true"
                className="absolute -top-1 right-1 min-w-5 rounded-full bg-rose-600 px-1.5 text-center text-xs leading-5 font-bold text-white"
              >
                {props.badge}
              </span>
            )}
          </span>
          {props.label}
          {props.extra && <span className="sr-only">{props.extra}</span>}
        </>
      )}
    </NavLink>
  )
}
