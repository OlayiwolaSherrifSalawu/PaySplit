import { Link } from 'react-router'
import { wholeNaira } from '../api/money'
import { walletCategories, type Wallet } from '../api/wallets'
import { WalletIcon } from './walletLook'
import { walletLook } from './walletLooks'

// "Dec 23 2026", as on the Figma cards.
const created = (iso: string) => {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? '' : d.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric', timeZone: 'Africa/Lagos' }).replace(',', '')
}

// WalletCard is the Figma wallet card: icon, name and category, balance,
// target bar, and the created date. link adds "View wallet" (the
// customer's own cards; an admin's view has nowhere to go).
export function WalletCard({ wallet: w, link = true }: { wallet: Wallet; link?: boolean }) {
  return (
    <li className={`flex flex-col rounded-3xl bg-gradient-to-b to-white p-6 sm:p-7 ${walletLook(w.category).tint}`}>
      <div className="flex items-start justify-between gap-3">
        <div className="flex min-w-0 items-center gap-3">
          <WalletIcon category={w.category} className="size-[52px]" />
          <div className="min-w-0">
            <h3 className="truncate text-base font-medium text-ink">{w.name}</h3>
            <p className="text-xs text-label">{walletCategories[w.category] ?? 'Other'}</p>
          </div>
        </div>
        <p className="shrink-0 text-2xl tabular-nums text-ink sm:text-[28px] sm:leading-9">
          <span className="sr-only">Balance </span><span>₦{wholeNaira(w.balance)}</span>
        </p>
      </div>
      {w.targetKobo !== null ? (
        <div className="mt-8">
          <div className="flex items-baseline justify-between text-xs">
            <span className="text-label">Target: ₦{wholeNaira(w.target)}</span>
            <span className="font-medium text-ink">{w.progressPercent}%</span>
          </div>
          <KnobBar label={`${w.name} progress towards target`} percent={w.progressPercent} />
        </div>
      ) : (
        <p className="mt-8 text-sm text-label">{link ? "No target set. Add one on the wallet's page." : 'No target set.'}</p>
      )}
      <div className="mt-auto pt-6">
        <div className="flex items-center justify-between gap-3 border-t border-dashed border-[#d6d6d6] pt-6 text-sm">
          <p className="text-label">Created: <span className="ml-1">{created(w.createdAt)}</span></p>
          {link && <Link to={`/wallets/${encodeURIComponent(w.id)}`} aria-label={`View wallet ${w.name}`}
            className="inline-flex items-center gap-1.5 text-xs font-medium text-ink hover:underline focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
            View wallet
            <svg aria-hidden="true" viewBox="0 0 24 24" className="size-4" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
              <path d="M5 12h14M13 6l6 6-6 6" />
            </svg>
          </Link>}
        </div>
      </div>
    </li>
  )
}

// KnobBar is the Figma target bar: a hatched dark fill on a light track,
// with a round knob where the fill ends. Inline widths are set through
// the DOM by React, which the CSP allows.
export function KnobBar({ label, percent }: { label: string; percent: number }) {
  const p = Math.max(0, Math.min(100, percent))
  return (
    <div role="progressbar" aria-label={label} aria-valuenow={p} aria-valuemin={0} aria-valuemax={100} className="relative mt-2 h-[46px]">
      <div className="absolute inset-x-0 top-1/2 h-[26px] -translate-y-1/2 overflow-hidden rounded-full bg-[#efefef]">
        <div className="h-full rounded-full bg-[#171918]"
          style={{ width: `${p}%`, backgroundImage: 'repeating-linear-gradient(135deg, rgba(255,255,255,0.16) 0 2px, transparent 2px 7px)' }} />
      </div>
      <div className="absolute top-0 size-[46px] rounded-full border border-white shadow-[0_2px_6px_rgba(0,0,0,0.25)]"
        style={{ left: `clamp(0px, calc(${p}% - 23px), calc(100% - 46px))`, background: 'radial-gradient(circle at 35% 30%, #ffffff 0%, #e2e2e2 45%, #8d8d8d 100%)' }} />
    </div>
  )
}
