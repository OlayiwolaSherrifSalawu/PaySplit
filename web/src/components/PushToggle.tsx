import { useEffect, useState } from 'react'
import { currentSubscription, disablePush, enablePush, pushError, pushSupported, usePushKey } from '../api/push'

// PushToggle turns browser notifications on or off for this browser. It
// only shows when the server has push set up and the browser can do it.
export function PushToggle() {
  const { data } = usePushKey()
  const supported = pushSupported()
  const [on, setOn] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!data || !supported) return
    let live = true
    currentSubscription().then((s) => live && setOn(s !== null), () => undefined)
    return () => { live = false }
  }, [data, supported])

  if (!data || !supported) return null

  const toggle = async () => {
    setBusy(true)
    setError(null)
    try {
      if (on) await disablePush()
      else await enablePush(data.publicKey)
      setOn(!on)
    } catch (err) {
      setError(pushError(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="mt-4 flex flex-wrap items-center gap-3 text-sm">
      <button type="button" role="switch" aria-checked={on} aria-label="Browser notifications" onClick={toggle} disabled={busy}
        className={`relative h-6 w-11 rounded-full transition-colors focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-600 focus-visible:ring-offset-2 disabled:opacity-60 ${on ? 'bg-emerald-700' : 'bg-slate-300'}`}>
        <span aria-hidden="true" className={`absolute top-0.5 h-5 w-5 rounded-full bg-white shadow transition-transform ${on ? 'translate-x-5' : 'translate-x-0.5'}`} />
      </button>
      <span className="text-slate-800">Browser notifications on this device</span>
      {error && <p role="alert" className="w-full text-red-800">{error}</p>}
    </div>
  )
}
