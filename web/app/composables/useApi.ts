import { FetchError } from 'ofetch'

export interface Artist {
  id: string
  name: string
  email: string
}

export class ApiError extends Error {
  constructor(message: string, readonly status: number) {
    super(message)
  }
}

async function call<T>(path: string, body?: Record<string, string>, method: 'GET' | 'POST' = 'POST'): Promise<T> {
  try {
    return await $fetch<T>(`/api/v1${path}`, { method, body })
  }
  catch (error) {
    if (!(error instanceof FetchError))
      throw error
    const detail = (error.data as { detail?: string } | undefined)?.detail
    throw new ApiError(detail || 'Something went wrong. Try again.', error.statusCode ?? 0)
  }
}

export function useApi() {
  return {
    me: () => call<Artist>('/auth/me', undefined, 'GET'),
    login: (email: string, password: string) => call<Artist>('/auth/login', { email, password }),
    logout: () => call('/auth/logout'),
    requestPasswordReset: (email: string) => call('/auth/password-reset', { email }),
    setPassword: (token: string, password: string) => call('/auth/password', { token, password }),
  }
}
