import { useState, type FormEvent } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError, errorText } from '../api/client'
import { formatPaidAt, nairaPattern, nairaPreview } from '../api/money'
import { displayName, useBeneficiaries } from '../api/beneficiaries'
import { useKyc } from '../api/kyc'
import { formatDate, useSalarySchedule } from '../api/salary'
import { useWallets } from '../api/wallets'
import {
  activateRule, amountText, categoryLabel, createRule, deleteRule, lineText, maxPriority, pauseRule, previewSplit, runSplit, statusLabel, updateRule,
  useRules, useSplitHistory, type Execution, type Line, type Preview, type Rule,
} from '../api/splits'
import { HistoryLines, RunTotals } from '../components/SplitRun'
import { useJumpToHash } from '../components/hooks'
import { AppShell, JumpButton, card, PageHeader, Pill, primaryButton, quietButton, tintCard, tray } from '../components/AppShell'
import { Alert, Field, Notice, SelectField } from '../components/ui'
import { RuleSummary } from '../components/RuleSummary'
import { ConfirmButton } from '../components/ConfirmButton'

// Splits (FR-14 to FR-20): rules that divide each salary between wallets and
// beneficiaries, Run Now with a preview, and the history of every run.
export default function Splits() {
  useJumpToHash()
  return (
    <AppShell>
      <div className="space-y-6">
        <PageHeader title="Splits" crumbs={[{ to: '/dashboard', label: 'Dashboard' }, { label: 'Split rules' }]}
          actions={<JumpButton to="new-rule-form"><span aria-hidden="true">+</span> Add new rule</JumpButton>} />
        <VerificationBanner />
        <Allocation />
        <div className="grid gap-6 lg:grid-cols-3">
          <div className="space-y-6 lg:col-span-2">
            <RuleList />
            <History />
          </div>
          <div className="space-y-6">
            <RunNow />
            <NewRule />
          </div>
        </div>
      </div>
    </AppShell>
  )
}

// Segment colours for the allocation bar, in rule order (from the Figma).
// The legend always repeats the amount, so colour is never the only cue.
const segmentColours = ['#33a7f5', '#33f5f1', '#121212', '#0c466d', '#0f3795']

