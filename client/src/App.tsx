import { useEffect, useMemo, useState, type FormEvent } from 'react'
import AuthDialog from './AuthDialog'
import AdminDashboard from './AdminDashboard'
import { ApiError, request, type Account, type AdminDashboardData, type ShortUrl } from './api'
import ContactForm from './ContactForm'
import './App.css'

type DialogMode = 'login' | 'register' | 'profile'
type LinkFilter = 'all' | 'starred'
type Theme = 'light' | 'dark'

const HERO_HEXAGONS = Array.from({ length: 35 * 22 }, (_, index) => {
  const row = Math.floor(index / 35)
  const column = index % 35
  return {
    x: 20 + column * 40 + (row % 2) * 20,
    y: 22 + row * 34.5,
  }
})
const HERO_GLOWING_HEXAGONS = new Set([2 * 35 + 11, 3 * 35 + 15, 4 * 35 + 9, 5 * 35 + 17, 6 * 35 + 12, 7 * 35 + 19, 8 * 35 + 10, 9 * 35 + 15, 10 * 35 + 20, 11 * 35 + 12, 12 * 35 + 17, 13 * 35 + 9, 14 * 35 + 14, 15 * 35 + 18])

function App() {
  const [account, setAccount] = useState<Account | null>(null)
  const [theme, setTheme] = useState<Theme>(() => window.localStorage.getItem('snip-theme') === 'dark' ? 'dark' : 'light')
  const [authReady, setAuthReady] = useState(false)
  const [urls, setUrls] = useState<ShortUrl[]>([])
  const [adminDashboard, setAdminDashboard] = useState<AdminDashboardData | null>(null)
  const [isAdmin, setIsAdmin] = useState(false)
  const [isAdminLoading, setIsAdminLoading] = useState(false)
  const [destination, setDestination] = useState('')
  const [customCode, setCustomCode] = useState('')
  const [editingLink, setEditingLink] = useState<ShortUrl | null>(null)
  const [editShortCode, setEditShortCode] = useState('')
  const [editDestination, setEditDestination] = useState('')
  const [editError, setEditError] = useState('')
  const [isSavingEdit, setIsSavingEdit] = useState(false)
  const [search, setSearch] = useState('')
  const [filter, setFilter] = useState<LinkFilter>('all')
  const [isLoading, setIsLoading] = useState(false)
  const [isCreating, setIsCreating] = useState(false)
  const [error, setError] = useState('')
  const [copiedCode, setCopiedCode] = useState('')
  const [dialog, setDialog] = useState<DialogMode | null>(null)
  const accountID = account?.id

  useEffect(() => {
    window.localStorage.setItem('snip-theme', theme)
  }, [theme])

  useEffect(() => {
    let active = true
    request<{ user: Account }>('/auth/me')
      .then((result) => {
        if (active) {
          setAccount(result.user)
          setIsLoading(true)
        }
      })
      .catch((cause: unknown) => {
        if (active && !(cause instanceof ApiError && cause.status === 401)) {
          setError(cause instanceof Error ? cause.message : 'Could not load your account.')
        }
      })
      .finally(() => {
        if (active) setAuthReady(true)
      })
    return () => { active = false }
  }, [])

  useEffect(() => {
    if (!authReady || !accountID) return

    let active = true
    request<ShortUrl[]>('/urls')
      .then((result) => {
        if (active) setUrls(result)
      })
      .catch((cause: unknown) => {
        if (active) setError(cause instanceof Error ? cause.message : 'Could not load your links.')
      })
      .finally(() => {
        if (active) setIsLoading(false)
      })
    return () => { active = false }
  }, [accountID, authReady])

  useEffect(() => {
    if (!authReady) return
    if (!accountID) {
      setIsAdmin(false)
      setAdminDashboard(null)
      setIsAdminLoading(false)
      return
    }

    let active = true
    setIsAdminLoading(true)
    request<AdminDashboardData>('/admin/dashboard')
      .then((result) => {
        if (active) {
          setIsAdmin(true)
          setAdminDashboard(result)
        }
      })
      .catch((cause: unknown) => {
        if (!active) return
        setIsAdmin(false)
        setAdminDashboard(null)
        if (!(cause instanceof ApiError && cause.status === 403)) {
          setError(cause instanceof Error ? cause.message : 'Could not load admin access.')
        }
      })
      .finally(() => {
        if (active) setIsAdminLoading(false)
      })
    return () => { active = false }
  }, [accountID, authReady])

  const filteredUrls = useMemo(() => {
    const query = search.trim().toLowerCase()
    return urls.filter((item) => {
      const matchesFilter = filter === 'all' || item.starred
      const matchesQuery =
        !query ||
        item.original_url.toLowerCase().includes(query) ||
        item.short_code.toLowerCase().includes(query)
      return matchesFilter && matchesQuery
    })
  }, [filter, search, urls])

  const totalClicks = urls.reduce((total, item) => total + item.clicks, 0)
  const starredCount = urls.filter((item) => item.starred).length

  async function createShortUrl(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setError('')
    setIsCreating(true)
    try {
      const created = await request<ShortUrl>('/urls', {
        method: 'POST',
        body: JSON.stringify({ url: destination.trim(), custom_code: customCode.trim() }),
      })
      setUrls((current) => [created, ...current])
      setDestination('')
      setCustomCode('')
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Could not create your short link.')
    } finally {
      setIsCreating(false)
    }
  }

  function startEditingLink(item: ShortUrl) {
    setEditingLink(item)
    setEditShortCode(item.short_code)
    setEditDestination(item.original_url)
    setEditError('')
  }

  async function saveLinkEdit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!editingLink) return
    setEditError('')
    setIsSavingEdit(true)
    try {
      const updated = await request<ShortUrl>(`/urls/${encodeURIComponent(editingLink.short_code)}`, {
        method: 'PUT',
        body: JSON.stringify({ short_code: editShortCode.trim(), url: editDestination.trim() }),
      })
      setUrls((current) => current.map((link) => link.short_code === editingLink.short_code ? updated : link))
      setEditingLink(null)
    } catch (cause) {
      setEditError(cause instanceof Error ? cause.message : 'Could not update this short link.')
    } finally {
      setIsSavingEdit(false)
    }
  }

  async function toggleStar(item: ShortUrl) {
    setError('')
    try {
      const updated = await request<ShortUrl>(`/urls/${item.short_code}/star`, {
        method: 'PUT',
        body: JSON.stringify({ starred: !item.starred }),
      })
      setUrls((current) => current.map((link) => link.short_code === updated.short_code ? updated : link))
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Could not update this link.')
    }
  }

  async function copyLink(item: ShortUrl) {
    try {
      await navigator.clipboard.writeText(item.short_url)
      setCopiedCode(item.short_code)
      window.setTimeout(() => setCopiedCode(''), 1800)
    } catch {
      setError('Clipboard access is unavailable in this browser.')
    }
  }

  async function logout() {
    try {
      await request<{ message: string }>('/auth/logout', { method: 'POST' })
      setAccount(null)
      setUrls([])
      setAdminDashboard(null)
      setIsAdmin(false)
      setDialog(null)
      setError('')
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Could not sign out.')
    }
  }

  return (
    <div className="app-shell" data-theme={theme}>
      <header className="topbar">
        <a className="brand" href="#" aria-label="Snip home">
          <span className="brand-mark" aria-hidden="true">
            <svg viewBox="0 0 24 24" fill="none"><path d="M9.6 14.4 7.8 16.2a3.1 3.1 0 0 1-4.4-4.4l4-4a3.1 3.1 0 0 1 4.4 0M14.4 9.6l1.8-1.8a3.1 3.1 0 0 1 4.4 4.4l-4 4a3.1 3.1 0 0 1-4.4 0M8.8 15.2l6.4-6.4" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" /></svg>
          </span>
          <span>snip<span className="brand-period">.</span></span>
        </a>
        <nav className="top-nav" aria-label="Main navigation">
          <a href="#features">Features</a>
          {account && <a href="#workspace">My links</a>}
          {isAdmin && <a href="#admin">Admin</a>}
          <a href="#contact">Contact</a>
        </nav>
        <div className="topbar-right">
          <button
            className="theme-toggle"
            type="button"
            onClick={() => setTheme((current) => current === 'light' ? 'dark' : 'light')}
            aria-label={`Switch to ${theme === 'light' ? 'dark' : 'light'} mode`}
            aria-pressed={theme === 'dark'}
            title={`Switch to ${theme === 'light' ? 'dark' : 'light'} mode`}
          >
            {theme === 'light' ? (
              <svg viewBox="0 0 24 24" fill="none" aria-hidden="true"><circle cx="12" cy="12" r="4" stroke="currentColor" strokeWidth="1.7" /><path d="M12 2v2m0 16v2M4.93 4.93l1.42 1.42m11.3 11.3 1.42 1.42M2 12h2m16 0h2M4.93 19.07l1.42-1.42m11.3-11.3 1.42-1.42" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" /></svg>
            ) : (
              <svg viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="M20.2 15.1A8.4 8.4 0 0 1 8.9 3.8 8.5 8.5 0 1 0 20.2 15.1Z" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" /></svg>
            )}
            <span>{theme === 'light' ? 'Dark' : 'Light'}</span>
          </button>
          {account ? (
            <>
              <button className="account-chip" type="button" onClick={() => setDialog('profile')}>
                <span className="avatar">{account.name.slice(0, 1).toUpperCase()}</span>
                <span className="account-chip-name">{account.name}</span>
              </button>
              <button className="topbar-signin" type="button" onClick={logout}>Sign out</button>
            </>
          ) : (
            <>
              <button className="topbar-signin" type="button" onClick={() => setDialog('login')}>Sign in</button>
              <button className="topbar-cta" type="button" onClick={() => setDialog('register')}>Get started <span aria-hidden="true">↗</span></button>
            </>
          )}
        </div>
      </header>

      <main>
        <section className="landing-hero">
          <div className="landing-hero-inner">
            <div className="hero-copy">
              <p className="eyebrow"><span /> LINK MANAGEMENT, MADE SIMPLE</p>
              <h1>Short links.<br /><span>More meaningful.</span></h1>
              <p className="hero-description">Turn long URLs into clean, easy-to-share links. Track clicks, save favorites, and manage everything from one workspace.</p>
              <div className="hero-actions">
                <button
                  className="primary-button hero-button"
                  type="button"
                  onClick={() => {
                    if (account) {
                      document.getElementById('workspace')?.scrollIntoView({ behavior: 'smooth' })
                    } else {
                      setDialog('register')
                    }
                  }}
                >
                  {account ? 'Open your workspace' : 'Create your free account'} <span aria-hidden="true">↗</span>
                </button>
                <a className="hero-secondary" href="#features">Explore features <span aria-hidden="true">↓</span></a>
              </div>
              <div className="hero-proof"><span className="proof-check">✓</span> Free to use <span className="proof-divider">·</span> No credit card required</div>
            </div>
            <div className="hero-visual" aria-hidden="true">
              <svg className="hero-hexagon-pattern" viewBox="0 0 1460 800" fill="none" xmlns="http://www.w3.org/2000/svg">
                {HERO_HEXAGONS.map(({ x, y }, index) => (
                  <g className={`hero-hexagon-cell${HERO_GLOWING_HEXAGONS.has(index) ? ' is-lit' : ''}`} key={index} transform={`translate(${x} ${y})`}>
                    <path d="M20 0 40 11.5v23L20 46 0 34.5v-23L20 0Z" />
                  </g>
                ))}
              </svg>
              <div className="preview-window">
                <div className="preview-topbar">
                  <span className="preview-brand-icon">
                    <svg viewBox="0 0 24 24" fill="none"><path d="M9.6 14.4 7.8 16.2a3.1 3.1 0 0 1-4.4-4.4l4-4a3.1 3.1 0 0 1 4.4 0M14.4 9.6l1.8-1.8a3.1 3.1 0 0 1 4.4 4.4l-4 4a3.1 3.1 0 0 1-4.4 0M8.8 15.2l6.4-6.4" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" /></svg>
                  </span>
                  <span className="preview-brand-name">snip<span>.</span></span>
                  <span className="preview-workspace-label">WORKSPACE PREVIEW</span>
                  <span className="preview-avatar">S</span>
                </div>
                <div className="preview-content">
                  <div className="preview-heading">
                    <div><span className="preview-overline">YOUR WORKSPACE</span><h2>Manage links</h2></div>
                    <span className="preview-private"><i /> PRIVATE</span>
                  </div>
                  <div className="preview-input">
                    <span className="preview-url-icon">↗</span>
                    <span>https://yourbrand.com/campaign/...</span>
                    <span className="preview-shorten">Shorten</span>
                  </div>
                  <div className="preview-result">
                    <span className="preview-result-check">✓</span>
                    <span className="preview-result-text"><small>YOUR SHORT LINK</small><strong>snip.link/summer</strong></span>
                    <span className="preview-copy">Copy link</span>
                  </div>
                  <div className="preview-list-heading"><strong>Recent links</strong><span>View all <b>↗</b></span></div>
                  <div className="preview-link-row">
                    <span className="preview-link-icon">↗</span>
                    <span className="preview-link-name"><strong>Summer collection</strong><small>yourbrand.com/summer</small></span>
                    <span className="preview-link-short">snip.link/summer</span>
                    <span className="preview-link-star">★</span>
                  </div>
                  <div className="preview-link-row">
                    <span className="preview-link-icon preview-link-icon-blue">↗</span>
                    <span className="preview-link-name"><strong>Product announcement</strong><small>yourbrand.com/launch</small></span>
                    <span className="preview-link-short">snip.link/launch</span>
                    <span className="preview-link-star is-muted">★</span>
                  </div>
                </div>
              </div>
              <span className="preview-note"><span>✓</span> A clear view of every link</span>
            </div>
          </div>
          <div className="hero-bottom-line"><span>SHORTEN LINKS</span><i /><span>TRACK CLICKS</span><i /><span>STAY ORGANIZED</span></div>
        </section>

        <section className="features-section" id="features">
          <div className="section-intro">
            <p className="section-eyebrow"><span /> BUILT FOR EVERYDAY SHARING</p>
            <h2>Simple tools.<br /><span>Useful by design.</span></h2>
            <p>Everything you need to create, manage, and understand the links you share.</p>
          </div>
          <div className="feature-grid">
            <article className="feature-card feature-card-lilac">
              <span className="feature-number">01</span>
              <span className="feature-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none"><path d="M9.6 14.4 7.8 16.2a3.1 3.1 0 0 1-4.4-4.4l4-4a3.1 3.1 0 0 1 4.4 0M14.4 9.6l1.8-1.8a3.1 3.1 0 0 1 4.4 4.4l-4 4a3.1 3.1 0 0 1-4.4 0M8.8 15.2l6.4-6.4" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" /></svg></span>
              <h3>Shorten in seconds</h3>
              <p>Replace long, hard-to-share URLs with a clean link that’s ready to go.</p>
              <span className="feature-decoration">snip.link/launch</span>
            </article>
            <article className="feature-card feature-card-mint">
              <span className="feature-number">02</span>
              <span className="feature-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none"><path d="M4 19V5m0 14h16M8 15v-3m4 3V8m4 7v-5" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" /></svg></span>
              <h3>Understand engagement</h3>
              <p>See click totals for your links and get a clear picture of what’s being opened.</p>
              <span className="feature-decoration feature-chart"><i /><i /><i /><i /><i /><i /><i /></span>
            </article>
            <article className="feature-card feature-card-peach">
              <span className="feature-number">03</span>
              <span className="feature-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none"><path d="m12 3 2.8 5.7 6.2.9-4.5 4.4 1.1 6.2-5.6-3-5.6 3 1.1-6.2L3 9.6l6.2-.9L12 3Z" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" /></svg></span>
              <h3>Keep things organized</h3>
              <p>Save important links, search your library, and find what you need quickly.</p>
              <span className="feature-decoration feature-stars">SAVED LINKS</span>
            </article>
          </div>
        </section>

        {account && (
          <section className="workspace-section" id="workspace">
            <div className="workspace-heading">
              <div>
                <p className="section-eyebrow"><span /> YOUR LINK WORKSPACE</p>
                <h2>Welcome back, <span>{account.name}.</span></h2>
                <p className="workspace-subtitle">Manage your links, track clicks, and keep everything in one place.</p>
              </div>
              <button className="workspace-account" type="button" onClick={() => setDialog('profile')}>
                <span className="avatar">{account.name.slice(0, 1).toUpperCase()}</span>
                <span><b>{account.name}</b><small>Account settings ↗</small></span>
              </button>
            </div>

            <section className="create-card" aria-labelledby="create-heading">
              <div className="card-heading">
                <div className="heading-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none"><path d="M12 5v14M5 12h14" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" /></svg></div>
                <div><h2 id="create-heading">Create a short link</h2><p>Paste a URL to create a link that’s ready to share.</p></div>
              </div>
              <form className="url-form" onSubmit={createShortUrl}>
                <div className="url-form-fields">
                  <div className="destination-field">
                    <span className="create-field-label">Destination URL</span>
                    <label className="url-input-wrap">
                      <svg viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="M10 13.5a4.9 4.9 0 0 0 7.4.5l2-2a4.9 4.9 0 0 0-6.9-6.9l-1.1 1.1M14 10.5a4.9 4.9 0 0 0-7.4-.5l-2 2a4.9 4.9 0 0 0 6.9 6.9l1.1-1.1" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" /></svg>
                      <input type="url" value={destination} onChange={(event) => setDestination(event.target.value)} placeholder="https://example.com/your-page" aria-label="URL to shorten" required />
                    </label>
                  </div>
                  <label className="custom-code-field">
                    <span className="custom-code-label">Custom short name <span>Optional</span></span>
                    <span className="custom-code-input"><span>{window.location.host}/s/</span><input value={customCode} onChange={(event) => setCustomCode(event.target.value)} minLength={3} maxLength={50} pattern="[A-Za-z0-9-]{3,50}" placeholder="summer-sale" aria-label="Custom short name" title="Use 3–50 letters, numbers, or hyphens" /></span>
                  </label>
                </div>
                <button type="submit" className="create-button" disabled={isCreating}>{isCreating ? 'Shortening...' : 'Shorten URL'} {!isCreating && <span aria-hidden="true">↗</span>}</button>
              </form>
              {error && <p className="error-message" role="alert">{error}</p>}
              <div className="form-footnote"><span className="secure-dot" /> Leave the name blank to generate a random short link.</div>
            </section>

            <div className="section-heading links-heading">
              <div><div className="section-kicker">YOUR WORKSPACE</div><h2>Your links <span className="count-pill">{urls.length}</span></h2></div>
              <label className="search-box">
                <svg viewBox="0 0 24 24" fill="none" aria-hidden="true"><circle cx="10.8" cy="10.8" r="6.8" stroke="currentColor" strokeWidth="1.7" /><path d="m16 16 4 4" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" /></svg>
                <input type="search" value={search} onChange={(event) => setSearch(event.target.value)} placeholder="Search links" aria-label="Search links" />
              </label>
            </div>
            <div className="stats-row">
              <div className="stat-card"><span className="stat-icon stat-icon-purple" aria-hidden="true">↗</span><div><span className="stat-label">Total links</span><strong>{urls.length}</strong></div></div>
              <div className="stat-card"><span className="stat-icon stat-icon-blue" aria-hidden="true">◎</span><div><span className="stat-label">Total clicks</span><strong>{totalClicks.toLocaleString()}</strong></div></div>
              <div className="stat-card"><span className="stat-icon stat-icon-peach" aria-hidden="true">☆</span><div><span className="stat-label">Starred</span><strong>{starredCount}</strong></div></div>
            </div>
            <div className="link-filters" role="group" aria-label="Filter links">
              <button type="button" className={filter === 'all' ? 'active' : ''} onClick={() => setFilter('all')}>All links <span>{urls.length}</span></button>
              <button type="button" className={filter === 'starred' ? 'active' : ''} onClick={() => setFilter('starred')}>★ Starred <span>{starredCount}</span></button>
            </div>
            <div className="links-table-wrap">
              <div className="table-header"><span>SHORT LINK</span><span>DESTINATION</span><span>CLICKS</span><span>CREATED</span><span /></div>
              {isLoading ? (
                <div className="empty-state"><span className="loader" /> Loading your links...</div>
              ) : filteredUrls.length === 0 ? (
                <div className="empty-state"><span className="empty-icon" aria-hidden="true">↗</span><strong>{filter === 'starred' ? 'No starred links yet' : search ? 'No matching links' : 'Your first link is one paste away'}</strong><span>{filter === 'starred' ? 'Tap the star on any link to save it here.' : search ? 'Try another search term.' : 'Create a short link above and it will show up here.'}</span></div>
              ) : (
                <div className="link-list">
                  {filteredUrls.map((item) => (
                    <article className="link-row" key={item.short_code}>
                      <div className="short-link-cell"><span className="link-favicon" aria-hidden="true">↗</span><a href={item.short_url} target="_blank" rel="noreferrer">{item.short_url.replace(/^https?:\/\//, '')}</a></div>
                      <a className="destination-cell" href={item.original_url} target="_blank" rel="noreferrer" title={item.original_url}>{item.original_url.replace(/^https?:\/\//, '')}</a>
                      <span className="clicks-cell"><span className="clicks-dot" />{item.clicks.toLocaleString()}</span>
                      <time className="date-cell" dateTime={item.created_at}>{new Date(item.created_at).toLocaleDateString(undefined, { month: 'short', day: 'numeric', year: 'numeric' })}</time>
                      <div className="row-actions">
                        <button className="edit-link-button" type="button" onClick={() => startEditingLink(item)} aria-label={`Edit ${item.short_url}`}>Edit</button>
                        <button className={`star-button${item.starred ? ' starred' : ''}`} type="button" onClick={() => toggleStar(item)} aria-label={item.starred ? 'Remove from starred' : 'Add to starred'} aria-pressed={item.starred}>★</button>
                        <button className={`copy-button${copiedCode === item.short_code ? ' is-copied' : ''}`} type="button" onClick={() => copyLink(item)} aria-label={`Copy ${item.short_url}`}>
                          {copiedCode === item.short_code ? 'Copied' : <><svg viewBox="0 0 24 24" fill="none" aria-hidden="true"><rect x="8" y="8" width="12" height="12" rx="2" stroke="currentColor" strokeWidth="1.6" /><path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2" stroke="currentColor" strokeWidth="1.6" /></svg>Copy</>}
                        </button>
                      </div>
                    </article>
                  ))}
                </div>
              )}
            </div>
            <div className="table-footer"><span>Showing {filteredUrls.length} of {urls.length} links</span><span><span className="footer-shield">✓</span> Your links are ready to share</span></div>
          </section>
        )}

        {isAdmin && <AdminDashboard data={adminDashboard} isLoading={isAdminLoading} />}

        <ContactForm />
      </main>

      <footer className="site-footer">
        <a className="footer-brand" href="#">snip<span className="brand-period">.</span></a>
        <span>Make it short. Make it count.</span>
        <div><a href="#features">Features</a><a href="#contact">Contact</a><span className="footer-version">API v1</span></div>
      </footer>

      {dialog && (
        <AuthDialog
          key={dialog}
          initialMode={dialog}
          account={account}
          onClose={() => setDialog(null)}
          onAuthenticated={(user) => { setIsLoading(true); setAccount(user); setDialog(null); setError('') }}
          onAccountUpdated={setAccount}
          onPasswordReset={() => { setAccount(null); setUrls([]); setIsLoading(false) }}
        />
      )}
      {editingLink && (
        <div className="dialog-backdrop edit-link-backdrop" onMouseDown={(event) => {
          if (event.target === event.currentTarget && !isSavingEdit) setEditingLink(null)
        }}>
          <section className="auth-dialog edit-link-dialog" role="dialog" aria-modal="true" aria-labelledby="edit-link-title">
            <button className="dialog-close" type="button" onClick={() => setEditingLink(null)} aria-label="Close dialog" disabled={isSavingEdit}>×</button>
            <div className="dialog-brand-mark" aria-hidden="true">↗</div>
            <p className="dialog-eyebrow">LINK SETTINGS</p>
            <h2 id="edit-link-title">Edit short link</h2>
            <p className="dialog-subtitle">Change the link name or the page it redirects to.</p>
            <form className="dialog-form" onSubmit={saveLinkEdit}>
              <label className="form-label">Short name
                <input value={editShortCode} onChange={(event) => setEditShortCode(event.target.value)} minLength={3} maxLength={50} pattern="[A-Za-z0-9-]{3,50}" required />
              </label>
              <label className="form-label">Destination URL
                <input type="url" value={editDestination} onChange={(event) => setEditDestination(event.target.value)} maxLength={2048} required />
              </label>
              <p className="edit-link-warning">Changing the short name makes the old short URL stop working. Destination changes take effect immediately.</p>
              {editError && <p className="dialog-error" role="alert">{editError}</p>}
              <button className="primary-button dialog-submit" disabled={isSavingEdit}>{isSavingEdit ? 'Saving…' : 'Save changes'}</button>
            </form>
          </section>
        </div>
      )}
      {!authReady && <div className="auth-loading" aria-label="Checking your session" />}
    </div>
  )
}

export default App
