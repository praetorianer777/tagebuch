import { describe, expect, it } from 'vitest'
import { ApiError } from '../api/client'
import { de } from '../i18n/de'
import { en } from '../i18n/en'
import { errorText } from './errors'

describe('errorText', () => {
  it('translates known codes', () => {
    const wrong = new ApiError(401, 'wrong username or password', 'wrong_credentials')
    expect(errorText(de, wrong)).toBe('Benutzername oder Passwort falsch.')
    expect(errorText(en, wrong)).toBe('Wrong username or password.')
  })

  it('fills in parameters', () => {
    const taken = new ApiError(409, 'username "ben" is taken', 'username_taken', { username: 'ben' })
    expect(errorText(de, taken)).toBe('Der Benutzername „ben“ ist schon vergeben.')
    const short = new ApiError(400, 'password: at least 8 characters', 'password_too_short', { min: 8 })
    expect(errorText(en, short)).toBe('The password needs at least 8 characters.')
  })

  it('falls back to the server text for unknown or missing codes', () => {
    expect(errorText(de, new ApiError(400, 'something new', 'brand_new_code'))).toBe('something new')
    expect(errorText(de, new ApiError(502, 'Bad Gateway'))).toBe('Bad Gateway')
    expect(errorText(de, new ApiError(400, 'odd', 'toString'))).toBe('odd')
    expect(errorText(de, new TypeError('Failed to fetch'))).toBe('Failed to fetch')
  })

  it('has every code in both languages', () => {
    expect(Object.keys(de.errors).sort()).toEqual(Object.keys(en.errors).sort())
  })
})
