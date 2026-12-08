import { useState, type FormEvent } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError, errorText } from '../api/client'
import { formatPaidAt, nairaPattern } from '../api/money'
import { displayName, useBeneficiaries } from '../api/beneficiaries'
import { useKyc } from '../api/kyc'
import { formatDate, useSalarySchedule } from '../api/salary'
import { useWallets } from '../api/wallets'
import {
  activateRule, amountText, categoryLabel, createRule, deleteRule, lineOutcome, lineText, maxPriority, pauseRule, previewSplit, runSplit, statusLabel, updateRule,
  useRules, useSplitHistory, type Execution, type Line, type Preview, type Rule,
} from '../api/splits'
import { AppShell, card, primaryButton, quietButton } from '../components/AppShell'
import { Alert, Field, Notice, SelectField } from '../components/ui'
import { RuleSummary } from '../components/RuleSummary'

// Splits (FR-14 to FR-20): rules that divide each salary between wallets and
// beneficiaries, Run Now with a preview, and the history of every run.
export default function Splits() {
  return (
    <AppShell>
      <h1 className="text-2xl font-semibold text-slate-900">Splits</h1>
      <VerificationBanner />
      <NextSplit />
      <RunNow />
      <NewRule />
      <RuleList />
      <History />
    </AppShell>
  )
}

const percentPattern = /^[0-9]{1,3}(\.[0-9]{1,2})?$/
const priorityError = 'Enter a whole number from 1 (first) to 10 (last)'
const validPriority = (p: string) => /^[0-9]{1,2}$/.test(p) && Number(p) >= 1 && Number(p) <= maxPriority

// VerificationBanner says which actions are locked until KYC is approved,
// and where to finish (FR-02). The server enforces it either way.
function VerificationBanner() {
  const { data: kyc } = useKyc()
  if (!kyc || kyc.status === 'approved') return null
  return (
    <p role="status" className="rounded-md bg-amber-50 p-3 text-sm text-amber-900">
      Finish identity verification to activate rules, run splits and move money.{' '}
      <Link to="/onboarding" className="font-medium underline">Continue verification</Link>
    </p>
  )
}

// NextSplit: automatic splits run when salary arrives, so the next split is
// expected on the expected salary date (FR-08). It's an estimate.
function NextSplit() {
  const { data: schedule } = useSalarySchedule()
  if (!schedule?.nextExpectedDate) return null
  return (
    <p className="text-sm text-slate-700">
      Next expected split: <span className="font-medium">{formatDate(schedule.nextExpectedDate)}</span>, when your salary arrives (estimate).
    </p>
  )
}

function NewRule() {
  const queryClient = useQueryClient()
  const wallets = useWallets()
  const beneficiaries = useBeneficiaries()
  const { data: rules } = useRules()
  // "Save and create split rule" on Wallets or Beneficiaries arrives here
  // with ?destination=wallet:<id>, so that destination starts selected.
  const [params] = useSearchParams()
  const [name, setName] = useState('')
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
    if (!name.trim()) local.name = 'Give the rule a name'
    if (!destination) local.destinationId = 'Choose a wallet or beneficiary'
    if (kind === 'fixed' && !nairaPattern.test(amount)) local.amount = 'Enter an amount like 20000 or 20000.50'
    if (kind === 'percent' && !percentPattern.test(percent)) local.percent = 'Enter a percentage like 30 or 12.5'
    if (!validPriority(priority)) local.priority = priorityError
    setFields(local)
    setError(null)
    if (Object.keys(local).length) return
    const [destinationType, destinationId] = destination.split(':')
    setBusy(true)
    try {
      await createRule({
        name: name.trim(), destinationType, destinationId, amountKind: kind,
        amount: kind === 'fixed' ? amount : '', percent: kind === 'percent' ? percent : '', priority: Number(priority),
      })
      setName('')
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
        Rules run in priority order, from 1 (first) to 10 (last). A rule is paid in full or skipped, never partly. New rules start as drafts.
      </p>
      {error && <Alert>{error}</Alert>}
      <form noValidate onSubmit={submit}>
        <Field label="Rule name" name="ruleName" value={name} maxLength={60} error={fields.name}
          placeholder="Rent" onChange={(e) => setName(e.target.value)} />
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
          <Field label="Priority" name="rulePriority" inputMode="numeric" maxLength={2} value={priority} error={fields.priority}
            onChange={(e) => setPriority(e.target.value)} />
        </div>
        <button type="submit" disabled={busy} className={primaryButton}>{busy ? 'Adding…' : 'Add rule'}</button>
      </form>
    </section>
  )
}

const ruleStatus: Record<Rule['status'], string> = { draft: 'Draft', active: 'Active', paused: 'Paused' }

const tabs = [['all', 'All'], ['active', 'Active'], ['paused', 'Paused'], ['draft', 'Draft']] as const
type Tab = (typeof tabs)[number][0]

