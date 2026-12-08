import { useState } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router'
import { RequireAuth } from './auth/RequireAuth'
import Register from './pages/Register'
import CheckEmail from './pages/CheckEmail'
import VerifyEmail from './pages/VerifyEmail'
import Login from './pages/Login'
import ForgotPassword from './pages/ForgotPassword'
import ResetPassword from './pages/ResetPassword'
import Dashboard from './pages/Dashboard'
import Onboarding from './pages/onboarding/Onboarding'
import Wallets from './pages/Wallets'
import Beneficiaries from './pages/Beneficiaries'
import Settings from './pages/Settings'
import BeneficiaryDetail from './pages/BeneficiaryDetail'
import WalletDetail from './pages/WalletDetail'
import Splits from './pages/Splits'
import SplitRule from './pages/SplitRule'
import Transactions from './pages/Transactions'
import TransactionDetail from './pages/TransactionDetail'
import AdminHome from './pages/admin/AdminHome'
import AdminPayIn from './pages/admin/AdminPayIn'
import AdminSettings from './pages/admin/AdminSettings'
import AdminSalaryPayments from './pages/admin/AdminSalaryPayments'
import AdminUser from './pages/admin/AdminUser'
import AdminUsers from './pages/admin/AdminUsers'
import NotFound from './pages/NotFound'

export default function App() {
  // One cache per app instance (and per test render).
  const [queryClient] = useState(() => new QueryClient({ defaultOptions: { queries: { retry: false } } }))
  return (
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <Routes>
          <Route path="/" element={<Navigate to="/dashboard" replace />} />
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
      </BrowserRouter>
    </QueryClientProvider>
  )
}
