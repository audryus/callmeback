import type { ReactNode } from 'react'
import { CircleAlert, CircleCheck, TriangleAlert } from 'lucide-react'

const icons = { error: CircleAlert, success: CircleCheck, warning: TriangleAlert }

/**
 * A message in the page. Errors interrupt screen readers (role alert);
 * success and warnings wait their turn (role status).
 */
export function Alert({ tone = 'error', children }: { tone?: keyof typeof icons; children: ReactNode }) {
  const Icon = icons[tone]
  return (
    <p className={`alert alert-${tone}`} role={tone === 'error' ? 'alert' : 'status'}>
      <Icon size={18} aria-hidden="true" />
      <span>{children}</span>
    </p>
  )
}
