import { useState } from 'react'
import { quietButton } from './AppShell'

// CopyButton copies text to the clipboard and says so for a moment.
export function CopyButton({ text, label }: { text: string; label: string }) {
  const [copied, setCopied] = useState(false)
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text)
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    } catch {
      setCopied(false) // clipboard blocked: the number is on screen to copy by hand
    }
  }
  return (
    <button type="button" aria-label={label} className={`${quietButton} px-2 py-0.5 text-xs`} onClick={copy}>
      <span aria-live="polite">{copied ? 'Copied' : 'Copy'}</span>
    </button>
  )
}
