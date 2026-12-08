import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError, errorText } from '../api/client'
import {
  addBeneficiary, beneficiaryCategories, deleteBeneficiary, displayName, maskAccount, resolveAccount, useBanks, useBeneficiaries,
  type Beneficiary,
} from '../api/beneficiaries'
import { AppShell, card, primaryButton, quietButton } from '../components/AppShell'
import { Alert, Field, SelectField } from '../components/ui'

// Beneficiaries (FR-12/13): bank accounts to pay out to. The customer checks
// the account holder's name with the bank before saving it.
export default function Beneficiaries() {
  const { data: list, isPending, isError } = useBeneficiaries()
  return (
    <AppShell>
      <h1 className="text-2xl font-semibold text-slate-900">Beneficiaries</h1>
      <NewBeneficiary />
      <section aria-labelledby="saved" className={card}>
        <h2 id="saved" className="text-lg font-semibold text-slate-900">Saved accounts</h2>
        {isPending && <p role="status" className="mt-2 text-sm text-slate-600">Loading…</p>}
        {isError && <p role="alert" className="mt-2 text-sm text-red-700">Couldn't load your beneficiaries. Refresh to try again.</p>}
        {list?.length === 0 && <p className="mt-2 text-sm text-slate-600">No saved accounts yet.</p>}
        <ul className="mt-2 divide-y divide-slate-100">
          {list?.map((b) => <BeneficiaryRow key={b.id} b={b} />)}
        </ul>
      </section>
    </AppShell>
  )
}

function NewBeneficiary() {
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const { data: banks, isError: banksError } = useBanks()
  const [bankCode, setBankCode] = useState('')
  const [number, setNumber] = useState('')
  const [nickname, setNickname] = useState('')
  const [category, setCategory] = useState('')
  const [narration, setNarration] = useState('')
  const [checkedName, setCheckedName] = useState<string | null>(null)
  const [fields, setFields] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  // Any change to the bank or number means the checked name no longer applies.
  const edit = (fn: () => void) => {
    fn()
    setCheckedName(null)
  }

  const fail = (err: unknown) => {
    if (err instanceof ApiError && err.fields) setFields(err.fields)
    else setError(errorText(err))
  }

  const check = async (e: FormEvent) => {
    e.preventDefault()
    const local: Record<string, string> = {}
    if (!bankCode) local.bankCode = 'Choose a bank'
    if (!/^[0-9]{10}$/.test(number.trim())) local.accountNumber = 'Enter the 10-digit account number'
    setFields(local)
    setError(null)
    if (Object.keys(local).length) return
    setBusy(true)
    try {
      setCheckedName((await resolveAccount(bankCode, number.trim())).accountName)
    } catch (err) {
      fail(err)
    } finally {
      setBusy(false)
    }
  }

  // save stores the beneficiary; with andRule it then opens Splits with it
  // already chosen as the rule's destination (FR-12).
  const save = async (andRule: boolean) => {
    if (!category) {
      setFields({ category: 'Choose a category' })
      return
    }
    setBusy(true)
    setError(null)
    setFields({})
    try {
      const b = await addBeneficiary({ bankCode, accountNumber: number.trim(), nickname, category, narration })
      setBankCode('')
      setNumber('')
      setNickname('')
      setCategory('')
      setNarration('')
      setCheckedName(null)
      await queryClient.invalidateQueries({ queryKey: ['beneficiaries'] })
      if (andRule) navigate(`/splits?destination=beneficiary:${encodeURIComponent(b.id)}`)
    } catch (err) {
      fail(err)
    } finally {
      setBusy(false)
    }
  }

  return (
    <section aria-labelledby="new-beneficiary" className={card}>
      <h2 id="new-beneficiary" className="mb-4 text-lg font-semibold text-slate-900">Add a bank account</h2>
      {error && <Alert>{error}</Alert>}
      {banksError && <Alert>Couldn't load the list of banks. Refresh to try again.</Alert>}
      <form noValidate onSubmit={check} className="sm:grid sm:grid-cols-2 sm:gap-x-4">
        <SelectField label="Bank" name="bankCode" value={bankCode} error={fields.bankCode}
          onChange={(e) => edit(() => setBankCode(e.target.value))}>
          <option value="">Choose a bank</option>
          {banks?.map((b) => <option key={b.code} value={b.code}>{b.name}</option>)}
        </SelectField>
        <Field label="Account number" name="accountNumber" inputMode="numeric" maxLength={10} value={number}
          error={fields.accountNumber} onChange={(e) => edit(() => setNumber(e.target.value))} />
        <div className="sm:col-span-2">
          {checkedName === null ? (
            <button type="submit" disabled={busy} className={primaryButton}>{busy ? 'Checking…' : 'Check account'}</button>
          ) : (
            <div role="status" className="rounded-md bg-emerald-50 p-3">
              <p className="text-sm text-emerald-900">Account name: <span className="font-semibold">{checkedName}</span></p>
              <p className="mt-1 text-sm text-emerald-900">Is this who you want to pay?</p>
              <div className="mt-3 sm:grid sm:grid-cols-2 sm:gap-x-4">
                <SelectField label="Category" name="beneficiaryCategory" value={category} error={fields.category}
                  onChange={(e) => setCategory(e.target.value)}>
                  <option value="">Choose…</option>
                  {Object.entries(beneficiaryCategories).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
                </SelectField>
                <Field label="Name (optional)" name="beneficiaryNickname" value={nickname} maxLength={60} error={fields.nickname}
                  hint="What you call them, like Mum" onChange={(e) => setNickname(e.target.value)} />
                <Field label="Narration (optional)" name="beneficiaryNarration" value={narration} maxLength={100}
                  error={fields.narration} hint="Shows on their bank statement" onChange={(e) => setNarration(e.target.value)} />
              </div>
              <div className="flex flex-wrap gap-2">
                <button type="button" onClick={() => void save(false)} disabled={busy} className={primaryButton}>
                  {busy ? 'Saving…' : 'Save beneficiary'}
                </button>
                <button type="button" onClick={() => void save(true)} disabled={busy} className={quietButton}>
                  Save and create split rule
                </button>
              </div>
            </div>
          )}
        </div>
      </form>
    </section>
  )
}

function BeneficiaryRow({ b }: { b: Beneficiary }) {
  const queryClient = useQueryClient()
  const [shown, setShown] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const remove = async () => {
    setBusy(true)
    setError(null)
    try {
      await deleteBeneficiary(b.id)
      await queryClient.invalidateQueries({ queryKey: ['beneficiaries'] })
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }
  return (
    <li className="flex flex-wrap items-center justify-between gap-3 py-4">
      <div>
        <p className="font-medium text-slate-900">
          <Link to={`/beneficiaries/${encodeURIComponent(b.id)}`} className="underline-offset-2 hover:underline">{displayName(b)}</Link> <span className="ml-1 text-sm font-normal text-slate-500">{beneficiaryCategories[b.category] ?? 'Other'}</span>
        </p>
        <p className="text-sm text-slate-600">
          {b.nickname && <>{b.accountName} · </>}{b.bankName} · <span className="tabular-nums">{shown ? b.accountNumber : maskAccount(b.accountNumber)}</span>
          <button type="button" onClick={() => setShown(!shown)} aria-label={`${shown ? 'Hide' : 'Show'} account number for ${displayName(b)}`}
            className="ml-2 text-sm font-medium text-emerald-700 underline-offset-2 hover:underline">
            {shown ? 'Hide' : 'Show'}
          </button>
        </p>
        {b.narration && <p className="text-sm text-slate-500">Narration: {b.narration}</p>}
        {error && <p role="alert" className="mt-1 text-sm text-red-700">{error}</p>}
      </div>
      <button type="button" onClick={remove} disabled={busy} className={quietButton}>
        {busy ? 'Removing…' : `Remove ${displayName(b)}`}
      </button>
    </li>
  )
}