// Allocation shows how the last split divided the salary: one bar segment
// per rule that received money, and what stayed in the salary account.
// Amounts come formatted from the server; kobo is used only for widths.
function Allocation() {
  const { data: runs } = useSplitHistory()
  const { data: schedule } = useSalarySchedule()
  const last = runs?.[0]
  const next = schedule?.nextExpectedDate
  if (!last) {
    return (
      <section aria-labelledby="allocation" className={tintCard}>
        <h2 id="allocation" className="text-lg font-semibold text-ink">How your salary is split</h2>
        <p className="mt-1 text-sm text-label">
          Your first split will show here: what went to each rule and what stayed in your salary account.
          {next && <> Next expected split: <span className="font-medium text-ink">{formatDate(next)}</span>, when your salary arrives (estimate).</>}
        </p>
      </section>
    )
  }
  const paid = last.lines.filter((l) => l.allocatedKobo > 0)
  const width = (k: number) => (last.availableKobo > 0 ? `${(k / last.availableKobo) * 100}%` : '0%')
  const share = last.availableKobo > 0 ? Math.round((last.allocatedKobo / last.availableKobo) * 100) : 0
  return (
    <section aria-labelledby="allocation" className={tintCard}>
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h2 id="allocation" className="text-lg font-semibold text-ink">How your last split went</h2>
        <p className="text-sm text-label">{formatPaidAt(last.createdAt)} · {last.trigger === 'auto' ? 'Automatic' : 'Run now'}</p>
      </div>
      <dl className="mt-4 grid gap-4 sm:grid-cols-3">
        <div>
          <dt className="text-sm text-label">Available to split</dt>
          <dd className="mt-1 text-2xl font-semibold tabular-nums text-ink">₦{last.available}</dd>
        </div>
        <div>
          <dt className="text-sm text-label">Allocated by your rules</dt>
          <dd className="mt-1 text-2xl font-semibold tabular-nums text-ink">₦{last.allocated}</dd>
        </div>
        <div>
          <dt className="text-sm text-label">Stayed in salary</dt>
          <dd className="mt-1 text-2xl font-semibold tabular-nums text-gain">₦{last.remaining}</dd>
        </div>
      </dl>
      <p className="mt-6 text-sm font-medium text-ink">Allocation: {share}% of what was available</p>
      <div aria-hidden="true" className="mt-2 flex h-[26px] overflow-hidden rounded-full bg-[#e4e4e4]">
        {paid.map((l, i) => (
          <span key={i} style={{ width: width(l.allocatedKobo), background: segmentColours[i % segmentColours.length] }}
            className="h-full border-r-2 border-white last:border-r-0" />
        ))}
      </div>
      <ul aria-label="Where the money went" className="mt-3 flex flex-wrap gap-x-5 gap-y-2 text-sm">
        {paid.map((l, i) => (
          <li key={i} className="flex items-center gap-2">
            <span aria-hidden="true" className="size-3 rounded-full" style={{ background: segmentColours[i % segmentColours.length] }} />
            <span className="text-label">{l.destinationLabel}</span>
            <span className="font-medium tabular-nums text-ink">₦{l.allocated}</span>
          </li>
        ))}
        <li className="flex items-center gap-2">
          <span aria-hidden="true" className="size-3 rounded-full bg-[#e4e4e4]" />
          <span className="text-label">Salary account</span>
          <span className="font-medium tabular-nums text-ink">₦{last.remaining}</span>
        </li>
      </ul>
      {next && (
        <p className="mt-4 text-sm text-label">
          Next expected split: <span className="font-medium text-ink">{formatDate(next)}</span>, when your salary arrives (estimate).
        </p>
      )}
    </section>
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
    <p role="status" className="rounded-2xl border border-amber-200 bg-amber-50 p-4 text-sm text-amber-900">
      Finish identity verification to activate rules, run splits and move money.{' '}
      <Link to="/onboarding" className="font-medium underline">Continue verification</Link>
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
    <section id="new-rule-form" aria-labelledby="new-rule" className={`${card} scroll-mt-24`}>
      <h2 id="new-rule" className="text-lg font-semibold text-ink">New rule</h2>
      <p className="mb-4 mt-1 text-sm text-label">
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
          <legend className="mb-1 text-sm font-medium text-ink">Amount</legend>
          <div className="flex flex-wrap gap-4 text-sm text-ink">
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
            <Field label="Amount (₦)" name="ruleAmount" inputMode="decimal" value={amount} error={fields.amount} hint={nairaPreview(amount) ?? undefined}
              placeholder="20000" onChange={(e) => setAmount(e.target.value)} />
          ) : (
            <Field label="Percentage (%)" name="rulePercent" inputMode="decimal" value={percent} error={fields.percent}
              placeholder="30" onChange={(e) => setPercent(e.target.value)} />
          )}
          <Field label="Priority" name="rulePriority" inputMode="numeric" maxLength={2} value={priority} error={fields.priority}
            onChange={(e) => setPriority(e.target.value)} />
        </div>
        <button type="submit" disabled={busy} className={`${primaryButton} w-full`}>{busy ? 'Adding…' : 'Add rule'}</button>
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
    <section aria-labelledby="your-rules" className={tray}>
      <div className="flex flex-wrap items-center justify-between gap-3 px-3 pb-3 pt-2">
        <h2 id="your-rules" className="text-lg font-semibold text-ink">Your rules</h2>
        <div role="tablist" aria-label="Show rules" className="inline-flex h-10 items-center rounded-xl border border-line bg-white p-0.5">
          {tabs.map(([value, label]) => (
            <button key={value} type="button" role="tab" aria-selected={tab === value} onClick={() => setTab(value)}
              className={`h-full rounded-[10px] px-3 text-sm focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 ${
                tab === value ? 'bg-brand-50 font-medium text-brand-800' : 'text-label hover:text-ink'}`}>
              {label}
            </button>
          ))}
        </div>
      </div>
      <div className="rounded-[20px] border border-line bg-white">
        <div aria-hidden="true" className="hidden grid-cols-[minmax(0,2fr)_minmax(0,2fr)_minmax(0,1.3fr)_auto] gap-4 border-b border-line px-5 py-3 text-xs font-medium uppercase tracking-wide text-muted md:grid">
          <span>Rule</span><span>Destination</span><span>Amount</span><span>Status</span>
        </div>
        {isPending && <p role="status" className="p-5 text-sm text-label">Loading…</p>}
        {isError && <p role="alert" className="p-5 text-sm text-loss">Couldn't load your rules. Refresh to try again.</p>}
        {rules?.length === 0 && <p className="p-5 text-sm text-label">No split rules yet. Add one with the form on this page.</p>}
        {rules && rules.length > 0 && shown?.length === 0 && <p className="p-5 text-sm text-label">No {tab} rules.</p>}
        <ul>
          {shown?.map((r) => <RuleRow key={r.id} rule={r} />)}
        </ul>
      </div>
    </section>
  )
}

