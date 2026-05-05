import { useState, useEffect, useRef } from 'react'
import Sidebar from './components/Sidebar'
import MessageArea from './components/MessageArea'
import UserList from './components/UserList'
import TextInput from './components/TextInput'
import SettingsModal from './components/SettingsModal'
import wailsRuntime, { Go } from './wails'
import './App.css'

export interface ChatMessageData {
  from: string
  text: string
  timestamp: string
  isSystem: boolean
}

export interface UserInfo {
  index: number
  name: string
  speaking: boolean
}

export default function App() {
  const [messages, setMessages] = useState<ChatMessageData[]>([])
  const [users, setUsers]       = useState<UserInfo[]>([])
  const [micOn, setMicOn]       = useState(false)
  const [settingsOpen, setSettingsOpen] = useState(false)
  const [currentChannel, setCurrentChannel] = useState('General')

  // Wails event listeners
  useEffect(() => {
    const offChat = wailsRuntime.EventsOn('chatMessage', (msg: ChatMessageData) => {
      setMessages(prev => [...prev, msg])
    })
    const offUserUpdate = wailsRuntime.EventsOn('userUpdate', (user: UserInfo) => {
      setUsers(prev => {
        const next = prev.filter(u => u.index !== user.index)
        return [...next, user].sort((a, b) => a.index - b.index)
      })
    })
    const offUserLeft = wailsRuntime.EventsOn('userLeft', (index: number) => {
      setUsers(prev => prev.filter(u => u.index !== index))
    })
    const offSpeaking = wailsRuntime.EventsOn('speakingUpdate', (data: { index: number; speaking: boolean }) => {
      setUsers(prev => prev.map(u => u.index === data.index ? { ...u, speaking: data.speaking } : u))
    })

    // Load initial user list
    Go.GetUsers().then((list: UserInfo[]) => setUsers(list)).catch(() => {})

    return () => {
      offChat?.()
      offUserUpdate?.()
      offUserLeft?.()
      offSpeaking?.()
    }
  }, [])

  const handleSend = (text: string) => {
    Go.SendMessage(text).catch(console.error)
  }

  const handleToggleMic = () => {
    Go.ToggleMic().then((state: boolean) => setMicOn(state)).catch(console.error)
  }

  return (
    <div className="app-layout">
      <Sidebar currentChannel={currentChannel} onSelectChannel={setCurrentChannel} />

      <div className="main-area">
        <div className="topbar">
          <span className="channel-name"># {currentChannel}</span>
          <button className="settings-btn" onClick={() => setSettingsOpen(true)} title="Settings">⚙</button>
        </div>

        <div className="content">
          <MessageArea messages={messages} />
          <UserList users={users} />
        </div>

        <TextInput onSend={handleSend} micOn={micOn} onToggleMic={handleToggleMic} />
      </div>

      {settingsOpen && <SettingsModal onClose={() => setSettingsOpen(false)} />}
    </div>
  )
}
