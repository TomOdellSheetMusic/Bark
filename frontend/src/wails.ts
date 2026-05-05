/**
 * Wails runtime shim – used during `npm run dev` outside of Wails context.
 * In a real Wails build this file is replaced by the generated runtime.
 */

// eslint-disable-next-line @typescript-eslint/no-explicit-any
const wailsRuntime: any = (window as any).runtime ?? {
  EventsOn: (_event: string, _cb: (...args: unknown[]) => void) => () => {},
  EventsOff: (_event: string) => {},
}

export default wailsRuntime

// Wails-bound Go methods (auto-generated in real build; stubs here for dev)
// eslint-disable-next-line @typescript-eslint/no-explicit-any
const goMethods: any = (window as any).go?.main?.App ?? {
  SendMessage: async (_msg: string) => {},
  GetUsers: async () => [],
  SetVolume: async (_name: string, _vol: number) => {},
  OpenConfig: async () => {},
  GetConfig: async () => null,
  ToggleMic: async () => false,
}

export const Go = goMethods
