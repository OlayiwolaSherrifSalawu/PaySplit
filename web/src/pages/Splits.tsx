import { useState, type FormEvent } from 'react'
import { useSearchParams } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError, errorText } from '../api/client'
import { formatPaidAt, nairaPattern } from '../api/money'
import { displayName, useBeneficiaries } from '../api/beneficiaries'
import { useWallets } from '../api/wallets'
import {
  activateRule, createRule, deleteRule, lineText, pauseRule, previewSplit, runSplit, statusLabel,
  useRules, useSplitHistory, type Execution, type Line, type Preview, type Rule,
} from '../api/splits'
import { AppShell, card, primaryButton, quietButton } from '../components/AppShell'
import { Alert, Field, Notice, SelectField } from '../components/ui'

// Splits (FR-14 to FR-20): rules that divide each salary between wallets and
// beneficiaries, Run Now with a preview, and the history of every run.
export default function Splits() {
  return (
    <AppShell>
      <h1 className="text-2xl font-semibold text-slate-900">Splits</h1>
      <RunNow />
      <NewRule />
      <RuleList />
      <History />
    </AppShell>
  )
}

const percentPattern = /^[0-9]{1,3}(\.[0-9]{1,2})?$/

function NewRule() {
  const queryClient = useQueryClient()
  const wallets = useWallets()
  const beneficiaries = useBeneficiaries()
  const { data: rules } = useRules()
  // "Save and create split rule" on Wallets or Beneficiaries arrives here
  // with ?destination=wallet:<id>, so that destination starts selected.
  const [params] = useSearchParams()
  const [destination, setDestination] = useState(() => {
    const d = params.get('destination') ?? ''
    return /^(wallet|beneficiary):[0-9a-zA-Z-]+$/.test(d) ? d : ''
  })
  // One rule per destination (FR-14): point at the existing one instead.
  const taken = rules?.some((r) => `${r.destinationType}:${r.destinationId}` === destination)
  const [kind, setKind] = useState<'fixed' | 'percent'>('fixed')
  const [amount, setAmount] = useState('')
  const [percent, setPercent] = useState('')
  const [priority, setPriority] = useState('1')
  const [fields, setFields] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const local: Record<string, string> = {}
    if (!destination) local.destinationId = 'Choose a wallet or beneficiary'
    if (kind === 'fixed' && !nairaPattern.test(amount)) local.amount = 'Enter an amount like 20000 or 20000.50'
    if (kind === 'percent' && !percentPattern.test(percent)) local.percent = 'Enter a percentage like 30 or 12.5'
    if (!/^[0-9]{1,3}$/.test(priority) || Number(priority) < 1) local.priority = 'Enter a whole number from 1 to 999'
    setFields(local)
    setError(null)
    if (Object.keys(local).length) return
    const [destinationType, destinationId] = destination.split(':')
    setBusy(true)
    try {
      await createRule({
        destinationType, destinationId, amountKind: kind,
        amount: kind === 'fixed' ? amount : '', percent: kind === 'percent' ? percent : '', priority: Number(priority),
      })
      setAmount('')
      setPercent('')
      setDestination('')
      await queryClient.invalidateQueries({ queryKey: ['split-rules'] })
    } catch (err) {
      if (err instanceof ApiError && err.fields) setFields(err.fields)
      else setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <section aria-labelledby="new-rule" className={card}>
      <h2 id="new-rule" className="text-lg font-semibold text-slate-900">New rule</h2>
      <p className="mb-4 mt-1 text-sm text-slate-600">
        Rules run in priority order (1 first). A rule is paid in full or skipped, never partly. New rules start as drafts.
      </p>
      {error && <Alert>{error}</Alert>}
      <form noValidate onSubmit={submit}>
        <SelectField label="Send to" name="ruleDestination" value={destination} error={fields.destinationId}
          onChange={(e) => setDestination(e.target.value)}>
          <option value="">Choose…</option>
          {wallets.data?.map((w) => <option key={w.id} value={`wallet:${w.id}`}>Wallet: {w.name}</option>)}
          {beneficiaries.data?.map((b) => (
            <option key={b.id} value={`beneficiary:${b.id}`}>Beneficiary: {displayName(b)} · {b.bankName}</option>
          ))}
        </SelectField>
        {taken && <p role="status" className="-mt-2 mb-4 text-sm text-amber-800">This destination already has a rule. Edit it below instead.</p>}
        <fieldset className="mb-4">
          <legend className="mb-1 text-sm font-medium text-slate-800">Amount</legend>
          <div className="flex flex-wrap gap-4 text-sm text-slate-800">
            <label className="flex items-center gap-2">
              <input type="radio" name="ruleKind" checked={kind === 'fixed'} onChange={() => setKind('fixed')} />
              Fixed amount
            </label>
            <label className="flex items-center gap-2">
              <input type="radio" name="ruleKind" checked={kind === 'percent'} onChange={() => setKind('percent')} />
              Percentage of salary
            </label>
          </div>
        </fieldset>
        <div className="sm:grid sm:grid-cols-2 sm:gap-x-4">
          {kind === 'fixed' ? (
            <Field label="Amount (₦)" name="ruleAmount" inputMode="decimal" value={amount} error={fields.amount}
              placeholder="20000" onChange={(e) => setAmount(e.target.value)} />
          ) : (
            <Field label="Percentage (%)" name="rulePercent" inputMode="decimal" value={percent} error={fields.percent}
              placeholder="30" onChange={(e) => setPercent(e.target.value)} />
          )}
          <Field label="Priority" name="rulePriority" inputMode="numeric" value={priority} error={fields.priority}
            onChange={(e) => setPriority(e.target.value)} />
        </div>
        <button type="submit" disabled={busy} className={primaryButton}>{busy ? 'Adding…' : 'Add rule'}</button>
      </form>
    </section>
  )
}

