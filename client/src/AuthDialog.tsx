import { useState, type FormEvent } from 'react'
import { request, type Account } from './api'

type DialogMode = 'login' | 'register' | 'forgot' | 'profile'
type LoginMethod = 'password' | 'code'
type RegistrationStep = 'email' | 'verify' | 'password'

type AuthDialogProps = {
  initialMode: DialogMode
  account: Account | null
  onClose: () => void
  onAuthenticated: (account: Account) => void
  onAccountUpdated: (account: Account) => void
  onPasswordReset: () => void
}

export default function AuthDialog({
  initialMode,
  account,
  onClose,
  onAuthenticated,
  onAccountUpdated,
  onPasswordReset,
}: AuthDialogProps) {
  const [mode, setMode] = useState<DialogMode>(initialMode)
  const [method, setMethod] = useState<LoginMethod>('password')
  const [registrationStep, setRegistrationStep] = useState<RegistrationStep>('email')
  const [email, setEmail] = useState(account?.email ?? '')
  const [name, setName] = useState(account?.name ?? '')
  const [password, setPassword] = useState('')
  const [currentPassword, setCurrentPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [code, setCode] = useState('')
  const [codeSent, setCodeSent] = useState(false)
  const [isSubmitting, setIsSubmitting] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  async function sendCode(purpose: 'login' | 'reset' | 'register') {
    setError('')
    setNotice('')
    setIsSubmitting(true)
    try {
      const path = purpose === 'login'
        ? '/auth/login/code'
        : purpose === 'reset'
          ? '/auth/password/forgot'
          : '/auth/register/code'
      const result = await request<{ message: string }>(path, {
        method: 'POST',
        body: JSON.stringify({ email }),
      })
      setCodeSent(true)
      if (purpose === 'register') {
        setRegistrationStep('verify')
        setCode('')
      }
      setNotice(result.message)
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Could not send the code.')
    } finally {
      setIsSubmitting(false)
    }
  }

  function useDifferentRegistrationEmail() {
    setRegistrationStep('email')
    setCodeSent(false)
    setCode('')
    setPassword('')
    setNewPassword('')
    setError('')
    setNotice('')
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setError('')
    setNotice('')
    setIsSubmitting(true)

    try {
      if (mode === 'register') {
        if (registrationStep === 'email') {
          await sendCode('register')
          return
        }
        if (registrationStep === 'verify') {
          const result = await request<{ message: string }>('/auth/register/code/verify', {
            method: 'POST',
            body: JSON.stringify({ email, code }),
          })
          setRegistrationStep('password')
          setNotice(result.message)
          return
        }
        if (password !== newPassword) {
          setError('Your passwords do not match.')
          return
        }
        const result = await request<{ user: Account }>('/auth/register', {
          method: 'POST',
          body: JSON.stringify({ email, code, password }),
        })
        onAuthenticated(result.user)
        return
      }

      if (mode === 'login' && method === 'password') {
        const result = await request<{ user: Account }>('/auth/login/password', {
          method: 'POST',
          body: JSON.stringify({ email, password }),
        })
        onAuthenticated(result.user)
        return
      }

      if (mode === 'login' && method === 'code') {
        if (!codeSent) {
          await sendCode('login')
          return
        }
        const result = await request<{ user: Account }>('/auth/login/code/verify', {
          method: 'POST',
          body: JSON.stringify({ email, code }),
        })
        onAuthenticated(result.user)
        return
      }

      if (mode === 'forgot') {
        if (!codeSent) {
          await sendCode('reset')
          return
        }
        await request<{ message: string }>('/auth/password/reset', {
          method: 'POST',
          body: JSON.stringify({ email, code, new_password: newPassword }),
        })
        onPasswordReset()
        setMode('login')
        setCode('')
        setNewPassword('')
        setPassword('')
        setCurrentPassword('')
        setNotice('Password reset. Sign in with your new password.')
        return
      }

      if (mode === 'profile' && account) {
        const updated = await request<{ user: Account }>('/auth/profile', {
          method: 'PATCH',
          body: JSON.stringify({ name }),
        })
        onAccountUpdated(updated.user)
        setNotice('Your profile name has been updated.')
      }
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Something went wrong.')
    } finally {
      setIsSubmitting(false)
    }
  }

  async function changePassword(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setError('')
    setNotice('')
    setIsSubmitting(true)
    try {
      const result = await request<{ message: string }>('/auth/password/change', {
        method: 'POST',
        body: JSON.stringify({
          current_password: currentPassword,
          new_password: newPassword,
        }),
      })
      setNotice(result.message)
      setCurrentPassword('')
      setNewPassword('')
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Could not change your password.')
    } finally {
      setIsSubmitting(false)
    }
  }

  const title =
    mode === 'register'
      ? registrationStep === 'verify'
        ? 'Verify your email'
        : registrationStep === 'password'
          ? 'Set your password'
          : 'Create your account'
      : mode === 'forgot'
        ? 'Reset your password'
        : mode === 'profile'
          ? 'Your account'
          : 'Welcome back'

  return (
    <div className="dialog-backdrop" onMouseDown={(event) => {
      if (event.target === event.currentTarget) onClose()
    }}>
      <section className="auth-dialog" role="dialog" aria-modal="true" aria-labelledby="dialog-title">
        <button className="dialog-close" type="button" onClick={onClose} aria-label="Close dialog">×</button>
        <div className="dialog-brand-mark" aria-hidden="true">s.</div>
        <p className="dialog-eyebrow">
          {mode === 'profile'
            ? 'ACCOUNT SETTINGS'
            : mode === 'register'
              ? registrationStep === 'verify'
                ? 'EMAIL VERIFICATION'
                : registrationStep === 'password'
                  ? 'SECURE YOUR ACCOUNT'
                  : 'CREATE YOUR ACCOUNT'
              : 'SECURE ACCOUNT ACCESS'}
        </p>
        <h2 id="dialog-title">{title}</h2>
        <p className="dialog-subtitle">
          {mode === 'register'
            ? registrationStep === 'email'
              ? 'Start with your email. We’ll send you a six-digit verification code.'
              : registrationStep === 'verify'
                ? `Enter the six-digit code we sent to ${email}.`
                : 'Your email is verified. Choose a password to finish creating your account.'
            : mode === 'profile'
              ? `Signed in as ${account?.email ?? ''}`
              : mode === 'forgot'
                ? 'We’ll email you a secure six-digit reset code.'
                : 'Sign in with your password or a one-time email code.'}
        </p>

        {mode === 'profile' ? (
          <div className="profile-forms">
            <form className="dialog-form" onSubmit={submit}>
              <label className="form-label">Display name
                <input value={name} onChange={(event) => setName(event.target.value)} minLength={2} maxLength={80} required />
              </label>
              <button className="primary-button dialog-submit" disabled={isSubmitting}>Save name</button>
            </form>
            <form className="dialog-form" onSubmit={changePassword}>
              <label className="form-label">Current password
                <input type="password" autoComplete="current-password" value={currentPassword} onChange={(event) => setCurrentPassword(event.target.value)} required />
              </label>
              <label className="form-label">New password
                <input type="password" autoComplete="new-password" value={newPassword} onChange={(event) => setNewPassword(event.target.value)} minLength={8} maxLength={72} required />
              </label>
              <button className="secondary-button dialog-submit" disabled={isSubmitting}>Change password</button>
            </form>
          </div>
        ) : (
          <form className="dialog-form" onSubmit={submit}>
            {mode === 'login' && (
              <div className="auth-tabs" role="tablist" aria-label="Sign-in method">
                <button type="button" role="tab" aria-selected={method === 'password'} className={method === 'password' ? 'active' : ''} onClick={() => { setMethod('password'); setCodeSent(false); setCode(''); setError(''); setNotice('') }}>Password</button>
                <button type="button" role="tab" aria-selected={method === 'code'} className={method === 'code' ? 'active' : ''} onClick={() => { setMethod('code'); setCodeSent(false); setCode(''); setError(''); setNotice('') }}>Email code</button>
              </div>
            )}

            <label className="form-label">Email address
              <input type="email" autoComplete="email" value={email} onChange={(event) => { setEmail(event.target.value); setCodeSent(false) }} placeholder="you@example.com" readOnly={mode === 'register' && registrationStep !== 'email'} required />
            </label>

            {mode === 'register' && registrationStep === 'verify' && (
              <>
                <label className="form-label">Six-digit verification code
                  <input inputMode="numeric" autoComplete="one-time-code" pattern="[0-9]{6}" maxLength={6} value={code} onChange={(event) => setCode(event.target.value.replace(/\D/g, '').slice(0, 6))} required />
                </label>
                <div className="registration-actions">
                  <button className="text-button" type="button" onClick={useDifferentRegistrationEmail}>Use a different email</button>
                  <button className="text-button" type="button" disabled={isSubmitting} onClick={() => void sendCode('register')}>Resend code</button>
                </div>
              </>
            )}

            {mode === 'register' && registrationStep === 'password' && (
              <>
                <label className="form-label">Password
                  <input type="password" autoComplete="new-password" value={password} onChange={(event) => setPassword(event.target.value)} minLength={8} maxLength={72} required />
                </label>
                <label className="form-label">Confirm password
                  <input type="password" autoComplete="new-password" value={newPassword} onChange={(event) => setNewPassword(event.target.value)} minLength={8} maxLength={72} required />
                </label>
                <button className="text-button registration-change-email" type="button" onClick={useDifferentRegistrationEmail}>Use a different email</button>
              </>
            )}

            {mode === 'login' && method === 'password' && (
              <label className="form-label">Password
                <input type="password" autoComplete="current-password" value={password} onChange={(event) => setPassword(event.target.value)} required />
              </label>
            )}

            {mode === 'login' && method === 'code' && codeSent && (
              <label className="form-label">Six-digit code
                <input inputMode="numeric" autoComplete="one-time-code" pattern="[0-9]{6}" maxLength={6} value={code} onChange={(event) => setCode(event.target.value)} required />
              </label>
            )}

            {mode === 'forgot' && codeSent && (
              <>
                <label className="form-label">Six-digit code
                  <input inputMode="numeric" autoComplete="one-time-code" pattern="[0-9]{6}" maxLength={6} value={code} onChange={(event) => setCode(event.target.value)} required />
                </label>
                <label className="form-label">New password
                  <input type="password" autoComplete="new-password" value={newPassword} onChange={(event) => setNewPassword(event.target.value)} minLength={8} maxLength={72} required />
                </label>
              </>
            )}

            <button className="primary-button dialog-submit" disabled={isSubmitting}>
              {isSubmitting
                ? 'Please wait...'
                : mode === 'register'
                  ? registrationStep === 'email'
                    ? 'Send verification code'
                    : registrationStep === 'verify'
                      ? 'Verify email'
                      : 'Create account'
                  : mode === 'forgot'
                    ? codeSent ? 'Reset password' : 'Send reset code'
                    : method === 'code'
                      ? codeSent ? 'Verify and sign in' : 'Send sign-in code'
                      : 'Sign in'}
              {!isSubmitting && <span aria-hidden="true">↗</span>}
            </button>
          </form>
        )}

        {error && <p className="dialog-error" role="alert">{error}</p>}
        {notice && <p className="dialog-notice" role="status">{notice}</p>}

        {mode === 'login' && method === 'password' && (
          <button className="text-button forgot-link" type="button" onClick={() => { setMode('forgot'); setCodeSent(false); setError(''); setNotice('') }}>Forgot password?</button>
        )}
        {mode === 'login' && (
          <p className="dialog-switch">New to Snip? <button className="text-button" type="button" onClick={() => { setMode('register'); setRegistrationStep('email'); setCodeSent(false); setCode(''); setPassword(''); setNewPassword(''); setError(''); setNotice('') }}>Create an account</button></p>
        )}
        {mode === 'register' && (
          <p className="dialog-switch">Already have an account? <button className="text-button" type="button" onClick={() => { setMode('login'); setError(''); setNotice('') }}>Sign in</button></p>
        )}
        {mode === 'forgot' && (
          <p className="dialog-switch"><button className="text-button" type="button" onClick={() => { setMode('login'); setError(''); setNotice('') }}>Back to sign in</button></p>
        )}
      </section>
    </div>
  )
}
