import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useState } from 'react'
import { api } from '../api/client'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { card, field, hint, primary, textButton } from '../lib/ui'

/**
 * Connects the account's own Immich library with an API key; shown once an
 * admin set Immich up. In the admin's Immich settings it sits right below
 * the address (inline), since the key belongs to the account, not the server.
 */
export function ImmichSettings({ inline = false }: { inline?: boolean }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const state = useQuery({ queryKey: ['immich-me'], queryFn: ({ signal }) => api.immichMe(signal) })
  const [key, setKey] = useState('')
  const done = (s: Awaited<ReturnType<typeof api.immichMe>>) => {
    qc.setQueryData(['immich-me'], s)
    setKey('')
  }
  const connect = useMutation({ mutationFn: api.setImmichKey, onSuccess: done })
  const disconnect = useMutation({ mutationFn: api.clearImmichKey, onSuccess: done })
  if (!state.data?.configured) {
    return inline && state.isSuccess ? <p className={hint}>{t.immich.addressFirst}</p> : null
  }
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (key.trim()) connect.mutate(key.trim())
  }
  const s = state.data
  return (
    <section className={inline ? 'space-y-3' : `${card} space-y-3 p-4`}>
      {inline ? (
        <h3 className="font-semibold">{t.immich.own}</h3>
      ) : (
        <h2 className="text-lg font-semibold">{t.immich.heading}</h2>
      )}
      {s.connected ? (
        <div className="flex flex-wrap items-center gap-x-3">
          <p role="status">{t.immich.connected(s.name ?? '')}</p>
          <button type="button" className={`${textButton} text-accent`} onClick={() => disconnect.mutate()}>
            {t.immich.disconnect}
          </button>
        </div>
      ) : (
        <form onSubmit={submit} className="space-y-3">
          <p className={hint}>{t.immich.hint}</p>
          {s.error === 'immich_key' && <p className="text-danger">{t.immich.broken}</p>}
          <label className="block">
            <span className="mb-1 block text-sm font-medium">{t.immich.key}</span>
            <input
              type="password"
              autoComplete="off"
              className={field}
              value={key}
              onChange={(e) => setKey(e.target.value)}
            />
          </label>
          <button type="submit" className={primary} disabled={!key.trim() || connect.isPending}>
            {t.immich.connect}
          </button>
        </form>
      )}
      {(connect.error ?? disconnect.error) && (
        <p role="alert" className="text-danger">
          {errorText(t, connect.error ?? disconnect.error)}
        </p>
      )}
    </section>
  )
}
