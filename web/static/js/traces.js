import {
  api,
  esc,
  url,
  number,
  usd,
  estimated,
  pct,
  ms,
  time,
  id,
  tag,
  stats,
  empty,
  setupLink,
  pager,
  icon,
  next,
} from './ui.js'

const status = (s) =>
  s === 'ERROR' ? tag('Error', 'rust') : s === 'SUCCESS' ? tag('Success', 'green') : tag(s || 'Unknown')

export async function traces(key, f, signal) {
  const params = new URLSearchParams({ compact: 1, limit: 15, ...f, sessionId: key })
  const { data: rows, total = 0 } = await api('traces?' + params, { signal })
  const selected = key || f.focus || f.search || f.status
  return `${key ? `<div class="toolbar"><a class="btn" href="#session/${url(key)}">${icon('back')} Session ${id(key)}</a><a href="#traces">All traces</a></div>` : ''}
    <section><div class="heading"><h2>${number(total)} ${total === 1 ? 'turn' : 'turns'}</h2>
      <a download href="/api/v1/traces/export?${esc(new URLSearchParams({ sessionId: key, search: f.search, status: f.status, focus: f.focus }))}">${icon('export')} Export matches</a></div>
    ${
      rows?.length
        ? `<table><thead><tr><th>Turn</th><th class="wide">Session</th><th>Status</th><th>Duration</th>
      <th class="wide">Tools</th><th class="wide">Tokens</th><th class="wide">Est. cost</th><th></th></tr></thead><tbody>
      ${rows
        .map(
          (
            t,
          ) => `<tr><td><a href="#trace/${url(t.ID)}"><span class="clip">${esc(t.Model || t.Name || t.ID)}<small>${time(t.At)}</small></span></a></td>
        <td class="wide">${id(t.Session)}</td><td>${status(t.Status)}</td><td>${ms(t.Duration)}</td>
        <td class="wide">${number(t.Tools)}</td><td class="wide">${number(t.Tokens)}</td><td class="wide">${esc(estimated(t.Cost, t.Unpriced))}</td><td>${next}</td></tr>`,
        )
        .join('')}
    </tbody></table>`
        : selected
          ? empty('No matching turns', 'Adjust the filters or wait for new traces.')
          : empty(
              'Waiting for Claude Code logs',
              'Restart Claude Code once after installation to load the log exporter.',
              setupLink,
            )
    }
    ${pager(f.offset, total, 15)}</section>
    ${!selected && total ? '<button id="clear" class="quiet">Clear stored traces</button>' : ''}`
}

function spanRow(s, start, span) {
  const offset = Math.min(100, Math.max(0, ((Date.parse(s.startTime) - start) * 100) / span))
  const width = Math.min(100 - offset, Math.max(0, ((s.durationMs || 0) * 100) / span))
  const details = [
    ['Input tokens', s.tokens.inputTokens],
    ['Output tokens', s.tokens.outputTokens],
    ['Cache reads', s.tokens.cacheReadInputTokens],
    ['Cache writes', s.tokens.cacheCreationInputTokens],
    ['First token', s.ttftMs && ms(s.ttftMs)],
    ['Tokens / second', s.tokensPerSec?.toFixed(1)],
    ['Estimated cost', s.costUsd || s.priced ? usd(s.costUsd) : s.tokens.totalTokens && 'Unpriced'],
    ['Speed', s.speed],
    ['Inference', s.usInference && 'US only'],
    [
      'Cost source',
      {
        cost_usd: 'Claude Code (USD)',
        cost_usd_micros: 'Claude Code (microdollars)',
        model_rates: 'Model rates',
      }[s.costSource],
    ],
    ['Agent', s.agentId],
    ['Exit code', s.tool?.exitCode],
  ].filter(([, v]) => v)
  return `<details data-id="${esc(s.id)}"><summary>${next}
    <span class="clip">${esc(s.tool?.name || s.model || s.name || s.kind)}</span>
    <span class="track"><i class="${s.status === 'ERROR' ? 'fail' : s.tool ? 'tool' : ''}" style="left:${offset}%;width:${width}%"></i></span>
    <code>${ms(s.durationMs)}</code></summary>
    <div class="body">${status(s.status)} ${esc(s.kind)}
      ${details.map(([k, v]) => `<div class="line"><span>${k}</span><b>${esc(v)}</b></div>`).join('')}
      ${[s.errorMsg, s.tool?.input, s.tool?.output]
        .filter(Boolean)
        .map((v) => `<pre>${esc(v)}</pre>`)
        .join('')}
      <details><summary>Span JSON</summary><pre>${esc(JSON.stringify(s, (k, v) => (k === 'children' ? undefined : v), 2))}</pre></details>
    </div></details>`
}
export async function trace(key, signal) {
  const { data: t } = await api('traces/' + encodeURIComponent(key), { signal })
  const spans = (t.spans || []).sort((a, b) => Date.parse(a.startTime) - Date.parse(b.startTime))
  const start = Date.parse(t.startTime)
  return `<div class="toolbar">${status(t.status)}<code class="long">${esc(t.id)}</code>
      ${t.sessionId ? `<a href="#traces/${url(t.sessionId)}" class="btn">All session traces</a>` : ''}</div>
    ${stats([
      ['time', 'Turn duration', ms(t.durationMs), time(start)],
      ['tools', 'Tool calls', number(t.toolCount), ms(t.toolDurationMs) + ' total'],
      [
        'tokens',
        'Tokens',
        number(t.totalTokens.totalTokens),
        pct(t.contextSaturationPct) + ' peak context',
      ],
      ['cost', 'Estimated cost', estimated(t.totalCost, t.unpriced), usd(t.cacheSavingsUsd) + ' saved on reads'],
    ])}
    ${t.userPrompt || t.userOutput ? `<section class="body"><h2>Captured content</h2><pre>${esc(t.userPrompt)}</pre><pre>${esc(t.userOutput)}</pre></section>` : ''}
    <section class="timeline"><div class="heading"><h2>Timeline</h2><small>${spans.length} spans</small></div>
      ${spans.map((s) => spanRow(s, start, Math.max(1, t.durationMs))).join('')}</section>
    <section class="body"><h2>Evaluation</h2>
      ${(t.scores || []).map((s) => `<p>${esc(s.name)} · ${esc(s.value)} ${esc(s.comment)}</p>`).join('')}
      <form id="score" class="toolbar">
        <input required name="name" placeholder="Metric" aria-label="Metric" maxlength="60">
        <input required name="value" type="number" step=".01" min="0" max="1" placeholder="0 – 1" aria-label="Score">
        <input name="comment" maxlength="500" placeholder="Optional note" aria-label="Note">
        <button class="primary">Save score</button>
      </form></section>`
}
