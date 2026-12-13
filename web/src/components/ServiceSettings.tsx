import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useState } from 'react'
import { ApiError, api, type PullLine, type Setting, type TestResult } from '../api/client'
import { useI18n } from '../i18n'
import type { Messages } from '../i18n/en'
import { errorText } from '../lib/errors'
import { card, field, hint, primary, textButton } from '../lib/ui'

const groups = [
  { service: 'stt', names: ['sttUrl', 'sttModel', 'sttLanguage', 'sttKey'] },
  { service: 'llm', names: ['llmApi', 'llmUrl', 'llmModel', 'llmKey'] },
  { service: 'gotree', names: ['gotreeUrl', 'gotreeToken'] },
] as const

/** Admin form for the transcription and language model services. */
export function ServiceSettings() {
  const { t } = useI18n()
  const settings = useQuery({ queryKey: ['settings'], queryFn: ({ signal }) => api.settings(signal) })
  return (
    <div className={`${card} space-y-3 p-4`}>
      <h2 className="text-lg font-semibold">{t.settings.heading}</h2>
      <p className={hint}>{t.settings.hint}</p>
      {settings.isError && <p role="alert">{t.common.loadFailed(errorText(t, settings.error))}</p>}
      {settings.data && <SettingsForm key={JSON.stringify(settings.data)} settings={settings.data} />}
    </div>
  )
}

function SettingsForm({ settings }: { settings: Setting[] }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const byName = Object.fromEntries(settings.map((s) => [s.name, s]))
  const [values, setValues] = useState<Record<string, string>>(() =>
    Object.fromEntries(settings.map((s) => [s.name, s.secret || !s.overridden ? '' : s.value])),
  )
  const [resetSecrets, setResetSecrets] = useState<string[]>([])

  const save = useMutation({
    mutationFn: () => {
      const changes: Record<string, string | null> = {}
      for (const s of settings) {
        const v = values[s.name]?.trim() ?? ''
        if (s.secret) {
          if (v) changes[s.name] = v
          else if (resetSecrets.includes(s.name)) changes[s.name] = null
        } else if (v !== (s.overridden ? s.value : '')) {
          changes[s.name] = v === '' ? null : v
        }
      }
      return api.updateSettings(changes)
    },
    onSuccess: (data) => qc.setQueryData(['settings'], data),
  })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    save.mutate()
  }
  const set = (name: string, v: string) => setValues((x) => ({ ...x, [name]: v }))

  return (
    <form onSubmit={submit} className="space-y-6">
      {groups.map((g) => (
        <fieldset key={g.service} className="space-y-3 rounded-xl border border-line p-4">
          <legend className="px-1 font-semibold">{t.settings.groups[g.service]}</legend>
          {g.service === 'gotree' && <p className={hint}>{t.settings.gotreeHint}</p>}
          {g.names.map((name) => {
            const s = byName[name]
            if (!s) return null
            const label = t.settings.labels[name]
            if (s.secret) {
              const resetting = resetSecrets.includes(name)
              return (
                <label key={name} className="block">
                  <span className="mb-1 block text-sm font-medium">{label}</span>
                  <input
                    type="password"
                    autoComplete="off"
                    className={field}
                    value={values[name] ?? ''}
                    placeholder={s.set ? t.settings.secretSet : t.settings.secretUnset}
                    onChange={(e) => set(name, e.target.value)}
                  />
                  {s.overridden && (
                    <button
                      type="button"
                      className={`${textButton} -ml-2 text-accent`}
                      aria-pressed={resetting}
                      onClick={() => setResetSecrets((r) => (resetting ? r.filter((n) => n !== name) : [...r, name]))}
                    >
                      {resetting ? t.settings.undoReset : t.settings.reset(s.defaultSet)}
                    </button>
                  )}
                </label>
              )
            }
            if (name === 'llmApi') {
              return (
                <label key={name} className="block">
                  <span className="mb-1 block text-sm font-medium">{label}</span>
                  <select className={field} value={values[name] ?? ''} onChange={(e) => set(name, e.target.value)}>
                    <option value="">{t.settings.defaultOption(s.default)}</option>
                    <option value="ollama">Ollama</option>
                    <option value="openai">{t.settings.openai}</option>
                  </select>
                </label>
              )
            }
            return (
              <label key={name} className="block">
                <span className="mb-1 block text-sm font-medium">{label}</span>
                <input
                  className={field}
                  value={values[name] ?? ''}
                  placeholder={s.default || t.settings.empty}
                  autoCapitalize="none"
                  spellCheck={false}
                  onChange={(e) => set(name, e.target.value)}
                />
                {name === 'sttLanguage' && <span className={`mt-1 block ${hint}`}>{t.settings.languageHint}</span>}
                {name === 'llmModel' && <span className={`mt-1 block ${hint}`}>{t.settings.modelHint}</span>}
              </label>
            )
          })}
          {g.service === 'llm' && byName.llmApi?.value === 'ollama' && (
            <OllamaModel url={byName.llmUrl?.value ?? ''} model={byName.llmModel?.value ?? ''} />
          )}
          <ServiceTest service={g.service} />
        </fieldset>
      ))}
      {save.isError && (
        <p role="alert" className="text-danger">
          {errorText(t, save.error)}
        </p>
      )}
      {save.isSuccess && (
        <p role="status" className="text-success">
          {t.settings.saved}
        </p>
      )}
      <button type="submit" disabled={save.isPending} className={primary}>
        {t.settings.save}
      </button>
    </form>
  )
}

