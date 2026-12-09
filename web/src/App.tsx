import { lazy, Suspense, useState } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { BrowserRouter, Route, Routes } from 'react-router'
import { RequireAuth } from './auth/RequireAuth'
import Landing from './pages/Landing'
import Register from './pages/Register'
import CheckEmail from './pages/CheckEmail'
import VerifyEmail from './pages/VerifyEmail'
import Login from './pages/Login'
import ForgotPassword from './pages/ForgotPassword'
import ResetPassword from './pages/ResetPassword'
const Dashboard = lazy(() => import('./pages/Dashboard'))
const Onboarding = lazy(() => import('./pages/onboarding/Onboarding'))
const Wallets = lazy(() => import('./pages/Wallets'))
const Beneficiaries = lazy(() => import('./pages/Beneficiaries'))
const Settings = lazy(() => import('./pages/Settings'))
const BeneficiaryDetail = lazy(() => import('./pages/BeneficiaryDetail'))
const WalletDetail = lazy(() => import('./pages/WalletDetail'))
const Splits = lazy(() => import('./pages/Splits'))
const SplitRule = lazy(() => import('./pages/SplitRule'))
const Transactions = lazy(() => import('./pages/Transactions'))
const TransactionDetail = lazy(() => import('./pages/TransactionDetail'))
const AdminHome = lazy(() => import('./pages/admin/AdminHome'))
const AdminPayIn = lazy(() => import('./pages/admin/AdminPayIn'))
const AdminSettings = lazy(() => import('./pages/admin/AdminSettings'))
const AdminSalaryPayments = lazy(() => import('./pages/admin/AdminSalaryPayments'))
const AdminUser = lazy(() => import('./pages/admin/AdminUser'))
const AdminUsers = lazy(() => import('./pages/admin/AdminUsers'))
import NotFound from './pages/NotFound'

export default function App() {
  // One cache per app instance (and per test render).
  const [queryClient] = useState(() => new QueryClient({ defaultOptions: { queries: { retry: false } } }))
  return (
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <Suspense fallback={<p role="status" className="p-8 text-center text-label">Loading…</p>}>
        <Routes>
          <Route path="/" element={<Landing />} />
          <Route path="/register" element={<Register />} />
          <Route path="/check-email" element={<CheckEmail />} />
          <Route path="/verify-email" element={<VerifyEmail />} />
          <Route path="/login" element={<Login />} />
          <Route path="/forgot-password" element={<ForgotPassword />} />
          <Route path="/reset-password" element={<ResetPassword />} />
          <Route path="/dashboard" element={<RequireAuth role="customer"><Dashboard /></RequireAuth>} />
          <Route path="/onboarding" element={<RequireAuth role="customer"><Onboarding /></RequireAuth>} />
          <Route path="/wallets" element={<RequireAuth role="customer"><Wallets /></RequireAuth>} />
          <Route path="/wallets/:id" element={<RequireAuth role="customer"><WalletDetail /></RequireAuth>} />
          <Route path="/beneficiaries" element={<RequireAuth role="customer"><Beneficiaries /></RequireAuth>} />
          <Route path="/beneficiaries/:id" element={<RequireAuth role="customer"><BeneficiaryDetail /></RequireAuth>} />
          <Route path="/splits" element={<RequireAuth role="customer"><Splits /></RequireAuth>} />
          <Route path="/splits/rules/:id" element={<RequireAuth role="customer"><SplitRule /></RequireAuth>} />
          <Route path="/transactions" element={<RequireAuth role="customer"><Transactions /></RequireAuth>} />
          <Route path="/settings" element={<RequireAuth role="customer"><Settings /></RequireAuth>} />
          <Route path="/transactions/:id" element={<RequireAuth role="customer"><TransactionDetail /></RequireAuth>} />

          {/* The admin area is separate: its own sign-in, reset pages and role check. */}
          <Route path="/admin/login" element={<Login admin />} />
          <Route path="/admin/forgot-password" element={<ForgotPassword admin />} />
          <Route path="/admin/reset-password" element={<ResetPassword admin />} />
          <Route path="/admin" element={<RequireAuth role="admin"><AdminHome /></RequireAuth>} />
          <Route path="/admin/users" element={<RequireAuth role="admin"><AdminUsers /></RequireAuth>} />
          <Route path="/admin/users/:id" element={<RequireAuth role="admin"><AdminUser /></RequireAuth>} />
          <Route path="/admin/salary-payments" element={<RequireAuth role="admin"><AdminSalaryPayments /></RequireAuth>} />
          <Route path="/admin/pay-ins/:id" element={<RequireAuth role="admin"><AdminPayIn /></RequireAuth>} />
          <Route path="/admin/settings" element={<RequireAuth role="admin"><AdminSettings /></RequireAuth>} />

          <Route path="*" element={<NotFound />} />
        </Routes>
        </Suspense>
      </BrowserRouter>
    </QueryClientProvider>
  )
}
