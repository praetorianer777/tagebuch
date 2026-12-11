import { ApiError, type ErrorParams } from '../api/client'
import type { Messages } from '../i18n/en'

type ErrorText = string | ((p: ErrorParams) => string)

/** The error in the interface language: translated by its server code, otherwise the server's English text. */
export function errorText(t: Messages, error: unknown): string {
  if (error instanceof ApiError && Object.hasOwn(t.errors, error.code)) {
    const text = (t.errors as Record<string, ErrorText | undefined>)[error.code]
    if (typeof text === 'function') return text(error.params)
    if (text) return text
  }
  return error instanceof Error ? error.message : String(error)
}
