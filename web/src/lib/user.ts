import { useOutletContext } from 'react-router'
import type { User } from './api'

/** The signed-in user and the server's limits, for the pages under /app (its layout provides them). */
export function useUser(): User {
  return useOutletContext<User>()
}
