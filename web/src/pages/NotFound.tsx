import { AuthLayout, TextLink } from '../components/ui'

export default function NotFound() {
  return (
    <AuthLayout title="Page not found">
      <p className="text-slate-700">That page doesn't exist.</p>
      <p className="mt-4 text-sm"><TextLink to="/">Go to PaySplit</TextLink></p>
    </AuthLayout>
  )
}
