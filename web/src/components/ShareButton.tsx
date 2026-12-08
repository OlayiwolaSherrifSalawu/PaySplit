import { useState } from 'react'
import { quietButton } from './AppShell'

type Props = {
  label: string // the button's accessible name, e.g. "Share account details"
  title: string
  text?: string // shared as text
  file?: () => Promise<File> // or fetched and shared as a file
}

// ShareButton uses the system share sheet when the browser has one
// (mostly phones). Otherwise text is copied ("Copied") and a file is
// downloaded, so the button always does something useful.
export function ShareButton({ label, title, text, file }: Props) {
  const [state, setState] = useState<'idle' | 'busy' | 'copied' | 'failed'>('idle')

  const share = async () => {
    setState('busy')
    try {
      if (file) {
        const f = await file()
        if (typeof navigator.share === 'function' && navigator.canShare?.({ files: [f] })) {
          await navigator.share({ title, files: [f] })
        } else {
          download(f)
        }
        setState('idle')
        return
      }
      if (typeof navigator.share === 'function') {
        await navigator.share({ title, text })
        setState('idle')
        return
      }
      await navigator.clipboard.writeText(text ?? '')
      setState('copied')
      setTimeout(() => setState('idle'), 2000)
    } catch (err) {
      // Closing the share sheet is not an error.
      setState(err instanceof DOMException && err.name === 'AbortError' ? 'idle' : 'failed')
    }
  }

  return (
    <button type="button" aria-label={label} disabled={state === 'busy'} className={`${quietButton} px-2 py-0.5 text-xs`} onClick={share}>
      <span aria-live="polite">{state === 'copied' ? 'Copied' : state === 'failed' ? "Couldn't share" : 'Share'}</span>
    </button>
  )
}

function download(f: File) {
  const url = URL.createObjectURL(f)
  const a = document.createElement('a')
  a.href = url
  a.download = f.name
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
