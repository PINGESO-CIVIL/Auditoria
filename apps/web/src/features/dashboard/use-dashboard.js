import { useCallback, useEffect, useState } from 'react'
import { getDashboardData } from './dashboard.api.js'

export function useDashboard() {
  const [data, setData] = useState({ events: [], summary: null, timeline: null })
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState(null)

  const reload = useCallback(async () => {
    setLoading(true)
    try {
      setData(await getDashboardData())
      setError(null)
    } catch (requestError) {
      setError(requestError.message)
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    reload()
  }, [reload])

  return { ...data, loading, error, reload }
}
