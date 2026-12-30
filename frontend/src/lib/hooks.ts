import { useCallback, useEffect, useState, type DependencyList } from 'react'
import { ApiError } from './api'

interface AsyncState<T> {
  data: T | undefined
  loading: boolean
  error: ApiError | null
  reload: () => void
  setData: (value: T) => void
}

export function useAsync<T>(loader: (signal: AbortSignal) => Promise<T>, deps: DependencyList): AsyncState<T> {
  const [data, setData] = useState<T | undefined>(undefined)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<ApiError | null>(null)
  const [tick, setTick] = useState(0)

  const reload = useCallback(() => setTick((value) => value + 1), [])

  useEffect(() => {
    const controller = new AbortController()
    let alive = true
    setLoading(true)
    setError(null)
    loader(controller.signal)
      .then((result) => {
        if (alive) setData(result)
      })
      .catch((err: unknown) => {
        if (!alive || controller.signal.aborted) return
        if (err instanceof ApiError) {
          setError(err)
        } else if ((err as { name?: string })?.name !== 'AbortError') {
          setError(new ApiError(0, 'UNKNOWN', 'Terjadi kesalahan yang tidak terduga.'))
        }
      })
      .finally(() => {
        if (alive) setLoading(false)
      })
    return () => {
      alive = false
      controller.abort()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, tick])

  return { data, loading, error, reload, setData: (value: T) => setData(value) }
}

export function useDebounced<T>(value: T, delay = 350): T {
  const [debounced, setDebounced] = useState(value)
  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(value), delay)
    return () => window.clearTimeout(timer)
  }, [value, delay])
  return debounced
}

/** Menyimpan filter di URL query string agar tautan/refresh mempertahankan filter. */
export function useUrlFilters<T extends Record<string, string>>(
  defaults: T,
  setSearchParams: (next: URLSearchParams, options?: { replace?: boolean }) => void,
  searchParams: URLSearchParams,
): [T, (patch: Partial<T>) => void] {
  const current = { ...defaults }
  for (const key of Object.keys(defaults)) {
    const value = searchParams.get(key)
    if (value !== null) (current as Record<string, string>)[key] = value
  }
  const update = (patch: Partial<T>) => {
    const next = new URLSearchParams(searchParams)
    for (const [key, value] of Object.entries(patch)) {
      if (value === undefined || value === null || value === '' || value === defaults[key]) {
        next.delete(key)
      } else {
        next.set(key, String(value))
      }
    }
    if (!('page' in patch)) next.delete('page')
    setSearchParams(next, { replace: true })
  }
  return [current, update]
}
