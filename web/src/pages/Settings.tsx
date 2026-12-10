import { Link } from 'react-router'
import { useMe } from '../auth/useMe'
import { statusLabel, useKyc } from '../api/kyc'
import { useSalaryAccount, wholeNaira } from '../api/money'
import { useWallets, walletCategories } from '../api/wallets'
import { AppShell, PageHeader, Pill } from '../components/AppShell'
import { AccountFailed } from '../components/AccountFailed'
import { CopyButton } from '../components/CopyButton'
import { NotificationPrefs } from '../components/NotificationPrefs'
import { CloseAccount, PasswordForm, ProfileForm } from '../components/ProfileForms'
import { SalaryDayCard } from '../components/SalaryDayCard'
import { WalletIcon } from '../components/walletLook'
import { walletLook } from '../components/walletLooks'

// Profile & Settings (FR-25), as the Figma frame (node 6187:45479): who you
// are, your salary account and wallets on the left; personal details, the
// salary day, notifications (FR-24), security and closing the account on
// the right. The Figma's profile photo, employer and salary amount fields,
// SMS alerts and "Contact support" aren't shown: PaySplit has none of
// them, and a control that does nothing is worse than no control.
export default function Settings() {
  const { data: user } = useMe()
  const { data: kyc } = useKyc()
  if (!user) return null
  const approved = kyc?.status === 'approved'
  return (
    <AppShell>
      <div className="space-y-6">
        <PageHeader title="Profile & Settings" crumbs={[{ to: '/dashboard', label: 'Dashboard' }, { label: 'Profile & Settings' }]} />
        <div className="grid items-start gap-4 rounded-[30px] border border-line bg-white p-3 sm:p-4 lg:grid-cols-[minmax(0,26rem)_minmax(0,1fr)]">
          <aside className="space-y-4">
            <section aria-labelledby="verification" className="rounded-[20px] bg-gradient-to-b from-[#eaf6ff] to-white p-5">
              <div className="flex items-center gap-4">
                <span aria-hidden="true" className="grid size-[72px] shrink-0 place-items-center rounded-full border-4 border-white bg-brand-50 text-2xl font-semibold text-brand-800 shadow-sm">
                  {user.firstName.charAt(0).toUpperCase()}{user.lastName.charAt(0).toUpperCase()}
                </span>
                <div className="min-w-0">
                  <p className="truncate text-2xl text-ink sm:text-[28px]">{user.firstName} {user.lastName}</p>
                  <p className="break-all text-sm text-label">{user.email}</p>
                </div>
              </div>
              <h2 id="verification" className="sr-only">Verification</h2>
              {kyc && (
                <div className="mt-3 flex flex-wrap items-center gap-3 text-sm">
                  <Pill tone={approved ? 'gain' : kyc.status === 'rejected' ? 'loss' : 'wait'}>{statusLabel[kyc.status]}</Pill>
                  {!approved && <Link to="/onboarding" className="font-medium text-cta underline-offset-2 hover:underline">Continue verification</Link>}
                </div>
              )}
              <dl className="mt-5 border-t border-line pt-4 text-sm">
                <div className="flex items-center justify-between gap-3">
                  <dt className="text-label">Account ID:</dt>
                  <dd className="flex items-center gap-2 text-ink">
                    <span className="tabular-nums" title={user.id}>{user.id.slice(0, 8).toUpperCase()}</span>
                    <CopyButton text={user.id} label="Copy account ID" />
                  </dd>
                </div>
              </dl>
            </section>
            <AccountDetails approved={approved} />
            <WalletList />
          </aside>
          <div className="space-y-4">
            <ProfileForm user={user} title="Personal details" />
            <SalaryDayCard />
            <NotificationPrefs />
            <PasswordForm />
            <CloseAccount />
          </div>
        </div>
      </div>
    </AppShell>
  )
}

const tray = 'rounded-3xl border border-line bg-tray p-2'

// AccountDetails is the Figma "Account Details" card: the salary account
// number, big, with its name and bank.
function AccountDetails({ approved }: { approved: boolean }) {
  const { data: acct } = useSalaryAccount(approved)
  return (
    <section aria-labelledby="account-details" className={tray}>
      <h2 id="account-details" className="px-4 pb-3 pt-2 text-lg text-ink">Account Details</h2>
      <div className="rounded-[20px] border border-line bg-white p-4">
        {!approved && <p className="text-sm text-label">Your salary account appears here once your identity is verified.</p>}
        {approved && acct?.status === 'pending' && <p className="text-sm text-label">Your salary account is being set up.</p>}
        {approved && acct?.status === 'failed' && <AccountFailed />}
        {approved && acct?.status === 'ready' && (
          <dl className="space-y-4">
            <div>
              <dt className="flex items-center justify-between text-xs text-label">
                Account Number:
                <CopyButton text={acct.accountNumber} label="Copy account number" />
              </dt>
              <dd className="mt-1 text-3xl tabular-nums tracking-tight text-black sm:text-[40px] sm:leading-[48px]">{acct.accountNumber}</dd>
            </div>
            <div><dt className="text-xs text-label">Account Name:</dt><dd className="text-base text-ink">{acct.accountName}</dd></div>
            <div><dt className="text-xs text-label">Bank Name:</dt><dd className="text-base text-ink">{acct.bankName}</dd></div>
          </dl>
        )}
      </div>
    </section>
  )
}

// WalletList is the Figma "Wallets" list: one tinted row per wallet.
function WalletList() {
  const { data: wallets } = useWallets()
  return (
    <section aria-labelledby="settings-wallets" className={tray}>
      <h2 id="settings-wallets" className="px-4 pb-3 pt-2 text-lg text-ink">Wallets</h2>
      {wallets?.length === 0 && (
        <p className="rounded-[20px] bg-white p-4 text-sm text-label">
          No wallets yet. <Link to="/wallets#new-wallet-form" className="font-medium text-cta hover:underline">Create one</Link>
        </p>
      )}
      <ul className="space-y-1">
        {wallets?.map((w) => (
          <li key={w.id}>
            <Link to={`/wallets/${encodeURIComponent(w.id)}`}
              className={`flex items-center gap-3 rounded-[20px] bg-gradient-to-r to-white p-4 hover:brightness-[0.98] focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 ${walletLook(w.category).tint}`}>
              <WalletIcon category={w.category} />
              <span className="min-w-0 flex-1">
                <span className="block truncate text-sm font-medium text-ink">{w.name}</span>
                <span className="block text-xs text-label">{walletCategories[w.category] ?? 'Other'}</span>
              </span>
              <span className="text-lg tabular-nums text-ink">₦{wholeNaira(w.balance)}</span>
              <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 text-ink" fill="none" stroke="currentColor" strokeWidth="1.5">
                <path d="m9 6 6 6-6 6" strokeLinecap="round" strokeLinejoin="round" />
              </svg>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  )
}
