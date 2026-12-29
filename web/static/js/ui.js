// Keep telemetry as text, including inside attributes and deep links.
export const esc = (value) =>
  String(value ?? '').replace(
    /[&<>"']/g,
    (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c],
  )
export const url = (value) => esc(encodeURIComponent(value))
export const number = (n) => (n == null ? '—' : n.toLocaleString('en-US'))
export const short = (n) =>
  n == null ? '—' : n.toLocaleString('en-US', { notation: 'compact', maximumFractionDigits: 1 })
export const usd = (n) =>
  n == null
    ? '—'
    : n > 0 && n < 1e-9
      ? '<$0.000000001'
      : '$' +
        n.toLocaleString('en-US', {
          minimumFractionDigits: 2,
          maximumFractionDigits: n < 0.01 ? 9 : n < 0.1 ? 4 : 2,
        })
export const estimated = (n, unpriced) =>
  unpriced ? (n ? usd(n) + ' (partial)' : 'Unpriced') : usd(n)
export const pct = (n) => (n == null ? '—' : n.toFixed(1) + '%')
export const ms = (n) =>
  !n ? '—' : n >= 1000 ? (n / 1000).toFixed(2) + ' s' : Number(n.toFixed(2)) + ' ms'
export const time = (at) =>
  new Date(at).toLocaleString('en-US', {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  })
export const tag = (label, kind = '') => `<span class="tag ${kind}">${esc(label)}</span>`
export const id = (key) => `<code title="${esc(key)}">${esc(key?.slice(0, 10)) || '—'}</code>`

const icons = {
  overview: 'M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z',
  sessions: 'M6 3h12M4 7h16M3 11h18v10H3z',
  traces: 'M5 5v12q0 2 2 2h4M5 10h6M11 7h10v6H11zM11 16h7v6h-7z',
  analytics: 'M4 20V9m5 11V4m6 16v-7m5 7V7',
  learning: 'M3 5q4-2 9 1 5-3 9-1v14q-4-2-9 1-5-3-9-1zM12 6v14',
  setup: 'M9 9a3 3 0 116 0c0 3-3 3-3 5m0 3h.01M22 12a10 10 0 11-20 0 10 10 0 0120 0',
  export: 'M12 3v12m-5-5 5 5 5-5M4 15v5h16v-5',
  tools: 'M4 4l5 5m-1 1 2-2 10 10-2 2zM4 4l2 1-1 1zM14 9l1-4 5-2-2 4 3 3-4 1M10 14l-6 6',
  tokens: 'M2 7l10-5 10 5-10 5zM2 12l10 5 10-5M2 17l10 5 10-5',
  cost: 'M15 8c-6-3-9 3-3 4s3 7-3 4m3-11v14M22 12a10 10 0 11-20 0 10 10 0 0120 0',
  time: 'M12 6v6l4 2M22 12a10 10 0 11-20 0 10 10 0 0120 0',
  arrow: 'M5 12h14m-6-6 6 6-6 6',
  right: 'M9 6l6 6-6 6',
  back: 'M19 12H5m6-6-6 6 6 6',
  copy: 'M8 8h12v13H8zM4 16V3h12',
  calendar: 'M3 5h18v16H3zM3 10h18M7 3v4M17 3v4',
  search: 'M17 10a7 7 0 11-14 0 7 7 0 0114 0m-2 5 6 6',
  alert: 'M12 8v5m0 3h.01M12 2l10 18H2z',
  check: 'M5 12l5 5 9-10',
  terminal: 'M3 4h18v16H3zM7 9l3 3-3 3m6 0h4',
}
export const icon = (name) =>
  `<svg aria-hidden="true" width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="${icons[name]}"/></svg>`
export const options = (items, selected) =>
  Object.entries(items)
    .map(
      ([key, name]) =>
        `<option value="${esc(key)}" ${key === selected ? 'selected' : ''}>${esc(name)}</option>`,
    )
    .join('')
export const empty = (title, detail = '', link = '') =>
  `<div class="empty"><h3>${esc(title)}</h3><p>${esc(detail)}</p>${link}</div>`
export const stats = (rows) =>
  `<div class="stats">${rows
    .map(
      ([symbol, label, value, detail]) =>
        `<section><div class="label">${icon(symbol)}${label}</div><strong${String(value).length > 9 ? ' class="long-value"' : ''}>${esc(value)}</strong><small>${esc(detail)}</small></section>`,
    )
    .join('')}</div>`
export const command = (text) =>
  `<div class="command"><code>${esc(text)}</code><button data-copy aria-label="Copy command">${icon('copy')}</button></div>`
export const next = icon('right')
export const setupLink = `<a class="btn" href="#setup">Setup guide ${icon('arrow')}</a>`
export function pager(offset, total, size) {
  if (total <= size && !offset) return ''
  return `<footer>${number(Math.min(total, offset + 1))}–${number(Math.min(total, offset + size))} of ${number(total)}
    <button data-offset="${Math.max(0, offset - size)}" ${!offset ? 'disabled' : ''}>Previous</button>
    <button data-offset="${offset + size}" ${offset + size >= total ? 'disabled' : ''}>Next</button></footer>`
}
export async function api(path, config) {
  const res = await fetch('/api/v1/' + path, config)
  const body = await res.json()
  if (!res.ok) throw Error(body.error || 'Request failed')
  return body
}
let timeout
export function notify(text) {
  const node = document.querySelector('#notice')
  node.textContent = text
  clearTimeout(timeout)
  timeout = setTimeout(() => (node.textContent = ''), 3000)
}