function RuleList() {
  const { data: rules, isPending, isError } = useRules()
  const [tab, setTab] = useState<Tab>('all')
  const shown = rules?.filter((r) => tab === 'all' || r.status === tab)
  return (
    <section aria-labelledby="your-rules" className={card}>
      <h2 id="your-rules" className="text-lg font-semibold text-slate-900">Your rules</h2>
      <div role="tablist" aria-label="Show rules" className="mt-3 flex flex-wrap gap-1">
        {tabs.map(([value, label]) => (
          <button key={value} type="button" role="tab" aria-selected={tab === value} onClick={() => setTab(value)}
            className={`rounded-md px-3 py-1 text-sm font-medium ${tab === value ? 'bg-slate-900 text-white' : 'text-slate-700 hover:bg-slate-100'}`}>
            {label}
          </button>
        ))}
      </div>
      {isPending && <p role="status" className="mt-2 text-sm text-slate-600">Loading…</p>}
      {isError && <p role="alert" className="mt-2 text-sm text-red-700">Couldn't load your rules. Refresh to try again.</p>}
      {rules?.length === 0 && <p className="mt-2 text-sm text-slate-600">No split rules yet. Add one above.</p>}
      {rules && rules.length > 0 && shown?.length === 0 && <p className="mt-2 text-sm text-slate-600">No {tab} rules.</p>}
      <ul className="mt-2 divide-y divide-slate-100">
        {shown?.map((r) => <RuleRow key={r.id} rule={r} />)}
      </ul>
    </section>
  )
}

function RuleRow({ rule: r }: { rule: Rule }) {
  const queryClient = useQueryClient()
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [mode, setMode] = useState<'view' | 'review' | 'edit'>('view')

  const act = async (fn: () => Promise<unknown>) => {
    setBusy(true)
    setError(null)
    try {
      await fn()
      setMode('view')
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
          <Link to={`/splits/rules/${encodeURIComponent(r.id)}`} className="underline-offset-2 hover:underline">{r.name}</Link>
        </p>
        <p className="text-sm text-slate-700">{ruleStatus[r.status]}</p>
      </div>
      <p className="text-sm text-slate-600">
        {r.destinationLabel} · {categoryLabel(r.destinationType, r.destinationCategory)}
      </p>
      <p className="text-slate-900">{amountText(r)}</p>
      {!r.destinationActive && <p className="mt-1 text-sm text-amber-800">This {r.destinationType} was removed, so the rule is skipped.</p>}
      {error && <p role="alert" className="mt-2 text-sm text-red-700">{error}</p>}
      {mode === 'review' && (
        // FR-16: the customer sees the whole rule and confirms explicitly.
        <div role="group" aria-labelledby={`review-${r.id}`} className="mt-3 rounded-md bg-slate-50 p-3">
          <p id={`review-${r.id}`} className="mb-2 font-medium text-slate-900">Activate rule?</p>
          <RuleSummary rule={r} />
          <p className="mt-2 text-sm text-slate-600">It will run on every salary from now on, in priority order.</p>
          <div className="mt-3 flex flex-wrap gap-2">
            <button type="button" disabled={busy} className={primaryButton} onClick={() => act(() => activateRule(r.id))}>
              {busy ? 'Activating…' : 'Confirm activation'}
            </button>
            <button type="button" disabled={busy} className={quietButton} onClick={() => setMode('view')}>Cancel</button>
          </div>
        </div>
      )}
      {mode === 'edit' && <EditRule rule={r} onDone={() => setMode('view')} />}
      {mode === 'view' && (
        <div className="mt-3 flex flex-wrap gap-2">
          {r.status === 'active' ? (
            <button type="button" disabled={busy} className={quietButton} onClick={() => act(() => pauseRule(r.id))}>
              Pause {r.name}
            </button>
          ) : (
            <button type="button" disabled={busy} className={quietButton} onClick={() => setMode('review')}>
              Activate {r.name}
            </button>
          )}
          <button type="button" disabled={busy} className={quietButton} onClick={() => setMode('edit')}>Edit {r.name}</button>
          <button type="button" disabled={busy} className={quietButton} onClick={() => act(() => deleteRule(r.id))}>
            Delete {r.name}
          </button>
        </div>
      )}
    </li>
  )
}

// EditRule changes name, amount and priority. The destination is fixed:
// a different destination is a different rule.
function EditRule({ rule: r, onDone }: { rule: Rule; onDone: () => void }) {
  const queryClient = useQueryClient()
  const [name, setName] = useState(r.name)
  const [kind, setKind] = useState<'fixed' | 'percent'>(r.amountKind)
  const [amount, setAmount] = useState(r.amountKind === 'fixed' ? (r.amount ?? '').replaceAll(',', '') : '')
  const [percent, setPercent] = useState(r.percent ?? '')
  const [priority, setPriority] = useState(String(r.priority))
  const [fields, setFields] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const local: Record<string, string> = {}
    if (!name.trim()) local.name = 'Give the rule a name'
    if (kind === 'fixed' && !nairaPattern.test(amount)) local.amount = 'Enter an amount like 20000 or 20000.50'
    if (kind === 'percent' && !percentPattern.test(percent)) local.percent = 'Enter a percentage like 30 or 12.5'
    if (!validPriority(priority)) local.priority = priorityError
    setFields(local)
    if (Object.keys(local).length) return
    setBusy(true)
    try {
      await updateRule(r.id, { name: name.trim(), amountKind: kind, amount: kind === 'fixed' ? amount : '',
        percent: kind === 'percent' ? percent : '', priority: Number(priority) })
      await queryClient.invalidateQueries({ queryKey: ['split-rules'] })
      onDone()
    } catch (err) {
      setFields(err instanceof ApiError && err.fields ? err.fields : { name: errorText(err) })
    } finally {
      setBusy(false)
    }
  }

  return (
    <form noValidate aria-label={`Edit ${r.name}`} onSubmit={submit} className="mt-3 rounded-md bg-slate-50 p-3">
      <Field label="Rule name" name={`edit-name-${r.id}`} value={name} maxLength={60} error={fields.name} onChange={(e) => setName(e.target.value)} />
      <fieldset className="mb-4">
        <legend className="mb-1 text-sm font-medium text-slate-800">Amount</legend>
        <div className="flex flex-wrap gap-4 text-sm text-slate-800">
          <label className="flex items-center gap-2">
            <input type="radio" name={`edit-kind-${r.id}`} checked={kind === 'fixed'} onChange={() => setKind('fixed')} /> Fixed amount
          </label>
          <label className="flex items-center gap-2">
            <input type="radio" name={`edit-kind-${r.id}`} checked={kind === 'percent'} onChange={() => setKind('percent')} /> Percentage of salary
          </label>
        </div>
      </fieldset>
      <div className="sm:grid sm:grid-cols-2 sm:gap-x-4">
        {kind === 'fixed' ? (
          <Field label="Amount (₦)" name={`edit-amount-${r.id}`} inputMode="decimal" value={amount} error={fields.amount}
            onChange={(e) => setAmount(e.target.value)} />
        ) : (
          <Field label="Percentage (%)" name={`edit-percent-${r.id}`} inputMode="decimal" value={percent} error={fields.percent}
            onChange={(e) => setPercent(e.target.value)} />
        )}
        <Field label="Priority" name={`edit-priority-${r.id}`} inputMode="numeric" maxLength={2} value={priority} error={fields.priority}
          onChange={(e) => setPriority(e.target.value)} />
      </div>
      <div className="flex flex-wrap gap-2">
        <button type="submit" disabled={busy} className={primaryButton}>{busy ? 'Saving…' : 'Save changes'}</button>
        <button type="button" disabled={busy} className={quietButton} onClick={onDone}>Cancel</button>
      </div>
    </form>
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

function Figure({ label, value }: { label: string; value: string }) {
  return (
    <li>
      <span className="block text-slate-600">{label}</span>
      <span className="block font-medium tabular-nums text-slate-900">₦{value}</span>
    </li>
  )
}

// HistoryLines shows each rule's turn in priority order as it was when the
// split ran: what it asked for, what moved and why not. An allocated line
// links to its transaction (FR-20).
function HistoryLines({ lines }: { lines: Line[] }) {
  return (
    <ul aria-label="Rules in this split" className="mt-3 space-y-1 text-sm">
      {lines.map((l, i) => {
        const body = (
          <>
            <span className="text-slate-900">#{l.priority} {l.destinationLabel}</span>
            <span className={l.outcome === 'allocated' ? 'tabular-nums text-slate-700' : 'tabular-nums text-amber-800'}>
              ₦{l.requested} requested → ₦{l.allocated} moved · {lineOutcome(l)}
            </span>
          </>
        )
        const row = 'flex flex-wrap justify-between gap-x-3 gap-y-0.5 rounded-md px-2 py-1'
        return (
          <li key={i}>
            {l.entryId ? (
              <Link to={`/transactions/${encodeURIComponent(l.entryId)}`}
                className={`${row} hover:bg-slate-50 focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-600`}>{body}</Link>
            ) : <div className={row}>{body}</div>}
          </li>
        )
      })}
    </ul>
  )
}

// RunNow shows what would happen first; nothing moves until the customer
// confirms. The server plans again under its lock, so a stale preview can
// never move more than the balance.
function RunNow() {
  const queryClient = useQueryClient()
  const [preview, setPreview] = useState<Preview | null>(null)
  const [requestId, setRequestId] = useState('')
  const [done, setDone] = useState<Execution | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const load = async () => {
    setBusy(true)
    setError(null)
    setDone(null)
    try {
      setPreview(await previewSplit())
      setRequestId(crypto.randomUUID())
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
      setDone(await runSplit(requestId))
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
            <ul aria-label="Totals" className="mt-2 grid grid-cols-2 gap-2 text-sm sm:grid-cols-4">
              <Figure label="Available to split" value={e.available} />
              <Figure label="To wallets" value={e.wallets} />
              <Figure label="To beneficiaries" value={e.beneficiaries} />
              <Figure label="Left in salary" value={e.remaining} />
            </ul>
            <HistoryLines lines={e.lines} />
          </li>
        ))}
      </ul>
    </section>
  )
}
