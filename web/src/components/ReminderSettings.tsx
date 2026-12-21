import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useState } from 'react'
import { api } from '../api/client'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { currentSubscription, pushProblem, requestPermission, subscribe, timeZone } from '../lib/push'
import { card, hint, primary, textButton } from '../lib/ui'

async function load(signal: AbortSignal) {
  const problem = await pushProblem()
  if (problem) return { problem, subscription: null, state: null }
  const subscription = await currentSubscription()
  const state = await api.reminder(subscription?.endpoint, signal)
  return { problem, subscription, state }
}

/** The daily reminders of this device, sent as push notifications. */
export function ReminderSettings() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const query = useQuery({ queryKey: ['reminder'], queryFn: ({ signal }) => load(signal) })
  const [time, setTime] = useState('')
  // null while unchanged; empty means no second time.
  const [second, setSecond] = useState<string | null>(null)
  const reminder = query.data?.state?.reminder ?? null
  const shown = time || reminder?.time || '20:00'
  const shownSecond = second ?? reminder?.secondTime ?? ''
  const unchanged = !!reminder && shown === reminder.time && shownSecond === (reminder.secondTime ?? '')

  const save = useMutation({
    mutationFn: async (permission: Promise<NotificationPermission> | null) => {
      if (permission && (await permission) !== 'granted') {
        void qc.invalidateQueries({ queryKey: ['reminder'] })
        return
      }
      const subscription = await subscribe(query.data?.state?.publicKey ?? '')
      await api.saveReminder({
        subscription: subscription.toJSON(),
        time: shown,
        secondTime: shownSecond,
        timeZone: timeZone(),
        title: t.reminder.notificationTitle,
        body: t.reminder.notificationBody,
        morningBody: t.reminder.notificationMorning,
        questionTitle: t.reminder.questionTitle,
      })
      await qc.invalidateQueries({ queryKey: ['reminder'] })
      setTime('')
      setSecond(null)
    },
  })
  const turnOff = useMutation({
    mutationFn: async () => {
      const subscription = query.data?.subscription
      if (subscription) {
        await api.deleteReminder(subscription.endpoint)
        await subscription.unsubscribe()
      }
      await qc.invalidateQueries({ queryKey: ['reminder'] })
    },
  })

  const submit = (e: FormEvent) => {
    e.preventDefault()
    save.mutate(reminder ? null : requestPermission())
  }
  const error = save.error ?? turnOff.error ?? query.error

  return (
    <form onSubmit={submit} className={`${card} space-y-3 p-4`}>
      <h2 className="text-lg font-semibold">{t.reminder.heading}</h2>
      <p className={hint}>{t.reminder.hint}</p>
      <p className={hint}>{t.reminder.ios}</p>
      {query.isPending && <p>{t.common.loading}</p>}
      {query.data?.problem === 'unsupported' && <p role="status">{t.reminder.unsupported}</p>}
      {query.data?.problem === 'denied' && <p role="status">{t.reminder.denied}</p>}
      {query.data?.state && (
        <>
          {reminder && (
            <p role="status" className="text-success">
              {t.reminder.on([reminder.time, reminder.secondTime].filter(Boolean).sort())}
            </p>
          )}
          <div className="flex flex-wrap items-end gap-x-4 gap-y-3">
            <label className="block">
              <span className="mb-1 block text-sm font-medium">{t.reminder.time}</span>
              <input
                type="time"
                required
                className="min-h-11 rounded-lg border border-line-strong bg-surface px-3 py-2 text-base text-ink"
                value={shown}
                onChange={(e) => setTime(e.target.value)}
              />
            </label>
            {shownSecond ? (
              <>
                <label className="block">
                  <span className="mb-1 block text-sm font-medium">{t.reminder.secondTime}</span>
                  <input
                    type="time"
                    className="min-h-11 rounded-lg border border-line-strong bg-surface px-3 py-2 text-base text-ink"
                    value={shownSecond}
                    onChange={(e) => setSecond(e.target.value)}
                  />
                </label>
                <button type="button" className={textButton} onClick={() => setSecond('')}>
                  {t.reminder.removeSecond}
                </button>
              </>
            ) : (
              <button
                type="button"
                className={textButton}
                onClick={() => setSecond(shown < '12:00' ? '20:00' : '08:00')}
              >
                {t.reminder.addSecond}
              </button>
            )}
            <button type="submit" className={primary} disabled={save.isPending || turnOff.isPending || unchanged}>
              {reminder ? t.reminder.save : t.reminder.turnOn}
            </button>
            {reminder && (
              <button
                type="button"
                className={textButton}
                disabled={turnOff.isPending}
                onClick={() => turnOff.mutate()}
              >
                {t.reminder.turnOff}
              </button>
            )}
          </div>
        </>
      )}
      {error && (
        <p role="alert" className="text-danger">
          {t.reminder.failed(errorText(t, error))}
        </p>
      )}
    </form>
  )
}
