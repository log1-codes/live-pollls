import { useEffect, useRef, useState } from 'react'

const MIN_RECONNECT_MS = 1000
const MAX_RECONNECT_MS = 30000

function resolveWsBaseUrl() {
  const configured = import.meta.env.VITE_WS_URL
  if (configured) {
    return configured.replace(/^http/, 'ws').replace(/\/$/, '')
  }
  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  return `${protocol}//${window.location.host}`
}

export function useLivePoll(pollId) {
  const [counts, setCounts] = useState({})
  const [totalVotes, setTotalVotes] = useState(0)
  const [viewers, setViewers] = useState(0)
  const [status, setStatus] = useState('connecting') // connecting | live | reconnecting | closed

  const wsRef = useRef(null)
  const reconnectTimerRef = useRef(null)
  const attemptRef = useRef(0)
  const closedByClientRef = useRef(false)

  useEffect(() => {
    if (!pollId) return undefined

    closedByClientRef.current = false
    attemptRef.current = 0
    // oxlint-disable-next-line react/set-state-in-effect -- reset connection state when poll changes
    setStatus('connecting')

    function clearReconnectTimer() {
      if (reconnectTimerRef.current) {
        clearTimeout(reconnectTimerRef.current)
        reconnectTimerRef.current = null
      }
    }

    function scheduleReconnect() {
      if (closedByClientRef.current) return
      const attempt = attemptRef.current
      const delay = Math.min(MAX_RECONNECT_MS, MIN_RECONNECT_MS * 2 ** attempt)
      attemptRef.current = attempt + 1
      setStatus('reconnecting')
      clearReconnectTimer()
      reconnectTimerRef.current = setTimeout(connect, delay)
    }

    function connect() {
      if (closedByClientRef.current) return

      const url = `${resolveWsBaseUrl()}/ws/polls/${encodeURIComponent(pollId)}`
      const ws = new WebSocket(url)
      wsRef.current = ws

      ws.onopen = () => {
        attemptRef.current = 0
        setStatus('live')
      }

      ws.onmessage = (event) => {
        let message
        try {
          message = JSON.parse(event.data)
        } catch {
          return
        }

        if (message.type === 'counts') {
          if (message.counts && typeof message.counts === 'object') {
            setCounts(message.counts)
          }
          if (typeof message.totalVotes === 'number') {
            setTotalVotes(message.totalVotes)
          }
          if (typeof message.viewers === 'number') {
            setViewers(message.viewers)
          }
          return
        }

        if (message.type === 'viewers') {
          if (typeof message.viewers === 'number') {
            setViewers(message.viewers)
          }
        }
      }

      ws.onerror = () => {
        // onclose will handle reconnect; closing here avoids stalled sockets.
        try {
          ws.close()
        } catch {
          // ignore
        }
      }

      ws.onclose = () => {
        if (wsRef.current === ws) {
          wsRef.current = null
        }
        if (closedByClientRef.current) {
          setStatus('closed')
          return
        }
        scheduleReconnect()
      }
    }

    connect()

    return () => {
      closedByClientRef.current = true
      clearReconnectTimer()
      const ws = wsRef.current
      wsRef.current = null
      if (ws) {
        try {
          ws.onopen = null
          ws.onmessage = null
          ws.onerror = null
          ws.onclose = null
          ws.close()
        } catch {
          // ignore
        }
      }
      setStatus('closed')
    }
  }, [pollId])

  return { counts, totalVotes, viewers, status }
}
