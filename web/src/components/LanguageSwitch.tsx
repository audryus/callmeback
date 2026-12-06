import { useLocation } from 'react-router'
import { getLocale, localeNames, locales, localizeHref, m } from '../lib/i18n'

/**
 * Links to this page in each language. Plain links, not a select: changing
 * language loads the page under its new prefix, and crawlers can follow them.
 */
export function LanguageSwitch() {
  const { pathname, search, hash } = useLocation()
  const current = getLocale()
  return (
    <nav className="lang" aria-label={m.language()}>
      {locales.map((locale) => (
        <a
          key={locale}
          href={localizeHref(pathname + search + hash, { locale })}
          hrefLang={locale}
          lang={locale}
          aria-current={locale === current ? 'true' : undefined}
        >
          {localeNames[locale]}
        </a>
      ))}
    </nav>
  )
}
