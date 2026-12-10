import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError, errorText } from '../api/client'
import { formatKobo, formatPaidAt, nairaPattern, nairaPreview, wholeNaira } from '../api/money'
import { displayName, useBeneficiaries } from '../api/beneficiaries'
import { useKyc } from '../api/kyc'
import { formatDate, useSalarySchedule } from '../api/salary'
import { tableDate } from '../api/transactions'
import { useWallets } from '../api/wallets'
import {
  activateRule, createRule, deleteRule, lineText, maxPriority, pauseRule, previewSplit, runSplit, statusLabel, thisMonthByRule, updateRule,
  useRules, useSplitHistory, type Execution, type Line, type Preview, type Rule,
} from '../api/splits'
import { HistoryLines, RunTotals } from '../components/SplitRun'
import { AppShell, card, PageHeader, Pill, primaryButton, quietButton, Segmented, tray } from '../components/AppShell'
import { Alert, authButton, inputClass, labelClass, Notice } from '../components/ui'
import { RuleSummary } from '../components/RuleSummary'
import { ConfirmPrompt } from '../components/ConfirmButton'
import { Modal } from '../components/Modal'

type Editing = { rule?: Rule } // no rule: a new one
export type Said = { tone: 'done' | 'warn'; text: string }

// Split Rules (FR-14 to FR-20), as the Figma frame (node 6057:29667): how
// the last salary was allocated, the "All Salary Rules" table, and the
// "Create Split Rule" modal. Run now and the split history follow, since
// the Figma has no place for them and they're the point of the rules.
export default function Splits() {
  const [params] = useSearchParams()
  const { hash } = useLocation()
  // "Create split rule" on a wallet or beneficiary arrives with
  // ?destination=wallet:<id>; the dashboard checklist with #new-rule-form.
  const linked = params.get('destination') ?? ''
  // A link like that opens the modal until it's closed, which drops it.
  const fromLink = /^(wallet|beneficiary):[0-9a-zA-Z-]+$/.test(linked) || hash === '#new-rule-form'
  const [picked, setEditing] = useState<Editing | null>(null)
  const editing = picked ?? (fromLink ? {} : null)
  const [said, setSaid] = useState<Said | null>(null)
  const navigate = useNavigate()
  const close = (result?: Said) => {
    setEditing(null)
    if (result) setSaid(result)
    if (params.has('destination') || hash) navigate({ search: '', hash: '' }, { replace: true })
  }

  return (
    <AppShell>
      <div className="space-y-6">
        <PageHeader title="Split Rules" crumbs={[{ to: '/dashboard', label: 'Dashboard' }, { label: 'Split Rules' }]}
          actions={
            <button type="button" onClick={() => { setSaid(null); setEditing({}) }} className={`${primaryButton} h-[60px] px-[18px] text-base`}>
              <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round">
                <path d="M6 12h12M12 18V6" />
              </svg>
              Add New Rule
            </button>
          } />
        <VerificationBanner />
        {said && (
          <p role="status" className={`rounded-2xl border p-4 text-sm ${said.tone === 'done' ? 'border-[#b7e4c0] bg-gain-bg text-gain' : 'border-amber-200 bg-amber-50 text-amber-900'}`}>
            {said.text}
          </p>
        )}
        <div className="space-y-6 rounded-[30px] border border-line bg-white p-3 sm:p-4">
          <Allocation />
          <RuleTable onEdit={(rule) => { setSaid(null); setEditing({ rule }) }} />
        </div>
        <div className="grid gap-6 lg:grid-cols-3">
          <div className="lg:col-span-2"><History /></div>
          <RunNow />
        </div>
      </div>
      {editing && (
        <Modal title={editing.rule ? 'Edit Split Rule' : 'Create Split Rule'} onClose={() => close()}
          subtitle={editing.rule ? 'Change the name, priority or amount. The destination stays the same.' : 'Configure automatic distribution of incoming funds, in priority order.'}>
          <RuleForm rule={editing.rule} linked={editing.rule ? '' : linked} onDone={close} />
        </Modal>
      )}
    </AppShell>
  )
}

// Segment colours for the allocation bar, in rule order, from the Figma;
// every other segment is hatched as in the design. The legend names each
// one, so colour is never the only cue.
const segmentColours = ['#33a7f5', '#33f5f1', '#171918', '#0c466d', '#0f3795']
const segmentLook = (i: number) => ({
  backgroundColor: segmentColours[i % segmentColours.length],
  backgroundImage: i % 2 === 0 ? 'repeating-linear-gradient(135deg, rgba(255,255,255,0.22) 0 2px, transparent 2px 7px)' : undefined,
})

