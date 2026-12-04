import axios from 'axios'

const TOKEN_KEY = 'live_poll_token'

export function getStoredToken() {
  return localStorage.getItem(TOKEN_KEY)
}

export function storeToken(token) {
  localStorage.setItem(TOKEN_KEY, token)
}

export function clearStoredToken() {
  localStorage.removeItem(TOKEN_KEY)
}

const api = axios.create({
  baseURL: import.meta.env.VITE_API_URL || 'http://localhost:8080',
  headers: {
    'Content-Type': 'application/json',
  },
  timeout: 15000,
})

// Attach the JWT on every request when present.
api.interceptors.request.use((config) => {
  const token = getStoredToken()
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

// Normalize API errors so UI components can show a consistent message.
api.interceptors.response.use(
  (response) => response,
  (error) => {
    const apiError = error.response?.data?.error
    const normalized = {
      message:
        apiError?.message ||
        (error.code === 'ECONNABORTED'
          ? 'The request took too long. Please try again.'
          : 'Something went wrong. Please try again.'),
      code: apiError?.code || 'network_error',
      fields: apiError?.fields || {},
      status: error.response?.status,
    }
    return Promise.reject(normalized)
  },
)

export default api
