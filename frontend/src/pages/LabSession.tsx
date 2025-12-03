import { useState, useEffect, useRef, useCallback } from 'react'
import { useParams, useNavigate } from 'react-router-dom'
import { Terminal } from 'xterm'
import { FitAddon } from 'xterm-addon-fit'
import { WebLinksAddon } from 'xterm-addon-web-links'
import 'xterm/css/xterm.css'
import { getSession, submitSession, getResult, deleteSession, Session, Submission, Question } from '../services/api'

export default function LabSession() {
  const { sessionId } = useParams<{ sessionId: string }>()
  const navigate = useNavigate()
  
  const [session, setSession] = useState<Session | null>(null)
  const [loading, setLoading] = useState(true)
  const [submitting, setSubmitting] = useState(false)
  const [result, setResult] = useState<Submission | null>(null)
  const [timeLeft, setTimeLeft] = useState<number>(0)
  const [error, setError] = useState('')
  const [questions, setQuestions] = useState<Question[]>([])
  const [showHints, setShowHints] = useState<boolean[]>([])
  const [currentQuestionIndex, setCurrentQuestionIndex] = useState(0)

  const terminalRef = useRef<HTMLDivElement>(null)
  const terminalInstance = useRef<Terminal | null>(null)
  const fitAddon = useRef<FitAddon | null>(null)
  const wsRef = useRef<WebSocket | null>(null)

  // Load session data
  useEffect(() => {
    if (!sessionId) return
    
    const loadSession = async () => {
      try {
        const data = await getSession(sessionId)
        setSession(data)
        
        // Calculate time left
        const expiresAt = new Date(data.expires_at).getTime()
        const now = Date.now()
        setTimeLeft(Math.max(0, Math.floor((expiresAt - now) / 1000)))

        // Get questions from sessionStorage
        const storedQuestions = sessionStorage.getItem(`questions-${sessionId}`)
        if (storedQuestions) {
          const q = JSON.parse(storedQuestions) as Question[]
          setQuestions(q)
          setShowHints(new Array(q.length).fill(false))
        }
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Failed to load session')
      } finally {
        setLoading(false)
      }
    }
    
    loadSession()
  }, [sessionId])

  // Timer countdown
  useEffect(() => {
    if (timeLeft <= 0) return

    const timer = setInterval(() => {
      setTimeLeft(prev => {
        if (prev <= 1) {
          clearInterval(timer)
          return 0
        }
        return prev - 1
      })
    }, 1000)

    return () => clearInterval(timer)
  }, [timeLeft])

  // Initialize terminal
  const initTerminal = useCallback(() => {
    if (!terminalRef.current || terminalInstance.current) return

    const term = new Terminal({
      theme: {
        background: '#0d1117',
        foreground: '#c9d1d9',
        cursor: '#58a6ff',
        cursorAccent: '#0d1117',
        selectionBackground: '#264f78',
        black: '#0d1117',
        red: '#f85149',
        green: '#3fb950',
        yellow: '#d29922',
        blue: '#58a6ff',
        magenta: '#bc8cff',
        cyan: '#39c5cf',
        white: '#b1bac4',
        brightBlack: '#6e7681',
        brightRed: '#ffa198',
        brightGreen: '#56d364',
        brightYellow: '#e3b341',
        brightBlue: '#79c0ff',
        brightMagenta: '#d2a8ff',
        brightCyan: '#56d4dd',
        brightWhite: '#f0f6fc',
      },
      fontFamily: 'JetBrains Mono, Fira Code, monospace',
      fontSize: 14,
      lineHeight: 1.4,
      cursorBlink: true,
      cursorStyle: 'block',
      scrollback: 10000,
    })

    fitAddon.current = new FitAddon()
    term.loadAddon(fitAddon.current)
    term.loadAddon(new WebLinksAddon())

    term.open(terminalRef.current)
    fitAddon.current.fit()

    terminalInstance.current = term

    // Connect WebSocket
    connectWebSocket(term)

    // Handle resize
    const handleResize = () => {
      if (fitAddon.current) {
        fitAddon.current.fit()
      }
    }
    window.addEventListener('resize', handleResize)

    return () => {
      window.removeEventListener('resize', handleResize)
    }
  }, [sessionId])

  const connectWebSocket = (term: Terminal) => {
    if (!sessionId) return

    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    const wsUrl = `${protocol}//${window.location.host}/ws/terminal/${sessionId}`
    
    const ws = new WebSocket(wsUrl)
    wsRef.current = ws

    ws.onopen = () => {
      term.writeln('\x1b[32m● Connected to lab environment\x1b[0m')
      term.writeln('')
    }

    ws.onmessage = (event) => {
      term.write(event.data)
    }

    ws.onerror = () => {
      term.writeln('\x1b[31m● Connection error. Please refresh the page.\x1b[0m')
    }

    ws.onclose = () => {
      term.writeln('\x1b[33m● Disconnected from lab environment\x1b[0m')
    }

    term.onData((data) => {
      if (ws.readyState === WebSocket.OPEN) {
        ws.send(data)
      }
    })
  }

  useEffect(() => {
    if (session && !loading) {
      initTerminal()
    }

    return () => {
      if (wsRef.current) {
        wsRef.current.close()
      }
      if (terminalInstance.current) {
        terminalInstance.current.dispose()
        terminalInstance.current = null
      }
    }
  }, [session, loading, initTerminal])

  const handleSubmit = async () => {
    if (!sessionId) return
    
    setSubmitting(true)
    setError('')
    
    try {
      await submitSession(sessionId)
      await new Promise(resolve => setTimeout(resolve, 1000))
      const resultData = await getResult(sessionId)
      setResult(resultData)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Submission failed')
    } finally {
      setSubmitting(false)
    }
  }

  const handleEndSession = async () => {
    if (!sessionId) return
    if (!confirm('Are you sure you want to end this session? This cannot be undone.')) return
    
    try {
      await deleteSession(sessionId)
      navigate('/labs')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to end session')
    }
  }

  const formatTime = (seconds: number) => {
    const mins = Math.floor(seconds / 60)
    const secs = seconds % 60
    return `${mins.toString().padStart(2, '0')}:${secs.toString().padStart(2, '0')}`
  }

  const handlePrevQuestion = () => {
    setCurrentQuestionIndex(prev => Math.max(0, prev - 1))
  }

  const handleNextQuestion = () => {
    setCurrentQuestionIndex(prev => Math.min(questions.length - 1, prev + 1))
  }

  const currentQuestion = questions[currentQuestionIndex]

  if (loading) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-gray-950">
        <div className="animate-spin rounded-full h-12 w-12 border-t-2 border-b-2 border-brand-500"></div>
      </div>
    )
  }

  if (error && !session) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-gray-950">
        <div className="text-center">
          <p className="text-red-400 mb-4">{error}</p>
          <button
            onClick={() => navigate('/labs')}
            className="px-4 py-2 bg-brand-500 text-white rounded-lg hover:bg-brand-600 transition-colors"
          >
            Back to Labs
          </button>
        </div>
      </div>
    )
  }

  return (
    <div className="h-screen flex flex-col bg-gray-950">
      {/* Header */}
      <header className="flex-shrink-0 border-b border-gray-800 bg-gray-900/50 backdrop-blur-xl px-4 py-3">
        <div className="flex items-center justify-between">
          <div className="flex items-center space-x-4">
            <button
              onClick={() => navigate('/labs')}
              className="p-2 hover:bg-gray-800 rounded-lg transition-colors"
            >
              <svg className="w-5 h-5 text-gray-400" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M10 19l-7-7m0 0l7-7m-7 7h18" />
              </svg>
            </button>
            <div>
              <h1 className="text-lg font-semibold">CKAD Practice Session</h1>
              <p className="text-xs text-gray-500">Namespace: {session?.namespace}</p>
            </div>
          </div>

          <div className="flex items-center space-x-4">
            {/* Question Progress */}
            {questions.length > 0 && (
              <div className="flex items-center space-x-2 px-4 py-2 bg-brand-500/20 rounded-lg">
                <svg className="w-4 h-4 text-brand-400" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                  <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2M9 5a2 2 0 012-2h2a2 2 0 012 2" />
                </svg>
                <span className="text-brand-300 font-medium">
                  Question {currentQuestionIndex + 1} / {questions.length}
                </span>
              </div>
            )}

            {/* Timer */}
            <div className={`flex items-center space-x-2 px-4 py-2 rounded-lg ${
              timeLeft < 300 ? 'bg-red-500/20 text-red-400' : 
              timeLeft < 600 ? 'bg-yellow-500/20 text-yellow-400' : 
              'bg-gray-800 text-gray-300'
            }`}>
              <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M12 8v4l3 3m6-3a9 9 0 11-18 0 9 9 0 0118 0z" />
              </svg>
              <span className="font-mono font-semibold">{formatTime(timeLeft)}</span>
            </div>

            {/* Submit Button */}
            <button
              onClick={handleSubmit}
              disabled={submitting || result !== null}
              className="px-4 py-2 bg-brand-500 hover:bg-brand-600 text-white font-medium rounded-lg transition-all disabled:opacity-50 disabled:cursor-not-allowed flex items-center"
            >
              {submitting ? (
                <>
                  <svg className="animate-spin -ml-1 mr-2 h-4 w-4" fill="none" viewBox="0 0 24 24">
                    <circle className="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" strokeWidth="4"></circle>
                    <path className="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4z"></path>
                  </svg>
                  Grading...
                </>
              ) : (
                <>
                  <svg className="w-4 h-4 mr-2" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                    <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M9 12l2 2 4-4m6 2a9 9 0 11-18 0 9 9 0 0118 0z" />
                  </svg>
                  Submit
                </>
              )}
            </button>

            {/* End Session */}
            <button
              onClick={handleEndSession}
              className="px-4 py-2 bg-gray-800 hover:bg-gray-700 text-gray-300 rounded-lg transition-colors"
            >
              End Session
            </button>
          </div>
        </div>
      </header>

      {/* Main Content */}
      <div className="flex-1 flex overflow-hidden">
        {/* Instructions Panel - Left Side */}
        <div className="w-[420px] flex-shrink-0 border-r border-gray-800 bg-gray-900/30 flex flex-col">
          {/* Question Content */}
          <div className="flex-1 overflow-y-auto p-6">
            {questions.length > 0 && currentQuestion ? (
              <div className="space-y-4">
                {/* Question Header */}
                <div className="flex items-center justify-between">
                  <div className="flex items-center space-x-3">
                    <div className="w-10 h-10 rounded-xl bg-gradient-to-br from-brand-500 to-emerald-500 flex items-center justify-center text-white font-bold">
                      {currentQuestionIndex + 1}
                    </div>
                    <div>
                      <span className={`text-xs px-2 py-1 rounded-full ${
                        currentQuestion.difficulty === 'easy' ? 'bg-green-500/20 text-green-400 border border-green-500/30' :
                        currentQuestion.difficulty === 'medium' ? 'bg-yellow-500/20 text-yellow-400 border border-yellow-500/30' :
                        'bg-red-500/20 text-red-400 border border-red-500/30'
                      }`}>
                        {currentQuestion.difficulty}
                      </span>
                      <span className="text-xs text-gray-500 ml-2">
                        ~{currentQuestion.time_minutes} min
                      </span>
                    </div>
                  </div>
                </div>

                {/* Question Title */}
                <h2 className="text-xl font-bold text-white">{currentQuestion.title}</h2>
                
                {/* Question Description */}
                <p className="text-gray-300 leading-relaxed">{currentQuestion.description}</p>
                
                {/* Tasks */}
                {currentQuestion.tasks && currentQuestion.tasks.length > 0 && (
                  <div className="bg-gray-800/50 rounded-xl p-4 border border-gray-700">
                    <h4 className="text-sm font-semibold text-brand-400 uppercase tracking-wider mb-3 flex items-center">
                      <svg className="w-4 h-4 mr-2" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2M9 5a2 2 0 012-2h2a2 2 0 012 2m-6 9l2 2 4-4" />
                      </svg>
                      Tasks
                    </h4>
                    <ul className="space-y-2">
                      {currentQuestion.tasks.map((task, i) => (
                        <li key={i} className="flex items-start text-gray-300">
                          <span className="w-5 h-5 rounded-full bg-gray-700 flex items-center justify-center text-xs text-gray-400 mr-3 mt-0.5 flex-shrink-0">
                            {i + 1}
                          </span>
                          <span>{task}</span>
                        </li>
                      ))}
                    </ul>
                  </div>
                )}

                {/* Hints */}
                {currentQuestion.hints && currentQuestion.hints.length > 0 && (
                  <div className="mt-4">
                    <button
                      onClick={() => {
                        const newShowHints = [...showHints]
                        newShowHints[currentQuestionIndex] = !newShowHints[currentQuestionIndex]
                        setShowHints(newShowHints)
                      }}
                      className="flex items-center text-sm text-yellow-400 hover:text-yellow-300 transition-colors"
                    >
                      <svg className={`w-4 h-4 mr-2 transition-transform ${showHints[currentQuestionIndex] ? 'rotate-90' : ''}`} fill="none" viewBox="0 0 24 24" stroke="currentColor">
                        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M9 5l7 7-7 7" />
                      </svg>
                      <svg className="w-4 h-4 mr-1" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M9.663 17h4.673M12 3v1m6.364 1.636l-.707.707M21 12h-1M4 12H3m3.343-5.657l-.707-.707m2.828 9.9a5 5 0 117.072 0l-.548.547A3.374 3.374 0 0014 18.469V19a2 2 0 11-4 0v-.531c0-.895-.356-1.754-.988-2.386l-.548-.547z" />
                      </svg>
                      {showHints[currentQuestionIndex] ? 'Hide Hints' : 'Show Hints'}
                    </button>
                    {showHints[currentQuestionIndex] && (
                      <div className="mt-3 p-4 bg-yellow-500/10 rounded-xl border border-yellow-500/20">
                        <ul className="space-y-2">
                          {currentQuestion.hints.map((hint, i) => (
                            <li key={i} className="text-sm text-yellow-200/80 flex items-start">
                              <span className="text-yellow-400 mr-2">💡</span>
                              {hint}
                            </li>
                          ))}
                        </ul>
                      </div>
                    )}
                  </div>
                )}

                {/* Question Progress Dots */}
                {questions.length > 1 && (
                  <div className="flex items-center justify-center space-x-2 pt-4">
                    {questions.map((_, idx) => (
                      <button
                        key={idx}
                        onClick={() => setCurrentQuestionIndex(idx)}
                        className={`w-3 h-3 rounded-full transition-all ${
                          idx === currentQuestionIndex 
                            ? 'bg-brand-500 scale-125' 
                            : 'bg-gray-600 hover:bg-gray-500'
                        }`}
                      />
                    ))}
                  </div>
                )}
              </div>
            ) : (
              <div className="text-center text-gray-500 py-10">
                <p>No questions loaded</p>
              </div>
            )}

            {/* Result Panel */}
            {result && (
              <div className="mt-6 space-y-4">
                <h3 className="text-lg font-semibold">Results</h3>
                
                {/* Score */}
                <div className={`p-4 rounded-lg ${result.passed ? 'bg-green-500/20 border border-green-500/30' : 'bg-red-500/20 border border-red-500/30'}`}>
                  <div className="flex items-center justify-between mb-2">
                    <span className="font-semibold">Score</span>
                    <span className={`text-2xl font-bold ${result.passed ? 'text-green-400' : 'text-red-400'}`}>
                      {result.score}/{result.max_score}
                    </span>
                  </div>
                  <p className={`text-sm ${result.passed ? 'text-green-400' : 'text-red-400'}`}>
                    {result.passed ? '✓ Passed!' : '✗ Not passed yet'}
                  </p>
                </div>

                {/* Check Results */}
                {result.feedback?.checks && (
                  <div className="space-y-2">
                    <h4 className="font-medium text-gray-300">Check Results</h4>
                    {result.feedback.checks.map((check, index) => (
                      <div
                        key={index}
                        className={`p-3 rounded-lg text-sm ${
                          check.passed 
                            ? 'bg-green-500/10 text-green-400 border border-green-500/20' 
                            : 'bg-red-500/10 text-red-400 border border-red-500/20'
                        }`}
                      >
                        {check.message}
                      </div>
                    ))}
                  </div>
                )}

                {/* Return to Labs */}
                <button
                  onClick={() => navigate('/labs')}
                  className="w-full py-3 bg-gray-800 hover:bg-gray-700 text-white rounded-lg transition-colors"
                >
                  Back to Labs
                </button>
              </div>
            )}
          </div>

          {/* Navigation Footer */}
          {questions.length > 1 && (
            <div className="flex-shrink-0 p-4 border-t border-gray-800 bg-gray-900/50">
              <div className="flex items-center justify-between">
                <button
                  onClick={handlePrevQuestion}
                  disabled={currentQuestionIndex === 0}
                  className="flex items-center px-4 py-2 bg-gray-800 hover:bg-gray-700 text-gray-300 rounded-lg transition-colors disabled:opacity-30 disabled:cursor-not-allowed"
                >
                  <svg className="w-4 h-4 mr-2" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                    <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M15 19l-7-7 7-7" />
                  </svg>
                  Previous
                </button>

                <span className="text-sm text-gray-500">
                  {currentQuestionIndex + 1} of {questions.length}
                </span>

                <button
                  onClick={handleNextQuestion}
                  disabled={currentQuestionIndex === questions.length - 1}
                  className="flex items-center px-4 py-2 bg-brand-500 hover:bg-brand-600 text-white rounded-lg transition-colors disabled:opacity-30 disabled:cursor-not-allowed"
                >
                  Next
                  <svg className="w-4 h-4 ml-2" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                    <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M9 5l7 7-7 7" />
                  </svg>
                </button>
              </div>
            </div>
          )}
        </div>

        {/* Terminal - Right Side */}
        <div className="flex-1 bg-terminal-bg flex flex-col">
          {/* Terminal Header */}
          <div className="flex-shrink-0 px-4 py-2 bg-gray-900 border-b border-gray-800 flex items-center justify-between">
            <div className="flex items-center space-x-2">
              <div className="flex space-x-1.5">
                <div className="w-3 h-3 rounded-full bg-red-500"></div>
                <div className="w-3 h-3 rounded-full bg-yellow-500"></div>
                <div className="w-3 h-3 rounded-full bg-green-500"></div>
              </div>
              <span className="text-xs text-gray-500 ml-3 font-mono">kubectl @ {session?.namespace}</span>
            </div>
            <div className="flex items-center space-x-2 text-xs text-gray-500">
              <span className="flex items-center">
                <span className="w-2 h-2 rounded-full bg-green-500 mr-1.5 animate-pulse"></span>
                Connected
              </span>
            </div>
          </div>
          
          {/* Terminal Content */}
          <div ref={terminalRef} className="flex-1" />
        </div>
      </div>

      {/* Error Toast */}
      {error && (
        <div className="fixed bottom-4 right-4 p-4 bg-red-500/90 text-white rounded-lg shadow-lg flex items-center">
          <svg className="w-5 h-5 mr-2" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M12 8v4m0 4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z" />
          </svg>
          {error}
          <button
            onClick={() => setError('')}
            className="ml-4 text-white/80 hover:text-white"
          >
            ✕
          </button>
        </div>
      )}
    </div>
  )
}
