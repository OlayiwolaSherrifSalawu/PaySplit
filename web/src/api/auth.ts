import { api } from './client'

// Mirrors userJSON in backend/internal/identity/adapters/http/handlers.go.
export type User = {
  id: string
  firstName: string
  lastName: string
  email: string
  role: 'customer' | 'admin'
  emailVerified: boolean
}

type Message = { message: string }

export type RegisterInput = { firstName: string; lastName: string; email: string; password: string; confirmPassword: string }

export const register = (input: RegisterInput) => api<Message>('POST', '/auth/register', input)
export const verifyEmail = (token: string) => api<Message>('POST', '/auth/verify-email', { token })
export const resendVerification = (email: string) => api<Message>('POST', '/auth/resend-verification', { email })
export const login = (email: string, password: string) => api<{ user: User }>('POST', '/auth/login', { email, password })
export const adminLogin = (email: string, password: string) => api<{ user: User }>('POST', '/admin/auth/login', { email, password })
export const logout = () => api<void>('POST', '/auth/logout')
export const me = () => api<{ user: User }>('GET', '/auth/me')
export const forgotPassword = (email: string) => api<Message>('POST', '/auth/forgot-password', { email })
export const resetPassword = (token: string, password: string, confirmPassword: string) =>
  api<Message>('POST', '/auth/reset-password', { token, password, confirmPassword })
