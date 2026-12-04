import { useCallback, useEffect, useMemo, useState } from 'react'
import { AuthContext } from './authContext'
import api, { clearStoredToken, getStoredToken, storeToken } from '../api/client'

export function AuthProvider({ children }) {
  const [token, setToken] = useState(() => getStoredToken())
  const [user, setUser] = useState(null)
  const [loading, setLoading] = useState(() => Boolean(getStoredToken()))

  // Restore the session when a token is present.
  useEffect(() => {
    if (!token) {
      return
    }

    let cancelled = false

    api
      .get('/api/auth/me')
      .then((response) => {
        if (!cancelled) {
          setUser(response.data.user)
        }
      })
      .catch((error) => {
        // A revoked/expired token should not trap the UI in a broken state.
        if (!cancelled && (error.status === 401 || error.status === 403)) {
          clearStoredToken()
          setToken(null)
          setUser(null)
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoading(false)
        }
      })

    return () => {
      cancelled = true
    }
  }, [token])

  const login = useCallback(async ({ email, password }) => {
    const response = await api.post('/api/auth/login', { email, password })
    const nextToken = response.data.token
    storeToken(nextToken)
    setToken(nextToken)
    setUser(response.data.user)
    setLoading(false)
    return response.data.user
  }, [])

  const signup = useCallback(async ({ name, email, password }) => {
    const response = await api.post('/api/auth/signup', { name, email, password })
    const nextToken = response.data.token
    storeToken(nextToken)
    setToken(nextToken)
    setUser(response.data.user)
    setLoading(false)
    return response.data.user
  }, [])

  const logout = useCallback(() => {
    clearStoredToken()
    setToken(null)
    setUser(null)
    setLoading(false)
  }, [])

  const value = useMemo(
    () => ({
      user,
      token,
      isAuthenticated: Boolean(token && user),
      loading,
      login,
      signup,
      logout,
    }),
    [user, token, loading, login, signup, logout],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

