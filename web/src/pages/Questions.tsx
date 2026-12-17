import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, type ReactNode, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { api, type Question } from '../api/client'
import { JournalTabs } from '../components/JournalTabs'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { formatDay } from '../lib/labels'
import { card, field, hint, pageTitle, primary, sectionLabel, shortTextArea, textButton, twoColumns } from '../lib/ui'

export function Questions() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const members = useQuery({ queryKey: ['members'], queryFn: ({ signal }) => api.members(signal) })
  const list = useQuery({ queryKey: ['questions'], queryFn: ({ signal }) => api.questions(signal) })
  // A person's page links here with ?to= to ask them.
  const [params] = useSearchParams()
  const [to, setTo] = useState(params.get('to') ?? '')
  const [text, setText] = useState('')
  const refresh = () => qc.invalidateQueries({ queryKey: ['questions'] })
  const ask = useMutation({
    mutationFn: () => api.ask(Number(to || members.data?.[0]?.id), text),
    onSuccess: () => {
      setText('')
      void refresh()
    },
  })
  const withdraw = useMutation({ mutationFn: api.withdraw, onSuccess: refresh })
  const decline = useMutation({
    mutationFn: ({ id, declined }: { id: number; declined: boolean }) => api.decline(id, declined),
    onSuccess: refresh,
  })
  const failed = ask.error ?? withdraw.error ?? decline.error

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (text.trim()) ask.mutate()
  }

  return (
    <section className="space-y-6">
      <JournalTabs scope="family" current="questions" />
      <div className="space-y-1">
        <h1 className={pageTitle}>{t.questions.heading}</h1>
        <p className={hint}>{t.questions.hint}</p>
      </div>

      {members.isSuccess && members.data.length === 0 ? (
        <p className="text-muted">{t.questions.nobody}</p>
      ) : (
        <form onSubmit={submit} className={`${card} space-y-3 p-4 lg:max-w-2xl`}>
          <h2 className="text-lg font-semibold">{t.questions.ask}</h2>
          <label className="block space-y-1">
            <span className="text-sm font-medium">{t.questions.to}</span>
            <select
              className={field}
              value={to || String(members.data?.[0]?.id ?? '')}
              onChange={(e) => setTo(e.target.value)}
            >
              {members.data?.map((m) => (
                <option key={m.id} value={m.id}>
                  {m.displayName}
                </option>
              ))}
            </select>
          </label>
          <label className="block space-y-1">
            <span className="text-sm font-medium">{t.questions.text}</span>
            <textarea
              className={shortTextArea}
              placeholder={t.questions.placeholder}
              maxLength={300}
              value={text}
              onChange={(e) => setText(e.target.value)}
            />
          </label>
          <button type="submit" className={primary} disabled={!text.trim() || !members.data || ask.isPending}>
            {t.questions.send}
          </button>
          {ask.isSuccess && (
            <p role="status" className="text-success">
              {t.questions.sent(ask.data.to.displayName)}
            </p>
          )}
        </form>
      )}
      {failed && <p role="alert">{errorText(t, failed)}</p>}
      {list.isError && <p role="alert">{t.common.loadFailed(errorText(t, list.error))}</p>}

      <div className={twoColumns}>
        <section aria-labelledby="received" className="space-y-3">
          <h2 id="received" className={sectionLabel}>
            {t.questions.received}
          </h2>
          {list.isSuccess && list.data.received.length === 0 && (
            <p className="text-muted">{t.questions.noneReceived}</p>
          )}
          {list.data?.received.map((q) => (
            <QuestionCard key={q.id} q={q} who={t.questions.from(q.from.displayName)}>
              {q.answered ? (
                <Answers q={q} />
              ) : q.declined ? (
                <>
                  <span className="text-muted">{t.questions.declined}</span>
                  <button
                    type="button"
                    className={`${textButton} text-accent`}
                    onClick={() => decline.mutate({ id: q.id, declined: false })}
                  >
                    {t.questions.undecline}
                  </button>
                </>
              ) : (
                <>
                  <Link to={`/?question=${q.id}`} className={primary}>
                    {t.questions.answer}
                  </Link>
                  <button
                    type="button"
                    className={`${textButton} text-muted`}
                    onClick={() => decline.mutate({ id: q.id, declined: true })}
                  >
                    {t.questions.decline}
                  </button>
                </>
              )}
            </QuestionCard>
          ))}
        </section>

        <section aria-labelledby="asked" className="space-y-3">
          <h2 id="asked" className={sectionLabel}>
            {t.questions.asked}
          </h2>
          {list.isSuccess && list.data.asked.length === 0 && <p className="text-muted">{t.questions.noneAsked}</p>}
          {list.data?.asked.map((q) => (
            <QuestionCard key={q.id} q={q} who={t.questions.toName(q.to.displayName)}>
              {q.answers.length > 0 ? (
                <Answers q={q} />
              ) : (
                <span className="text-muted">{q.declined ? t.questions.declined : t.questions.waiting}</span>
              )}
              <button type="button" className={`${textButton} text-muted`} onClick={() => withdraw.mutate(q.id)}>
                {t.questions.withdraw}
              </button>
            </QuestionCard>
          ))}
        </section>
      </div>
    </section>
  )
}

function QuestionCard({ q, who, children }: { q: Question; who: string; children: ReactNode }) {
  const { t } = useI18n()
  return (
    <article className={`${card} space-y-2 p-4`}>
      <p className="flex justify-between gap-2 text-sm text-muted">
        <span className="font-medium">{who}</span>
        <time dateTime={q.createdAt}>{formatDay(q.createdAt, t.locale)}</time>
      </p>
      <h3 className="font-display text-xl leading-snug">{q.text}</h3>
      <div className="flex flex-wrap items-center gap-2">{children}</div>
    </article>
  )
}

function Answers({ q }: { q: Question }) {
  const { t } = useI18n()
  if (q.answers.length === 0) return <span className="text-muted">{t.questions.answered}</span>
  return (
    <>
      {q.answers.map((id, i) => (
        <Link key={id} to={`/entry/${id}`} className={`${textButton} -ml-2 text-accent`}>
          {q.answers.length === 1 ? t.questions.readAnswer : t.questions.readAnswers(i + 1)}
        </Link>
      ))}
    </>
  )
}
