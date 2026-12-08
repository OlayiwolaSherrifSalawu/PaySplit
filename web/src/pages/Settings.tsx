import { Link } from 'react-router'
import { useMe } from '../auth/useMe'
import { statusLabel, useKyc } from '../api/kyc'
import { useSalaryAccount } from '../api/money'
import { AppShell, card } from '../components/AppShell'
import { CopyButton } from '../components/CopyButton'
import { NotificationPrefs } from '../components/NotificationPrefs'
import { CloseAccount, PasswordForm, ProfileForm } from '../components/ProfileForms'
import { SalaryDayCard } from '../components/SalaryDayCard'

// Settings (FR-25): profile, password, verification status, the salary
// account, the expected salary day, notifications (FR-24), and closing
// the account.
export default function Settings() {
  const { data: user } = useMe()
  const { data: kyc } = useKyc()
  if (!user) return null
  return (
    <AppShell>
      <h1 className="text-2xl font-semibold text-slate-900">Settings</h1>
      <ProfileForm user={user} />
      <PasswordForm />
      <section aria-labelledby="verification" className={card}>
        <h2 id="verification" className="text-lg font-semibold text-slate-900">Verification</h2>
        {kyc && (
          <p className="mt-1 text-sm text-slate-700">
            Status: <span className="font-medium">{statusLabel[kyc.status]}</span>
            {kyc.status !== 'approved' && (
              <> · <Link to="/onboarding" className="font-medium text-emerald-700 underline-offset-2 hover:underline">Continue verification</Link></>
            )}
          </p>
        )}
      </section>
      {kyc?.status === 'approved' && <SalaryAccount />}
      <SalaryDayCard />
      <NotificationPrefs />
      <CloseAccount />
    </AppShell>
  )
}

function SalaryAccount() {
  const { data: acct } = useSalaryAccount()
  return (
    <section aria-labelledby="salary-account" className={card}>
      <h2 id="salary-account" className="text-lg font-semibold text-slate-900">Salary account</h2>
      {acct?.status === 'pending' && <p className="mt-1 text-sm text-slate-700">Being set up.</p>}
      {acct?.status === 'ready' && (
        <dl className="mt-2 grid gap-x-6 gap-y-2 text-sm sm:grid-cols-3">
          <div><dt className="text-slate-500">Bank</dt><dd className="font-medium text-slate-900">{acct.bankName}</dd></div>
          <div>
            <dt className="text-slate-500">Account number</dt>
            <dd className="flex items-center gap-2 font-medium tabular-nums text-slate-900">
              {acct.accountNumber} <CopyButton text={acct.accountNumber} label="Copy account number" />
            </dd>
          </div>
          <div><dt className="text-slate-500">Account name</dt><dd className="font-medium text-slate-900">{acct.accountName}</dd></div>
        </dl>
      )}
    </section>
  )
}
