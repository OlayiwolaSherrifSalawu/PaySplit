import { amountText, categoryLabel, type Rule } from '../api/splits'

// RuleSummary is the whole rule at a glance: used by the activation review
// (FR-16) and the rule page.
export function RuleSummary({ rule: r }: { rule: Rule }) {
  return (
    <dl className="grid gap-x-6 gap-y-1 text-sm sm:grid-cols-2">
      <div><dt className="text-muted">Name</dt><dd className="text-ink">{r.name}</dd></div>
      <div>
        <dt className="text-muted">Destination</dt>
        <dd className="text-ink">{r.destinationType === 'wallet' ? 'Wallet' : 'Beneficiary'}: {r.destinationLabel}</dd>
      </div>
      <div><dt className="text-muted">Category</dt><dd className="text-ink">{categoryLabel(r.destinationType, r.destinationCategory)}</dd></div>
      <div>
        <dt className="text-muted">Allocation</dt>
        <dd className="text-ink">{r.amountKind === 'percent' ? 'Percentage: ' : 'Fixed: '}{amountText(r)}</dd>
      </div>
      <div><dt className="text-muted">Priority</dt><dd className="text-ink">{r.priority}</dd></div>
    </dl>
  )
}
