const DEFAULT_DAYS = 7

function periodForLastDays(days = DEFAULT_DAYS) {
  const to = new Date()
  const from = new Date(to)
  from.setDate(from.getDate() - days)
  return { from: from.toISOString(), to: to.toISOString() }
}

async function requestJson(url, options = {}) {
  const response = await fetch(url, {
    headers: { Accept: 'application/json' },
    ...options,
  })

  if (!response.ok) {
    throw new Error(`El backend respondió con estado ${response.status}`)
  }

  return response.json()
}

export async function getDashboardData() {
  const period = periodForLastDays()
  const query = new URLSearchParams(period)
  const [events, summary, timeline] = await Promise.all([
    requestJson(`/api/v1/events?${query.toString()}&limit=100`),
    requestJson(`/api/v1/dashboard/summary?${query.toString()}`),
    requestJson(
      `/api/v1/dashboard/timeline?${query.toString()}&interval=day&group_by=level`,
    ),
  ])

  return { events: events.data ?? [], summary, timeline, period }
}
