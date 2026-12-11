import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useState } from 'react'
import { api, type User } from '../api/client'
import { ReminderSettings } from '../components/ReminderSettings'
import { ServiceSettings } from '../components/ServiceSettings'
import { LanguageSelect, useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { useMe } from '../lib/me'

const field = 'w-full rounded-lg border border-stone-300 bg-white px-3 py-2 dark:border-stone-700 dark:bg-stone-900'
const button =
  'rounded-lg bg-stone-900 px-4 py-2 font-medium text-white disabled:opacity-40 dark:bg-white dark:text-stone-900'

export function Account() {
  const { t } = useI18n()
  const me = useMe()
  const qc = useQueryClient()
  const logout = useMutation({
    mutationFn: api.logout,
    onSuccess: () => {
      qc.clear()
      qc.setQueryData(['auth'], { loggedIn: false })
    },
  })
  return (
    <section className="space-y-8">
      <div>
        <h1 className="text-2xl font-semibold">{me.displayName}</h1>
        <p className="text-sm text-stone-500">
          {t.account.signedInAs(me.username)}
          {me.isAdmin && ` · ${t.account.admin}`}
        </p>
      </div>
      <LanguageSelect />
      <ReminderSettings />
      <ChangePassword />
      <Backup />
      {me.isAdmin && <Users />}
      {me.isAdmin && <ServiceSettings />}
      <button type="button" className="underline" onClick={() => logout.mutate()}>
        {t.account.logout}
      </button>
    </section>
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
    <form onSubmit={submit} className="space-y-3">
      <h2 className="text-lg font-semibold">{t.account.changePassword}</h2>
      <label className="block">
        <span className="mb-1 block text-sm">{t.account.current}</span>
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
        <span className="mb-1 block text-sm">{t.account.newPassword}</span>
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
        <p role="alert" className="text-rose-700 dark:text-rose-400">
          {errorText(t, change.error)}
        </p>
      )}
      {change.isSuccess && (
        <p role="status" className="text-emerald-700 dark:text-emerald-400">
          {t.account.changed}
        </p>
      )}
      <button type="submit" className={button} disabled={change.isPending}>
        {t.account.change}
      </button>
    </form>
  )
}

function Backup() {
  const { t } = useI18n()
  const me = useMe()
  return (
    <div className="space-y-3">
      <h2 className="text-lg font-semibold">{t.backup.title}</h2>
      <p className="text-sm text-stone-600 dark:text-stone-400">{t.backup.exportHint}</p>
      <a href="/api/export" download className={`inline-block ${button}`}>
        {t.backup.export}
      </a>
      {me.isAdmin && (
        <>
          <p className="text-sm text-stone-600 dark:text-stone-400">{t.backup.fullHint}</p>
          <a href="/api/backup" download className={`inline-block ${button}`}>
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
    <div className="space-y-3">
      <h2 className="text-lg font-semibold">{t.account.accounts}</h2>
      <p className="text-sm text-stone-600 dark:text-stone-400">{t.account.accountsHint}</p>
      {users.isError && <p role="alert">{t.common.loadFailed(errorText(t, users.error))}</p>}
      <ul className="space-y-2">
        {users.data?.map((u) => (
          <UserRow key={u.id} user={u} />
        ))}
      </ul>
      {adding ? (
        <UserForm onDone={() => setAdding(false)} />
      ) : (
        <button type="button" className="underline" onClick={() => setAdding(true)}>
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
    <li className="flex items-center justify-between gap-3 rounded-xl border border-stone-200 p-3 dark:border-stone-800">
      <div>
        <div className="font-medium">
          {user.displayName}
          {user.isAdmin && <span className="ml-2 text-xs text-stone-500">{t.account.admin}</span>}
          {user.id === me.id && <span className="ml-2 text-xs text-stone-500">{t.account.you}</span>}
        </div>
        <div className="text-sm text-stone-500">
          {user.username} · {t.account.entries(user.entries)}
        </div>
      </div>
      <button type="button" className="text-sm underline" onClick={() => setEditing(true)}>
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
      <form onSubmit={submit} className="space-y-3 rounded-xl border border-stone-300 p-4 dark:border-stone-700">
        {!user && (
          <label className="block">
            <span className="mb-1 block text-sm">{t.account.username}</span>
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
          <span className="mb-1 block text-sm">{t.account.displayName}</span>
          <input
            className={field}
            value={displayName}
            placeholder={username}
            onChange={(e) => setDisplayName(e.target.value)}
          />
        </label>
        <label className="block">
          <span className="mb-1 block text-sm">{user ? t.account.keepPassword : t.account.startPassword}</span>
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
        <label className="flex items-center gap-3">
          <input type="checkbox" className="h-5 w-5" checked={isAdmin} onChange={(e) => setIsAdmin(e.target.checked)} />
          {t.account.isAdmin}
        </label>
        {error && (
          <p role="alert" className="text-rose-700 dark:text-rose-400">
            {errorText(t, error)}
          </p>
        )}
        <div className="flex flex-wrap items-center gap-4">
          <button type="submit" className={button} disabled={save.isPending}>
            {user ? t.account.save : t.account.create}
          </button>
          <button type="button" className="underline" onClick={onDone}>
            {t.common.cancel}
          </button>
          {user &&
            user.id !== me.id &&
            (confirmDelete ? (
              <span className="flex flex-wrap gap-3 text-sm">
                {t.account.deleteQuestion(user.entries)}
                <button type="button" className="font-semibold text-rose-700 underline" onClick={() => remove.mutate()}>
                  {t.account.yesDelete}
                </button>
                <button type="button" className="underline" onClick={() => setConfirmDelete(false)}>
                  {t.account.no}
                </button>
              </span>
            ) : (
              <button
                type="button"
                className="text-rose-700 underline dark:text-rose-400"
                onClick={() => setConfirmDelete(true)}
              >
                {t.account.deleteAccount}
              </button>
            ))}
        </div>
      </form>
    </li>
  )
}
