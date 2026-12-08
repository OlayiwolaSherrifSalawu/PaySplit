import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { useMe } from '../auth/useMe'
import { errorText } from '../api/client'
import { statusLabel, useKyc, type KycView } from '../api/kyc'
import { formatDate, setSalaryDay, useSalarySchedule } from '../api/salary'
import { SelectField } from '../components/ui'
import { AppShell, card } from '../components/AppShell'
import { formatPaidAt, useSalaryAccount } from '../api/money'

export default function Dashboard() {
  const { data: user } = useMe()
  const { data: kyc } = useKyc()
  if (!user) return null
  return (
    <AppShell>
      <h1 className="text-2xl font-semibold text-slate-900">Welcome, {user.firstName}</h1>
      {kyc?.status === 'approved' && <SalaryAccountCard />}
      <KycCard />
      <SalaryCard />
    </AppShell>
  )
}

// SalaryAccountCard shows where the employer pays salary in, and the
// balance the ledger holds for it (FR-07, FR-21).
function SalaryAccountCard() {
  const { data: acct, isPending, isError } = useSalaryAccount()
  return (
    <section aria-labelledby="salary-account" className={card}>
      <h2 id="salary-account" className="text-lg font-semibold text-slate-900">Salary account</h2>
      {isPending && <p role="status" className="mt-2 text-sm text-slate-600">Loading…</p>}
      {isError && <p role="alert" className="mt-2 text-sm text-red-700">Couldn't load your salary account. Refresh to try again.</p>}
      {acct?.status === 'pending' && (
        <p className="mt-2 text-sm text-slate-700">
          <span className="font-medium">Salary account: being set up</span>
          <span className="block text-slate-500">Your account number for receiving salary will appear here once it's ready.</span>
        </p>
      )}
      {acct?.status === 'ready' && (
        <>
          <p className="mt-3 text-sm text-slate-600">Balance</p>
          <p className="text-3xl font-semibold tabular-nums text-slate-900">₦{acct.balance}</p>
          <dl className="mt-4 grid gap-x-6 gap-y-2 rounded-md bg-slate-50 p-3 text-sm sm:grid-cols-3">
            <div><dt className="text-slate-500">Bank</dt><dd className="font-medium text-slate-900">{acct.bankName}</dd></div>
            <div><dt className="text-slate-500">Account number</dt><dd className="font-medium tabular-nums text-slate-900">{acct.accountNumber}</dd></div>
            <div><dt className="text-slate-500">Account name</dt><dd className="font-medium text-slate-900">{acct.accountName}</dd></div>
          </dl>
          <p className="mt-2 text-sm text-slate-600">Give your employer these details to have your salary paid into PaySplit.</p>
          <h3 className="mt-5 text-sm font-semibold text-slate-900">Recent salary payments</h3>
          {acct.recentPayments.length === 0 ? (
            <p className="mt-1 text-sm text-slate-600">No salary received yet.</p>
          ) : (
            <ul className="mt-2 divide-y divide-slate-100 text-sm">
              {acct.recentPayments.map((p) => (
                <li key={p.reference} className="flex justify-between py-2">
                  <span className="text-slate-600">{formatPaidAt(p.paidAt)}</span>
                  <span className="font-medium tabular-nums text-slate-900">+₦{p.amount}</span>
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </section>
  )
}

const badgeTone: Record<KycView['status'], string> = {
  not_started: 'bg-slate-100 text-slate-700',
  in_progress: 'bg-sky-50 text-sky-800',
  action_required: 'bg-amber-50 text-amber-900',
  pending_review: 'bg-sky-50 text-sky-800',
  approved: 'bg-emerald-50 text-emerald-800',
  rejected: 'bg-red-50 text-red-800',
  reverification_required: 'bg-amber-50 text-amber-900',
}

// KycCard shows where the customer is in verification (FR-02) and what
// unlocks next. The server decides eligibility; this card only explains it.
function KycCard() {
  const { data: kyc, isPending, isError } = useKyc()
  const approved = kyc?.status === 'approved'
  return (
    <section aria-labelledby="kyc" className={card}>
      <h2 id="kyc" className="text-lg font-semibold text-slate-900">
        {approved ? 'Your account' : 'Finish setting up your account'}
      </h2>
      {isPending && <p role="status" className="mt-2 text-sm text-slate-600">Loading…</p>}
      {isError && <p role="alert" className="mt-2 text-sm text-red-700">Couldn't load your verification status. Refresh to try again.</p>}
      {kyc && (
        <>
          <div className="mt-4 flex items-center justify-between gap-3 rounded-md bg-slate-50 px-3 py-2 text-sm">
            <span>
              Identity verification
              {kyc.idMasked && <span className="ml-2 text-slate-500">{kyc.idType.toUpperCase()} {kyc.idMasked}</span>}
            </span>
            <span className={`rounded-full px-2 py-0.5 text-xs font-medium ${badgeTone[kyc.status]}`}>{statusLabel[kyc.status]}</span>
          </div>
          {approved ? null : kyc.nextStep === 'support' ? (
            <p className="mt-4 text-sm text-slate-700">We couldn't verify your identity online. Please contact PaySplit support.</p>
          ) : (
            <>
              <p className="mt-2 text-sm text-slate-600">Salary splitting unlocks once your identity is verified.</p>
              <Link to="/onboarding"
                className="mt-4 inline-block rounded-md bg-emerald-700 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-800 focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-600 focus-visible:ring-offset-2">
                Continue verification
              </Link>
            </>
          )}
        </>
      )}
    </section>
  )
}

// SalaryCard sets the expected salary day. It's configuration, so it's
// allowed before verification; the server works out the next date.
function SalaryCard() {
  const queryClient = useQueryClient()
  const { data: schedule } = useSalarySchedule()
  const [picked, setPicked] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const day = picked ?? (schedule?.day ? String(schedule.day) : '')

  const save = async (e: FormEvent) => {
    e.preventDefault()
    if (!day) {
      setError('Choose the day your salary usually arrives')
      return
    }
    setBusy(true)
    setError(null)
    try {
      queryClient.setQueryData(['salary-schedule'], await setSalaryDay(Number(day)))
      setPicked(null)
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <section aria-labelledby="salary" className={card}>
      <h2 id="salary" className="text-lg font-semibold text-slate-900">Expected salary day</h2>
      <p className="mt-1 mb-4 text-sm text-slate-600">
        If a month is shorter than your day (for example the 31st), we expect it on the last day of that month.
      </p>
      <form noValidate onSubmit={save} className="sm:flex sm:items-end sm:gap-3">
        <div className="sm:w-48">
          <SelectField label="Salary day" name="salaryDay" value={day} error={error ?? undefined}
            onChange={(e) => setPicked(e.target.value)}>
            <option value="">Choose a day</option>
            {Array.from({ length: 31 }, (_, i) => (
              <option key={i + 1} value={String(i + 1)}>{i + 1}</option>
            ))}
          </SelectField>
        </div>
        <button type="submit" disabled={busy}
          className="mb-4 rounded-md bg-emerald-700 px-4 py-2 font-medium text-white hover:bg-emerald-800 focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-600 focus-visible:ring-offset-2 disabled:opacity-60">
          {busy ? 'Saving…' : 'Save salary day'}
        </button>
      </form>
      {schedule?.nextExpectedDate && (
        <p className="text-sm text-slate-700">Next expected salary: {formatDate(schedule.nextExpectedDate)} (estimate)</p>
      )}
    </section>
  )
}
