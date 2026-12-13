import { Version } from '../components/Version'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useState } from 'react'
import { api } from '../api/client'
import { LanguageSelect, useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { field, primary } from '../lib/ui'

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
  return (
    <main className="mx-auto flex min-h-dvh max-w-sm flex-col justify-center p-6">
      <h1 className="mb-8 text-center font-display text-4xl font-semibold">Tagebuch</h1>
      <form onSubmit={submit} className="space-y-4">
        <label className="block">
          <span className="mb-1 block text-sm font-medium text-muted">{t.login.username}</span>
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
          <span className="mb-1 block text-sm font-medium text-muted">{t.login.password}</span>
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
          <p role="alert" className="text-danger">
            {errorText(t, login.error)}
          </p>
        )}
        <button type="submit" disabled={login.isPending} className={`${primary} w-full text-lg`}>
          {t.login.submit}
        </button>
      </form>
      <div className="mt-8 text-center">
        <LanguageSelect />
      </div>
      <Version className="mt-6 text-center" />
    </main>
  )
}
