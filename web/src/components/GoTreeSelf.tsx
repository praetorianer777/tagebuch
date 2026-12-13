import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useState } from 'react'
import { api, type GoTreePerson } from '../api/client'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { card, field, hint, secondary, textButton } from '../lib/ui'

/** "Anna Weber (1950–2020)": the name with the years GoTree knows, to tell people of the same name apart. */
export function personWithYears(p: GoTreePerson) {
  const year = (d: string) => d.match(/\d{4}/)?.[0] ?? ''
  const born = year(p.birthDate)
  const died = year(p.deathDate)
  if (!born && !died) return p.name
  return `${p.name} (${born}–${died})`
}

/** Who the account owner is in GoTree; shown only once an admin set GoTree up. */
export function GoTreeSelf() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const me = useQuery({ queryKey: ['gotree-me'], queryFn: ({ signal }) => api.gotreeMe(signal) })
  const [searching, setSearching] = useState(false)
  const [q, setQ] = useState('')
  const [submitted, setSubmitted] = useState('')
  const found = useQuery({
    queryKey: ['gotree-search', submitted],
    queryFn: ({ signal }) => api.gotreeSearch(submitted, signal),
    enabled: (searching || !me.data?.person) && submitted !== '',
  })
  const done = (data: Awaited<ReturnType<typeof api.gotreeMe>>) => {
    qc.setQueryData(['gotree-me'], data)
    setSearching(false)
    setSubmitted('')
    setQ('')
  }
  const pick = useMutation({ mutationFn: api.setGotreePerson, onSuccess: done })
  const clear = useMutation({ mutationFn: api.clearGotreePerson, onSuccess: done })

  if (!me.data?.configured) return null
  const person = me.data.person
  const search = (e: FormEvent) => {
    e.preventDefault()
    setSubmitted(q.trim())
  }
  const error = found.error ?? pick.error ?? clear.error

  return (
    <div className={`${card} space-y-3 p-4`}>
      <h2 className="text-lg font-semibold">{t.gotreeSelf.heading}</h2>
      <p className={hint}>{t.gotreeSelf.hint}</p>
      <p className="font-medium">{person ? t.gotreeSelf.you(person.name) : t.gotreeSelf.none}</p>
      {person && !searching && (
        <div className="-ml-2 flex flex-wrap gap-x-4">
          <button type="button" className={`${textButton} text-accent`} onClick={() => setSearching(true)}>
            {t.gotreeSelf.change}
          </button>
          <button
            type="button"
            className={`${textButton} text-danger`}
            disabled={clear.isPending}
            onClick={() => clear.mutate()}
          >
            {t.gotreeSelf.remove}
          </button>
        </div>
      )}
      {(!person || searching) && (
        <form onSubmit={search} className="space-y-3">
          <label className="block">
            <span className="mb-1 block text-sm font-medium">{t.gotreeSelf.search}</span>
            <input
              type="search"
              className={field}
              value={q}
              autoComplete="off"
              onChange={(e) => setQ(e.target.value)}
            />
          </label>
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
            <button type="submit" className={secondary} disabled={!q.trim() || found.isFetching}>
              {t.gotreeSelf.searchButton}
            </button>
            {person && (
              <button type="button" className={textButton} onClick={() => setSearching(false)}>
                {t.common.cancel}
              </button>
            )}
          </div>
        </form>
      )}
      {(searching || !person) && submitted && (
        <>
          {found.data?.length === 0 && <p className={hint}>{t.gotreeSelf.noMatch}</p>}
          {!!found.data?.length && (
            <ul className="space-y-2">
              {found.data.map((p) => (
                <li key={p.id}>
                  <button
                    type="button"
                    className={`${secondary} w-full justify-start text-left`}
                    disabled={pick.isPending}
                    onClick={() => pick.mutate(p.id)}
                  >
                    {t.gotreeSelf.pick(personWithYears(p))}
                  </button>
                </li>
              ))}
            </ul>
          )}
        </>
      )}
      {error && (
        <p role="alert" className="text-danger">
          {errorText(t, error)}
        </p>
      )}
    </div>
  )
}
