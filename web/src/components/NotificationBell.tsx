import { useEffect, useRef, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { formatPaidAt } from '../api/money'
import { markAllRead, useInbox } from '../api/notifications'

// NotificationBell is the in-app notification centre (FR-24). Opening the
// panel marks everything read; Escape closes it and focus goes back to the
// bell.
export function NotificationBell() {
  const queryClient = useQueryClient()
  const { data } = useInbox()
  const [open, setOpen] = useState(false)
  const button = useRef<HTMLButtonElement>(null)
  const unread = data?.unread ?? 0

  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setOpen(false)
        button.current?.focus()
      }
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [open])

  const toggle = async () => {
    const next = !open
    setOpen(next)
    if (next && unread > 0) {
      await markAllRead().catch(() => undefined) // the count just stays until the next poll
      await queryClient.invalidateQueries({ queryKey: ['notifications'] })
    }
  }

  return (
    <div className="relative">
      <button ref={button} type="button" onClick={toggle} aria-expanded={open} aria-controls="notification-panel"
        aria-label={`Notifications, ${unread} unread`}
        className="relative rounded-md p-1.5 text-slate-700 hover:bg-slate-100 focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-600">
        <svg aria-hidden="true" viewBox="0 0 24 24" className="h-5 w-5" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
          <path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9" />
          <path d="M10.3 21a1.94 1.94 0 0 0 3.4 0" />
        </svg>
        {unread > 0 && (
          <span aria-hidden="true" className="absolute -right-1 -top-1 min-w-4 rounded-full bg-red-600 px-1 text-center text-[10px] font-semibold leading-4 text-white">
            {unread > 9 ? '9+' : unread}
          </span>
        )}
      </button>
      {open && (
        <div id="notification-panel" className="absolute right-0 z-10 mt-2 w-80 max-w-[calc(100vw-2rem)] rounded-lg bg-white shadow-lg ring-1 ring-slate-200">
          {data && data.items.length === 0 ? (
            <p className="p-4 text-sm text-slate-600">Nothing yet. You'll see salary, split and transfer news here.</p>
          ) : (
            <ul aria-label="Notifications" className="max-h-96 divide-y divide-slate-100 overflow-y-auto">
              {data?.items.map((n) => (
                <li key={n.id} className="p-3 text-sm">
                  <p className="font-medium text-slate-900">{n.title}</p>
                  <p className="text-slate-700">{n.body}</p>
                  <p className="mt-1 text-xs text-slate-500">{formatPaidAt(n.createdAt)}</p>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </div>
  )
}
