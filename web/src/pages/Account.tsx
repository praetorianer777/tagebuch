import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { api, type User } from '../api/client'
import { GoTreeSelf } from '../components/GoTreeSelf'
import { ImmichSettings } from '../components/ImmichSettings'
import { InstallSection } from '../components/Install'
import { KnownPeople } from '../components/KnownPeople'
import { ModelAccuracy } from '../components/ModelAccuracy'
import { ReminderSettings } from '../components/ReminderSettings'
import { ServiceSettings } from '../components/ServiceSettings'
import { Version } from '../components/Version'
import { LanguageSelect, useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { forgetUser, markLogoutPending } from '../lib/lastUser'
import { useMe } from '../lib/me'
import { withTimeout } from '../lib/timeout'
import { card, checkRow, field, hint, pageTitle, primary, secondary, textButton } from '../lib/ui'

const section = `${card} space-y-3 p-4`

const tabs = ['me', 'people', 'data', 'admin'] as const
type Tab = (typeof tabs)[number]

export function Account() {
  const { t } = useI18n()
  const me = useMe()
  const [params] = useSearchParams()
  const asked = params.get('tab') as Tab | null
  const shown = tabs.filter((k) => k !== 'admin' || me.isAdmin)
  const current: Tab = asked && shown.includes(asked) ? asked : 'me'
  return (
    <section className="space-y-5">
      <div>
        <h1 className={pageTitle}>{me.displayName}</h1>
        <p className={hint}>
          {t.account.signedInAs(me.username)}
          {me.isAdmin && ` · ${t.account.admin}`}
        </p>
      </div>
      <nav aria-label={t.account.tabsLabel} className="flex border-b border-line">
        {shown.map((k) => (
          <Link
            key={k}
            to={k === 'me' ? '/account' : `/account?tab=${k}`}
            replace
            aria-current={current === k ? 'page' : undefined}
            className={`-mb-px inline-flex min-h-12 flex-1 items-center justify-center border-b-2 px-2 ${
              current === k
                ? 'border-accent font-semibold text-accent'
                : 'border-transparent font-medium text-muted hover:text-ink'
            }`}
          >
            {t.account.tabs[k]}
          </Link>
        ))}
      </nav>
      {current === 'me' && <MeTab />}
      {current === 'people' && (
        <>
          <KnownPeople />
          <GoTreeSelf />
        </>
      )}
      {current === 'data' && <Backup />}
      {current === 'admin' && (
        <>
          <Users />
          <ServiceSettings />
          <ModelAccuracy />
        </>
      )}
    </section>
  )
}

function MeTab() {
  const { t } = useI18n()
  const qc = useQueryClient()
  // Logging out works without the server too; the server ends the session
  // the next time it answers.
  const logout = useMutation({
    mutationFn: () => api.logout(withTimeout(new AbortController().signal, 5000)).catch(markLogoutPending),
    onSuccess: () => {
      forgetUser()
      qc.setQueryData(['auth'], { loggedIn: false })
      qc.removeQueries({ predicate: (q) => q.queryKey[0] !== 'auth' })
    },
  })
  return (
    <>
      <LanguageSelect />
      <InstallSection />
      <ReminderSettings />
      <ImmichSettings />
      <ChangePassword />
      <button type="button" className={secondary} onClick={() => logout.mutate()}>
        {t.account.logout}
      </button>
      <Version />
    </>
  )
}

function ChangePassword() {
  const { t } = useI18n()
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const change = useMutation({
    mutationFn: () => api.changePassword(current, next),
    onSuccess: () => {
      setCurrent('')
      setNext('')
    },
  })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    change.mutate()
  }
  return (
    <form onSubmit={submit} className={section}>
      <h2 className="text-lg font-semibold">{t.account.changePassword}</h2>
      <label className="block">
        <span className="mb-1 block text-sm font-medium">{t.account.current}</span>
        <input
          type="password"
          autoComplete="current-password"
          required
          className={field}
          value={current}
          onChange={(e) => setCurrent(e.target.value)}
        />
      </label>
      <label className="block">
        <span className="mb-1 block text-sm font-medium">{t.account.newPassword}</span>
        <input
          type="password"
          autoComplete="new-password"
          required
          minLength={8}
          className={field}
          value={next}
          onChange={(e) => setNext(e.target.value)}
        />
      </label>
      {change.isError && (
        <p role="alert" className="text-danger">
          {errorText(t, change.error)}
        </p>
      )}
      {change.isSuccess && (
        <p role="status" className="text-success">
          {t.account.changed}
        </p>
      )}
      <button type="submit" className={primary} disabled={change.isPending}>
        {t.account.change}
      </button>
    </form>
  )
}

function Backup() {
  const { t } = useI18n()
  const me = useMe()
  return (
    <div className={section}>
      <h2 className="text-lg font-semibold">{t.backup.title}</h2>
      <p className={hint}>{t.backup.exportHint}</p>
      <a href="/api/export" download className={secondary}>
        {t.backup.export}
      </a>
      {me.isAdmin && (
        <>
          <p className={hint}>{t.backup.fullHint}</p>
          <a href="/api/backup" download className={secondary}>
            {t.backup.full}
          </a>
        </>
      )}
    </div>
  )
}

