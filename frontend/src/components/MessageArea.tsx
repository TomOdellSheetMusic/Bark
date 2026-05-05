import { useEffect, useRef } from 'react'
import type { ChatMessageData } from '../App'
import './MessageArea.css'

// Deterministic colour from nickname
function nameColor(name: string): string {
  const COLORS = [
    '#f23f43','#f0b232','#23a55a','#00a8fc',
    '#5865f2','#eb459e','#57f287','#fee75c',
  ]
  let hash = 0
  for (let i = 0; i < name.length; i++) hash = name.charCodeAt(i) + ((hash << 5) - hash)
  return COLORS[Math.abs(hash) % COLORS.length]
}

interface Props {
  messages: ChatMessageData[]
}

export default function MessageArea({ messages }: Props) {
  const bottomRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: 'smooth' })
  }, [messages])

  let lastAuthor = ''
  let lastTimestamp = ''

  return (
    <div className="message-area">
      {messages.map((msg, i) => {
        const isSameAuthor = msg.from === lastAuthor && msg.timestamp === lastTimestamp && !msg.isSystem
        if (!msg.isSystem) {
          lastAuthor = msg.from
          lastTimestamp = msg.timestamp
        }
        return (
          <div key={i} className={`message-row${isSameAuthor ? ' compact' : ''}`}>
            {!isSameAuthor && !msg.isSystem && (
              <div className="message-header">
                <span className="message-author" style={{ color: nameColor(msg.from) }}>
                  {msg.from}
                </span>
                <span className="message-time">{msg.timestamp}</span>
              </div>
            )}
            <div className={`message-text${msg.isSystem ? ' system' : ''}`}>
              {msg.text}
            </div>
          </div>
        )
      })}
      <div ref={bottomRef} />
    </div>
  )
}
