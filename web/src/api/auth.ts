import { api } from './client'

// Mirrors userJSON in backend/internal/identity/adapters/http/handlers.go.
export type User = {
  id: string
  firstName: string
  lastName: string
  email: string
  phone?: string // admins only; a customer's phone is in verification
  role: 'customer' | 'admin'
  emailVerified: boolean
  createdAt?: string
}

type Message = { message: string }

export type RegisterInput = { firstName: string; lastName: string; email: string; password: string; confirmPassword: string }

export const register = (input: RegisterInput) => api<Message>('POST', '/auth/register', input)
export const verifyEmail = (token: string) => api<Message>('POST', '/auth/verify-email', { token })
export const resendVerification = (email: string) => api<Message>('POST', '/auth/resend-verification', { email })
export const login = (email: string, password: string, remember = false) =>
  api<{ user: User }>('POST', '/auth/login', { email, password, remember })
export const adminLogin = (email: string, password: string) => api<{ user: User }>('POST', '/admin/auth/login', { email, password })
export const logout = () => api<void>('POST', '/auth/logout')
export const me = () => api<{ user: User }>('GET', '/auth/me')
export const forgotPassword = (email: string) => api<Message>('POST', '/auth/forgot-password', { email })
export const resetPassword = (token: string, password: string, confirmPassword: string) =>
  api<Message>('POST', '/auth/reset-password', { token, password, confirmPassword })

// Profile and password for the signed-in user, customer or admin (FR-25, FR-33).
export const updateProfile = (firstName: string, lastName: string, phone: string) =>
  api<{ user: User }>('PATCH', '/auth/me', { firstName, lastName, phone })
// Keeps this session and signs out every other one.
export const changePassword = (currentPassword: string, newPassword: string, confirmPassword: string) =>
  api<Message>('POST', '/auth/me/password', { currentPassword, newPassword, confirmPassword })
// FR-25: closes a customer's own account and ends every session. The
// server refuses while money or a transfer in progress remains.
export const closeAccount = (password: string) => api<void>('POST', '/auth/me/close', { password })