// Allocation is the Figma summary: the salary the last split worked from,
// what the rules took, and what stayed in the salary account ("Spend
// Account Remainder"), with a bar of who got what. It shows the last real
// split rather than a forecast, since the next salary isn't known yet.
function Allocation() {
  const { data: runs } = useSplitHistory()
  const { data: schedule } = useSalarySchedule()
  const last = runs?.[0]
  const next = schedule?.nextExpectedDate
  const nextLine = next && (
    <p className="mt-4 text-sm text-label">
      Next expected split: <span className="font-medium text-ink">{formatDate(next)}</span>, when your salary arrives (estimate).
    </p>
  )
  const look = 'rounded-[20px] bg-gradient-to-b from-[#eaf6ff] to-[#eaf6ff]/0 p-5 sm:p-7'
  if (!runs) {
    return <section aria-label="Salary allocation" className={look}><p role="status" className="text-sm text-label">Loading…</p></section>
  }
  if (!last) {
    return (
      <section aria-label="Salary allocation" className={look}>
        <p className="text-xs text-ink">Monthly Salary Baseline</p>
        <p className="mt-1 text-lg text-ink">No salary split yet</p>
        <p className="mt-2 max-w-prose text-sm text-label">
          When your salary arrives, this shows how your rules divided it and what stayed in your salary account.
        </p>
        {nextLine}
      </section>
    )
  }
  const whole = last.baseKobo || last.availableKobo
  const share = (k: number) => (whole > 0 ? (k / whole) * 100 : 0)
  const paid = last.lines.filter((l) => l.allocatedKobo > 0)
  return (
    <section aria-label="Salary allocation" className={look}>
      <dl className="flex flex-wrap items-end justify-between gap-6">
        <div>
          <dt className="text-xs text-ink">Monthly Salary Baseline</dt>
          <dd className="mt-1 text-[28px] leading-9 tabular-nums text-ink">₦{wholeNaira(last.base || last.available)}</dd>
        </div>
        <div className="flex flex-wrap gap-7">
          <div>
            <dt className="text-xs text-label">Total Allocated</dt>
            <dd className="mt-1 text-lg tabular-nums text-ink">₦{wholeNaira(last.allocated)}</dd>
          </div>
          <div>
            <dt className="text-xs text-label">Spend Account Remainder</dt>
            <dd className="mt-1 text-lg tabular-nums text-[#0f9523]">₦{wholeNaira(last.remaining)}</dd>
          </div>
        </div>
      </dl>
      <div className="mt-9 flex flex-wrap items-baseline justify-between gap-2 text-sm">
        <p className="text-label">Allocation Progress: <span className="font-medium text-ink">{Math.round(share(last.allocatedKobo))}% of Salary</span></p>
        <p className="text-label">₦{wholeNaira(last.remaining)} unallocated</p>
      </div>
      <div aria-hidden="true" className="mt-2 flex h-[26px] overflow-hidden rounded-lg bg-[#f0f0f0]">
        {paid.map((l, i) => (
          <span key={i} title={`${l.destinationLabel}: ₦${l.allocated}`} style={{ width: `${share(l.allocatedKobo)}%`, ...segmentLook(i) }} className="h-full" />
        ))}
      </div>
      <ul aria-label="Where the money went" className="mt-3 flex flex-wrap gap-x-5 gap-y-2 text-sm text-ink">
        {paid.map((l, i) => (
          <li key={i} className="flex items-center gap-2">
            <span aria-hidden="true" className="size-2.5 rounded-full" style={{ backgroundColor: segmentColours[i % segmentColours.length] }} />
            {l.destinationLabel}<span className="sr-only">: ₦{l.allocated}</span>
          </li>
        ))}
        <li className="flex items-center gap-2">
          <span aria-hidden="true" className="size-2.5 rounded-full bg-[#d9d9d9]" />
          Spend Balance<span className="sr-only">: ₦{last.remaining}</span>
        </li>
      </ul>
      <p className="mt-4 text-sm text-label">
        From your last split, {formatPaidAt(last.createdAt)} ({last.trigger === 'auto' ? 'automatic' : 'run now'}).
        {next && <> Next expected split: <span className="font-medium text-ink">{formatDate(next)}</span>, when your salary arrives (estimate).</>}
      </p>
    </section>
  )
}

