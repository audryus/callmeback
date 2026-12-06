import { useState } from 'react'
import { Check, Copy } from 'lucide-react'
import { m } from '../lib/i18n'

/** A button that copies text and says so for two seconds. */
export function CopyButton({ text, label = m.copy() }: { text: string; label?: string }) {
  const [copied, setCopied] = useState(false)
  async function copy() {
    await navigator.clipboard.writeText(text)
    setCopied(true)
    setTimeout(() => setCopied(false), 2000)
  }
  return (
    <button type="button" className="btn btn-outline btn-sm" onClick={copy} aria-live="polite">
      {copied ? <Check size={16} aria-hidden="true" /> : <Copy size={16} aria-hidden="true" />}
      {copied ? m.copied() : label}
    </button>
  )
}
