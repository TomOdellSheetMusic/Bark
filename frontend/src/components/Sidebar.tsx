import './Sidebar.css'

interface Props {
  currentChannel: string
  onSelectChannel: (ch: string) => void
}

const CHANNELS = ['General']

export default function Sidebar({ currentChannel, onSelectChannel }: Props) {
  return (
    <div className="sidebar">
      <div className="sidebar-server-header">
        <span className="server-name">CatseMeow</span>
      </div>
      <div className="sidebar-channels">
        <div className="channel-category">VOICE CHANNELS</div>
        {CHANNELS.map(ch => (
          <button
            key={ch}
            className={`channel-item${currentChannel === ch ? ' active' : ''}`}
            onClick={() => onSelectChannel(ch)}
          >
            <span className="channel-hash">#</span>
            {ch}
          </button>
        ))}
      </div>
    </div>
  )
}
