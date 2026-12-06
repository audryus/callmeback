import { useEffect, useId, useRef, type ReactNode } from 'react'

/**
 * A modal on the native <dialog>: the browser traps focus, closes it on Esc
 * and draws the (blurred) backdrop. A click on the backdrop closes it too.
 */
export function Modal({
  open,
  title,
  onClose,
  children,
}: {
  open: boolean
  title: string
  onClose: () => void
  children: ReactNode
}) {
  const ref = useRef<HTMLDialogElement>(null)
  const titleId = useId()

  useEffect(() => {
    const dialog = ref.current
    if (!dialog) return
    if (open && !dialog.open) dialog.showModal()
    if (!open && dialog.open) dialog.close()
  }, [open])

  return (
    <dialog
      ref={ref}
      className="modal"
      aria-labelledby={titleId}
      // Esc: let React's state close it, so open stays the truth.
      onCancel={(e) => {
        e.preventDefault()
        onClose()
      }}
      // The dialog itself is only the target when the click lands outside
      // its content, on the backdrop.
      onClick={(e) => e.target === e.currentTarget && onClose()}
    >
      <div className="modal-body">
        <h2 id={titleId}>{title}</h2>
        {children}
      </div>
    </dialog>
  )
}
