import { useEffect, useRef, useState, type ReactNode } from 'react'
import { quietButton } from './AppShell'

const dangerQuiet = quietButton.replace('text-ink', 'text-loss')
const dangerFilled =
  'inline-flex items-center justify-center rounded-xl bg-loss px-3 py-2 text-sm font-medium text-white hover:bg-red-800 focus:outline-none focus-visible:ring-2 focus-visible:ring-red-600 focus-visible:ring-offset-2 disabled:opacity-60'

// ConfirmButton is a two-step destructive action: the first click asks
// ("Delete Rent?"), and only "Yes, delete" acts. It's inline rather than a
// modal, so it stays next to the thing it's about. Focus moves to the
// confirm button, and back to the trigger on Cancel.
export function ConfirmButton({ verb, name, busy, busyText, note, onConfirm }: {
  verb: string // "Delete", "Archive", "Remove"
  name: string // what it acts on, e.g. the rule's name
  busy: boolean
  busyText: string
  note?: ReactNode // what happens, e.g. "Its history is kept."
  onConfirm: () => void
}) {
  const [asking, setAsking] = useState(false)
  const trigger = useRef<HTMLButtonElement>(null)
  const returnFocus = useRef(false)

  useEffect(() => {
    if (!asking && returnFocus.current) {
      trigger.current?.focus()
      returnFocus.current = false
    }
  }, [asking])

  if (!asking) {
    return (
      <button ref={trigger} type="button" aria-label={`${verb} ${name}`} disabled={busy} className={dangerQuiet}
        onClick={() => setAsking(true)}>
        {busy ? busyText : verb}
      </button>
    )
  }
  return (
    <ConfirmPrompt verb={verb} name={name} busy={busy} note={note}
      onConfirm={() => {
        setAsking(false)
        onConfirm()
      }}
      onCancel={() => {
        returnFocus.current = true
        setAsking(false)
      }} />
  )
}

// ConfirmPrompt is the question itself, for places where the trigger stays
// put and the question shows elsewhere (a table row's icon button, with the
// question in the row below). The confirm button takes focus; Escape and
// Cancel call onCancel, which should put focus back on the trigger.
export function ConfirmPrompt({ verb, name, busy, note, onConfirm, onCancel }: {
  verb: string
  name: string
  busy: boolean
  note?: ReactNode
  onConfirm: () => void
  onCancel: () => void
}) {
  const yes = useRef<HTMLButtonElement>(null)
  useEffect(() => yes.current?.focus(), [])
  return (
    <div role="group" aria-label={`${verb} ${name}?`}
      className="flex w-full flex-wrap items-center gap-2 rounded-xl border border-[#f0c9c9] bg-loss-bg p-2 pl-3 text-sm"
      onKeyDown={(e) => {
        if (e.key === 'Escape') onCancel()
      }}>
      <span className="mr-auto text-loss">
        <span className="font-medium">{verb} {name}?</span>
        {note && <span className="block text-xs text-label">{note}</span>}
      </span>
      <button ref={yes} type="button" disabled={busy} className={dangerFilled} onClick={onConfirm}>
        Yes, {verb.toLowerCase()}
      </button>
      <button type="button" className={quietButton} onClick={onCancel}>Cancel</button>
    </div>
  )
}
