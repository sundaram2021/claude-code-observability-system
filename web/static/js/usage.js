import { esc, number, short, usd, pct, ms, stats, empty, setupLink, icon } from './ui.js'
import { sessionTable } from './sessions.js'

const palette = ['#c9623e', '#495952', '#dbb481', '#879d98', '#aca599', '#dedad1']
const labels = { sessions: 'Sessions', tools: 'Tools', tokens: 'Tokens', spend: 'Cost' }
const sum = (rows, field) => rows.reduce((n, t) => n + t[field], 0)

function chart(a, metric, hookOnly = false) {
  const values = a[metric]
  const max = Math.max(...values)
  const step = Math.pow(10, Math.floor(Math.log10(max || 1)) - 1)
  const delta = metric === 'spend' ? Math.ceil(max / 4 / step) * step : Math.ceil(max / 4)
  // Keep axis labels short. Tooltips retain the full dollar amount.
  const fmt = metric !== 'spend' ? short : max < 0.01 ? (n) => short(n * 1e6) + 'µ$' : usd
  const tick = (i) =>
    new Date(a.start + i * a.width).toLocaleString(
      'en-GB',
      a.width >= 21600000
        ? { month: 'short', day: 'numeric' }
        : { hour: '2-digit', minute: '2-digit', second: a.width < 60000 ? '2-digit' : undefined },
    )
  return `<section class="usage">
    <div class="heading"><h2>${metric === 'sessions' ? 'Session starts' : 'Activity'}</h2><div class="switch" ${metric === 'sessions' ? 'hidden' : ''} role="group" aria-label="Chart metric">
      ${Object.entries(labels)
        .slice(hookOnly ? 2 : 1)
        .map(([k, v]) => `<button data-metric="${k}" aria-pressed="${metric === k}">${v}</button>`)
        .join('')}
    </div></div>
    ${
      !max
        ? empty('No ' + labels[metric].toLowerCase() + ' recorded', 'Try another metric or time range.')
        : `
    <div class="plot">
      ${[0, 1, 2, 3, 4].map((i) => `<div class="gridline" style="bottom:${25 * i}%"><small>${esc(fmt(i * delta))}</small></div>`).join('')}
      ${values
        .map(
          (
            n,
            i,
          ) => `<div class="bucket" tabindex="0" role="img" aria-label="${tick(i)} · ${esc(metric === 'spend' ? usd(n) : number(n))} ${labels[metric]}">
        <i style="height:${n ? Math.max(0.6, (25 * n) / delta) : 0}%"></i>
        <span class="tip">${tick(i)} – ${tick(i + 1)}<b>${esc(metric === 'spend' ? usd(n) : number(n) + ' ' + labels[metric].toLowerCase())}</b></span>
      </div>`,
        )
        .join('')}
      <div class="ticks">${[0, 1, 2, 3, 4].map((i) => `<small>${tick((i * values.length) / 4)}</small>`).join('')}</div>
    </div>`
    }
  </section>`
}

function tools(rows, total, lifecycle = false) {
  if (lifecycle && !total)
    return (
      '<section><div class="heading"><h2>Session duration</h2></div>' +
      empty('Waiting for session ends') +
      '</section>'
    )
  if (!total)
    return `<section><div class="heading"><h2>Tool usage</h2></div>${empty('No tool traces', 'Calls will appear as Claude uses tools.')}</section>`
  const top = rows.slice(0, 6)
  if (rows.length > 6) top[5] = { name: 'Other', callCount: sum(rows.slice(5), 'callCount') }
  let start = 0
  const stops = top.map(({ callCount }, i) => {
    const from = start
    start += (100 * callCount) / total
    return `${palette[i]} ${from}% ${start}%`
  })
  return `<section><div class="heading"><h2>${lifecycle ? 'Session duration' : 'Tool usage'}</h2><a href="${lifecycle ? '#sessions' : '#analytics'}" aria-label="See details">${icon('arrow')}</a></div>
    <div class="mix">
      <div class="ring" style="background:conic-gradient(${stops.join(',')})"><div><b>${short(total)}</b><small>${lifecycle ? 'sessions' : 'calls'}</small></div></div>
      <div class="legend">${top.map((t, i) => `<div><i style="background:${palette[i]}"></i><span title="${esc(t.name)}">${esc(t.name)}</span><b>${number(t.callCount)}</b></div>`).join('')}</div>
    </div></section>`
}

