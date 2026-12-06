import { useState, type ReactNode } from 'react'
import { errorMessage } from '../lib/api'
import { m } from '../lib/i18n'
import { Alert } from './Alert'
import { Modal } from './Modal'

/**
 * Asks before an action. Cancel has the focus, so Enter never destroys
 * anything by accident. A failed action stays open and says why.
 */
export function ConfirmDialog({
  open,
  title,
  confirmLabel,
  danger = false,
  onConfirm,
  onClose,
  children,
}: {
  open: boolean
  title: string
  confirmLabel: string
  danger?: boolean
  onConfirm: () => Promise<void>
  onClose: () => void
  children: ReactNode
}) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  function close() {
    if (busy) return
    setError('')
    onClose()
  }

  async function confirm() {
    setBusy(true)
    setError('')
    try {
      await onConfirm()
      onClose()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal open={open} title={title} onClose={close}>
      <p className="muted">{children}</p>
      {error && <Alert>{error}</Alert>}
      <div className="modal-actions">
        <button type="button" className="btn btn-outline btn-sm" onClick={close} disabled={busy} autoFocus>
          {m.cancel()}
        </button>
        <button
          type="button"
          className={`btn btn-sm ${danger ? 'btn-danger-solid' : 'btn-primary'}`}
          onClick={confirm}
          disabled={busy}
        >
          {confirmLabel}
        </button>
      </div>
    </Modal>
  )
}
