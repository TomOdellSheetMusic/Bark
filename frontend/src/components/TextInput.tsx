import { useState, useRef } from 'react'
import './TextInput.css'

interface Props {
  onSend: (msg: string) => void
  micOn: boolean
  onToggleMic: () => void
}

export default function TextInput({ onSend, micOn, onToggleMic }: Props) {
  const [value, setValue] = useState('')
  const inputRef = useRef<HTMLInputElement>(null)

  const submit = () => {
    const msg = value.trim()
    if (!msg) return
    onSend(msg)
    setValue('')
  }

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault()
      submit()
    }
  }

  return (
    <div className="text-input-bar">
      <button
        className={`mic-button${micOn ? ' active' : ''}`}
        onClick={onToggleMic}
        title={micOn ? 'Mute microphone' : 'Unmute microphone'}
        aria-label={micOn ? 'Mute microphone' : 'Unmute microphone'}
      >
        {micOn ? '🎤' : '🔇'}
      </button>
      <input
        ref={inputRef}
        className="message-input"
        type="text"
        placeholder="Message #general"
        maxLength={127}
        value={value}
        onChange={e => setValue(e.target.value)}
        onKeyDown={onKeyDown}
        autoComplete="off"
        spellCheck={false}
      />
      <button className="send-button" onClick={submit} disabled={!value.trim()} aria-label="Send">
        ➤
      </button>
    </div>
  )
}
