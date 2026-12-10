import { useMe } from '../../auth/useMe'
import { lagosDate } from '../../api/transactions'
import { PageHeader } from '../../components/AppShell'
import { AdminShell } from '../../components/AdminShell'
import { CopyButton } from '../../components/CopyButton'
import { PasswordForm, ProfileForm } from '../../components/ProfileForms'
import { SignOutButton } from '../SignOutButton'

// AdminSettings (FR-33), as the Figma admin Setting frame: the admin's card
// with Sign Out on the left; personal details (with a contact phone) and
// the password on the right. PaySplit has one admin role, so the card
// says "Admin" where the Figma says "Super Admin".
export default function AdminSettings() {
  const { data: user } = useMe()
  if (!user) return null
  const name = `${user.firstName} ${user.lastName}`
  return (
    <AdminShell>
      <PageHeader title="Settings" crumbs={[{ to: '/admin', label: 'Dashboard' }, { label: 'Settings' }]} />
      <div className="grid items-start gap-4 rounded-[30px] border border-line bg-white p-3 sm:p-4 lg:grid-cols-[minmax(0,26rem)_minmax(0,1fr)]">
        <section aria-labelledby="admin-name" className="rounded-[20px] bg-gradient-to-b from-[#eaf6ff] to-white p-5">
          <div className="flex items-center gap-4">
            <span aria-hidden="true" className="grid size-[72px] shrink-0 place-items-center rounded-full border-4 border-white bg-brand-50 text-2xl font-semibold text-brand-800 shadow-sm">
              {user.firstName.charAt(0).toUpperCase()}{user.lastName.charAt(0).toUpperCase()}
            </span>
            <div className="min-w-0">
              <h2 id="admin-name" className="truncate text-2xl text-ink sm:text-[28px]">{name}</h2>
              <p className="text-sm text-label">Admin</p>
            </div>
          </div>
          <dl className="mt-5 space-y-3 border-t border-line pt-4 text-sm">
            <div className="flex items-center justify-between gap-3">
              <dt className="text-label">Account ID:</dt>
              <dd className="flex items-center gap-2 text-ink">
                <span className="tabular-nums" title={user.id}>{user.id.slice(0, 8).toUpperCase()}</span>
                <CopyButton text={user.id} label="Copy account ID" />
              </dd>
            </div>
            <div className="flex items-center justify-between gap-3">
              <dt className="text-label">Email:</dt>
              <dd className="break-all text-right text-ink">{user.email}</dd>
            </div>
            {user.createdAt && (
              <div className="flex items-center justify-between gap-3">
                <dt className="text-label">Created:</dt>
                <dd className="text-ink">{lagosDate(new Date(user.createdAt))}</dd>
              </div>
            )}
          </dl>
          <SignOutButton to="/admin/login" label="Sign Out"
            className="mt-6 flex h-[60px] w-full items-center justify-center rounded-xl border border-cta bg-white text-base font-medium text-cta hover:bg-brand-50 focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500" />
        </section>
        <div className="space-y-4">
          <ProfileForm user={user} withPhone title="Personal details" />
          <PasswordForm />
        </div>
      </div>
    </AdminShell>
  )
}