export function overview(m, rows, metric, range) {
  // Prefer one source for tool counts. Do not add OTLP spans to hook totals.
  const hooks = rows.filter((x) => x.r && (range === 'all' || x.started >= m.activity.start))
  const hookTotal = hooks.reduce((n, x) => n + x.r.Tools, 0)
  const hookOnly = hookTotal > 0 && !m.tools.length
  const breakdown = new Map()
  if (hookOnly)
    for (const { r } of hooks) {
      let unclassified = r.Tools
      for (const [name, n] of Object.entries(r.ToolCounts || {})) {
        breakdown.set(name, (breakdown.get(name) || 0) + n)
        unclassified -= n
      }
      if (unclassified > 0) breakdown.set('Other', (breakdown.get('Other') || 0) + unclassified)
    }
  const records = hookOnly ? [...breakdown].map(([name, callCount]) => ({ name, callCount })) : m.tools
  const failed = hookOnly ? hooks.reduce((n, x) => n + x.r.Failures, 0) : sum(m.tools, 'errorCount')
  const sorted = records.sort((a, b) => b.callCount - a.callCount || a.name.localeCompare(b.name))
  const total = sum(sorted, 'callCount')
  const tokens = m.tokens
  const hasUsage = tokens.totalTokens || m.totalCostUsd
  if (!metric || (metric === 'tools' && hookOnly)) metric = m.tools.length ? 'tools' : 'tokens'
  const cards = stats([
    ['sessions', 'Traced sessions', number(m.totalSessions), number(m.totalTraces) + ' retained turns'],
    [
      'tools',
      hookOnly ? 'Tool calls · hooks' : 'Tool calls',
      number(total),
      number(failed) + ' failed calls',
    ],
    [
      'tokens',
      'Total tokens',
      short(tokens.totalTokens),
      tokens.totalTokens ? pct(m.cacheHitRate) + ' cache hit rate' : 'No usage reported',
    ],
    [
      'cost',
      'Estimated cost',
      m.unpriced && !m.totalCostUsd ? 'Unpriced' : hasUsage ? usd(m.totalCostUsd) : '—',
      m.unpriced
        ? m.unpriced + ' unpriced requests'
        : hasUsage
          ? usd(m.totalCacheSavingsUsd) + ' saved on reads'
          : 'No usage reported',
    ],
  ])
  const latest = `<section><div class="heading"><h2>Recent sessions</h2>
    <a href="#sessions">View all ${icon('arrow')}</a></div>${sessionTable(rows.slice(0, 5))}</section>`
  if (!m.totalTraces && rows.some((x) => x.r?.Started))
    return lifecycle(rows, range, m.activity, sorted, hookTotal) + latest
  if (!m.totalTraces)
    return `<section class="intro">${icon('terminal')}<h2>${rows.length ? 'Waiting for trace data' : 'Connect Claude Code'}</h2>
    <p>${
      rows.length
        ? 'No turns in this time range. If you just installed the plugin, restart Claude Code once to load the log exporter.'
        : 'Run a task with the plugin enabled. This page updates as Claude Code sends telemetry.'
    }</p>${setupLink}</section>${rows.length ? latest : ''}`
  return (
    cards +
    `<div class="charts">${chart(m.activity, metric, hookOnly)}${tools(sorted, total)}</div>` +
    latest
  )
}

