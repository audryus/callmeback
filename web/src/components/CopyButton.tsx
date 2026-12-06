import { useState } from 'react'
import { Check, Copy } from 'lucide-react'
import { m } from '../lib/i18n'

/**
 * A button that copies text and says so for two seconds. iconOnly keeps the
 * label for screen readers and the tooltip, not on screen.
 */
export function CopyButton({
  text,
  label = m.copy(),
  iconOnly = false,
}: {
  text: string
  label?: string
  iconOnly?: boolean
}) {
  const [copied, setCopied] = useState(false)
  async function copy() {
    await navigator.clipboard.writeText(text)
    setCopied(true)
    setTimeout(() => setCopied(false), 2000)
  }
  return (
    <button
      type="button"
      className={iconOnly ? 'btn btn-icon' : 'btn btn-outline btn-sm'}
      onClick={copy}
      aria-live="polite"
      aria-label={iconOnly ? (copied ? m.copied() : label) : undefined}
      title={iconOnly ? label : undefined}
    >
      {copied ? <Check size={16} aria-hidden="true" /> : <Copy size={16} aria-hidden="true" />}
      {!iconOnly && (copied ? m.copied() : label)}
    </button>
  )
}