const statusTone: Record<Rule['status'], 'gain' | 'wait' | 'neutral'> = { active: 'gain', paused: 'wait', draft: 'neutral' }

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
    <li className="border-b border-line px-5 py-4 last:border-b-0">
      <div className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-1 md:grid-cols-[minmax(0,2fr)_minmax(0,2fr)_minmax(0,1.3fr)_auto]">
        <p className="min-w-0 font-medium text-ink">
          <span className="mr-2 inline-grid size-6 place-items-center rounded-md bg-brand-50 text-xs font-semibold text-brand-800">#{r.priority}</span>
          <Link to={`/splits/rules/${encodeURIComponent(r.id)}`} className="underline-offset-2 hover:underline focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">{r.name}</Link>
        </p>
        <p className="order-3 col-span-2 min-w-0 text-sm text-label md:order-none md:col-span-1">
          {r.destinationLabel} <span className="text-muted">· {categoryLabel(r.destinationType, r.destinationCategory)}</span>
        </p>
        <p className="order-4 col-span-2 tabular-nums text-ink md:order-none md:col-span-1">{amountText(r)}</p>
        <p className="justify-self-end"><Pill tone={statusTone[r.status]}>{ruleStatus[r.status]}</Pill></p>
      </div>
      {!r.destinationActive && <p className="mt-2 text-sm text-amber-800">This {r.destinationType} was removed, so the rule is skipped.</p>}
      {error && <p role="alert" className="mt-2 text-sm text-loss">{error}</p>}
      {mode === 'review' && (
        // FR-16: the customer sees the whole rule and confirms explicitly.
        <div role="group" aria-labelledby={`review-${r.id}`} className="mt-3 rounded-2xl border border-line bg-tray p-4">
          <p id={`review-${r.id}`} className="mb-2 font-medium text-ink">Activate rule?</p>
          <RuleSummary rule={r} />
          <p className="mt-2 text-sm text-label">It will run on every salary from now on, in priority order.</p>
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
            <button type="button" aria-label={`Pause ${r.name}`} disabled={busy} className={quietButton} onClick={() => act(() => pauseRule(r.id))}>
              Pause
            </button>
          ) : (
            <button type="button" aria-label={`Activate ${r.name}`} disabled={busy} className={quietButton} onClick={() => setMode('review')}>
              Activate
            </button>
          )}
          <button type="button" aria-label={`Edit ${r.name}`} disabled={busy} className={quietButton} onClick={() => setMode('edit')}>Edit</button>
          <ConfirmButton verb="Delete" name={r.name} busy={busy} busyText="Deleting…" onConfirm={() => act(() => deleteRule(r.id))} />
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
    <form noValidate aria-label={`Edit ${r.name}`} onSubmit={submit} className="mt-3 rounded-2xl border border-line bg-tray p-4">
      <Field label="Rule name" name={`edit-name-${r.id}`} value={name} maxLength={60} error={fields.name} onChange={(e) => setName(e.target.value)} />
      <fieldset className="mb-4">
        <legend className="mb-1 text-sm font-medium text-ink">Amount</legend>
        <div className="flex flex-wrap gap-4 text-sm text-ink">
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
          <Field label="Amount (₦)" name={`edit-amount-${r.id}`} inputMode="decimal" value={amount} error={fields.amount} hint={nairaPreview(amount) ?? undefined}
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
    <ul className="mt-3 space-y-2 rounded-2xl border border-line bg-tray p-3 text-sm">
      {lines.map((l, i) => (
        <li key={i} className="flex flex-wrap justify-between gap-2">
          <span className="text-label">{l.destinationLabel}</span>
          <span className={l.outcome === 'allocated' ? 'tabular-nums text-ink' : 'text-amber-800'}>{lineText(l)}</span>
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
      <h2 id="run-now" className="text-lg font-semibold text-ink">Run now</h2>
      <p className="mt-1 text-sm text-label">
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
          <p className="text-sm text-ink">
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
        <button type="button" disabled={busy} className={`mt-4 w-full ${primaryButton}`} onClick={load}>
          {busy ? 'Loading…' : 'Preview split'}
        </button>
      )}
    </section>
  )
}

function History() {
  const { data: runs, isPending, isError } = useSplitHistory()
  return (
    <section aria-labelledby="split-history" className={tray}>
      <h2 id="split-history" className="px-3 pb-3 pt-2 text-lg font-semibold text-ink">Split history</h2>
      <div className="rounded-[20px] border border-line bg-white">
        {isPending && <p role="status" className="p-5 text-sm text-label">Loading…</p>}
        {isError && <p role="alert" className="p-5 text-sm text-loss">Couldn't load your split history. Refresh to try again.</p>}
        {runs?.length === 0 && <p className="p-5 text-sm text-label">No splits yet.</p>}
        <ul>
          {runs?.map((e) => (
            <li key={e.id} className="border-b border-line px-5 py-4 last:border-b-0">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <p className="font-medium text-ink">{e.trigger === 'auto' ? 'Automatic' : 'Run now'} · {statusLabel[e.status]}</p>
                <p className="text-sm text-muted">{formatPaidAt(e.createdAt)}</p>
              </div>
              <RunTotals run={e} />
              <HistoryLines lines={e.lines} />
            </li>
          ))}
        </ul>
      </div>
    </section>
  )
}