/** The test's detail in the interface language when the server gave a code for it. */
function testDetail(t: Messages, r: TestResult) {
  if (r.code === 'gotree_ok')
    return t.settings.gotreeOk(String(r.params?.version ?? ''), Number(r.params?.persons ?? 0))
  if (r.code) return errorText(t, new ApiError(0, r.detail, r.code, r.params))
  return r.detail
}

function ServiceTest({ service }: { service: 'stt' | 'llm' | 'gotree' }) {
  const { t } = useI18n()
  const test = useMutation({ mutationFn: () => api.testService(service) })
  return (
    <div>
      <div className="flex flex-wrap items-center gap-x-2">
        <button
          type="button"
          className={`${textButton} -ml-2 text-accent`}
          disabled={test.isPending}
          onClick={() => test.mutate()}
        >
          {test.isPending ? t.settings.testing : t.settings.test}
        </button>
        <span className={hint}>{t.settings.testHint}</span>
      </div>
      {test.data && (
        <p role="status" className={`mt-1 text-sm break-words ${test.data.ok ? 'text-success' : 'text-danger'}`}>
          {test.data.ok ? '✓' : '✗'} {testDetail(t, test.data)} ({test.data.seconds.toFixed(1)} s)
        </p>
      )}
      {test.isError && <p className="mt-1 text-sm text-danger">{errorText(t, test.error)}</p>}
    </div>
  )
}

/** Whether the saved model is on the Ollama server, with a button to download it there. */
function OllamaModel({ url, model }: { url: string; model: string }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const queryKey = ['ollamaModel', url, model]
  const status = useQuery({
    queryKey,
    queryFn: ({ signal }) => api.modelStatus(signal),
    refetchInterval: (q) => (q.state.data?.pulling ? 5000 : false),
  })
  const [line, setLine] = useState<PullLine | null>(null)
  const pull = useMutation({
    mutationFn: () => api.pullModel(setLine),
    onSettled: () => {
      setLine(null)
      qc.invalidateQueries({ queryKey })
    },
  })
  const st = status.data
  const percent = line?.total ? Math.floor(((line.completed ?? 0) / line.total) * 100) : null

  return (
    <div className="text-sm">
      {status.isPending && <p className="text-muted">{t.settings.modelChecking}</p>}
      {status.isError && <p className="text-danger">{errorText(t, status.error)}</p>}
      {st?.error && <p className="break-words text-danger">{t.settings.modelUnknown(st.error)}</p>}
      {st && !st.error && st.present && <p className="text-success">✓ {t.settings.modelPresent(st.model)}</p>}
      {st && !st.error && !st.present && !pull.isPending && (
        <p className="text-warning">
          {st.pulling ? t.settings.modelPulling(st.model) : t.settings.modelMissing(st.model)}
        </p>
      )}
      {st && !st.error && !st.present && !st.pulling && (
        <button
          type="button"
          className={`${textButton} -ml-2 text-accent`}
          disabled={pull.isPending}
          onClick={() => {
            pull.reset()
            pull.mutate()
          }}
        >
          {pull.isPending ? t.settings.downloading : t.settings.download}
        </button>
      )}
      {pull.isPending && (
        <div role="status" className="mt-1 space-y-1">
          <p className="break-words">
            {line?.status ?? t.settings.downloadStarting}
            {percent !== null && ` – ${percent} %`}
          </p>
          {percent !== null && (
            <progress className="w-full" max={100} value={percent} aria-label={t.settings.downloadProgress} />
          )}
          <p className="text-muted">{t.settings.downloadHint}</p>
        </div>
      )}
      {pull.isSuccess && (
        <p role="status" className="mt-1 text-success">
          {t.settings.downloaded}
        </p>
      )}
      {pull.isError && (
        <p role="alert" className="mt-1 break-words text-danger">
          {t.settings.downloadFailed(errorText(t, pull.error))}
        </p>
      )}
    </div>
  )
}
