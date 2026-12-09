import { useQuery } from '@tanstack/react-query'
import { api, ApiError, errorText } from './client'

// Web push (FR-24). The server answers /push/key only when push is set up;
// a 404 means there's no switch to show.
export const usePushKey = () =>
  useQuery({ queryKey: ['push-key'], queryFn: () => api<{ publicKey: string }>('GET', '/push/key'), retry: false, staleTime: Infinity })

export const pushSupported = () => typeof navigator !== 'undefined' && 'serviceWorker' in navigator && 'PushManager' in window

// The VAPID public key is base64url; subscribe wants the raw bytes.
function keyBytes(base64url: string): Uint8Array<ArrayBuffer> {
  const padded = (base64url + '='.repeat((4 - (base64url.length % 4)) % 4)).replace(/-/g, '+').replace(/_/g, '/')
  const raw = atob(padded)
  const out = new Uint8Array(new ArrayBuffer(raw.length))
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i)
  return out
}

// pushError is the sentence to show when turning push on or off fails:
// the server's message, the blocked-permission hint, or a plain fallback
// (browser errors are too technical to show as they are).
export class PushBlocked extends Error {}
export function pushError(err: unknown): string {
  if (err instanceof ApiError || err instanceof PushBlocked) return err instanceof ApiError ? errorText(err) : err.message
  return "This browser couldn't change notifications. Try again, or use another browser."
}

export async function currentSubscription(): Promise<PushSubscription | null> {
  const reg = await navigator.serviceWorker.getRegistration()
  return (await reg?.pushManager.getSubscription()) ?? null
}

// enablePush asks for permission, registers the service worker, subscribes
// and tells the server. Throws with a message to show if any step fails.
export async function enablePush(publicKey: string): Promise<void> {
  if ((await Notification.requestPermission()) !== 'granted') {
    throw new PushBlocked('Your browser blocked notifications. Allow them for this site, then try again.')
  }
  await navigator.serviceWorker.register('/sw.js')
  const reg = await navigator.serviceWorker.ready
  const sub = await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: keyBytes(publicKey) })
  await api<void>('POST', '/push/subscriptions', sub.toJSON())
}

export async function disablePush(): Promise<void> {
  const sub = await currentSubscription()
  if (!sub) return
  await api<void>('DELETE', '/push/subscriptions', { endpoint: sub.endpoint })
  await sub.unsubscribe()
}

// forgetPush is the best-effort cleanup when a session ends, so the next
// person on a shared browser doesn't get this customer's notices. With a
// session (sign-out) it also tells the server; without one (the account
// was just closed) it only unsubscribes here, and the server drops the
// endpoint the next time the push service answers that it's gone.
export async function forgetPush({ server }: { server: boolean }): Promise<void> {
  if (!pushSupported()) return
  try {
    if (server) {
      await disablePush()
      return
    }
    await (await currentSubscription())?.unsubscribe()
  } catch {
    // never block signing out on this
  }
}
