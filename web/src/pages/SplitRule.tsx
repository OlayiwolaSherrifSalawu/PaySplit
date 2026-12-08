import { Link, useParams } from 'react-router'
import { ApiError } from '../api/client'
import { formatPaidAt } from '../api/money'
import { useRule, useRuleHistory, type RuleRun } from '../api/splits'
import { AppShell, card } from '../components/AppShell'
import { RuleSummary } from '../components/RuleSummary'

const ruleStatus = { draft: 'Draft', active: 'Active', paused: 'Paused' } as const

// SplitRule (FR-14, FR-19): one rule's full configuration and what happened
// to it on each run, including why it was skipped.
export default function SplitRule() {
  const { id = '' } = useParams()
  const { data: rule, isPending, error } = useRule(id)
  const notFound = error instanceof ApiError && error.status === 404

  return (
    <AppShell>
      <p className="text-sm">
        <Link to="/splits" className="text-slate-700 underline">Back to splits</Link>
      </p>
      {isPending && <p role="status" className="text-sm text-slate-600">Loading…</p>}
      {notFound && <p role="alert" className="text-sm text-slate-700">We couldn't find that rule.</p>}
      {error && !notFound && <p role="alert" className="text-sm text-red-700">Couldn't load this rule. Refresh to try again.</p>}
      {rule && (
        <>
          <div className="flex flex-wrap items-baseline justify-between gap-2">
            <h1 className="text-2xl font-semibold text-slate-900">{rule.name}</h1>
            <p className="text-sm text-slate-700">{ruleStatus[rule.status]}</p>
          </div>
          <section aria-label="Configuration" className={card}>
            <RuleSummary rule={rule} />
            {!rule.destinationActive && (
              <p className="mt-2 text-sm text-amber-800">This {rule.destinationType} was removed, so the rule is skipped.</p>
            )}
          </section>
          <RunHistory id={id} />
        </>
      )}
    </AppShell>
  )
}

// runText explains one run of the rule. A skip for lack of money shows both
// sides of the comparison, so the customer sees exactly why (FR-19).
function runText(r: RuleRun): string {
  switch (r.outcome) {
    case 'skipped_insufficient_funds':
      return `Skipped: needed ₦${r.requested}, ₦${r.availableBefore} was left`
    case 'skipped_nothing_to_allocate':
    case 'skipped_destination_unavailable':
      return `Skipped: ${r.reason}`
  }
  switch (r.transferStatus) {
    case 'pending':
      return `₦${r.allocated} sending`
    case 'success':
      return `₦${r.allocated} sent`
    case 'failed':
      return `₦${r.allocated} failed, returned to salary`
    case 'reversed':
      return `₦${r.allocated} reversed, returned to salary`
  }
  return `₦${r.allocated} allocated`
}

function RunHistory({ id }: { id: string }) {
  const { data: runs, isPending, isError } = useRuleHistory(id)
  return (
    <section aria-labelledby="run-history" className={card}>
      <h2 id="run-history" className="text-lg font-semibold text-slate-900">Run history</h2>
      {isPending && <p role="status" className="mt-2 text-sm text-slate-600">Loading…</p>}
      {isError && <p role="alert" className="mt-2 text-sm text-red-700">Couldn't load the history. Refresh to try again.</p>}
      {runs?.length === 0 && <p className="mt-2 text-sm text-slate-600">This rule hasn't run yet.</p>}
      <ul className="mt-2 divide-y divide-slate-100">
        {runs?.map((r) => (
          <li key={r.executionId} className="flex flex-wrap justify-between gap-2 py-3 text-sm">
            <span className="text-slate-700">
              {formatPaidAt(r.createdAt)} · {r.trigger === 'auto' ? 'Automatic' : 'Run now'}
            </span>
            <span className={r.outcome === 'allocated' ? 'tabular-nums text-slate-900' : 'text-amber-800'}>{runText(r)}</span>
          </li>
        ))}
      </ul>
    </section>
  )
}
