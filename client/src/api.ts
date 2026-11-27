const API_BASE = import.meta.env.VITE_API_BASE_URL ?? '/api/v1'

export type Account = {
  id: string
  email: string
  name: string
}

export type ShortUrl = {
  original_url: string
  short_code: string
  short_url: string
  clicks: number
  starred: boolean
  created_at: string
}

export type AdminDashboardData = {
  users: number
  links: number
  clicks: number
  clicks_today: number
  daily_clicks: { date: string; clicks: number }[]
  top_links: {
    short_code: string
    short_url: string
    original_url: string
    owner_email: string
    clicks: number
    created_at: string
  }[]
}

export class ApiError extends Error {
  readonly status: number

  constructor(message: string, status: number) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

export async function request<T>(
  path: string,
  options?: RequestInit,
): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    ...options,
    credentials: 'same-origin',
    headers: {
      'Content-Type': 'application/json',
      ...options?.headers,
    },
  })

  if (!response.ok) {
    const body = (await response.json().catch(() => null)) as
      | { error?: string }
      | null
    throw new ApiError(
      body?.error ?? 'Something went wrong. Please try again.',
      response.status,
    )
  }

  return response.json() as Promise<T>
}
