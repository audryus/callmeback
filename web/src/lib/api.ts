import { localizeHref, m } from './i18n'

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

export type User = { id: string; email: string; self_hosted: boolean; limits: Limits }

/** The server's limits (CALLMEBACK_* settings); durations in seconds. */
export type Limits = {
  endpoints_per_user: number
  callbacks_per_user: number
  requests_per_endpoint: number
  request_retention: number
  delivery_attempts: number
  delivery_retention: number
  deleted_callback_retention: number
}

export type Endpoint = {
  id: string
  name: string
  url: string
  created_at: string
  callback_count: number
  last_callback_at: string | null
  /** The signed-in user may clear and delete it; anyone with the link reads it. */
  owner: boolean
  keep: number // how many requests the server keeps, the newest
}

/**
 * The URL to send callbacks to, on the origin this page came from. Whatever
 * serves the page also serves /c/ and /f/ (Go, or Vite's proxy in dev), so
 * this works even when CALLMEBACK_PUBLIC_URL names another port, as
 * Endpoint.url does.
 */
export const captureUrl = (id: string) => `${location.origin}/c/${id}`

/** The URL a callback receives on: what the user gives their services. */
export const forwardUrl = (id: string) => `${location.origin}/f/${id}`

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

/** A forward of an endpoint to the user's URL ("callback" in the UI). Its
 * fixed headers are secret: the API gives back their names only. */
export type Forward = {
  id: string
  name: string
  url: string
  idempotency_header: string
  header_names: string[]
  created_at: string
  /** Set once deleted: read-only, kept until sent or 24 hours. */
  deleted_at: string | null
  /** A localhost URL: sent by its owner's open app, not by the server. */
  via_browser: boolean
}

/** One try to send a delivery. status_code is 0 when no answer came. */
export type Attempt = {
  started_at: string
  duration_ms: number
  status_code: number
  error: string
  body: string
  body_encoding: 'utf8' | 'base64'
}

/** One received request on its way to the forward's URL, with its newest attempts, oldest first. */
export type Delivery = {
  id: string
  callback_id: string
  method: string
  path: string
  received_at: string
  status: 'pending' | 'delivered' | 'failed'
  created_at: string
  finished_at: string | null
  attempts: Attempt[]
}

// The API's error codes in the page's language. The API's own message, in
// English, is the fallback for a code the frontend doesn't know yet.
const apiMessages: Record<string, () => string> = {
  INTERNAL_ERROR: m.api_internal_error,
  INVALID_REQUEST: m.api_invalid_request,
  UNAUTHORIZED: m.api_unauthorized,
  FORBIDDEN: m.api_forbidden,
  NOT_FOUND: m.api_not_found,
  INVALID_CODE: m.api_invalid_code,
  TOO_MANY_REQUESTS: m.api_too_many_requests,
  SIGN_IN_REQUIRED: m.api_sign_in_required,
  SIGN_IN_FAILED: m.api_sign_in_failed,
  ENDPOINT_NOT_FOUND: m.api_endpoint_not_found,
  CALLBACK_NOT_FOUND: m.api_callback_not_found,
  PAYLOAD_TOO_LARGE: m.api_payload_too_large,
  ENDPOINT_LIMIT: m.api_endpoint_limit,
  FORWARD_NOT_FOUND: m.api_forward_not_found,
  FORWARD_LIMIT: m.api_forward_limit,
  INVALID_URL: m.api_invalid_url,
  INVALID_HEADER: m.api_invalid_header,
}

/** What to tell the user about a failed call. */
export function errorMessage(err: unknown): string {
  if (!(err instanceof ApiError)) return m.error_generic()
  return apiMessages[err.code]?.() ?? err.message
}

/** A sign-in failure the backend reports as ?auth_error=<code>. */
export function authErrorMessage(code: string): string {
  if (code === 'INVALID_CODE') return m.auth_error_invalid_code()
  if (code === 'INTERNAL_ERROR') return m.api_internal_error()
  return m.api_sign_in_failed()
}

/**
 * The ?return_to path to land on after sign-in, if it stays on this site.
 * Mirrors the backend's returnPath. It is the browser's path, language
 * prefix included: the backend sends the browser straight there.
 */
export function returnPath(p: string | null): string {
  if (!p || !p.startsWith('/') || p.startsWith('//') || p.includes('\\')) return localizeHref('/app')
  return p
}

/** Digits in the emailed sign-in code: Supabase's OTP length (Auth → Email). */
export const EMAIL_CODE_LENGTH = 8
