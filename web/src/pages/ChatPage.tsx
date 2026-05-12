import { useState } from 'react'
import ChatBubble from '../components/ChatBubble'
import ActionButton from '../components/ActionButton'
import { sendChat } from '../api'
import type { DiagnosisOutput } from '../types'

interface Message {
  role: 'user' | 'assistant'
  content: string
  diagnosis?: DiagnosisOutput
}

export default function ChatPage() {
  const [messages, setMessages] = useState<Message[]>([])
  const [input, setInput] = useState('')
  const [loading, setLoading] = useState(false)

  const send = async () => {
    if (!input.trim() || loading) return
    const userMsg = input.trim()
    setInput('')
    setMessages(prev => [...prev, { role: 'user', content: userMsg }])
    setLoading(true)

    try {
      const output = await sendChat(userMsg)
      setMessages(prev => [...prev, {
        role: 'assistant',
        content: output.explanation,
        diagnosis: output,
      }])
    } catch (err) {
      setMessages(prev => [...prev, { role: 'assistant', content: 'Failed to get response. Check your AI configuration.' }])
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="flex flex-col h-[calc(100vh-120px)]">
      <div className="flex-1 overflow-y-auto space-y-2 pb-4">
        {messages.length === 0 && (
          <p className="text-gray-600 text-center mt-20">Ask Internet Doctor about your network.</p>
        )}
        {messages.map((m, i) => (
          <ChatBubble key={i} role={m.role} content={m.content}>
            {m.diagnosis?.actions?.map((a, j) => (
              <div key={j} className="mt-2">
                <ActionButton label={a.description} riskLevel={a.risk_level} />
              </div>
            ))}
            {m.diagnosis?.confidence && (
              <div className="mt-2 text-xs text-gray-500">
                Confidence: {m.diagnosis.confidence}
              </div>
            )}
          </ChatBubble>
        ))}
        {loading && <ChatBubble role="assistant" content="Analyzing..." />}
      </div>
      <div className="flex gap-2">
        <input
          value={input} onChange={(e) => setInput(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && send()}
          placeholder="Ask about your network..."
          className="flex-1 bg-gray-800 border border-gray-700 rounded-full px-4 py-2 text-sm focus:outline-none focus:border-blue-500"
        />
        <button onClick={send} className="bg-blue-600 hover:bg-blue-700 rounded-full px-4 py-2 text-sm">
          Send
        </button>
      </div>
    </div>
  )
}
