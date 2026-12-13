import { useQuery } from '@tanstack/react-query'
import { api } from '../api/client'
import { useI18n } from '../i18n'

/**
 * The app's version, and the server's when it differs: an installed app can
 * run an older cached build than the server it talks to.
 */
export function Version({ className = '' }: { className?: string }) {
  const { t } = useI18n()
  const auth = useQuery({ queryKey: ['auth'], queryFn: ({ signal }) => api.authState(signal), enabled: false })
  const server = auth.data?.version
  const text = server && server !== APP_VERSION ? t.app.versions(APP_VERSION, server) : t.app.version(APP_VERSION)
  return <p className={`text-sm text-muted ${className}`}>{text}</p>
}
