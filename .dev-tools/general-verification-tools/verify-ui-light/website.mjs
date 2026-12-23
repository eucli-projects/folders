// Deterministic, loopback-only web fixture. Its lifetime and port belong to the isolated session.
import http from 'node:http'
import process from 'node:process'

const port = Number(process.argv[2])
if (!Number.isInteger(port) || port <= 0 || port > 65535) throw new Error('需要隔离会话分配的网页测试端口')
const titles = new Map([['/one', '网页甲 &amp; 收藏'], ['/two', '网页乙'], ['/partial', '图标待补'], ['/form', '表单原名'], ['/cli', 'CLI 页面'], ['/no-icon', '无图标页面']])
const icons = new Map([['/tab.svg', '#237e55'], ['/avatar.svg', '#d66b27'], ['/app.svg', '#436991']])
const pending = new Map()
const released = new Set()
function respond(id, res) {
  if (res.writableEnded || res.destroyed) return
  res.setHeader('Content-Type', 'text/html; charset=utf-8')
  res.end(`<title>进度样本 ${id}</title><link rel="icon" href="/tab.svg">`)
}
let partialVisits = 0
http.createServer((req, res) => {
  const route = new URL(req.url, 'http://127.0.0.1').pathname
  if (route === '/ready') return res.end('ready')
  const gated = /^\/(wait|release)\/([1234])$/.exec(route)
  if (gated) {
    const [, action, id] = gated
    if (action === 'release') {
      released.add(id)
      const list = pending.get(id)
      if (list) {
        pending.delete(id)
        for (const waiting of list) respond(id, waiting)
      }
      return res.end('ok')
    }
    if (released.has(id)) return respond(id, res)
    let list = pending.get(id)
    if (!list) {
      list = new Set()
      pending.set(id, list)
    }
    list.add(res)
    res.on('close', () => list.delete(res))
    return
  }
  if (icons.has(route)) {
    res.setHeader('Content-Type', 'image/svg+xml')
    return res.end(`<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64"><rect width="64" height="64" rx="12" fill="${icons.get(route)}"/></svg>`)
  }
  if (!titles.has(route)) { res.writeHead(404); return res.end() }
  if (route === '/no-icon') {
    res.setHeader('Content-Type', 'text/html; charset=utf-8')
    return res.end(`<!doctype html><html><head><title>${titles.get(route)}</title></head><body>plain</body></html>`)
  }
  const noIcon = route === '/partial' && ++partialVisits === 1
  const links = noIcon ? '' : '<link rel="apple-touch-icon" href="/app.svg"><link rel="icon" href="/tab.svg">'
  res.setHeader('Content-Type', 'text/html; charset=utf-8')
  res.end(`<!doctype html><html><head><title>${titles.get(route)}</title>${links}</head><body><img class="avatar" src="/avatar.svg"></body></html>`)
}).listen(port, '127.0.0.1')
