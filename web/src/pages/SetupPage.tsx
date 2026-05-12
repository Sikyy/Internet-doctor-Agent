import { useState, useEffect } from 'react'
import PrivacyConsent from '../components/PrivacyConsent'

interface Props {
  onComplete: () => void
}

type Step = 'welcome' | 'provider' | 'consent' | 'done'

export default function SetupPage({ onComplete }: Props) {
  const [step, setStep] = useState<Step>('welcome')
  const [provider, setProvider] = useState('ollama')

  if (step === 'welcome') {
    return (
      <div className="min-h-screen bg-gray-950 flex items-center justify-center">
        <div className="max-w-md text-center space-y-6">
          <div className="text-6xl">🩺</div>
          <h1 className="text-2xl font-bold text-white">Welcome to Internet Doctor</h1>
          <p className="text-gray-400">Your AI-powered home network diagnostic assistant.</p>
          <button onClick={() => setStep('provider')} className="bg-blue-600 hover:bg-blue-700 px-6 py-2 rounded-lg text-white">
            Get Started
          </button>
        </div>
      </div>
    )
  }

  if (step === 'provider') {
    return (
      <div className="min-h-screen bg-gray-950 flex items-center justify-center">
        <div className="max-w-md space-y-4 text-white">
          <h2 className="text-xl font-bold">Choose AI Provider</h2>
          <p className="text-gray-400 text-sm">Select how Internet Doctor should analyze your network.</p>
          {[
            { id: 'ollama', name: 'Ollama (Local)', desc: 'Free, private, runs on your machine. No API key needed.' },
            { id: 'claude', name: 'Claude (Anthropic)', desc: 'Best quality. Requires API key.' },
            { id: 'openai', name: 'OpenAI (GPT)', desc: 'Good quality. Requires API key.' },
          ].map(opt => (
            <button key={opt.id} onClick={() => { setProvider(opt.id); setStep(opt.id === 'ollama' ? 'done' : 'consent') }}
              className={`w-full text-left p-4 rounded-lg border ${provider === opt.id ? 'border-blue-500 bg-blue-500/10' : 'border-gray-700 hover:border-gray-600'}`}>
              <div className="font-medium">{opt.name}</div>
              <div className="text-gray-400 text-xs mt-1">{opt.desc}</div>
            </button>
          ))}
        </div>
      </div>
    )
  }

  if (step === 'consent') {
    return (
      <div className="min-h-screen bg-gray-950 flex items-center justify-center text-white">
        <div className="max-w-md">
          <PrivacyConsent provider={provider} onConsent={() => setStep('done')} />
        </div>
      </div>
    )
  }

  return <DoneStep onComplete={onComplete} />
}

function DoneStep({ onComplete }: { onComplete: () => void }) {
  useEffect(() => { onComplete() }, [onComplete])
  return (
    <div className="min-h-screen bg-gray-950 flex items-center justify-center">
      <p className="text-gray-400">Setting up...</p>
    </div>
  )
}
