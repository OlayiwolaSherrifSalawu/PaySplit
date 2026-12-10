import { useEffect, useId, useRef, type KeyboardEvent, type ReactNode } from 'react'
import { createPortal } from 'react-dom'

const focusable = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'

// Modal is the Figma dialog card (e.g. "Create Split Rule") over a dimmed
// page. It behaves like a native modal dialog: the page behind is inert,
// Tab stays inside, Escape and the close button close it, and focus goes
// back to whatever opened it. A custom one because jsdom, which the tests
// run in, has no <dialog>.showModal().
export function Modal({ title, subtitle, icon, onClose, children, width = 'max-w-[654px]' }: {
  title: string
  icon?: ReactNode // shown above the title
  subtitle?: ReactNode
  onClose: () => void
  children: ReactNode
  width?: string // a Tailwind max-width class
}) {
  const titleId = useId()
  const box = useRef<HTMLDivElement>(null)
  const close = useRef(onClose)
  useEffect(() => {
    close.current = onClose
  })

  useEffect(() => {
    const opener = document.activeElement as HTMLElement | null
    const host = box.current?.closest('[data-modal-host]')
    // Everything else on the page is inert while the modal is open.
    const others = [...document.body.children].filter((el) => el !== host && !el.hasAttribute('inert'))
    others.forEach((el) => el.setAttribute('inert', ''))
    const overflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    const first = box.current?.querySelector<HTMLElement>('[data-autofocus]') ?? box.current?.querySelector<HTMLElement>(focusable)
    first?.focus()
    return () => {
      others.forEach((el) => el.removeAttribute('inert'))
      document.body.style.overflow = overflow
      opener?.focus?.()
    }
  }, [])

  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key === 'Escape') {
      e.stopPropagation()
      close.current()
      return
    }
    if (e.key !== 'Tab' || !box.current) return
    const items = [...box.current.querySelectorAll<HTMLElement>(focusable)]
    if (items.length === 0) return
    const [first, last] = [items[0], items[items.length - 1]]
    if (e.shiftKey && document.activeElement === first) {
      e.preventDefault()
      last.focus()
    } else if (!e.shiftKey && document.activeElement === last) {
      e.preventDefault()
      first.focus()
    }
  }

  return createPortal(
    <div data-modal-host className="fixed inset-0 z-50 overflow-y-auto bg-[#424242]/85 px-4 py-8 sm:py-12">
      <div ref={box} role="dialog" aria-modal="true" aria-labelledby={titleId} onKeyDown={onKeyDown}
        className={`relative mx-auto w-full ${width} overflow-hidden rounded-[20px] bg-white shadow-[0px_20px_24px_-4px_#1018281a,0px_8px_8px_-4px_#1018280a]`}>
        <header className="bg-gradient-to-b from-[#e4e4e4] via-[#f6f6f6] to-white px-6 pb-6 pt-10 text-center">
          {icon}
          <h2 id={titleId} className="text-2xl font-medium leading-7 text-ink">{title}</h2>
          {subtitle && <p className="mt-2 text-sm text-subtle">{subtitle}</p>}
        </header>
        <button type="button" aria-label="Close" onClick={() => close.current()}
          className="absolute right-4 top-4 rounded-lg p-2 text-subtle hover:bg-white/70 focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
          <svg aria-hidden="true" viewBox="0 0 24 24" className="size-6" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round">
            <path d="M6 6l12 12M18 6 6 18" />
          </svg>
        </button>
        {children}
      </div>
    </div>,
    document.body,
  )
}