function breakdown(title, cols, rows) {
  return `<section><div class="heading"><h2>${title}</h2></div>${
    rows.length
      ? `<div class="scroll"><table><thead><tr>${cols.map((c) => `<th>${c}</th>`).join('')}</tr></thead>
    <tbody>${rows.map((r) => `<tr>${r.map((c) => `<td>${esc(c)}</td>`).join('')}</tr>`).join('')}</tbody></table></div>`
      : empty('No records in this range')
  }</section>`
}
export function analytics(m) {
  const t = m.tokens
  return (
    stats([
      ['time', 'Turn latency', ms(m.p95LatencyMs), 'p95 · ' + ms(m.avgLatencyMs) + ' average'],
      [
        'traces',
        'First token',
        ms(m.avgTtftMs),
        m.avgTokensPerSec ? m.avgTokensPerSec.toFixed(1) + ' tokens / second' : 'Average wait',
      ],
      ['alert', 'Turns with errors', pct(m.errorRate), pct(m.selfCorrectionRate) + ' recovered'],
      [
        'tokens',
        'Cache hit rate',
        t.totalTokens ? pct(m.cacheHitRate) : '—',
        usd(m.totalCacheSavingsUsd) + ' saved on reads',
      ],
    ]) +
    breakdown(
      'Models',
      ['Model', 'Requests', 'Tokens', 'Est. cost'],
      m.models
        .sort((a, b) => b.costUsd - a.costUsd)
        .map((x) => [
          x.model,
          number(x.calls),
          number(x.totalTokens),
          x.unpriced === x.calls ? 'Unpriced' : usd(x.costUsd) + (x.unpriced ? ' (partial)' : ''),
        ]),
    ) +
    breakdown(
      'Tools',
      ['Tool', 'Calls', 'Failures', 'Mean duration'],
      m.tools
        .sort((a, b) => b.callCount - a.callCount)
        .map((x) => [x.name, number(x.callCount), number(x.errorCount), ms(x.avgDurationMs)]),
    ) +
    breakdown(
      'Token usage',
      ['Input', 'Output', 'Cache reads', 'Cache writes', 'Peak context'],
      [
        [
          number(t.inputTokens),
          number(t.outputTokens),
          number(t.cacheReadInputTokens),
          number(t.cacheCreationInputTokens),
          pct(m.avgContextSaturation),
        ],
      ],
    ) +
    `<small>Totals cover retained turns started in the selected range. ${m.unpriced ? m.unpriced + ' requests with unknown prices excluded from cost.' : ''}</small>`
  )
}

// Hooks start immediately, even on a fresh install before OTLP is configured.
function lifecycle(rows, range, a, sorted, hookTotal) {
  const current = rows.filter((x) => x.r?.Started && (range === 'all' || x.started >= a.start))
  if (!current.length)
    return (
      '<section>' +
      empty('No session starts in this range', 'Choose a longer time range.') +
      '</section>'
    )
  const end = a.start + a.width * a.tokens.length
  if (range === 'all') {
    const first = current.reduce((n, x) => Math.min(n, x.started), end)
    a.width = Math.max(1000, Math.ceil((end - first) / 24))
    a.start = end - a.width * 24
  }
  const sessions = a.tokens.map(() => 0)
  const counts = { Ended: 0, Active: 0, Reported: 0 }
  const durations = []
  let calls = 0,
    failures = 0
  for (const x of current) {
    const bucket = Math.min(sessions.length - 1, Math.floor((x.started - a.start) / a.width))
    sessions[bucket]++
    counts[x.r.Ended ? 'Ended' : x.r.Finished ? 'Reported' : 'Active']++
    if (x.duration != null) durations.push(x.duration)
    calls += x.r.Tools
    failures += x.r.Failures
  }
  const cuts = [25, 50, 100, 250, Infinity]
  const groups = ['< 25 ms', '25–50 ms', '50–100 ms', '100–250 ms', '≥ 250 ms'].map((name) => ({
    name,
    callCount: 0,
  }))
  for (const d of durations) groups[cuts.findIndex((n) => d < n)].callCount++
  durations.sort((a, b) => a - b)
  return (
    stats([
      ['sessions', 'Sessions', number(current.length), number(counts.Active) + ' active'],
      ['check', 'Ended', number(counts.Ended), 'Session end hooks'],
      ['time', 'Median duration', ms(durations[Math.ceil(durations.length / 2) - 1]), 'Start to end'],
      calls
        ? ['tools', 'Tool calls', number(calls), number(failures) + ' failed calls']
        : [
            'analytics',
            'P95 duration',
            ms(durations[Math.ceil(durations.length * 0.95) - 1]),
            'Start to end',
          ],
    ]) +
    `<div class="charts">${chart({ ...a, sessions }, 'sessions')}${hookTotal ? tools(sorted, hookTotal) : tools(groups, durations.length, true)}</div>
    <small class="hint">${icon('traces')} Showing hook reports. Token and cost estimates appear when Claude Code sends usage logs. <a href="#setup">Setup guide</a></small>`
  )
}
