import { useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { errorText } from '../api/client'
import { channelLabel, requiredReason, setPreference, useNotificationPrefs, type Preferences } from '../api/notifications'
import { card } from './AppShell'
import { PushToggle } from './PushToggle'
import { Alert } from './ui'

// NotificationPrefs (FR-24): one row per notice, one switch per channel.
// A switch shows its new value at once; if the save fails it goes back.
export function NotificationPrefs() {
  const queryClient = useQueryClient()
  const { data } = useNotificationPrefs()
  const [error, setError] = useState<string | null>(null)

  const toggle = async (event: string, channel: string, enabled: boolean) => {
    const key = ['notification-preferences']
    const before = queryClient.getQueryData<Preferences>(key)
    setError(null)
    queryClient.setQueryData<Preferences>(key, (p) => p && {
      ...p, events: p.events.map((e) => (e.event === event ? { ...e, channels: { ...e.channels, [channel]: enabled } } : e)),
    })
    try {
      queryClient.setQueryData(key, await setPreference(event, channel, enabled))
    } catch (err) {
      queryClient.setQueryData(key, before)
      setError(errorText(err))
    }
  }

  return (
    <section aria-labelledby="notifications" className={card}>
      <h2 id="notifications" className="text-lg font-semibold text-slate-900">Notifications</h2>
      <p className="mt-1 text-sm text-slate-600">You always see every notice in PaySplit. Choose where else they reach you.</p>
      <PushToggle />
      {error && <div className="mt-3"><Alert>{error}</Alert></div>}
      {data && (
        <table className="mt-4 w-full text-sm">
          <thead>
            <tr className="text-left text-slate-500">
              <th scope="col" className="py-2 font-medium">Notice</th>
              {data.channels.map((ch) => <th key={ch} scope="col" className="py-2 font-medium capitalize">{channelLabel[ch] ?? ch}</th>)}
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {data.events.map((e) => (
              <tr key={e.event}>
                <th scope="row" className="py-2 pr-4 text-left font-normal text-slate-900">
                  {e.label}
                  {e.required && <span className="block text-xs text-slate-500">{requiredReason[e.event] ?? 'Always on.'}</span>}
                </th>
                {data.channels.map((ch) => (
                  <td key={ch} className="py-2">
                    <input type="checkbox" aria-label={`${e.label} by ${channelLabel[ch] ?? ch}`}
                      checked={e.channels[ch] ?? true} disabled={e.required}
                      onChange={(ev) => toggle(e.event, ch, ev.target.checked)}
                      className="h-4 w-4 accent-emerald-700 disabled:opacity-60" />
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  )
}
