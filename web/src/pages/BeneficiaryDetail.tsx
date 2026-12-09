import { useState, type FormEvent, type ReactNode } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError, errorText } from '../api/client'
import {
  beneficiaryCategories, deleteBeneficiary, displayName, maskAccount, updateBeneficiary, useBeneficiary, useBeneficiaryActivity,
  type Beneficiary,
} from '../api/beneficiaries'
import { formatPaidAt } from '../api/money'
import { AppShell, card, PageHeader, primaryButton, quietButton } from '../components/AppShell'
import { LinkedRule, RecentActivity } from '../components/DestinationParts'
import { Alert, Field, SelectField } from '../components/ui'
import { ConfirmButton } from '../components/ConfirmButton'

// BeneficiaryDetail (FR-13): who they are, what has reached them, the rule
// that pays them and recent transfers. Money sent to a beneficiary leaves
// PaySplit, so there is no balance here.
export default function BeneficiaryDetail() {
  const { id = '' } = useParams()
  const { data: b, isPending, error } = useBeneficiary(id)
  const notFound = error instanceof ApiError && error.status === 404
  const [editing, setEditing] = useState(false)

  return (
    <AppShell width="narrow">
      <div className="space-y-6">
      {!b && (
        <p className="text-sm">
          <Link to="/beneficiaries" className="font-medium text-brand-700 hover:underline">Back to beneficiaries</Link>
        </p>
      )}
      {isPending && <p role="status" className="text-sm text-label">Loading…</p>}
      {notFound && <p className="text-sm text-label">We couldn't find that beneficiary. They may have been removed.</p>}
      {error && !notFound && <p role="alert" className="text-sm text-loss">Couldn't load this beneficiary. Refresh to try again.</p>}
      {b && (
        <>
          <div>
            <PageHeader title={displayName(b)} crumbs={[{ to: '/beneficiaries', label: 'Beneficiaries' }, { label: displayName(b) }]} />
            <p className="mt-2 text-sm text-label">{beneficiaryCategories[b.category] ?? 'Other'}</p>
          </div>
          {editing ? <EditBeneficiary b={b} onDone={() => setEditing(false)} /> : <Details b={b} onEdit={() => setEditing(true)} />}
          <LinkedRule type="beneficiary" id={b.id} />
          <RecentActivity title="Recent transfers" filters={{ beneficiaryId: b.id }} receipts empty="No transfers to them yet." />
        </>
      )}
      </div>
    </AppShell>
  )
}

function Details({ b, onEdit }: { b: Beneficiary; onEdit: () => void }) {
  const [shown, setShown] = useState(false)
  const { data: activity, isError } = useBeneficiaryActivity(b.id)
  return (
    <section aria-label="Details" className={card}>
      <dl className="grid gap-x-6 gap-y-4 text-sm sm:grid-cols-2">
        <Item label="Account name">{b.accountName}</Item>
        <Item label="Bank">{b.bankName}</Item>
        <Item label="Account number">
          <span className="tabular-nums">{shown ? b.accountNumber : maskAccount(b.accountNumber)}</span>
          <button type="button" onClick={() => setShown(!shown)} aria-label={`${shown ? 'Hide' : 'Show'} account number for ${displayName(b)}`}
            className="ml-2 text-sm font-medium text-brand-700 underline-offset-2 hover:underline">
            {shown ? 'Hide' : 'Show'}
          </button>
        </Item>
        <Item label="Narration">{b.narration || 'None'}</Item>
        <Item label="Added">{formatPaidAt(b.createdAt)}</Item>
        <Item label="Paid so far">
          {activity ? (
            <>
              <span>₦{activity.sent} sent</span>
              {activity.pendingKobo > 0 && <span className="block text-amber-800">₦{activity.pending} on its way</span>}
            </>
          ) : isError ? 'Couldn’t load' : '…'}
        </Item>
      </dl>
      <div className="mt-6 flex flex-wrap gap-2 border-t border-line pt-4">
        <button type="button" onClick={onEdit} className={quietButton}>Edit details</button>
        <Remove b={b} />
      </div>
    </section>
  )
}

function Item({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div>
      <dt className="text-label">{label}</dt>
      <dd className="font-medium text-ink">{children}</dd>
    </div>
  )
}

// Bank and account number can't change; a different account is a new
// beneficiary, so the bank lookup runs for it.
function EditBeneficiary({ b, onDone }: { b: Beneficiary; onDone: () => void }) {
  const queryClient = useQueryClient()
  const [nickname, setNickname] = useState(b.nickname)
  const [category, setCategory] = useState<string>(b.category)
  const [narration, setNarration] = useState(b.narration)
  const [fields, setFields] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setFields({})
    setError(null)
    try {
      await updateBeneficiary(b.id, { nickname, category, narration })
      await queryClient.invalidateQueries({ queryKey: ['beneficiaries'] })
      onDone()
    } catch (err) {
      if (err instanceof ApiError && err.fields) setFields(err.fields)
      else setError(errorText(err))
      setBusy(false)
    }
  }

  return (
    <section aria-labelledby="edit-beneficiary" className={card}>
      <h2 id="edit-beneficiary" className="mb-4 text-lg font-semibold text-ink">Edit details</h2>
      {error && <Alert>{error}</Alert>}
      <form noValidate onSubmit={submit} className="sm:grid sm:grid-cols-2 sm:gap-x-4">
        <Field label="Name (optional)" name="beneficiaryNickname" value={nickname} maxLength={60} error={fields.nickname}
          hint="What you call them, like Mum" onChange={(e) => setNickname(e.target.value)} />
        <SelectField label="Category" name="beneficiaryCategory" value={category} error={fields.category}
          onChange={(e) => setCategory(e.target.value)}>
          {Object.entries(beneficiaryCategories).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
        </SelectField>
        <Field label="Narration (optional)" name="beneficiaryNarration" value={narration} maxLength={100}
          error={fields.narration} hint="Shows on their bank statement" onChange={(e) => setNarration(e.target.value)} />
        <div className="flex flex-wrap gap-2 sm:col-span-2">
          <button type="submit" disabled={busy} className={primaryButton}>{busy ? 'Saving…' : 'Save changes'}</button>
          <button type="button" disabled={busy} className={quietButton} onClick={onDone}>Cancel</button>
        </div>
      </form>
    </section>
  )
}

function Remove({ b }: { b: Beneficiary }) {
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const remove = async () => {
    setBusy(true)
    setError(null)
    try {
      await deleteBeneficiary(b.id)
      await queryClient.invalidateQueries({ queryKey: ['beneficiaries'] })
      navigate('/beneficiaries')
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }
  return (
    <>
      <ConfirmButton verb="Remove" name={displayName(b)} busy={busy} busyText="Removing…"
        note="A split rule that pays them will be skipped." onConfirm={remove} />
      {error && <p role="alert" className="w-full text-sm text-loss">{error}</p>}
    </>
  )
}
