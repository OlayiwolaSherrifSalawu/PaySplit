import type { WalletCategory } from '../api/wallets'

import { walletLook } from './walletLooks'

export function WalletIcon({ category, className = 'size-10' }: { category: WalletCategory; className?: string }) {
  const look = walletLook(category)
  return (
    <span aria-hidden="true" className={`grid shrink-0 place-items-center rounded-xl text-white ${look.tile} ${className}`}>
      <svg viewBox="0 0 24 24" className="size-1/2" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
        <path d={look.icon} />
      </svg>
    </span>
  )
}

// TargetProgress is a native <progress> (no inline styles: the CSP allows
// none from markup) coloured like the wallet, with the percentage in words.
export function TargetProgress({ wallet: w }: { wallet: { name: string; category: WalletCategory; progressPercent: number; target: string } }) {
  return (
    <div>
      <progress value={w.progressPercent} max={100} aria-label={`${w.name} progress towards target`}
        className={`h-2 w-full overflow-hidden rounded-full [&::-webkit-progress-bar]:bg-white/80 [&::-webkit-progress-bar]:rounded-full [&::-webkit-progress-value]:rounded-full ${walletLook(w.category).bar}`} />
      <p className="mt-1 text-sm text-label">{w.progressPercent}% of ₦{w.target}</p>
    </div>
  )
}
