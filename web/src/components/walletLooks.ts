import type { WalletCategory } from '../api/wallets'

// The Figma wallet cards: a coloured icon tile on a soft tint of the same
// colour, one colour per category. Text stays ink-coloured, so contrast
// never depends on the tint.
const looks: Record<WalletCategory, { tile: string; tint: string; bar: string; icon: string }> = {
  travel: { tile: 'bg-[#16a34a]', tint: 'from-[#e9fbe9]', bar: '[&::-webkit-progress-value]:bg-[#16a34a] [&::-moz-progress-bar]:bg-[#16a34a]', icon: 'M10.2 21 12 14l-4.5-1-2 2-1.5-.5 1.5-3-2-2.5 1.5-.5 3 1.5L12 7l-1-4h2l3 5 4 .5a1.5 1.5 0 0 1 0 3l-4 .5-3 5 1 4z' },
  emergency: { tile: 'bg-[#f2541b]', tint: 'from-[#fdece5]', bar: '[&::-webkit-progress-value]:bg-[#f2541b] [&::-moz-progress-bar]:bg-[#f2541b]', icon: 'M3 12h4l2-5 4 10 2-5h6' },
  investment: { tile: 'bg-[#8b3cf6]', tint: 'from-[#f1e8fe]', bar: '[&::-webkit-progress-value]:bg-[#8b3cf6] [&::-moz-progress-bar]:bg-[#8b3cf6]', icon: 'M4 18 9 12l4 3 7-8M15 7h5v5' },
  savings: { tile: 'bg-[#0a6fbd]', tint: 'from-[#e6f3fd]', bar: '[&::-webkit-progress-value]:bg-[#0a6fbd] [&::-moz-progress-bar]:bg-[#0a6fbd]', icon: 'M5 11a7 6 0 0 1 13 0v3l2 1-2 2v2h-3v-1H9v1H6v-2.5A6 6 0 0 1 5 11zM12 5V3' },
  rent: { tile: 'bg-[#0c466d]', tint: 'from-[#e5eef4]', bar: '[&::-webkit-progress-value]:bg-[#0c466d] [&::-moz-progress-bar]:bg-[#0c466d]', icon: 'M3 11 12 4l9 7M5 10v10h14V10M10 20v-6h4v6' },
  bills: { tile: 'bg-[#b7791f]', tint: 'from-[#fcf3e3]', bar: '[&::-webkit-progress-value]:bg-[#b7791f] [&::-moz-progress-bar]:bg-[#b7791f]', icon: 'M6 3h12v18l-3-2-3 2-3-2-3 2zM9 8h6M9 12h6' },
  education: { tile: 'bg-[#0f3795]', tint: 'from-[#e7ecf8]', bar: '[&::-webkit-progress-value]:bg-[#0f3795] [&::-moz-progress-bar]:bg-[#0f3795]', icon: 'M2 9l10-5 10 5-10 5zM6 11v5c3 2 9 2 12 0v-5' },
  other: { tile: 'bg-[#475569]', tint: 'from-[#eef1f5]', bar: '[&::-webkit-progress-value]:bg-[#475569] [&::-moz-progress-bar]:bg-[#475569]', icon: 'M4 7h16v12H4zM4 7l2-3h12l2 3M10 12h4' },
}

export const walletLook = (c: WalletCategory) => looks[c] ?? looks.other
