import { useEffect, useId, useRef, useState } from 'react'
import { useLocation } from 'react-router'
import { Check, ChevronDown, Globe } from 'lucide-react'
import { getLocale, localeNames, locales, localizeHref, m, type Locale } from '../lib/i18n'

const short: Record<Locale, string> = { en: 'EN', 'pt-BR': 'PT', de: 'DE' }

/**
 * A dropdown of links to this page in each language. Links, not a <select>:
 * changing language loads the page under its new prefix, and crawlers can
 * follow them. Closes on Escape, a click outside, or focus leaving it.
 */
export function LanguageSwitch() {
  const { pathname, search, hash } = useLocation()
  const current = getLocale()
  const [open, setOpen] = useState(false)
  const root = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  const menu = useId()

  useEffect(() => {
    if (!open) return
    const outside = (e: PointerEvent) => {
      if (!root.current?.contains(e.target as Node)) setOpen(false)
    }
    const escape = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      setOpen(false)
      button.current?.focus()
    }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('keydown', escape)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('keydown', escape)
    }
  }, [open])

  return (
    <div
      className="lang"
      ref={root}
      onBlur={(e) => {
        if (!root.current?.contains(e.relatedTarget as Node)) setOpen(false)
      }}
    >
      <button
        ref={button}
        type="button"
        className="lang-button"
        aria-expanded={open}
        aria-controls={menu}
        aria-label={`${m.language()}: ${localeNames[current]}`}
        onClick={() => setOpen((o) => !o)}
      >
        <Globe size={16} aria-hidden="true" />
        {short[current]}
        <ChevronDown size={14} aria-hidden="true" />
      </button>
      <ul id={menu} className="lang-menu" hidden={!open}>
        {locales.map((locale) => (
          <li key={locale}>
            <a
              href={localizeHref(pathname + search + hash, { locale })}
              hrefLang={locale}
              lang={locale}
              aria-current={locale === current ? 'true' : undefined}
            >
              {localeNames[locale]}
              {locale === current && <Check size={16} aria-hidden="true" />}
            </a>
          </li>
        ))}
      </ul>
    </div>
  )
}
