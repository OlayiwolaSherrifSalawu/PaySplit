import { amountText, categoryLabel, type Rule } from '../api/splits'

// RuleSummary is the whole rule at a glance: used by the activation review
// (FR-16) and the rule page.
export function RuleSummary({ rule: r }: { rule: Rule }) {
  return (
    <dl className="grid gap-x-6 gap-y-1 text-sm sm:grid-cols-2">
      <div><dt className="text-slate-500">Name</dt><dd className="text-slate-900">{r.name}</dd></div>
      <div>
        <dt className="text-slate-500">Destination</dt>
        <dd className="text-slate-900">{r.destinationType === 'wallet' ? 'Wallet' : 'Beneficiary'}: {r.destinationLabel}</dd>
      </div>
      <div><dt className="text-slate-500">Category</dt><dd className="text-slate-900">{categoryLabel(r.destinationType, r.destinationCategory)}</dd></div>
      <div>
        <dt className="text-slate-500">Allocation</dt>
        <dd className="text-slate-900">{r.amountKind === 'percent' ? 'Percentage: ' : 'Fixed: '}{amountText(r)}</dd>
      </div>
      <div><dt className="text-slate-500">Priority</dt><dd className="text-slate-900">{r.priority}</dd></div>
    </dl>
  )
}
