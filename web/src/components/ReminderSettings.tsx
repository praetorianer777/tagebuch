import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useState } from 'react'
import { api } from '../api/client'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { currentSubscription, pushProblem, requestPermission, subscribe, timeZone } from '../lib/push'

const button =
  'rounded-lg bg-stone-900 px-4 py-2 font-medium text-white disabled:opacity-40 dark:bg-white dark:text-stone-900'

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
    <form onSubmit={submit} className="space-y-3">
      <h2 className="text-lg font-semibold">{t.reminder.heading}</h2>
      <p className="text-sm text-stone-600 dark:text-stone-400">{t.reminder.hint}</p>
      <p className="text-sm text-stone-600 dark:text-stone-400">{t.reminder.ios}</p>
      {query.isPending && <p>{t.common.loading}</p>}
      {query.data?.problem === 'unsupported' && <p role="status">{t.reminder.unsupported}</p>}
      {query.data?.problem === 'denied' && <p role="status">{t.reminder.denied}</p>}
      {query.data?.state && (
        <>
          {reminder && (
            <p role="status" className="text-emerald-700 dark:text-emerald-400">
              {t.reminder.on(reminder.time)}
            </p>
          )}
          <div className="flex flex-wrap items-end gap-4">
            <label className="block">
              <span className="mb-1 block text-sm">{t.reminder.time}</span>
              <input
                type="time"
                required
                className="rounded-lg border border-stone-300 bg-white px-3 py-2 dark:border-stone-700 dark:bg-stone-900"
                value={shown}
                onChange={(e) => setTime(e.target.value)}
              />
            </label>
            <button
              type="submit"
              className={button}
              disabled={save.isPending || turnOff.isPending || (!!reminder && shown === reminder.time)}
            >
              {reminder ? t.reminder.save : t.reminder.turnOn}
            </button>
            {reminder && (
              <button type="button" className="underline" disabled={turnOff.isPending} onClick={() => turnOff.mutate()}>
                {t.reminder.turnOff}
              </button>
            )}
          </div>
        </>
      )}
      {error && (
        <p role="alert" className="text-rose-700 dark:text-rose-400">
          {t.reminder.failed(errorText(t, error))}
        </p>
      )}
    </form>
  )
}
