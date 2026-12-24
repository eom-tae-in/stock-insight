// 인터넷이 끊겼을 때 안내 화면만 보여 준다. 사용자의 데이터와 화면은 저장하지 않는다.
// offline.html을 바꾸면 이름의 숫자를 올린다.
const CACHE = 'offline-1'
const PAGE = '/offline.html'

self.addEventListener('install', event => {
  event.waitUntil(
    caches
      .open(CACHE)
      .then(cache => cache.add(new Request(PAGE, { cache: 'reload' })))
      .then(() => self.skipWaiting())
  )
})

self.addEventListener('activate', event => {
  event.waitUntil(
    caches
      .keys()
      .then(names =>
        Promise.all(
          names.filter(name => name !== CACHE).map(name => caches.delete(name))
        )
      )
      .then(() => self.clients.claim())
  )
})

self.addEventListener('fetch', event => {
  if (event.request.mode !== 'navigate') return
  event.respondWith(
    fetch(event.request).catch(async error => {
      const page = await caches.match(PAGE)
      if (page) return page
      throw error
    })
  )
})
