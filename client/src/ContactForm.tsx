import { useState, type FormEvent } from 'react'
import { request } from './api'

export default function ContactForm() {
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [message, setMessage] = useState('')
  const [website, setWebsite] = useState('')
  const [isSending, setIsSending] = useState(false)
  const [notice, setNotice] = useState('')
  const [error, setError] = useState('')

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setNotice('')
    setError('')
    setIsSending(true)
    try {
      const result = await request<{ message: string }>('/contact', {
        method: 'POST',
        body: JSON.stringify({ name, email, message, website }),
      })
      setNotice(result.message)
      setName('')
      setEmail('')
      setMessage('')
      setWebsite('')
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Could not send your message.')
    } finally {
      setIsSending(false)
    }
  }

  return (
    <section className="contact-section" id="contact" aria-labelledby="contact-title">
      <div className="contact-copy">
        <p className="section-eyebrow"><span /> GET IN TOUCH</p>
        <h2 id="contact-title">Have a question? <span>Let’s talk.</span></h2>
        <p>Share an idea, ask about your account, or send us a note. We’ll reply by email.</p>
        <a className="contact-email" href="mailto:irfanofficial.work@gmail.com">
          <span className="contact-email-icon" aria-hidden="true">@</span>
          irfanofficial.work@gmail.com
          <span aria-hidden="true">↗</span>
        </a>
      </div>
      <form className="contact-form" onSubmit={submit}>
        <div className="contact-form-top">
          <div><span className="contact-step">01</span><strong>Drop us a message</strong></div>
          <span className="contact-form-note">We’d love to hear from you</span>
        </div>
        <div className="contact-fields">
          <label className="form-label">Your name
            <input value={name} onChange={(event) => setName(event.target.value)} minLength={2} maxLength={80} placeholder="How should we call you?" required />
          </label>
          <label className="form-label">Email address
            <input type="email" value={email} onChange={(event) => setEmail(event.target.value)} placeholder="you@example.com" required />
          </label>
        </div>
        <label className="form-label">Your message
          <textarea value={message} onChange={(event) => setMessage(event.target.value)} minLength={10} maxLength={5000} rows={4} placeholder="Tell us what’s on your mind..." required />
        </label>
        <label className="contact-honeypot" aria-hidden="true">Website
          <input value={website} onChange={(event) => setWebsite(event.target.value)} tabIndex={-1} autoComplete="off" />
        </label>
        <div className="contact-submit-row">
          <span className="contact-privacy"><span aria-hidden="true">⌑</span> Your message goes straight to our inbox.</span>
          <button className="primary-button contact-submit" disabled={isSending}>{isSending ? 'Sending...' : 'Send message'} <span aria-hidden="true">↗</span></button>
        </div>
        {error && <p className="form-error" role="alert">{error}</p>}
        {notice && <p className="form-success" role="status">{notice}</p>}
      </form>
    </section>
  )
}
