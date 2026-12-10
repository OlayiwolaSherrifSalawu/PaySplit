import { useState, type FormEvent } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { errorText } from '../api/client'
import { formatDate, setSalaryDay, useSalarySchedule } from '../api/salary'
import { primaryButton, SettingsSection } from './AppShell'
import { SelectField } from './ui'

// SalaryDayCard sets the expected salary day (FR-08). It's configuration, so it's
// allowed before verification; the server works out the next date.
export function SalaryDayCard() {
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
    <SettingsSection id="salary" title="Salary Income Source">
      <form noValidate onSubmit={save} className="sm:flex sm:items-end sm:gap-3">
        <div className="sm:w-72">
          <SelectField label="Expected Payday Day of Month" name="salaryDay" value={day} error={error ?? undefined}
            onChange={(e) => setPicked(e.target.value)}>
            <option value="">Choose a day</option>
            {Array.from({ length: 31 }, (_, i) => (
              <option key={i + 1} value={String(i + 1)}>{ordinal(i + 1)}</option>
            ))}
          </SelectField>
        </div>
        <button type="submit" disabled={busy} className={`mb-4 h-[60px] px-5 ${primaryButton}`}>
          {busy ? 'Saving…' : 'Save salary day'}
        </button>
      </form>
      {schedule?.nextExpectedDate && (
        <p className="text-sm text-ink">Next expected salary: {formatDate(schedule.nextExpectedDate)} (estimate)</p>
      )}
      <p className="mt-1 text-sm text-label">In a shorter month (say your day is the 31st) we expect it on the month's last day.</p>
    </SettingsSection>
  )
}

// ordinal: 1 → "1st", 22 → "22nd", 28 → "28th".
function ordinal(n: number) {
  const tail = n % 100 >= 11 && n % 100 <= 13 ? 'th' : ({ 1: 'st', 2: 'nd', 3: 'rd' } as Record<number, string>)[n % 10] ?? 'th'
  return `${n}${tail}`
}
