import { writable } from 'svelte/store'

export const connected = writable(false)

let ws: WebSocket | null = null
let timer: ReturnType<typeof setTimeout> | null = null

export function connectWS(serverUrl: string, token: string): void {
  const wsUrl = serverUrl.replace(/^http/, 'ws') + '/ws?token=' + encodeURIComponent(token)

  function open() {
    if (ws) ws.close()
    ws = new WebSocket(wsUrl)

    ws.onopen = () => {
      connected.set(true)
      if (timer) { clearTimeout(timer); timer = null }
    }

    ws.onclose = () => {
      connected.set(false)
      timer = setTimeout(open, 5000)
    }

    ws.onerror = () => {
      ws?.close()
    }
  }

  open()
}
