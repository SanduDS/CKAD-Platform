const API_BASE = '/api'

interface ApiOptions {
  method?: string
  body?: unknown
  headers?: Record<string, string>
}

async function apiCall<T>(endpoint: string, options: ApiOptions = {}): Promise<T> {
  const token = localStorage.getItem('token')
  
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...options.headers,
  }
  
  if (token) {
    headers['Authorization'] = `Bearer ${token}`
  }

  const response = await fetch(`${API_BASE}${endpoint}`, {
    method: options.method || 'GET',
    headers,
    body: options.body ? JSON.stringify(options.body) : undefined,
  })

  if (!response.ok) {
    const error = await response.json().catch(() => ({ error: 'Request failed' }))
    throw new Error(error.error || 'Request failed')
  }

  return response.json()
}

// Auth
export interface LoginRequest {
  email: string
  password: string
}

export interface RegisterRequest {
  email: string
  password: string
  name: string
}

export interface AuthResponse {
  token: string
  user: {
    id: string
    email: string
    name: string
  }
}

export const login = (data: LoginRequest) => 
  apiCall<AuthResponse>('/auth/login', { method: 'POST', body: data })

export const register = (data: RegisterRequest) => 
  apiCall<AuthResponse>('/auth/register', { method: 'POST', body: data })

// Categories
export interface CategoriesResponse {
  enabled: boolean
  categories: string[]
}

export const getCategories = () => apiCall<CategoriesResponse>('/ai/status')

// Sessions
export interface Session {
  id: string
  namespace: string
  status: string
  started_at: string
  expires_at: string
}

export interface Question {
  title: string
  description: string
  tasks: string[]
  hints: string[]
  difficulty: string
  time_minutes: number
}

export interface PracticeSessionResponse {
  session: Session
  namespace: string
  expires_at: string
  questions: Question[]
}

export const createPracticeSession = (category: string = 'mixed', questionCount: number = 2) => 
  apiCall<PracticeSessionResponse>('/ai/session', { 
    method: 'POST', 
    body: { category, question_count: questionCount } 
  })

export const getSession = (id: string) => apiCall<Session>(`/sessions/${id}`)

export const deleteSession = (id: string) => 
  apiCall<{ message: string }>(`/sessions/${id}`, { method: 'DELETE' })

// Submissions
export interface SubmitResponse {
  submission_id: string
  status: string
  message: string
}

export interface Submission {
  id: string
  score: number
  max_score: number
  passed: boolean
  feedback: {
    checks: Array<{
      id: string
      passed: boolean
      message: string
      points: number
    }>
  }
}

export const submitSession = (sessionId: string) => 
  apiCall<SubmitResponse>(`/sessions/${sessionId}/submit`, { method: 'POST' })

export const getResult = (sessionId: string) => 
  apiCall<Submission>(`/sessions/${sessionId}/result`)
