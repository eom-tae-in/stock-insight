/** Chrome 계열이 설치할 수 있다고 알려 주는 이벤트. TypeScript의 DOM 타입에는 아직 없다. */
type InstallEvent = Event & { prompt(): Promise<unknown> }

export type InstallWay = 'PROMPT' | 'IOS' | null

let waiting: InstallEvent | null = null
const listeners = new Set<() => void>()

function set(event: InstallEvent | null) {
  waiting = event
  listeners.forEach(notify => notify())
}

/** 이벤트는 페이지를 열 때 한 번만 오므로 첫 화면부터 받아 둔다. */
export function watchInstall(): () => void {
  const onReady = (event: Event) => {
    event.preventDefault() // 브라우저가 알아서 띄우는 안내 대신 설정에서 권한다
    set(event as InstallEvent)
  }
  const onInstalled = () => set(null)
  window.addEventListener('beforeinstallprompt', onReady)
  window.addEventListener('appinstalled', onInstalled)
  return () => {
    window.removeEventListener('beforeinstallprompt', onReady)
    window.removeEventListener('appinstalled', onInstalled)
  }
}

export function subscribeInstall(onChange: () => void): () => void {
  listeners.add(onChange)
  return () => listeners.delete(onChange)
}

/** 홈 화면에 더하는 방법. 이미 앱으로 열었거나 더할 수 없는 브라우저면 null이다. */
export function installWay(): InstallWay {
  if (window.matchMedia('(display-mode: standalone)').matches) return null
  if (waiting) return 'PROMPT'
  const { userAgent, maxTouchPoints } = navigator
  // iPad는 자기를 Mac이라고 알린다.
  const ios =
    /iPhone|iPad|iPod/.test(userAgent) ||
    (userAgent.includes('Macintosh') && maxTouchPoints > 1)
  return ios ? 'IOS' : null
}

/** 브라우저의 설치 창을 연다. 창은 이벤트마다 한 번만 열 수 있다. */
export async function install(): Promise<void> {
  const event = waiting
  set(null)
  await event?.prompt()
}
