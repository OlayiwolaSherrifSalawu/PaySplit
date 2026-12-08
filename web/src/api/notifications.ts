import { useQuery } from '@tanstack/react-query'
import { api } from './client'

// Mirrors notificationsapp.PreferencesView (FR-24). channels are the ones
// this deployment can deliver; the in-app notice is always on.
export type EventPref = { event: string; label: string; required: boolean; channels: Record<string, boolean> }
export type Preferences = { channels: string[]; events: EventPref[] }

export const channelLabel: Record<string, string> = { email: 'email', push: 'browser', sms: 'SMS' }

// Why a required notice can't be switched off, per event.
export const requiredReason: Record<string, string> = {
  transfer_failed: "Always on: you need to know when money doesn't arrive.",
  verification_result: 'Always on: it says whether you can use PaySplit.',
}

export const useNotificationPrefs = () =>
  useQuery({ queryKey: ['notification-preferences'], queryFn: () => api<Preferences>('GET', '/notification-preferences') })

export const setPreference = (event: string, channel: string, enabled: boolean) =>
  api<Preferences>('PUT', '/notification-preferences', { event, channel, enabled })

// Mirrors notificationsapp.InboxView: the newest 30 notices.
export type Notice = { id: string; event: string; title: string; body: string; readAt: string | null; createdAt: string }
export type Inbox = { unread: number; items: Notice[] }

// The bell polls once a minute, so a salary that lands shows without a reload.
export const useInbox = () =>
  useQuery({ queryKey: ['notifications'], queryFn: () => api<Inbox>('GET', '/notifications'), refetchInterval: 60_000 })

export const markAllRead = () => api<void>('POST', '/notifications/read')
