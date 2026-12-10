import { useEffect, useState } from 'react'
import { useLocation, useNavigate } from 'react-router'

// useTitle names the browser tab after the page (WCAG 2.4.2), so people
// with several tabs, and screen-reader users, know where they are.
export function useTitle(title: string) {
  useEffect(() => {
    document.title = title ? `${title} · PaySplit` : 'PaySplit'
  }, [title])
}

// jumpTo scrolls to a section and puts focus in its first field, so an
// "Add new rule" button leaves the person ready to type, not just looking.
export function jumpTo(id: string) {
  const el = document.getElementById(id)
  if (!el) return
  const still = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? true
  el.scrollIntoView?.({ behavior: still ? 'auto' : 'smooth', block: 'start' })
  el.querySelector<HTMLElement>('input, select, textarea, button')?.focus({ preventScroll: true })
}

// useJumpToHash does jumpTo for a link that arrives with #section, like the
// dashboard's set-up checklist linking to /splits#new-rule-form.
export function useJumpToHash() {
  const { hash } = useLocation()
  useEffect(() => {
    if (hash) jumpTo(decodeURIComponent(hash.slice(1)))
  }, [hash])
}

// useLinkedModal is a modal that a link can open with #id, like the
// dashboard's "Create Wallet" going to /wallets#new-wallet-form. Closing
// it drops the hash, so a reload doesn't open it again.
export function useLinkedModal(id: string) {
  const { hash, pathname, search } = useLocation()
  const navigate = useNavigate()
  const [opened, setOpened] = useState(false)
  const open = opened || hash === `#${id}`
  const close = () => {
    setOpened(false)
    if (hash) navigate({ pathname, search, hash: '' }, { replace: true })
  }
  return { open, show: () => setOpened(true), close }
}