const percentPattern = /^[0-9]{1,3}(\.[0-9]{1,2})?$/
const priorities = Array.from({ length: maxPriority }, (_, i) => i + 1)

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

// Label is the modal's field label; "required" adds the Figma's asterisk
// in CSS, so it isn't read out as part of the name.
function Label({ htmlFor, required = false, children }: { htmlFor?: string; required?: boolean; children: ReactNode }) {
  const cls = `${labelClass} ${required ? "after:ml-0.5 after:content-['*']" : ''}`
  return htmlFor ? <label htmlFor={htmlFor} className={cls}>{children}</label> : <span className={cls}>{children}</span>
}

const FieldError = ({ id, text }: { id: string; text?: string }) => (text ? <p id={id} className="mt-1 text-sm text-loss">{text}</p> : null)

// RuleForm is the Figma "Create Split Rule" modal body, and its edit
// version. "Activate Split Rule" creates the rule and activates it, with
// the whole rule spelled out above the button first (FR-16); "Save as
// draft" only creates it. When activation is refused (identity not yet
// verified), the rule stays a draft and the page says why.
// submitLabel renames the main button (the setup checklist's last step).
export function RuleForm({ rule, linked, onDone, submitLabel = 'Activate Split Rule' }: { rule?: Rule; linked: string; onDone: (said?: Said) => void; submitLabel?: string }) {
  const queryClient = useQueryClient()
  const wallets = useWallets()
  const beneficiaries = useBeneficiaries()
  const { data: rules } = useRules()
  const [linkType, linkId] = linked.split(':')
  const [name, setName] = useState(rule?.name ?? '')
  const [priority, setPriority] = useState(() => {
    if (rule) return String(rule.priority)
    const last = Math.max(0, ...(rules ?? []).map((r) => r.priority))
    return String(Math.min(last + 1, maxPriority))
  })
  const [type, setType] = useState<'' | Rule['destinationType']>(rule?.destinationType ?? (linkType === 'wallet' || linkType === 'beneficiary' ? linkType : ''))
  const [destinationId, setDestinationId] = useState(rule?.destinationId ?? (linkId ?? ''))
  const [kind, setKind] = useState<Rule['amountKind']>(rule?.amountKind ?? 'fixed')
  const [amount, setAmount] = useState(rule?.amountKind === 'fixed' ? (rule.amount ?? '').replaceAll(',', '') : '')
  const [percent, setPercent] = useState(rule?.percent ?? '')
  const [fields, setFields] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState<'' | 'activate' | 'draft' | 'save'>('')

  // One rule per destination (FR-14): mark the ones that have a rule, and
  // point at the existing rule if one is picked anyway.
  const hasRule = (t: string, id: string) => (rules?.some((r) => r.destinationType === t && r.destinationId === id) ? ' · has a rule' : '')
  const taken = !rule && rules?.find((r) => r.destinationType === type && r.destinationId === destinationId)
  const destinationName = type === 'wallet'
    ? wallets.data?.find((w) => w.id === destinationId)?.name
    : beneficiaries.data?.map((b) => (b.id === destinationId ? displayName(b) : '')).find(Boolean)
  const value = kind === 'fixed' ? amount : percent
  const valueOk = kind === 'fixed' ? nairaPattern.test(amount) : percentPattern.test(percent)
  const summary = name.trim() && (rule || destinationName) && valueOk
    ? `${name.trim()} gets ${kind === 'fixed' ? `₦${wholeNaira(formatKobo(Math.round(Number(amount) * 100)))} from` : `${percent}% of`} each salary, as priority ${priority} of ${maxPriority}.`
    : ''

  const check = () => {
    const local: Record<string, string> = {}
    if (!name.trim()) local.name = 'Give the rule a name'
    if (!type) local.destinationType = 'Choose a destination type'
    else if (!destinationId) local.destinationId = type === 'wallet' ? 'Choose a wallet' : 'Choose a beneficiary'
    if (kind === 'fixed' && !nairaPattern.test(amount)) local.amount = 'Enter an amount like 20000 or 20000.50'
    if (kind === 'percent' && !percentPattern.test(percent)) local.percent = 'Enter a percentage like 30 or 12.5'
    setFields(local)
    setError(null)
    return Object.keys(local).length === 0
  }

  const fail = (err: unknown) => {
    if (err instanceof ApiError && err.fields) setFields(err.fields)
    else setError(errorText(err))
  }

  const create = async (activate: boolean) => {
    if (!check()) return
    setBusy(activate ? 'activate' : 'draft')
    let made: Rule
    try {
      made = await createRule({
        name: name.trim(), destinationType: type, destinationId, amountKind: kind,
        amount: kind === 'fixed' ? amount : '', percent: kind === 'percent' ? percent : '', priority: Number(priority),
      })
    } catch (err) {
      fail(err)
      setBusy('')
      return
    }
    let said: Said = { tone: 'done', text: `${made.name} saved as a draft. Activate it from the table when you’re ready.` }
    if (activate) {
      try {
        await activateRule(made.id)
        said = { tone: 'done', text: `${made.name} is active. It runs on every salary from now on.` }
      } catch (err) {
        said = { tone: 'warn', text: `${made.name} was saved as a draft. ${errorText(err)}` }
      }
    }
    await Promise.all([queryClient.invalidateQueries({ queryKey: ['split-rules'] }), queryClient.invalidateQueries({ queryKey: ['dashboard'] })])
    onDone(said)
  }

  const save = async (e: FormEvent) => {
    e.preventDefault()
    if (!rule) return create(true)
    if (!check()) return
    setBusy('save')
    try {
      const saved = await updateRule(rule.id, { name: name.trim(), amountKind: kind, amount: kind === 'fixed' ? amount : '',
        percent: kind === 'percent' ? percent : '', priority: Number(priority) })
      await Promise.all([queryClient.invalidateQueries({ queryKey: ['split-rules'] }), queryClient.invalidateQueries({ queryKey: ['dashboard'] })])
      onDone({ tone: 'done', text: `${saved.name} saved.` })
    } catch (err) {
      fail(err)
      setBusy('')
    }
  }

  const describe = (key: string) => (fields[key] ? `rule-${key}-error` : undefined)
  const valueKey = kind === 'fixed' ? 'amount' : 'percent'

  return (
    <form noValidate aria-label={rule ? `Edit ${rule.name}` : 'New split rule'} onSubmit={save}>
      <div className="space-y-5 px-6">
        {error && <Alert>{error}</Alert>}
        <div className="grid gap-5 sm:grid-cols-2">
          <div>
            <Label htmlFor="rule-name" required>Rule Name</Label>
            <input id="rule-name" data-autofocus value={name} maxLength={60} required placeholder="e.g Payment for gbese"
              aria-invalid={fields.name ? true : undefined} aria-describedby={describe('name')}
              onChange={(e) => setName(e.target.value)} className={inputClass} />
            <FieldError id="rule-name-error" text={fields.name} />
          </div>
          <div>
            <Label htmlFor="rule-priority">Priority</Label>
            <div className="relative">
              <select id="rule-priority" value={priority} aria-describedby="rule-priority-hint" onChange={(e) => setPriority(e.target.value)}
                className={`${inputClass} appearance-none pr-12`}>
                {priorities.map((p) => <option key={p} value={p}>{p}</option>)}
              </select>
              <Chevron />
            </div>
            <p id="rule-priority-hint" className="mt-1 text-xs text-label">Priority 1 runs first and 10 runs last.</p>
            <FieldError id="rule-priority-error" text={fields.priority} />
          </div>
        </div>

        <fieldset aria-describedby={describe('destinationType')}>
          <legend className="contents"><Label required>Destination Type</Label></legend>
          <div className="grid gap-3 sm:grid-cols-2">
            <DestinationCard value="wallet" current={type} disabled={!!rule} title="Move to Wallet" hint="Internal budget, savings account"
              icon={<WalletIcon />} onPick={() => { setType('wallet'); setDestinationId('') }} />
            <DestinationCard value="beneficiary" current={type} disabled={!!rule} title="Send to Beneficiary" hint="External bank payout"
              icon={<PeopleIcon />} onPick={() => { setType('beneficiary'); setDestinationId('') }} />
          </div>
          <FieldError id="rule-destinationType-error" text={fields.destinationType} />
        </fieldset>

        {type && (
          <div>
            <Label htmlFor="rule-destination" required>{type === 'wallet' ? 'Select Wallet' : 'Select Beneficiary'}</Label>
            <div className="relative">
              <select id="rule-destination" value={destinationId} disabled={!!rule} required
                aria-invalid={fields.destinationId ? true : undefined} aria-describedby={describe('destinationId')}
                onChange={(e) => setDestinationId(e.target.value)} className={`${inputClass} appearance-none pr-12 disabled:bg-tray`}>
                <option value="">{type === 'wallet' ? 'Select a wallet' : 'Select a beneficiary'}</option>
                {rule && <option value={rule.destinationId}>{rule.destinationLabel}</option>}
                {!rule && type === 'wallet' && wallets.data?.map((w) => (
                  <option key={w.id} value={w.id}>{w.name} (balance ₦{w.balance}){hasRule('wallet', w.id)}</option>
                ))}
                {!rule && type === 'beneficiary' && beneficiaries.data?.map((b) => (
                  <option key={b.id} value={b.id}>{displayName(b)} · {b.bankName}{hasRule('beneficiary', b.id)}</option>
                ))}
              </select>
              <Chevron />
            </div>
            <FieldError id="rule-destinationId-error" text={fields.destinationId} />
            {!rule && type === 'wallet' && wallets.data?.length === 0 && (
              <p className="mt-1 text-sm text-label">No wallets yet. <Link to="/wallets#new-wallet-form" className="font-medium text-cta hover:underline">Create a wallet</Link> first.</p>
            )}
            {!rule && type === 'beneficiary' && beneficiaries.data?.length === 0 && (
              <p className="mt-1 text-sm text-label">No beneficiaries yet. <Link to="/beneficiaries" className="font-medium text-cta hover:underline">Add a beneficiary</Link> first.</p>
            )}
            {taken && (
              <p role="status" className="mt-1 text-sm text-amber-800">
                This {type} already has a rule, {taken.name}. Close this and edit that rule instead.
              </p>
            )}
          </div>
        )}

        <div>
          <Label required>Allocation Method &amp; Value</Label>
          <Segmented label="Allocation method" value={kind} onChange={(k) => { setKind(k); setFields({}) }}
            options={[{ value: 'fixed', label: 'Fix Amount (₦)' }, { value: 'percent', label: 'Percentage (%)' }]} />
          <label htmlFor="rule-value" className="sr-only">{kind === 'fixed' ? 'Amount (₦)' : 'Percentage of each salary (%)'}</label>
          <input id="rule-value" inputMode="decimal" value={value} required placeholder={kind === 'fixed' ? 'e.g ₦30,000' : 'e.g 15'}
            aria-invalid={fields[valueKey] ? true : undefined}
            aria-describedby={[describe(valueKey), kind === 'fixed' && nairaPreview(amount) ? 'rule-value-hint' : ''].filter(Boolean).join(' ') || undefined}
            onChange={(e) => (kind === 'fixed' ? setAmount(e.target.value) : setPercent(e.target.value))} className={`${inputClass} mt-2`} />
          {kind === 'fixed' && nairaPreview(amount) && <p id="rule-value-hint" className="mt-1 text-sm text-label">{nairaPreview(amount)}</p>}
          <FieldError id={`rule-${valueKey}-error`} text={fields[valueKey]} />
        </div>
      </div>

      <div className="mt-6 border-t border-line px-6 pb-6 pt-6">
        {summary && <p className="mb-4 rounded-xl bg-tray px-4 py-3 text-sm text-ink">{summary}</p>}
        {rule ? (
          <div className="flex flex-col gap-3">
            <button type="submit" disabled={!!busy} className={authButton}>{busy ? 'Saving…' : 'Save changes'}</button>
            <button type="button" disabled={!!busy} onClick={() => onDone()} className="h-11 rounded-xl text-base font-medium text-ink hover:bg-tray focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">Cancel</button>
          </div>
        ) : (
          <div className="flex flex-col gap-3">
            <button type="submit" disabled={!!busy} className={authButton}>{busy === 'activate' ? 'Activating…' : submitLabel}</button>
            <button type="button" disabled={!!busy} onClick={() => create(false)}
              className="h-11 rounded-xl text-base font-medium text-cta hover:bg-brand-50 focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 disabled:opacity-60">
              {busy === 'draft' ? 'Saving…' : 'Save as draft'}
            </button>
          </div>
        )}
      </div>
    </form>
  )
}

