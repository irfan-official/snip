import { useMemo, useState } from 'react'
import type { AdminDashboardData } from './api'
import './AdminDashboard.css'

type AdminDashboardProps = {
  data: AdminDashboardData | null
  isLoading: boolean
}

export default function AdminDashboard({ data, isLoading }: AdminDashboardProps) {
  const [search, setSearch] = useState('')
  const links = useMemo(() => {
    const query = search.trim().toLowerCase()
    if (!query || !data) return data?.top_links ?? []
    return data.top_links.filter((link) =>
      link.short_code.toLowerCase().includes(query)
      || link.original_url.toLowerCase().includes(query)
      || link.owner_email.toLowerCase().includes(query),
    )
  }, [data, search])
  const peakClicks = Math.max(1, ...(data?.daily_clicks.map((day) => day.clicks) ?? []))

  return (
    <section className="admin-section" id="admin" aria-labelledby="admin-title">
      <div className="admin-heading">
        <div>
          <p className="section-eyebrow"><span /> ADMINISTRATION</p>
          <h2 id="admin-title">Platform overview</h2>
          <p className="workspace-subtitle">Link activity and account growth across Snip.</p>
        </div>
        <span className="admin-access-badge">Admin access</span>
      </div>

      <div className="admin-stats-grid">
        <article className="admin-stat-card"><span className="admin-stat-icon">U</span><div><span>Accounts</span><strong>{isLoading ? '—' : (data?.users ?? 0).toLocaleString()}</strong></div></article>
        <article className="admin-stat-card"><span className="admin-stat-icon admin-stat-icon-blue">↗</span><div><span>Short links</span><strong>{isLoading ? '—' : (data?.links ?? 0).toLocaleString()}</strong></div></article>
        <article className="admin-stat-card"><span className="admin-stat-icon admin-stat-icon-green">●</span><div><span>Total hits</span><strong>{isLoading ? '—' : (data?.clicks ?? 0).toLocaleString()}</strong></div></article>
        <article className="admin-stat-card"><span className="admin-stat-icon admin-stat-icon-orange">24h</span><div><span>Hits today</span><strong>{isLoading ? '—' : (data?.clicks_today ?? 0).toLocaleString()}</strong></div></article>
      </div>

      <div className="admin-activity-card">
        <div className="admin-card-heading"><div><h3>Link traffic</h3><p>Hits per day over the last 14 days</p></div><span>14 DAYS</span></div>
        <div className="admin-chart" role="img" aria-label="Daily short link hits for the last 14 days">
          {(data?.daily_clicks ?? []).map((day) => (
            <div className="admin-chart-day" key={day.date} title={`${new Date(`${day.date}T00:00:00`).toLocaleDateString()}: ${day.clicks} hits`}>
              <span className="admin-chart-count">{day.clicks > 0 ? day.clicks.toLocaleString() : ''}</span>
              <span className="admin-chart-track"><span className="admin-chart-bar" style={{ height: `${Math.max(4, (day.clicks / peakClicks) * 100)}%` }} /></span>
              <span className="admin-chart-label">{new Date(`${day.date}T00:00:00`).toLocaleDateString(undefined, { month: 'short', day: 'numeric' })}</span>
            </div>
          ))}
          {!isLoading && !data?.daily_clicks.length && <p className="admin-empty">No click history yet. New redirects will appear here.</p>}
        </div>
      </div>

      <div className="admin-links-card">
        <div className="admin-card-heading admin-links-heading">
          <div><h3>Top performing links</h3><p>Ranked by lifetime hits</p></div>
          <label className="admin-search"><span className="visually-hidden">Search links or owners</span><input type="search" value={search} onChange={(event) => setSearch(event.target.value)} placeholder="Search links or owners" /></label>
        </div>
        <div className="admin-table-wrap">
          <div className="admin-table admin-table-header"><span>SHORT LINK</span><span>DESTINATION</span><span>OWNER</span><span>HITS</span><span>CREATED</span></div>
          {isLoading ? <p className="admin-empty">Loading platform data…</p> : links.length === 0 ? <p className="admin-empty">{search ? 'No links match your search.' : 'No short links have been created yet.'}</p> : links.map((link) => (
            <div className="admin-table admin-link-row" key={link.short_code}>
              <a href={link.short_url} target="_blank" rel="noreferrer" title={link.short_url}>{link.short_code}</a>
              <a href={link.original_url} target="_blank" rel="noreferrer" title={link.original_url}>{link.original_url.replace(/^https?:\/\//, '')}</a>
              <span title={link.owner_email}>{link.owner_email}</span>
              <strong>{link.clicks.toLocaleString()}</strong>
              <time dateTime={link.created_at}>{new Date(link.created_at).toLocaleDateString(undefined, { month: 'short', day: 'numeric', year: 'numeric' })}</time>
            </div>
          ))}
        </div>
        {data && <p className="admin-table-footer">Showing {links.length} of up to {data.top_links.length} links</p>}
      </div>
    </section>
  )
}