const ruleStatus: Record<Rule['status'], string> = { draft: 'Draft', active: 'Active', paused: 'Paused' }

function amountText(r: Rule) {
  return r.amountKind === 'percent' ? `${r.percent}% of each salary` : `₦${r.amount}`
}

function RuleList() {
  const { data: rules, isPending, isError } = useRules()
  return (
    <section aria-labelledby="your-rules" className={card}>
      <h2 id="your-rules" className="text-lg font-semibold text-slate-900">Your rules</h2>
      {isPending && <p role="status" className="mt-2 text-sm text-slate-600">Loading…</p>}
      {isError && <p role="alert" className="mt-2 text-sm text-red-700">Couldn't load your rules. Refresh to try again.</p>}
      {rules?.length === 0 && <p className="mt-2 text-sm text-slate-600">No split rules yet. Add one above.</p>}
      <ul className="mt-2 divide-y divide-slate-100">
        {rules?.map((r) => <RuleRow key={r.id} rule={r} />)}
      </ul>
    </section>
  )
}

function RuleRow({ rule: r }: { rule: Rule }) {
  const queryClient = useQueryClient()
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const act = async (fn: () => Promise<unknown>) => {
    setBusy(true)
    setError(null)
    try {
      await fn()
      await queryClient.invalidateQueries({ queryKey: ['split-rules'] })
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <li className="py-4">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <p className="font-medium text-slate-900">
          <span className="mr-2 text-sm text-slate-500">#{r.priority}</span>
          {r.destinationLabel}
        </p>
        <p className="text-sm text-slate-700">{ruleStatus[r.status]}</p>
      </div>
      <p className="text-slate-900">{amountText(r)}</p>
      {!r.destinationActive && <p className="mt-1 text-sm text-amber-800">This {r.destinationType} was removed, so the rule is skipped.</p>}
      {error && <p role="alert" className="mt-2 text-sm text-red-700">{error}</p>}
      <div className="mt-3 flex flex-wrap gap-2">
        {r.status === 'active' ? (
          <button type="button" disabled={busy} className={quietButton} onClick={() => act(() => pauseRule(r.id))}>
            Pause {r.destinationLabel}
          </button>
        ) : (
          <button type="button" disabled={busy} className={quietButton} onClick={() => act(() => activateRule(r.id))}>
            Activate {r.destinationLabel}
          </button>
        )}
        <button type="button" disabled={busy} className={quietButton} onClick={() => act(() => deleteRule(r.id))}>
          Delete {r.destinationLabel}
        </button>
      </div>
    </li>
  )
}

function Lines({ lines }: { lines: Line[] }) {
  return (
    <ul className="mt-2 space-y-1 text-sm">
      {lines.map((l, i) => (
        <li key={i} className="flex flex-wrap justify-between gap-2">
          <span className="text-slate-700">{l.destinationLabel}</span>
          <span className={l.outcome === 'allocated' ? 'tabular-nums text-slate-900' : 'text-amber-800'}>{lineText(l)}</span>
        </li>
      ))}
    </ul>
  )
}

// RunNow shows what would happen first; nothing moves until the customer
// confirms. The server plans again under its lock, so a stale preview can
// never move more than the balance.
function RunNow() {
  const queryClient = useQueryClient()
  const [preview, setPreview] = useState<Preview | null>(null)
  const [done, setDone] = useState<Execution | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const load = async () => {
    setBusy(true)
    setError(null)
    setDone(null)
    try {
      setPreview(await previewSplit())
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  const run = async () => {
    setBusy(true)
    setError(null)
    try {
      setDone(await runSplit())
      setPreview(null)
      await Promise.all(['splits', 'wallets', 'salary-account'].map((k) => queryClient.invalidateQueries({ queryKey: [k] })))
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <section aria-labelledby="run-now" className={card}>
      <h2 id="run-now" className="text-lg font-semibold text-slate-900">Run now</h2>
      <p className="mt-1 text-sm text-slate-600">
        Your active rules run automatically when salary arrives. Run them now to split what's in your salary account.
      </p>
      {error && <div className="mt-3"><Alert>{error}</Alert></div>}
      {done && (
        <div className="mt-3">
          <Notice>Split done: {statusLabel[done.status]}. ₦{done.allocated} moved.</Notice>
        </div>
      )}
      {preview && (
        <div className="mt-4">
          <p className="text-sm text-slate-800">
            ₦{preview.allocated} of ₦{preview.available} will move. The rest stays in your salary account.
          </p>
          <Lines lines={preview.lines} />
          <div className="mt-4 flex flex-wrap gap-2">
            <button type="button" disabled={busy || preview.allocatedKobo === 0} className={primaryButton} onClick={run}>
              {busy ? 'Running…' : 'Run split now'}
            </button>
            <button type="button" disabled={busy} className={quietButton} onClick={() => setPreview(null)}>Cancel</button>
          </div>
        </div>
      )}
      {!preview && (
        <button type="button" disabled={busy} className={`mt-4 ${quietButton}`} onClick={load}>
          {busy ? 'Loading…' : 'Preview split'}
        </button>
      )}
    </section>
  )
}

function History() {
  const { data: runs, isPending, isError } = useSplitHistory()
  return (
    <section aria-labelledby="split-history" className={card}>
      <h2 id="split-history" className="text-lg font-semibold text-slate-900">Split history</h2>
      {isPending && <p role="status" className="mt-2 text-sm text-slate-600">Loading…</p>}
      {isError && <p role="alert" className="mt-2 text-sm text-red-700">Couldn't load your split history. Refresh to try again.</p>}
      {runs?.length === 0 && <p className="mt-2 text-sm text-slate-600">No splits yet.</p>}
      <ul className="mt-2 divide-y divide-slate-100">
        {runs?.map((e) => (
          <li key={e.id} className="py-4">
            <div className="flex flex-wrap items-baseline justify-between gap-2">
              <p className="font-medium text-slate-900">{e.trigger === 'auto' ? 'Automatic' : 'Run now'} · {statusLabel[e.status]}</p>
              <p className="text-sm text-slate-600">{formatPaidAt(e.createdAt)}</p>
            </div>
            <p className="text-sm text-slate-700">₦{e.allocated} moved</p>
            <Lines lines={e.lines} />
          </li>
        ))}
      </ul>
    </section>
  )
}
