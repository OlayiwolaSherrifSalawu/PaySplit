// Client-side checks so people see problems instantly. The backend repeats
// every check and is the authority; these messages match its wording.

export const passwordRules = ['At least 8 characters', 'At least one letter and one digit']

export function passwordProblem(pw: string): string | true {
  const length = [...pw].length // count characters, not UTF-16 units, like the Go backend counts runes
  if (length === 0) return 'Enter a password'
  if (length < 8) return 'Use at least 8 characters'
  if (length > 128) return 'Use at most 128 characters'
  if (!/\p{L}/u.test(pw) || !/\p{Nd}/u.test(pw)) return 'Include at least one letter and one digit'
  return true
}

export function confirmProblem(confirm: string, password: string): string | true {
  if (!confirm) return 'Confirm your password'
  return confirm === password || 'Passwords do not match'
}

export function emailProblem(email: string): string | true {
  if (!email.trim()) return 'Enter your email address'
  return /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim()) || 'Enter a valid email address'
}

export const required = (message: string) => (v: string) => (v.trim() ? true : message)