function Users() {
  const { t } = useI18n()
  const users = useQuery({ queryKey: ['users'], queryFn: ({ signal }) => api.users(signal) })
  const [adding, setAdding] = useState(false)
  return (
    <div className={section}>
      <h2 className="text-lg font-semibold">{t.account.accounts}</h2>
      <p className={hint}>{t.account.accountsHint}</p>
      {users.isError && <p role="alert">{t.common.loadFailed(errorText(t, users.error))}</p>}
      <ul className="space-y-2">
        {users.data?.map((u) => (
          <UserRow key={u.id} user={u} />
        ))}
      </ul>
      {adding ? (
        <UserForm onDone={() => setAdding(false)} />
      ) : (
        <button type="button" className={`${textButton} -ml-2 text-accent`} onClick={() => setAdding(true)}>
          {t.account.add}
        </button>
      )}
    </div>
  )
}

function UserRow({ user }: { user: User }) {
  const { t } = useI18n()
  const me = useMe()
  const [editing, setEditing] = useState(false)
  if (editing) return <UserForm user={user} onDone={() => setEditing(false)} />
  return (
    <li className="flex items-center justify-between gap-3 rounded-xl border border-line py-2 pr-2 pl-3">
      <div>
        <div className="font-medium">
          {user.displayName}
          {user.isAdmin && <span className="ml-2 text-sm font-normal text-muted">{t.account.admin}</span>}
          {user.id === me.id && <span className="ml-2 text-sm font-normal text-muted">{t.account.you}</span>}
        </div>
        <div className="text-sm text-muted">
          {user.username} · {t.account.entries(user.entries)}
        </div>
      </div>
      <button type="button" className={`${textButton} text-accent`} onClick={() => setEditing(true)}>
        {t.account.edit}
      </button>
    </li>
  )
}

function UserForm({ user, onDone }: { user?: User; onDone: () => void }) {
  const { t } = useI18n()
  const me = useMe()
  const qc = useQueryClient()
  const [username, setUsername] = useState(user?.username ?? '')
  const [displayName, setDisplayName] = useState(user?.displayName ?? '')
  const [password, setPassword] = useState('')
  const [isAdmin, setIsAdmin] = useState(user?.isAdmin ?? false)
  const [confirmDelete, setConfirmDelete] = useState(false)

  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ['users'] })
    void qc.invalidateQueries({ queryKey: ['auth'] })
  }
  const save = useMutation({
    mutationFn: () =>
      user
        ? api.updateUser(user.id, { displayName, password, isAdmin })
        : api.createUser({ username, displayName, password, isAdmin }),
    onSuccess: () => {
      refresh()
      onDone()
    },
  })
  const remove = useMutation({
    mutationFn: () => api.deleteUser(user?.id ?? 0),
    onSuccess: () => {
      refresh()
      onDone()
    },
  })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    save.mutate()
  }
  const error = save.error ?? remove.error

  return (
    <li className="list-none">
      <form onSubmit={submit} className="space-y-3 rounded-xl border border-line-strong p-4">
        {!user && (
          <label className="block">
            <span className="mb-1 block text-sm font-medium">{t.account.username}</span>
            <input
              required
              autoCapitalize="none"
              pattern="[a-z0-9][a-z0-9._\-]{0,31}"
              className={field}
              value={username}
              onChange={(e) => setUsername(e.target.value.toLowerCase())}
            />
          </label>
        )}
        <label className="block">
          <span className="mb-1 block text-sm font-medium">{t.account.displayName}</span>
          <input
            className={field}
            value={displayName}
            placeholder={username}
            onChange={(e) => setDisplayName(e.target.value)}
          />
        </label>
        <label className="block">
          <span className="mb-1 block text-sm font-medium">
            {user ? t.account.keepPassword : t.account.startPassword}
          </span>
          <input
            type="password"
            autoComplete="new-password"
            required={!user}
            minLength={8}
            className={field}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </label>
        <label className={checkRow}>
          <input
            type="checkbox"
            className="h-6 w-6 shrink-0 accent-accent"
            checked={isAdmin}
            onChange={(e) => setIsAdmin(e.target.checked)}
          />
          {t.account.isAdmin}
        </label>
        {error && (
          <p role="alert" className="text-danger">
            {errorText(t, error)}
          </p>
        )}
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <button type="submit" className={primary} disabled={save.isPending}>
            {user ? t.account.save : t.account.create}
          </button>
          <button type="button" className={textButton} onClick={onDone}>
            {t.common.cancel}
          </button>
          {user &&
            user.id !== me.id &&
            (confirmDelete ? (
              <span className="flex flex-wrap items-center gap-x-4">
                <span>{t.account.deleteQuestion(user.entries)}</span>
                <button type="button" className={`${textButton} text-danger`} onClick={() => remove.mutate()}>
                  {t.account.yesDelete}
                </button>
                <button type="button" className={textButton} onClick={() => setConfirmDelete(false)}>
                  {t.account.no}
                </button>
              </span>
            ) : (
              <button type="button" className={`${textButton} text-danger`} onClick={() => setConfirmDelete(true)}>
                {t.account.deleteAccount}
              </button>
            ))}
        </div>
      </form>
    </li>
  )
}
