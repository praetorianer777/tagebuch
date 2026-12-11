import { useMutation, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useState } from 'react'
import { api } from '../api/client'
import { LanguageSelect, useI18n } from '../i18n'

export function Login() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const login = useMutation({
    mutationFn: () => api.login(username, password),
    onSuccess: (data) => {
      qc.removeQueries({ predicate: (q) => q.queryKey[0] !== 'auth' })
      qc.setQueryData(['auth'], data)
    },
  })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    login.mutate()
  }
  const field =
    'w-full rounded-lg border border-stone-300 bg-white px-3 py-2 text-lg dark:border-stone-700 dark:bg-stone-900'
  return (
    <main className="mx-auto flex min-h-dvh max-w-sm flex-col justify-center p-6">
      <h1 className="mb-6 text-center text-3xl font-semibold">Tagebuch</h1>
      <form onSubmit={submit} className="space-y-4">
        <label className="block">
          <span className="mb-1 block text-sm text-stone-600 dark:text-stone-400">{t.login.username}</span>
          <input
            autoComplete="username"
            autoCapitalize="none"
            required
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            className={field}
          />
        </label>
        <label className="block">
          <span className="mb-1 block text-sm text-stone-600 dark:text-stone-400">{t.login.password}</span>
          <input
            type="password"
            autoComplete="current-password"
            required
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            className={field}
          />
        </label>
        {login.isError && (
          <p role="alert" className="text-rose-700 dark:text-rose-400">
            {login.error.message === 'wrong username or password' ? t.login.wrong : login.error.message}
          </p>
        )}
        <button
          type="submit"
          disabled={login.isPending}
          className="w-full rounded-lg bg-stone-900 py-3 text-lg font-semibold text-white disabled:opacity-50 dark:bg-white dark:text-stone-900"
        >
          {t.login.submit}
        </button>
      </form>
      <div className="mt-8 text-center">
        <LanguageSelect />
      </div>
    </main>
  )
}
