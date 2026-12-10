import { useQuery } from '@tanstack/react-query'
import { ApiError } from '../api/client'
import { me, type User } from '../api/auth'

// useMe asks the server who is signed in. null means signed out (401);
// the server's session check is the only source of truth.
export function useMe() {
  return useQuery<User | null>({
    queryKey: ['me'],
    queryFn: async () => {
      try {
        return (await me()).user
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) return null
        throw err
      }
    },
    retry: false,
    staleTime: 30_000,
  })
}

export const homeFor = (user: User) => (user.role === 'admin' ? '/admin' : '/dashboard')

// safeNext only allows same-site paths, so a crafted ?next=https://evil.com
// can't bounce a user to another site after sign-in (an "open redirect").
export function safeNext(next: string | null): string | null {
  // Browsers read a backslash as a slash, so "/\evil.com" is "//evil.com".
  return next && next.startsWith('/') && !next.startsWith('//') && !next.includes('\\') ? next : null
}
