import { useEffect, useRef, useState } from 'react'

// Camera shows a live front-camera preview and captures one JPEG frame.
// There is deliberately no file upload: a live capture is the first line of
// defence against someone submitting a saved photo of another person (the
// provider's liveness check is the real one).
//
// The camera only turns on after a click, so the browser's permission prompt
// appears when the user expects it, not as a surprise on page load.
export function Camera({ onCapture }: { onCapture: (base64Jpeg: string) => void }) {
  const videoRef = useRef<HTMLVideoElement>(null)
  const [stream, setStream] = useState<MediaStream | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [starting, setStarting] = useState(false)

  // Attach the stream once the <video> exists, and always release the camera
  // (the light goes off) when this component unmounts or the stream changes.
  useEffect(() => {
    if (!stream) return
    if (videoRef.current) videoRef.current.srcObject = stream
    return () => stream.getTracks().forEach((t) => t.stop())
  }, [stream])

  const start = async () => {
    setError(null)
    if (!navigator.mediaDevices?.getUserMedia) {
      setError('No camera found. Use a phone or a computer with a camera.')
      return
    }
    setStarting(true)
    try {
      setStream(await navigator.mediaDevices.getUserMedia({ video: { facingMode: 'user' }, audio: false }))
    } catch (err) {
      setError(cameraError(err))
    } finally {
      setStarting(false)
    }
  }

  const capture = () => {
    const video = videoRef.current
    if (!video || !video.videoWidth) return
    // 640px wide is plenty for face matching and keeps the upload ~50 KB.
    const width = 640
    const height = Math.round((video.videoHeight / video.videoWidth) * width)
    const canvas = document.createElement('canvas')
    canvas.width = width
    canvas.height = height
    const ctx = canvas.getContext('2d')
    if (!ctx) {
      setError("Couldn't take the photo. Try again.")
      return
    }
    ctx.drawImage(video, 0, 0, width, height)
    const dataUrl = canvas.toDataURL('image/jpeg', 0.85)
    setStream(null) // stops the camera via the effect cleanup
    onCapture(dataUrl.slice(dataUrl.indexOf(',') + 1))
  }

  return (
    <div className="mb-4">
      {error && (
        <p role="alert" className="mb-3 rounded-xl bg-loss-bg p-3 text-sm text-loss">
          {error}
        </p>
      )}
      {stream ? (
        <>
          {/* Mirrored like a mirror, which is what people expect from a selfie preview. */}
          {/* The Figma's oval: the live preview in a circle with a green ring. */}
          <div className="grid place-items-center rounded-2xl bg-[#f4f6f8] py-6">
            <video ref={videoRef} autoPlay playsInline muted aria-label="Camera preview"
              className="size-64 -scale-x-100 rounded-full bg-ink object-cover ring-4 ring-gain" />
          </div>
          <p className="mb-4 mt-3 text-center text-sm font-medium text-ink">Position your face inside the oval</p>
          <button type="button" onClick={capture}
            className="h-[60px] w-full rounded-xl bg-cta px-4 font-medium text-white hover:bg-cta-hover focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-600 focus-visible:ring-offset-2">
            Take shot
          </button>
        </>
      ) : (
        <button type="button" onClick={start} disabled={starting}
          className="h-12 w-full rounded-xl border border-brand-700 px-4 font-medium text-brand-800 hover:bg-brand-50 focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-600 disabled:opacity-60">
          {starting ? 'Starting camera…' : 'Turn on camera'}
        </button>
      )}
    </div>
  )
}

function cameraError(err: unknown): string {
  const name = err instanceof DOMException || err instanceof Error ? err.name : ''
  if (name === 'NotAllowedError' || name === 'SecurityError') {
    return 'Camera access is blocked. Allow it in your browser settings, then try again.'
  }
  if (name === 'NotFoundError' || name === 'OverconstrainedError') {
    return 'No camera found. Use a phone or a computer with a camera.'
  }
  if (name === 'NotReadableError') {
    return 'Your camera is being used by another app. Close it, then try again.'
  }
  return "Couldn't start the camera. Try again."
}
