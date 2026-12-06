import { useState, type Ref } from 'react'

/**
 * The email code, drawn as one box per digit over one real input, so the
 * phone can still fill it in. Digits only, so a code pasted as "1234 5678"
 * works too; onComplete fires with the last digit.
 */
export function CodeInput({
  length,
  value,
  busy,
  label,
  onChange,
  onComplete,
  inputRef,
}: {
  length: number
  value: string
  busy: boolean
  label: string
  onChange: (code: string) => void
  onComplete: (code: string) => void
  inputRef?: Ref<HTMLInputElement>
}) {
  const [focused, setFocused] = useState(false)

  function type(raw: string) {
    const code = raw.replace(/\D/g, '').slice(0, length)
    onChange(code)
    if (code.length === length) onComplete(code)
  }

  // The box the next digit goes in is outlined; the rest show if they're filled.
  function state(i: number): string {
    if (busy) return 'busy'
    if (focused && i === Math.min(value.length, length - 1)) return 'next'
    return value[i] ? 'filled' : ''
  }

  return (
    <label className="code-field">
      <span>{label}</span>
      <span className="code-boxes">
        {Array.from({ length }, (_, i) => (
          <span
            key={i}
            className={`code-box ${state(i)}`}
            // Split in halves, so the code is easier to read back.
            data-gap={length % 2 === 0 && i === length / 2 ? '' : undefined}
            aria-hidden="true"
          >
            {value[i] ?? ''}
          </span>
        ))}
        <input
          ref={inputRef}
          name="code"
          inputMode="numeric"
          autoComplete="one-time-code"
          pattern={`\\d{${length}}`}
          required
          autoFocus
          readOnly={busy}
          value={value}
          onChange={(e) => type(e.target.value)}
          onFocus={() => setFocused(true)}
          onBlur={() => setFocused(false)}
        />
      </span>
    </label>
  )
}
