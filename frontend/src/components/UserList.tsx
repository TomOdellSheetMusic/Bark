import type { UserInfo } from '../App'
import './UserList.css'

interface Props {
  users: UserInfo[]
}

export default function UserList({ users }: Props) {
  const online = users.filter(u => u.index >= 0)

  return (
    <div className="user-list">
      <div className="user-list-header">MEMBERS — {online.length}</div>
      {online.map(user => (
        <div key={user.index} className={`user-item${user.speaking ? ' speaking' : ''}`}>
          <div className="user-avatar" aria-hidden="true">
            {user.name[0]?.toUpperCase() ?? '?'}
          </div>
          <div className="user-details">
            <span className="user-name">{user.name}</span>
            {user.index === 0 && <span className="user-badge">You</span>}
          </div>
          {user.speaking && (
            <span className="speaking-indicator" title="Speaking">
              🎤
            </span>
          )}
        </div>
      ))}
    </div>
  )
}
