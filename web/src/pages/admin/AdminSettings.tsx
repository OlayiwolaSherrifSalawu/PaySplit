import { useMe } from '../../auth/useMe'
import { AdminShell } from '../../components/AdminShell'
import { PasswordForm, ProfileForm } from '../../components/ProfileForms'

// AdminSettings (FR-33): the admin's own profile, with a contact phone,
// and password.
export default function AdminSettings() {
  const { data: user } = useMe()
  if (!user) return null
  return (
    <AdminShell>
      <h1 className="text-2xl font-normal tracking-tight text-ink">Settings</h1>
      <ProfileForm user={user} withPhone />
      <PasswordForm />
    </AdminShell>
  )
}
