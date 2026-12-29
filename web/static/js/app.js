import { api, icon, options, command, empty, notify } from './ui.js'
import { sessions, listSessions, learning, report } from './sessions.js'
import { overview, analytics } from './usage.js'
import { traces, trace } from './traces.js'

const $ = (selector) => document.querySelector(selector)
const pages = {
  overview: 'Overview',
  sessions: 'Sessions',
  traces: 'Traces',
  analytics: 'Analytics',
  learning: 'Learning',
  setup: 'Setup guide',
}
const details = { session: 'Sessions', trace: 'Traces' }
const names = { session: 'Session report', trace: 'Trace details' }
const view = $('#view')
const formats = {}
const filters = { offset: 0, focus: '', search: '', status: '' }
let page,
  key,
  controller,
  range = 'all',
  metric,
  debounce,
  pending,
  busy = false,
  queued = false
$('nav').innerHTML = Object.entries(pages)
  .map(([k, v]) => `<a href="#${k}">${icon(k)}${v}</a>`)
  .join('')

function setup({ companion }) {
  const cli = companion ? 'claude-observe' : 'observe'
  const installation = companion
    ? `<p>The directory plugin uses the local collector on your PATH. Check it in Bash or Git Bash before starting Claude Code.</p>
       ${command('type -P claude-observe')}
       <p>Keep only one copy of the plugin enabled. Start Claude Code from the project you want to observe.</p>
       ${command('claude')}`
    : `<p>For a local checkout, save the plugin path and add its commands to this Bash session.</p>
       ${command('export OBSERVER="$PWD" PATH="$PWD/bin:$PATH"')}
       <p>Switch to the project you want to observe and launch Claude Code. Skip this flag if the marketplace plugin is enabled.</p>
       ${command('claude --plugin-dir "$OBSERVER"')}`
  return `<section class="guide body"><h2>Connect a project</h2>
    ${installation}
    <p>Restart Claude Code once to load telemetry settings. Run a task. Hooks produce session reports, and the log exporter supplies traces, tokens and costs.</p>
    <h2>Missing usage data?</h2><p>Check the collector in your terminal. With an existing exporter, route Claude Code OTLP JSON logs to <code>${location.origin}/v1/logs</code>.</p>
    ${command(cli + ' status')}
    <h2>Local storage</h2><p>The collector strips prompt and tool content by default. To keep this dashboard available after Claude Code exits, start the collector before your next session.</p>
    ${command(cli + ' start')}</section>`
}

function route() {
  clearTimeout(debounce)
  const [name, arg = ''] = location.hash.slice(1).split('/')
  page = Object.hasOwn(pages, name) || Object.hasOwn(names, name) ? name : 'overview'
  try {
    key = decodeURIComponent(arg)
  } catch {
    key = ''
  }
  Object.assign(filters, { offset: 0, focus: '', search: '', status: '' })
  const title = pages[page] || names[page]
  document.title = title + ' · Claude Code Observability'
  for (const a of document.querySelectorAll('nav a')) {
    if (a.hash === '#' + (details[page]?.toLowerCase() || page)) a.setAttribute('aria-current', 'page')
    else a.removeAttribute('aria-current')
  }
  const ranged = page === 'overview' || page === 'analytics'
  $('header').innerHTML =
    `<h1>${details[page] ? `<a aria-label="Back to ${details[page]}" href="#${details[page].toLowerCase()}">${icon('back')}</a>` : ''}${title}</h1>
    ${
      ranged
        ? `<div class="toolbar"><label class="range">${icon('calendar')}<select aria-label="Time range" id="range">${options({ '24h': 'Last 24 hours', '7d': 'Last 7 days', all: 'All history' }, range)}</select></label>
    <a class="btn" href="/api/v1/traces/export" download title="Export all retained traces">${icon('export')} Export traces</a></div>`
        : ''
    }`
  const traceList = page === 'traces'
  $('#controls').innerHTML =
    traceList || page === 'sessions'
      ? `<div class="toolbar">
    <label class="search">${icon('search')}<input type="search" aria-label="Search" placeholder="${traceList ? 'Search turns or sessions' : 'Search sessions or projects'}"></label>
    ${traceList ? `<select id="status" aria-label="Status">${options({ '': 'All statuses', SUCCESS: 'Success', ERROR: 'Error' })}</select>` : ''}
    <select id="focus" aria-label="Filter">${options(
      traceList
        ? { '': 'All turns', tools: 'With tools', slow: '3 s or longer', cache: 'High cache use' }
        : { '': 'All sessions', active: 'Active', errors: 'Tool failures', issues: 'With findings' },
    )}</select></div>`
      : ''
  view.replaceChildren()
  window.scrollTo(0, 0)
  refresh()
}

