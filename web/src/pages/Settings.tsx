import { Link } from 'react-router'
import { useMe } from '../auth/useMe'
import { statusLabel, useKyc } from '../api/kyc'
import { useSalaryAccount } from '../api/money'
import { AppShell, card, PageHeader, Pill } from '../components/AppShell'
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
  const approved = kyc?.status === 'approved'
  const sections = [
    ['profile', 'Profile'], ['password', 'Password'], ...(approved ? [['salary-account', 'Salary account']] : []),
    ['salary', 'Salary day'], ['notifications', 'Notifications'], ['close-account', 'Close account'],
  ]
  return (
    <AppShell>
      <div className="space-y-6">
        <PageHeader title="Settings" crumbs={[{ to: '/dashboard', label: 'Dashboard' }, { label: 'Settings' }]} />
        <div className="grid items-start gap-6 lg:grid-cols-[18rem_minmax(0,1fr)]">
          <aside className="space-y-4 lg:sticky lg:top-24">
            <section aria-labelledby="verification" className={`${card} text-center`}>
              <span aria-hidden="true" className="mx-auto grid size-16 place-items-center rounded-full bg-brand-50 text-2xl font-semibold text-brand-800">
                {user.firstName.charAt(0).toUpperCase()}
              </span>
              <p className="mt-3 font-semibold text-ink">{user.firstName} {user.lastName}</p>
              <p className="break-all text-sm text-label">{user.email}</p>
              <h2 id="verification" className="sr-only">Verification</h2>
              {kyc && (
                <div className="mt-3 space-y-2 text-sm">
                  <p><Pill tone={approved ? 'gain' : kyc.status === 'rejected' ? 'loss' : 'wait'}>{statusLabel[kyc.status]}</Pill></p>
                  {!approved && (
                    <Link to="/onboarding" className="font-medium text-brand-700 underline-offset-2 hover:underline">Continue verification</Link>
                  )}
                </div>
              )}
            </section>
            <nav aria-label="Settings sections" className="hidden rounded-[20px] border border-line bg-white p-2 lg:block">
              <ul>
                {sections.map(([id, label]) => (
                  <li key={id}>
                    <a href={`#${id}-section`} className="block rounded-xl px-3 py-2 text-sm text-label hover:bg-tray hover:text-ink focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">{label}</a>
                  </li>
                ))}
              </ul>
            </nav>
          </aside>
          <div className="space-y-6 [&>section]:scroll-mt-24">
            <ProfileForm user={user} />
            <PasswordForm />
            {approved && <SalaryAccount />}
            <SalaryDayCard />
            <NotificationPrefs />
            <CloseAccount />
          </div>
        </div>
      </div>
    </AppShell>
  )
}

function SalaryAccount() {
  const { data: acct } = useSalaryAccount()
  return (
    <section id="salary-account-section" aria-labelledby="salary-account" className={card}>
      <h2 id="salary-account" className="text-lg font-semibold text-ink">Salary account</h2>
      {acct?.status === 'pending' && <p className="mt-1 text-sm text-label">Being set up.</p>}
      {acct?.status === 'ready' && (
        <dl className="mt-2 grid gap-x-6 gap-y-2 text-sm sm:grid-cols-3">
          <div><dt className="text-muted">Bank</dt><dd className="font-medium text-ink">{acct.bankName}</dd></div>
          <div>
            <dt className="text-muted">Account number</dt>
            <dd className="flex items-center gap-2 font-medium tabular-nums text-ink">
              {acct.accountNumber} <CopyButton text={acct.accountNumber} label="Copy account number" />
            </dd>
          </div>
          <div><dt className="text-muted">Account name</dt><dd className="font-medium text-ink">{acct.accountName}</dd></div>
        </dl>
      )}
    </section>
  )
}
