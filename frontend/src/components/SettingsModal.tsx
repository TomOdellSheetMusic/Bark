import { useState, useEffect } from 'react'
import { Go } from '../wails'
import './SettingsModal.css'

interface Props {
  onClose: () => void
}

interface AppConfig {
  NumChannels: number
  BitDepth: number
  SampleRate: number
  ToggleKey: number
  HoldKey: number
  NoiseGateThreshold: number
  TargetDelayMs: number
  TransmitIntervalMs: number
  Nickname: string
  DefaultChannelName: string
  ServerAddress: string
  ServerPort: string
}

export default function SettingsModal({ onClose }: Props) {
  const [cfg, setCfg] = useState<AppConfig | null>(null)

  useEffect(() => {
    Go.GetConfig().then((c: AppConfig) => setCfg(c)).catch(console.error)
  }, [])

  return (
    <div className="modal-overlay" onClick={e => { if (e.target === e.currentTarget) onClose() }}>
      <div className="modal-box" role="dialog" aria-modal="true" aria-label="Settings">
        <div className="modal-header">
          <span>Settings</span>
          <button className="modal-close" onClick={onClose} aria-label="Close settings">✕</button>
        </div>
        <div className="modal-body">
          {cfg == null ? (
            <p className="loading">Loading…</p>
          ) : (
            <div className="settings-grid">
              <Row label="Nickname"       value={cfg.Nickname} />
              <Row label="Server"         value={`${cfg.ServerAddress}:${cfg.ServerPort}`} />
              <Row label="Sample Rate"    value={`${cfg.SampleRate} Hz`} />
              <Row label="Bit Depth"      value={`${cfg.BitDepth}-bit`} />
              <Row label="Channels"       value={cfg.NumChannels === 1 ? 'Mono' : 'Stereo'} />
              <Row label="Target Delay"   value={`${cfg.TargetDelayMs} ms`} />
              <Row label="Noise Gate"     value={cfg.NoiseGateThreshold === 0 ? 'Off' : String(cfg.NoiseGateThreshold)} />
              <Row label="Toggle Key"     value={`VK ${cfg.ToggleKey}`} />
              <Row label="Hold Key"       value={`VK ${cfg.HoldKey}`} />
            </div>
          )}
          <button className="open-cfg-btn" onClick={() => Go.OpenConfig()}>
            Open config file in editor
          </button>
        </div>
      </div>
    </div>
  )
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <>
      <span className="settings-label">{label}</span>
      <span className="settings-value">{value}</span>
    </>
  )
}