async function render(signal) {
  const metrics = async () => (await api('metrics?window=' + range, { signal })).data
  switch (page) {
    case 'setup':
      return setup(await api('coach', { signal }))
    case 'analytics':
      return analytics(await metrics())
    case 'traces':
      return traces(key, filters, signal)
    case 'trace':
      return trace(key, signal)
    case 'sessions':
      return listSessions(await sessions(signal), filters)
    case 'session':
      return report(await sessions(signal), key)
    case 'learning':
      return learning(await api('coach', { signal }), key, formats)
    case 'overview': {
      const [m, v] = await Promise.all([metrics(), sessions(signal)])
      return overview(m, v.rows, metric, range)
    }
  }
}

async function refresh(live = false) {
  if (
    live &&
    (busy ||
      document.hidden ||
      view.querySelector('form:focus-within,select:focus,form input:valid:not(:placeholder-shown)'))
  ) {
    queued = true
    return
  }
  queued = false
  clearTimeout(pending)
  pending = 0
  controller?.abort()
  controller = new AbortController()
  const { signal } = controller
  busy = true
  try {
    const html = await render(signal)
    if (signal.aborted) return
    const open = new Set([...view.querySelectorAll('details[open][data-id]')].map((d) => d.dataset.id))
    const previous = view.querySelector('form')
    view.innerHTML = html
    if (previous && view.querySelector('form')) view.querySelector('form').replaceWith(previous)
    for (const d of view.querySelectorAll('details[data-id]')) d.open = open.has(d.dataset.id)
  } catch (e) {
    if (signal.aborted) return
    if (live && view.children.length) notify(e.message)
    else
      view.innerHTML = empty(
        'Could not load this view',
        e.message,
        '<button id="retry">Try again</button>',
      )
  } finally {
    if (!signal.aborted) {
      busy = false
      if (queued) schedule()
    }
  }
}

document.addEventListener('change', ({ target: t }) => {
  if (t.id === 'range') range = t.value
  else if (t.id === 'project') {
    location.hash = 'learning/' + encodeURIComponent(t.value)
    return
  } else if (t.dataset.format) formats[t.dataset.format] = t.value
  else if (['status', 'focus'].includes(t.id)) {
    filters[t.id] = t.value
    filters.offset = 0
  } else return
  refresh()
})
document.addEventListener('input', ({ target: t }) => {
  if (t.type !== 'search') return
  filters.search = t.value
  filters.offset = 0
  clearTimeout(debounce)
  debounce = setTimeout(refresh, 160)
})
view.addEventListener('click', async (e) => {
  const button = e.target.closest('button')
  if (!button || button.form) return
  try {
    if (button.hasAttribute('data-copy')) {
      await navigator.clipboard.writeText(button.previousElementSibling.textContent)
      return notify('Command copied')
    }
    if (button.id === 'clear') {
      if (!confirm('Remove all retained traces? Session reports and project changes will remain.'))
        return
      await api('traces', { method: 'DELETE' })
      notify('Stored traces cleared')
    }
    if (button.dataset.metric) metric = button.dataset.metric
    if (button.dataset.offset) {
      filters.offset = Number(button.dataset.offset)
      window.scrollTo(0, 0)
    }
    refresh()
  } catch (e) {
    notify(e.message)
  }
})
view.addEventListener('submit', async (e) => {
  e.preventDefault()
  const form = e.target
  const data = Object.fromEntries(new FormData(form))
  try {
    await api('scores', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ...data, value: Number(data.value), traceId: key }),
    })
    form.reset()
    notify('Evaluation saved')
    refresh()
  } catch (e) {
    notify(e.message)
  }
})

function schedule() {
  if (page === 'setup' || pending) return
  pending = setTimeout(() => {
    pending = 0
    refresh(true)
  }, 750)
}
const stream = new EventSource('/api/v1/live')
function connection(ok) {
  $('.connection').classList.toggle('live', ok)
  $('.connection span').textContent = ok ? 'Collector online' : 'Reconnecting…'
}
stream.onerror = () => connection(false)
let firstConnection = true
stream.addEventListener('connected', () => {
  connection(true)
  if (!firstConnection) schedule()
  firstConnection = false
})
stream.addEventListener('TRACE_CREATED', schedule)
stream.addEventListener('SESSION_ALERT', () => {
  if (!['analytics', 'trace', 'traces'].includes(page)) schedule()
})
document.addEventListener('visibilitychange', () => {
  if (!document.hidden && queued) schedule()
})
view.addEventListener('focusout', () => {
  if (queued) schedule()
})
window.addEventListener('hashchange', route)
$('.skip').onclick = (e) => {
  e.preventDefault()
  $('#content').focus()
}
route()
