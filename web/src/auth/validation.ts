// Client-side checks so people see problems instantly. The backend repeats
// every check and is the authority; these messages match its wording.

export const passwordRules = ['At least 8 characters', 'At least one letter and one digit']

// passwordChecks drive the live checklist; same rules as passwordProblem.
export const passwordChecks: { label: string; ok: (pw: string) => boolean }[] = [
  { label: passwordRules[0], ok: (pw) => [...pw].length >= 8 },
  { label: passwordRules[1], ok: (pw) => /\p{L}/u.test(pw) && /\p{Nd}/u.test(pw) },
]

// Common mail domains. suggestEmail offers the closest one when the typed
// domain is one or two letters off (gmial.com → gmail.com), so a typo
// doesn't create an account whose verification email never arrives.
const mailDomains = ['gmail.com', 'yahoo.com', 'outlook.com', 'hotmail.com', 'icloud.com', 'ymail.com', 'live.com', 'aol.com', 'protonmail.com']

function distance(a: string, b: string): number {
  const d = Array.from({ length: a.length + 1 }, (_, i) => [i, ...Array(b.length).fill(0)])
  for (let j = 1; j <= b.length; j++) d[0][j] = j
  for (let i = 1; i <= a.length; i++) {
    for (let j = 1; j <= b.length; j++) {
      d[i][j] = Math.min(d[i - 1][j] + 1, d[i][j - 1] + 1, d[i - 1][j - 1] + (a[i - 1] === b[j - 1] ? 0 : 1))
    }
  }
  return d[a.length][b.length]
}

export function suggestEmail(email: string): string | null {
  const at = email.trim().lastIndexOf('@')
  if (at < 1) return null
  const local = email.trim().slice(0, at)
  const domain = email.trim().slice(at + 1).toLowerCase()
  if (!domain || mailDomains.includes(domain)) return null
  let best: string | null = null
  let bestDistance = 3
  for (const d of mailDomains) {
    const n = distance(domain, d)
    if (n < bestDistance) [best, bestDistance] = [d, n]
  }
  return best ? `${local}@${best}` : null
}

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
