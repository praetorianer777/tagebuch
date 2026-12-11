import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'
import { Link, NavLink, Navigate, Route, Routes, useLocation } from 'react-router'
import { useRegisterSW } from 'virtual:pwa-register/react'
import { UNAUTHORIZED_EVENT, type User, api } from './api/client'
import { useI18n } from './i18n'
import { MeContext } from './lib/me'
import { flushPending } from './lib/uploads'
import { Account } from './pages/Account'
import { EntryPage } from './pages/EntryPage'
import { Journal } from './pages/Journal'
import { Login } from './pages/Login'
import { People } from './pages/People'
import { Record } from './pages/Record'
import { Review } from './pages/Review'

export function App() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const auth = useQuery({ queryKey: ['auth'], queryFn: api.authState, staleTime: Number.POSITIVE_INFINITY })

  useEffect(() => {
    const onUnauthorized = () => qc.setQueryData(['auth'], { loggedIn: false })
    window.addEventListener(UNAUTHORIZED_EVENT, onUnauthorized)
    return () => window.removeEventListener(UNAUTHORIZED_EVENT, onUnauthorized)
  }, [qc])

  if (auth.isPending) return null
  if (auth.isError) {
    return (
      <main className="mx-auto max-w-md p-6">
        <p role="alert">{t.app.offline}</p>
        <button
          type="button"
          className="mt-4 rounded-lg bg-stone-900 px-4 py-2 text-white"
          onClick={() => auth.refetch()}
        >
          {t.app.retry}
        </button>
      </main>
    )
  }
  if (!auth.data.loggedIn || !auth.data.user) return <Login />
  return (
    <MeContext.Provider value={auth.data.user}>
      <Shell me={auth.data.user} />
    </MeContext.Provider>
  )
}

function Shell({ me }: { me: User }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const status = useQuery({
    queryKey: ['status'],
    queryFn: ({ signal }) => api.status(signal),
    refetchInterval: 15000,
  })
  const toReview = (status.data?.counts.review ?? 0) + (status.data?.counts.failed ?? 0)
  const {
    needRefresh: [needRefresh],
    updateServiceWorker,
  } = useRegisterSW()

  useEffect(() => {
    const flush = () =>
      void flushPending(me.id).then((r) => {
        if (r.uploaded > 0) void qc.invalidateQueries()
      })
    flush()
    window.addEventListener('online', flush)
    const t = setInterval(flush, 60000)
    return () => {
      window.removeEventListener('online', flush)
      clearInterval(t)
    }
  }, [qc, me.id])

  const location = useLocation()
  const people = location.pathname === '/people'
  const familyPeople = people && new URLSearchParams(location.search).get('scope') === 'family'
  const tab = ({ isActive }: { isActive: boolean }) =>
    `flex flex-1 flex-col items-center gap-0.5 py-2 text-xs ${isActive ? 'font-semibold text-stone-900 dark:text-white' : 'text-stone-500'}`

  return (
    <div className="mx-auto flex min-h-dvh max-w-2xl flex-col">
      {needRefresh && (
        <div className="flex items-center justify-between gap-2 bg-amber-100 px-4 py-2 text-sm text-amber-950">
          {t.app.update}
          <button type="button" className="font-semibold underline" onClick={() => updateServiceWorker(true)}>
            {t.app.reload}
          </button>
        </div>
      )}
      <header className="flex items-center justify-end px-4 pt-3 text-sm text-stone-500">
        <Link to="/account" className="rounded-full px-3 py-1 hover:bg-stone-100 dark:hover:bg-stone-800">
          {me.displayName} ⚙
        </Link>
      </header>
      <main className="flex-1 px-4 pt-1 pb-24">
        <Routes>
          <Route path="/" element={<Record />} />
          <Route path="/review" element={<Review />} />
          <Route path="/journal" element={<Journal scope="mine" />} />
          <Route path="/family" element={<Journal scope="family" />} />
          <Route path="/people" element={<People />} />
          <Route path="/entry/:id" element={<EntryPage />} />
          <Route path="/account" element={<Account />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </main>
      <nav
        aria-label={t.app.nav}
        className="fixed inset-x-0 bottom-0 border-t border-stone-200 bg-white/95 pb-[env(safe-area-inset-bottom)] backdrop-blur dark:border-stone-800 dark:bg-stone-900/95"
      >
        <div className="mx-auto flex max-w-2xl">
          <NavLink to="/" end className={tab}>
            <span aria-hidden="true" className="text-xl">
              🎙️
            </span>
            {t.app.record}
          </NavLink>
          <NavLink to="/review" className={tab}>
            <span aria-hidden="true" className="relative text-xl">
              ✅
              {toReview > 0 && (
                <span className="absolute -top-1 -right-3 rounded-full bg-rose-600 px-1.5 text-[10px] font-bold text-white">
                  {toReview}
                </span>
              )}
            </span>
            {t.app.review}
            {toReview > 0 && <span className="sr-only">{t.app.open(toReview)}</span>}
          </NavLink>
          <NavLink to="/journal" className={({ isActive }) => tab({ isActive: isActive || (people && !familyPeople) })}>
            <span aria-hidden="true" className="text-xl">
              📖
            </span>
            {t.app.journal}
          </NavLink>
          <NavLink to="/family" className={({ isActive }) => tab({ isActive: isActive || familyPeople })}>
            <span aria-hidden="true" className="text-xl">
              👪
            </span>
            {t.app.family}
          </NavLink>
        </div>
      </nav>
    </div>
  )
}
