import { useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { errorText } from '../api/client'
import { channelLabel, requiredReason, setPreference, useNotificationPrefs, type Preferences } from '../api/notifications'
import { SettingsSection } from './AppShell'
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
    <SettingsSection id="notifications" title="Notifications">
      <p className="text-sm text-label">You always see every notice in PaySplit. Choose where else they reach you.</p>
      <PushToggle />
      {error && <div className="mt-3"><Alert>{error}</Alert></div>}
      {data && (
        <table className="mt-4 w-full text-sm">
          <thead>
            <tr className="text-left text-label">
              <th scope="col" className="py-2 font-normal">Notice</th>
              {data.channels.map((ch) => <th key={ch} scope="col" className="w-20 py-2 text-right font-normal capitalize">{channelLabel[ch] ?? ch}</th>)}
            </tr>
          </thead>
          <tbody>
            {data.events.map((e) => (
              <tr key={e.event}>
                <th scope="row" className="py-2.5 pr-4 text-left text-base font-normal text-ink">
                  {e.label}
                  {e.required && <span className="block text-xs text-muted">{requiredReason[e.event] ?? 'Always on.'}</span>}
                </th>
                {data.channels.map((ch) => (
                  <td key={ch} className="py-2.5 text-right">
                    {/* A real checkbox, drawn as the Figma switch. */}
                    <label className="relative inline-flex cursor-pointer align-middle">
                      <input type="checkbox" aria-label={`${e.label} by ${channelLabel[ch] ?? ch}`}
                        checked={e.channels[ch] ?? true} disabled={e.required}
                        onChange={(ev) => toggle(e.event, ch, ev.target.checked)} className="peer sr-only" />
                      <span aria-hidden="true"
                        className="h-6 w-10 rounded-full bg-[#e4e4e4] transition-colors after:absolute after:left-0.5 after:top-0.5 after:size-5 after:rounded-full after:bg-white after:shadow after:transition-transform peer-checked:bg-cta peer-checked:after:translate-x-4 peer-focus-visible:ring-2 peer-focus-visible:ring-brand-500 peer-focus-visible:ring-offset-2 peer-disabled:opacity-50" />
                    </label>
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </SettingsSection>
  )
}
