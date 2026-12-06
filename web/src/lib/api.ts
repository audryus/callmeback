// The backend's JSON API. Every call is same-origin (Vite proxies /api in
// development), so the session cookie goes along by itself.

/** An error the API answered: {"error": {"code", "message"}}. */
export class ApiError extends Error {
  status: number
  code: string
  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

export async function api<T>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch(path, {
    method,
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  if (res.status === 204) return undefined as T
  const data = await res.json().catch(() => null)
  if (!res.ok) {
    const e = data?.error
    throw new ApiError(res.status, e?.code ?? 'INTERNAL_ERROR', e?.message ?? 'Something went wrong.')
  }
  return data as T
}

export type User = { id: string; email: string }

export type Endpoint = {
  id: string
  name: string
  url: string
  created_at: string
  callback_count: number
  last_callback_at: string | null
  /** The signed-in user may clear and delete it; anyone with the link reads it. */
  owner: boolean
}

export type CallbackSummary = {
  id: string
  method: string
  path: string
  query: string
  content_type: string
  size: number
  received_at: string
}

export type Callback = Omit<CallbackSummary, 'size'> & {
  headers: Record<string, string[]>
  body: string
  body_encoding: 'utf8' | 'base64'
  remote_addr: string
}

/** Sign-in failures the backend reports as ?auth_error=<code>. */
export const authErrors: Record<string, string> = {
  SIGN_IN_FAILED: 'The sign-in was cancelled or failed. Try again.',
  INVALID_CODE: 'That sign-in link expired. Start again.',
  INTERNAL_ERROR: 'Something went wrong on our side. Try again.',
}

/** The ?return_to path to land on after sign-in, if it stays on this site. Mirrors the backend's returnPath. */
export function returnPath(p: string | null): string {
  if (!p || !p.startsWith('/') || p.startsWith('//') || p.includes('\\')) return '/app'
  return p
}

/** Digits in the emailed sign-in code: Supabase's OTP length (Auth → Email). */
export const EMAIL_CODE_LENGTH = 8
