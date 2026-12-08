import { useState, type FormEvent, type ReactNode } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import {
  kycLabel, kycTone, payIn, splitStatusLabel, useAdminBeneficiaries, useAdminRules, useAdminSplits, useAdminUser, useAdminWallets,
  type AdminUser as User,
} from '../../api/admin'
import { beneficiaryCategories } from '../../api/beneficiaries'
import { ApiError, errorText } from '../../api/client'
import { formatPaidAt, nairaPattern } from '../../api/money'
import { amountText, statusLabel, type Rule } from '../../api/splits'
import { walletCategories } from '../../api/wallets'
import { card, primaryButton } from '../../components/AppShell'
import { AdminShell, Badge } from '../../components/AdminShell'
import { HistoryLines, RunTotals } from '../../components/SplitRun'
import { Alert, Field } from '../../components/ui'

const ruleStatus: Record<Rule['status'], string> = { active: 'Active', paused: 'Paused', draft: 'Draft' }

// AdminUser (FR-31): one customer's profile, money and setup, read-only,
// and the pay-in panel when they can receive a test salary (FR-32).
// Opening this page is written to the audit log by the server (FR-29).
export default function AdminUser() {
  const { id = '' } = useParams()
  const { data: u, isPending, error } = useAdminUser(id)
  const notFound = error instanceof ApiError && error.status === 404
  return (
    <AdminShell>
      <p className="text-sm"><Link to="/admin/users" className="text-slate-700 underline">Back to users</Link></p>
      {isPending && <p role="status" className="text-sm text-slate-600">Loading…</p>}
      {notFound && <p className="text-sm text-slate-700">No customer has that ID.</p>}
      {error && !notFound && <p role="alert" className="text-sm text-red-700">Couldn't load this customer. Refresh to try again.</p>}
      {u && (
        <>
          <div>
            <h1 className="text-2xl font-semibold text-slate-900">{u.name}</h1>
            <p className="text-sm text-slate-600">{u.email}{u.phone && <> · {u.phone}</>}</p>
          </div>
          <Profile u={u} />
          {u.eligible && <PayInPanel u={u} />}
          <Wallets id={u.id} />
          <Beneficiaries id={u.id} />
          <Rules id={u.id} />
          <Splits id={u.id} />
        </>
      )}
    </AdminShell>
  )
}

function Item({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div>
      <dt className="text-slate-600">{label}</dt>
      <dd className="font-medium text-slate-900">{children}</dd>
    </div>
  )
}

function Profile({ u }: { u: User }) {
  return (
    <section aria-label="Profile" className={card}>
      <dl className="grid gap-x-6 gap-y-3 text-sm sm:grid-cols-2">
        <Item label="Identity verification"><Badge tone={kycTone(u.kycStatus)}>{kycLabel[u.kycStatus] ?? u.kycStatus}</Badge></Item>
        {u.closed && <Item label="Account"><Badge tone="red">Closed</Badge></Item>}
        <Item label="Test salary">{u.eligible ? 'Eligible for pay-in' : `Not eligible: ${u.ineligibleReason}`}</Item>
        <Item label="Salary account">
          {u.salaryAccount ? `${u.salaryAccount.bankName} · ${u.salaryAccount.accountNumber} · ${u.salaryAccount.accountName}` : 'Not set up yet'}
        </Item>
        <Item label="Unallocated salary"><span className="tabular-nums">₦{u.balance}</span></Item>
        <Item label="Joined">{formatPaidAt(u.createdAt)}</Item>
      </dl>
      <h2 className="mt-6 text-base font-semibold text-slate-900">Salary payments</h2>
      {u.payments.length === 0 ? <p className="mt-1 text-sm text-slate-600">None yet.</p> : (
        <ul className="mt-1 divide-y divide-slate-100 text-sm">
          {u.payments.map((p) => (
            <li key={p.id} className="flex flex-wrap justify-between gap-2 py-2">
              <span>{formatPaidAt(p.paidAt)} · {splitStatusLabel[p.splitStatus]} {p.test && <Badge>Test</Badge>}</span>
              <span className="tabular-nums font-medium">₦{p.amount}</span>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

// PayInPanel sends a test salary (FR-32). It only renders for an eligible
// customer; the server checks again. The admin then follows the run.
function PayInPanel({ u }: { u: User }) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { data: rules } = useAdminRules(u.id)
  const active = rules?.filter((r) => r.status === 'active' && r.destinationActive) ?? []
  const [amount, setAmount] = useState('')
  const [fieldError, setFieldError] = useState<string | undefined>()
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    if (!nairaPattern.test(amount)) {
      setFieldError('Enter an amount like 250000 or 250000.50')
      return
    }
    setFieldError(undefined)
    setBusy(true)
    try {
      const res = await payIn(u.id, amount)
      await queryClient.invalidateQueries({ queryKey: ['admin'] })
      navigate(`/admin/pay-ins/${encodeURIComponent(res.id)}`)
    } catch (err) {
      if (err instanceof ApiError && err.fields?.amount) setFieldError(err.fields.amount)
      else setError(errorText(err))
      setBusy(false)
    }
  }

  return (
    <section aria-labelledby="pay-in" className={card}>
      <h2 id="pay-in" className="text-lg font-semibold text-slate-900">Send a test salary</h2>
      <p className="mt-1 text-sm text-slate-600">
        Sandbox only: pays into {u.name}'s salary account as if their employer sent it, through the same webhook path as real money.
      </p>
      <h3 id="will-run" className="mt-4 text-sm font-semibold text-slate-900">Rules that will run</h3>
      {active.length === 0 ? <p className="text-sm text-slate-600">No active rules: the salary will stay in the salary account.</p> : (
        <ul aria-labelledby="will-run" className="mt-1 space-y-1 text-sm text-slate-700">
          {[...active].sort((a, b) => a.priority - b.priority).map((r) => (
            <li key={r.id}>#{r.priority} {r.name} · {amountText(r)} to {r.destinationLabel}</li>
          ))}
        </ul>
      )}
      {error && <div className="mt-4"><Alert>{error}</Alert></div>}
      <form noValidate onSubmit={submit} className="mt-4 flex flex-wrap items-start gap-2">
        <div className="min-w-48 flex-1">
          <Field label="Amount (₦)" name="payInAmount" inputMode="decimal" value={amount} error={fieldError} placeholder="250000"
            onChange={(e) => setAmount(e.target.value)} />
        </div>
        <button type="submit" disabled={busy} className={`mt-6 ${primaryButton}`}>{busy ? 'Sending…' : 'Send salary'}</button>
      </form>
    </section>
  )
}

function Section({ title, pending, failed, empty, children }: {
  title: string; pending: boolean; failed: boolean; empty: boolean; children: ReactNode
}) {
  const id = title.toLowerCase().replace(/\s+/g, '-')
  return (
    <section aria-labelledby={id} className={card}>
      <h2 id={id} className="text-lg font-semibold text-slate-900">{title}</h2>
      {pending && <p role="status" className="mt-2 text-sm text-slate-600">Loading…</p>}
      {failed && <p role="alert" className="mt-2 text-sm text-red-700">Couldn't load this. Refresh to try again.</p>}
      {empty && <p className="mt-2 text-sm text-slate-600">None.</p>}
      {children}
    </section>
  )
}

function Wallets({ id }: { id: string }) {
  const { data, isPending, isError } = useAdminWallets(id)
  return (
    <Section title="Wallets" pending={isPending} failed={isError} empty={data?.length === 0}>
      <ul className="mt-2 divide-y divide-slate-100 text-sm">
        {data?.map((w) => (
          <li key={w.id} className="flex flex-wrap justify-between gap-2 py-2">
            <span>{w.name} <span className="text-slate-500">{walletCategories[w.category] ?? 'Other'}</span>
              {w.targetKobo !== null && <span className="text-slate-500"> · {w.progressPercent}% of ₦{w.target}</span>}</span>
            <span className="tabular-nums font-medium">₦{w.balance}</span>
          </li>
        ))}
      </ul>
    </Section>
  )
}

function Beneficiaries({ id }: { id: string }) {
  const { data, isPending, isError } = useAdminBeneficiaries(id)
  return (
    <Section title="Beneficiaries" pending={isPending} failed={isError} empty={data?.length === 0}>
      <ul className="mt-2 divide-y divide-slate-100 text-sm">
        {data?.map((b) => (
          <li key={b.id} className="py-2">
            {b.nickname || b.accountName} <span className="text-slate-500">{beneficiaryCategories[b.category] ?? 'Other'}</span>
            <span className="block text-slate-600">{b.accountName} · {b.bankName} · <span className="tabular-nums">{b.accountNumber}</span></span>
          </li>
        ))}
      </ul>
    </Section>
  )
}

function Rules({ id }: { id: string }) {
  const { data, isPending, isError } = useAdminRules(id)
  return (
    <Section title="Split rules" pending={isPending} failed={isError} empty={data?.length === 0}>
      <ul className="mt-2 divide-y divide-slate-100 text-sm">
        {data?.map((r) => (
          <li key={r.id} className="flex flex-wrap justify-between gap-2 py-2">
            <span>#{r.priority} {r.name} · {amountText(r)} to {r.destinationLabel}</span>
            <Badge tone={r.status === 'active' ? 'green' : 'slate'}>{ruleStatus[r.status]}</Badge>
          </li>
        ))}
      </ul>
    </Section>
  )
}

function Splits({ id }: { id: string }) {
  const { data, isPending, isError } = useAdminSplits(id)
  return (
    <Section title="Split history" pending={isPending} failed={isError} empty={data?.length === 0}>
      <ul className="mt-2 divide-y divide-slate-100">
        {data?.map((e) => (
          <li key={e.id} className="py-3">
            <p className="text-sm font-medium text-slate-900">
              {e.trigger === 'auto' ? 'Automatic' : 'Run now'} · {statusLabel[e.status]} · {formatPaidAt(e.createdAt)}
            </p>
            <RunTotals run={e} />
            <HistoryLines lines={e.lines} link={false} />
          </li>
        ))}
      </ul>
    </Section>
  )
}
