import React, { useState } from 'react'
import { Link } from 'react-router-dom'
import { Eye, EyeOff, Lock, ArrowLeft } from 'lucide-react'
import { BrandLogo } from '../../components/BrandLogo'

interface AdminLoginScreenProps {
  onLogin: (password: string) => Promise<void>
  initialError?: string | null
  isUnconfigured?: boolean
}

export const AdminLoginScreen: React.FC<AdminLoginScreenProps> = ({
  onLogin,
  initialError = null,
  isUnconfigured = false,
}) => {
  const [password, setPassword] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(initialError)

  const displayError = error ?? initialError

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!password.trim()) {
      setError('Enter the admin password to continue.')
      return
    }
    setSubmitting(true)
    setError(null)
    try {
      await onLogin(password)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unable to sign in.')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="w-full max-w-md mx-auto py-8 px-2">
      <div className="bg-slate-900/90 rounded-2xl p-6 sm:p-8 border border-slate-800 text-slate-100">
        <div className="flex items-center justify-between pb-5 border-b border-slate-800/80 mb-6">
          <div className="flex items-center gap-3">
            <BrandLogo size="sm" />
            <div>
              <h1 className="text-lg font-semibold tracking-tight text-white">Owner Analytics</h1>
              <p className="text-xs text-slate-400">Restricted dashboard access</p>
            </div>
          </div>
          <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md bg-slate-950 border border-slate-800 text-xs text-slate-300">
            <Lock className="w-3.5 h-3.5 text-cyan-400" aria-hidden="true" />
            Protected
          </span>
        </div>

        {isUnconfigured && (
          <div
            role="alert"
            className="mb-5 p-3.5 rounded-xl bg-amber-500/10 border border-amber-500/30 text-amber-200 text-xs leading-relaxed"
          >
            Admin access is disabled until <code className="font-mono text-amber-100">ADMIN_PASSWORD</code> is set on
            the server.
          </div>
        )}

        {displayError && !isUnconfigured && (
          <div
            role="alert"
            className="mb-5 p-3.5 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-200 text-xs leading-relaxed"
          >
            {displayError}
          </div>
        )}

        <form onSubmit={handleSubmit} className="space-y-4">
          <div>
            <label htmlFor="admin-password" className="block text-xs font-medium text-slate-300 mb-1.5">
              Admin password
            </label>
            <div className="relative">
              <input
                id="admin-password"
                type={showPassword ? 'text' : 'password'}
                value={password}
                onChange={(e) => {
                  setPassword(e.target.value)
                  if (error) setError(null)
                }}
                autoComplete="current-password"
                disabled={submitting || isUnconfigured}
                placeholder="Enter server admin password"
                className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3.5 py-2.5 pr-10 text-sm text-white placeholder:text-slate-500 focus:outline-none focus:border-cyan-400 focus:ring-1 focus:ring-cyan-400 disabled:opacity-50"
              />
              <button
                type="button"
                onClick={() => setShowPassword((prev) => !prev)}
                aria-label={showPassword ? 'Hide password' : 'Show password'}
                className="absolute right-2.5 top-1/2 -translate-y-1/2 p-1 text-slate-400 hover:text-slate-200 cursor-pointer"
              >
                {showPassword ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
              </button>
            </div>
          </div>

          <button
            type="submit"
            disabled={submitting || isUnconfigured}
            className="w-full py-2.5 px-4 rounded-xl bg-cyan-500 hover:bg-cyan-400 disabled:bg-slate-800 disabled:text-slate-500 text-slate-950 font-semibold text-sm transition cursor-pointer disabled:cursor-not-allowed"
          >
            {submitting ? 'Signing in...' : 'Sign in to Analytics'}
          </button>
        </form>

        <div className="mt-6 pt-4 border-t border-slate-800/80 flex justify-between items-center text-xs">
          <Link to="/" className="inline-flex items-center gap-1.5 text-slate-400 hover:text-cyan-300 transition">
            <ArrowLeft className="w-3.5 h-3.5" aria-hidden="true" />
            Return to game
          </Link>
        </div>
      </div>
    </div>
  )
}
