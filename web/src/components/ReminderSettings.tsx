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

/** The daily reminder of this device, sent as a push notification. */
export function ReminderSettings() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const query = useQuery({ queryKey: ['reminder'], queryFn: ({ signal }) => load(signal) })
  const [time, setTime] = useState('')
  const reminder = query.data?.state?.reminder ?? null
  const shown = time || reminder?.time || '20:00'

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
        timeZone: timeZone(),
        title: t.reminder.notificationTitle,
        body: t.reminder.notificationBody,
        questionTitle: t.reminder.questionTitle,
      })
      setTime('')
      await qc.invalidateQueries({ queryKey: ['reminder'] })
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
              {t.reminder.on(reminder.time)}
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
            <button
              type="submit"
              className={primary}
              disabled={save.isPending || turnOff.isPending || (!!reminder && shown === reminder.time)}
            >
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