function Chevron() {
  return (
    <svg aria-hidden="true" width="24" height="24" viewBox="0 0 24 24" className="pointer-events-none absolute right-4 top-1/2 size-6 -translate-y-1/2">
      <path d="M6 9l6 6 6-6" fill="none" stroke="#464646" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}

// DestinationCard is one of the Figma's two radio cards.
function DestinationCard({ value, current, disabled, title, hint, icon, onPick }: {
  value: Rule['destinationType']; current: string; disabled: boolean; title: string; hint: string; icon: ReactNode; onPick: () => void
}) {
  const on = current === value
  return (
    <label className={`flex min-w-0 items-center gap-3 rounded-xl border p-3 focus-within:ring-2 focus-within:ring-brand-500 ${
      on ? 'border-ink' : 'border-line'} ${disabled ? 'opacity-70' : 'cursor-pointer hover:bg-tray'}`}>
      <input type="radio" name="rule-destination-type" value={value} checked={on} disabled={disabled} onChange={onPick} className="peer sr-only" />
      <span aria-hidden="true" className="grid size-10 shrink-0 place-items-center rounded-lg bg-[#f1f1f1] text-ink">{icon}</span>
      <span className="min-w-0 flex-1">
        <span className="block text-sm font-medium text-ink">{title}</span>
        <span className="block truncate text-sm text-label">{hint}</span>
      </span>
      <span aria-hidden="true" className={`grid size-6 shrink-0 place-items-center rounded-full border ${on ? 'border-ink' : 'border-line'}`}>
        {on && <span className="size-3 rounded-full bg-ink" />}
      </span>
    </label>
  )
}

const WalletIcon = () => (
  <svg viewBox="0 0 24 24" className="size-5" fill="currentColor">
    <path d="M9 3h6l-1.5 3h-3zM6.5 8h11c1.7 2.2 3 5.3 3 8 0 2.8-2.2 5-5 5h-7.5c-2.8 0-5-2.2-5-5 0-2.7 1.3-5.8 3.5-8z" />
    <text x="12" y="17.5" textAnchor="middle" fontSize="8" fontWeight="700" fill="#fff">$</text>
  </svg>
)
const PeopleIcon = () => (
  <svg viewBox="0 0 24 24" className="size-5" fill="currentColor">
    <circle cx="12" cy="6" r="2.5" /><circle cx="6" cy="10" r="2" /><circle cx="18" cy="10" r="2" /><circle cx="12" cy="13" r="2.5" />
    <path d="M7.5 21c0-2.5 2-4.5 4.5-4.5s4.5 2 4.5 4.5z" />
  </svg>
)

const ruleStatus: Record<Rule['status'], string> = { draft: 'Draft', active: 'Active', paused: 'Paused' }
const statusTone: Record<Rule['status'], 'gain' | 'wait' | 'neutral'> = { active: 'gain', paused: 'wait', draft: 'neutral' }
type Show = 'all' | Rule['status']

// RuleTable is the Figma "All Salary Rules" tray: search, an All / Active
// / Paused / Draft switch, and one row per rule.
function RuleTable({ onEdit }: { onEdit: (r: Rule) => void }) {
  const { data: rules, isPending, isError } = useRules()
  const { data: runs } = useSplitHistory()
  const [show, setShow] = useState<Show>('all')
  const [text, setText] = useState('')
  const q = text.trim().toLowerCase()
  const shown = rules?.filter((r) => (show === 'all' || r.status === show)
    && (!q || r.name.toLowerCase().includes(q) || r.destinationLabel.toLowerCase().includes(q)))
  const moved = thisMonthByRule(runs)

  return (
    <section aria-labelledby="all-rules" className={tray}>
      <div className="flex flex-wrap items-center justify-between gap-3 px-3 py-2 sm:px-4">
        <h2 id="all-rules" className="text-lg text-ink sm:text-xl">All Salary Rules</h2>
        <div className="flex flex-wrap items-center gap-2">
          <label className="flex h-10 w-full items-center gap-2 rounded-xl border border-line bg-white px-3 text-sm focus-within:ring-2 focus-within:ring-brand-500 sm:w-[146px]">
            <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0 text-muted" fill="none" stroke="currentColor" strokeWidth="1.5">
              <circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" strokeLinecap="round" />
            </svg>
            <span className="sr-only">Search rules</span>
            <input type="search" value={text} onChange={(e) => setText(e.target.value)} placeholder="Search"
              className="min-w-0 flex-1 bg-transparent text-ink placeholder:text-muted focus:outline-none" />
          </label>
          <Segmented label="Show" value={show} onChange={setShow}
            options={[{ value: 'all', label: 'All' }, { value: 'active', label: 'Active' }, { value: 'paused', label: 'Paused' }, { value: 'draft', label: 'Draft' }]} />
        </div>
      </div>
      <div className="overflow-x-auto rounded-[20px] border border-line bg-white">
        <table className="w-full min-w-[880px] text-left text-sm">
          <caption className="sr-only">All Salary Rules</caption>
          <thead>
            <tr className="border-b border-line text-[13px] text-label">
              <th scope="col" className="py-3 pl-5 font-normal">Rule Name</th>
              <th scope="col" className="px-4 py-3 font-normal">Destination</th>
              <th scope="col" className="px-4 py-3 font-normal">Method</th>
              <th scope="col" className="px-4 py-3 font-normal">Date Created</th>
              <th scope="col" className="px-4 py-3 font-normal">Allocated This Month</th>
              <th scope="col" className="py-3 pl-4 pr-5 text-right font-normal">Action</th>
            </tr>
          </thead>
          <tbody>
            {shown?.map((r) => <RuleRow key={r.id} rule={r} movedKobo={moved.get(r.id) ?? 0} onEdit={onEdit} />)}
          </tbody>
        </table>
        {isPending && <p role="status" className="p-4 text-sm text-label">Loading…</p>}
        {isError && <p role="alert" className="p-4 text-sm text-loss">Couldn't load your rules. Refresh to try again.</p>}
        {rules?.length === 0 && <p className="p-4 text-sm text-label">No split rules yet. Use Add New Rule to make your first one.</p>}
        {rules && rules.length > 0 && shown?.length === 0 && <p className="p-4 text-sm text-label">No rules match.</p>}
      </div>
      {rules && rules.length > 0 && (
        <p className="px-3 py-3 text-sm text-label sm:px-4">Showing {shown?.length ?? 0} of {rules.length} {rules.length === 1 ? 'rule' : 'rules'}</p>
      )}
    </section>
  )
}

const iconButton = 'grid size-8 place-items-center rounded-lg text-ink hover:bg-tray focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 disabled:opacity-50'

// RuleRow is one rule. Activating asks first, showing the whole rule
// (FR-16), and deleting asks too; both questions open in a row under it,
// and Cancel puts focus back on the icon that asked.
function RuleRow({ rule: r, movedKobo, onEdit }: { rule: Rule; movedKobo: number; onEdit: (r: Rule) => void }) {
  const queryClient = useQueryClient()
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [mode, setMode] = useState<'view' | 'review' | 'delete'>('view')
  const activateButton = useRef<HTMLButtonElement>(null)
  const deleteButton = useRef<HTMLButtonElement>(null)
  const refocus = useRef<HTMLButtonElement | null>(null)
  useEffect(() => {
    if (mode === 'view' && refocus.current) {
      refocus.current.focus()
      refocus.current = null
    }
  }, [mode])
  const cancel = (back: HTMLButtonElement | null) => {
    refocus.current = back
    setMode('view')
  }

  const act = async (fn: () => Promise<unknown>) => {
    setBusy(true)
    setError(null)
    setMode('view')
    try {
      await fn()
      await Promise.all([queryClient.invalidateQueries({ queryKey: ['split-rules'] }), queryClient.invalidateQueries({ queryKey: ['dashboard'] })])
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  const to = `/splits/rules/${encodeURIComponent(r.id)}`
  const method = r.amountKind === 'percent' ? `${r.percent}%` : `₦${wholeNaira(r.amount ?? '')}`
  const destination = r.destinationType === 'wallet' ? `${r.destinationLabel} (wallet)` : r.destinationLabel
  const extra = mode !== 'view' || error || !r.destinationActive

  return (
    <>
      <tr className={`${extra ? '' : 'border-b border-line'} align-middle`}>
        <td className="py-3 pl-5">
          <span className="flex flex-wrap items-center gap-2">
            <Link to={to} className="text-ink hover:underline focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">{r.name}</Link>
            <Pill tone={statusTone[r.status]}>{ruleStatus[r.status]}</Pill>
          </span>
          <span className="mt-0.5 block text-xs text-muted">Priority {r.priority}</span>
        </td>
        <td className="px-4 py-3 text-ink">{destination}</td>
        <td className="whitespace-nowrap px-4 py-3 tabular-nums text-ink">{method}</td>
        <td className="whitespace-nowrap px-4 py-3 text-ink">{r.createdAt ? tableDate(r.createdAt) : '—'}</td>
        <td className="whitespace-nowrap px-4 py-3 font-medium tabular-nums text-ink">₦{wholeNaira(formatKobo(movedKobo))}</td>
        <td className="py-3 pl-4 pr-5">
          <span className="flex items-center justify-end gap-1">
            {r.status === 'active' ? (
              <button type="button" aria-label={`Pause ${r.name}`} title="Pause" disabled={busy} className={iconButton} onClick={() => act(() => pauseRule(r.id))}>
                <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="1.5">
                  <rect x="5" y="4" width="5" height="16" rx="1.5" /><rect x="14" y="4" width="5" height="16" rx="1.5" />
                </svg>
              </button>
            ) : (
              <button ref={activateButton} type="button" aria-label={`Activate ${r.name}`} title="Activate" aria-expanded={mode === 'review'}
                disabled={busy} className={iconButton} onClick={() => setMode('review')}>
                <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinejoin="round">
                  <path d="M7 4.5v15l12-7.5z" />
                </svg>
              </button>
            )}
            <button type="button" aria-label={`Edit ${r.name}`} title="Edit" disabled={busy} className={iconButton} onClick={() => onEdit(r)}>
              <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
                <path d="M11 4H6a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-5" /><path d="M17.6 3.6a2 2 0 0 1 2.8 2.8L12 14.8 8.5 15.5l.7-3.5z" />
              </svg>
            </button>
            <button ref={deleteButton} type="button" aria-label={`Delete ${r.name}`} title="Delete" aria-expanded={mode === 'delete'}
              disabled={busy} className={`${iconButton} text-loss`} onClick={() => setMode('delete')}>
              <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
                <path d="M4 6h16M9 6V4h6v2M6.5 6l1 14h9l1-14M10 10.5v6M14 10.5v6" />
              </svg>
            </button>
          </span>
        </td>
      </tr>
      {extra && (
        <tr className="border-b border-line">
          <td colSpan={6} className="px-5 pb-4">
            {!r.destinationActive && <p className="text-sm text-amber-800">This {r.destinationType} was removed, so the rule is skipped.</p>}
            {error && <p role="alert" className="text-sm text-loss">{error}</p>}
            {mode === 'review' && (
              <div role="group" aria-labelledby={`review-${r.id}`} className="mt-2 rounded-2xl border border-line bg-tray p-4">
                <p id={`review-${r.id}`} className="mb-2 font-medium text-ink">Activate rule?</p>
                <RuleSummary rule={r} />
                <p className="mt-2 text-sm text-label">It will run on every salary from now on, in priority order.</p>
                <div className="mt-3 flex flex-wrap gap-2">
                  <button type="button" disabled={busy} className={primaryButton} onClick={() => act(() => activateRule(r.id))}>
                    {busy ? 'Activating…' : 'Confirm activation'}
                  </button>
                  <button type="button" disabled={busy} className={quietButton} onClick={() => cancel(activateButton.current)}>Cancel</button>
                </div>
              </div>
            )}
            {mode === 'delete' && (
              <div className="mt-2">
                <ConfirmPrompt verb="Delete" name={r.name} busy={busy} note="Its split history is kept."
                  onConfirm={() => act(() => deleteRule(r.id))} onCancel={() => cancel(deleteButton.current)} />
              </div>
            )}
          </td>
        </tr>
      )}
    </>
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
// never move more than the salary that hasn't been split yet.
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
      await Promise.all(['splits', 'wallets', 'salary-account', 'dashboard', 'transactions'].map((k) => queryClient.invalidateQueries({ queryKey: [k] })))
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
        Your active rules run automatically when salary arrives. If a salary arrived and wasn't split, run them on it now.
      </p>
      {error && <div className="mt-3"><Alert>{error}</Alert></div>}
      {done && (
        <div className="mt-3">
          <Notice>Split done: {statusLabel[done.status]}. ₦{done.allocated} moved.</Notice>
        </div>
      )}
      {preview && preview.availableKobo === 0 && (
        <div className="mt-3">
          <Notice>There is no new salary to split. Each salary is split once, and what's left stays in your salary account.</Notice>
        </div>
      )}
      {preview && preview.availableKobo > 0 && (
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
      {!preview?.availableKobo && (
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
