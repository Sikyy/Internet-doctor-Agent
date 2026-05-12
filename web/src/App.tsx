import { BrowserRouter, Routes, Route, Link } from 'react-router-dom'
import { useState } from 'react'
import HomePage from './pages/HomePage'
import ChatPage from './pages/ChatPage'
import SettingsPage from './pages/SettingsPage'
import SetupPage from './pages/SetupPage'

export default function App() {
  const [firstRun] = useState(() => !localStorage.getItem('setup_complete'))

  if (firstRun) {
    return <SetupPage onComplete={() => {
      localStorage.setItem('setup_complete', 'true')
      location.reload()
    }} />
  }

  return (
    <BrowserRouter>
      <div className="min-h-screen bg-gray-950 text-white">
        <nav className="border-b border-gray-800 px-6 py-3 flex items-center gap-6">
          <span className="text-lg font-bold">Internet Doctor</span>
          <Link to="/" className="text-gray-400 hover:text-white text-sm">Home</Link>
          <Link to="/chat" className="text-gray-400 hover:text-white text-sm">Chat</Link>
          <Link to="/settings" className="text-gray-400 hover:text-white text-sm">Settings</Link>
        </nav>
        <main className="p-6 max-w-4xl mx-auto">
          <Routes>
            <Route path="/" element={<HomePage />} />
            <Route path="/chat" element={<ChatPage />} />
            <Route path="/settings" element={<SettingsPage />} />
          </Routes>
        </main>
      </div>
    </BrowserRouter>
  )
}
