// The page's language comes from its URL: English at /, the others under a
// prefix (/pt-BR/…, /de/…). Texts live in web/messages/{locale}.json and
// compile to ./paraglide; use them as m.key().
import { baseLocale, getLocale, locales } from './paraglide/runtime'

export { m } from './paraglide/messages'
export { getLocale, localizeHref, deLocalizeHref, locales } from './paraglide/runtime'
export type { Locale } from './paraglide/runtime'

/** Each language's name in itself, for the switcher. */
export const localeNames: Record<(typeof locales)[number], string> = {
  en: 'English',
  'pt-BR': 'Português',
  de: 'Deutsch',
}

/** The router's basename: the language prefix, so routes and links stay unprefixed. */
export function basename(): string {
  const locale = getLocale()
  return locale === baseLocale ? '/' : `/${locale}`
}
