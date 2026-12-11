import { useState } from 'react'
import { useI18n } from '../i18n'
import { dismissInstall, installDismissed, useInstall } from '../lib/install'
import { card, hint, primary, textButton } from '../lib/ui'
import { Icon } from './Icon'

function IosHint() {
  const { t } = useI18n()
  return (
    <p className="flex items-start gap-2">
      <Icon name="share" size={20} className="mt-0.5 shrink-0 text-accent" />
      <span>{t.install.ios}</span>
    </p>
  )
}

/** A dismissible invitation to install the app; it stays away once dismissed on this device. */
export function InstallBanner() {
  const { t } = useI18n()
  const { mode, install } = useInstall()
  const [dismissed, setDismissed] = useState(installDismissed)
  if (dismissed || (mode !== 'prompt' && mode !== 'ios')) return null
  return (
    <aside aria-label={t.install.heading} className={`${card} w-full space-y-3 p-4`}>
      <p className="flex items-start gap-3">
        <Icon name="install" className="mt-0.5 shrink-0 text-accent" />
        <span>{t.install.banner}</span>
      </p>
      {mode === 'ios' && <IosHint />}
      <div className="flex flex-wrap items-center justify-end gap-x-6 gap-y-2">
        <button
          type="button"
          className={`${textButton} text-muted`}
          onClick={() => {
            dismissInstall()
            setDismissed(true)
          }}
        >
          {t.install.dismiss}
        </button>
        {mode === 'prompt' && (
          <button type="button" className={primary} onClick={() => void install()}>
            {t.install.install}
          </button>
        )}
      </div>
    </aside>
  )
}

/** The install button of the account page, shown wherever installing is possible. */
export function InstallSection() {
  const { t } = useI18n()
  const { mode, install } = useInstall()
  if (mode !== 'prompt' && mode !== 'ios') return null
  return (
    <div className={`${card} space-y-3 p-4`}>
      <h2 className="text-lg font-semibold">{t.install.heading}</h2>
      <p className={hint}>{t.install.banner}</p>
      {mode === 'ios' ? (
        <IosHint />
      ) : (
        <button type="button" className={primary} onClick={() => void install()}>
          <Icon name="install" size={20} />
          {t.install.install}
        </button>
      )}
    </div>
  )
}
