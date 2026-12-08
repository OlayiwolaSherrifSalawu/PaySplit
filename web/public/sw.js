// PaySplit service worker: shows web push notices (FR-24). It does nothing
// else: no caching, no offline mode.
self.addEventListener('push', (event) => {
  let data = { title: 'PaySplit', body: '', url: '/' }
  try {
    data = { ...data, ...event.data.json() }
  } catch {
    // not JSON: show the default title
  }
  event.waitUntil(self.registration.showNotification(data.title, { body: data.body, data: { url: data.url }, icon: '/favicon.svg' }))
})

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  // Only ever open a path in this app, whatever the message said.
  const path = typeof event.notification.data?.url === 'string' && event.notification.data.url.startsWith('/') && !event.notification.data.url.startsWith('//')
    ? event.notification.data.url : '/'
  event.waitUntil(self.clients.openWindow(path))
})
