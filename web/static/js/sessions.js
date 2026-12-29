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
  command,
  empty,
  setupLink,
  pager,
  icon,
  next,
  options,
} from './ui.js'

export async function sessions(signal) {
  const [view, list] = await Promise.all([
    api('coach', { signal }),
    api('sessions?limit=10000', { signal }),
  ])
  const reports = new Map((view.Reports || []).map((r) => [r.Session, r]))
  const traces = new Map((list.data || []).map((t) => [t.id, t]))
  const keys = new Set([...reports.keys(), ...traces.keys()])
  view.rows = [...keys]
    .map((key) => {
      const r = reports.get(key),
        t = traces.get(key)
      const at = r ? r.Updated / 1000 : Date.parse(t.updatedAt)
      const started = r?.Started ? r.Started / 1000 : t ? Date.parse(t.createdAt) : null
      return {
        key,
        r,
        t,
        at,
        started,
        tokens: r?.Tokens || t?.totalTokens,
        cost: r?.Tokens ? r.Cost : r?.Cost || t?.totalCost,
        unpriced: r?.Tokens ? r.Unknown : t?.unpriced,
        duration: r?.Started && r.Ended ? (r.Ended - r.Started) / 1000 : null,
      }
    })
    .sort((a, b) => b.at - a.at)
  return view
}

function status(r) {
  if (!r) return tag('Trace only')
  if (r.Ended) return tag('Ended')
  return r.Finished ? tag('Reported') : tag('Active', 'green')
}
export function sessionTable(rows) {
  if (!rows.length)
    return empty('No matching sessions', 'Check the filters or start a Claude Code session.')
  const usage = rows.some((x) => x.tokens || x.cost)
  return `<table class="session-list"><thead><tr>
    <th>Session</th><th>Status</th><th class="wide">Project</th><th>${usage ? 'Tools' : 'Duration'}</th>
    <th class="wide">${usage ? 'Tokens' : 'Tools'}</th><th class="wide">${usage ? 'Est. cost' : 'Failures'}</th>
    <th class="wide">Last update</th><th></th></tr></thead><tbody>
    ${rows
      .map(
        (x) => `<tr><td><a href="#session/${url(x.key)}">${icon('terminal')}${id(x.key)}</a></td>
      <td>${status(x.r)}</td><td class="wide">${id(x.r?.Project)}</td>
      <td>${usage ? number(x.r?.Tools) : ms(x.duration)}</td>
      <td class="wide">${number(usage ? x.tokens : x.r?.Tools)}</td>
      <td class="wide">${usage ? esc(estimated(x.cost, x.unpriced)) : number(x.r?.Failures)}</td>
      <td class="wide">${time(x.at)}</td><td>${next}</td></tr>`,
      )
      .join('')}
    </tbody></table>`
}
export function listSessions(view, f) {
  const rows = view.rows.filter(
    ({ r, key }) =>
      (key + ' ' + (r?.Project || '')).toLowerCase().includes(f.search.toLowerCase()) &&
      (!f.focus ||
        (f.focus === 'active' && r && !r.Finished) ||
        (f.focus === 'errors' && r?.Failures) ||
        (f.focus === 'issues' && Object.keys(r?.Issues || {}).length)),
  )
  return `<section>${sessionTable(rows.slice(f.offset, f.offset + 15))}${pager(f.offset, rows.length, 15)}</section>`
}

function line(label, value) {
  return `<div class="line"><span>${label}</span><b>${esc(value)}</b></div>`
}
export function report(view, key) {
  const x = view.rows.find((x) => x.key === key)
  if (!x) return empty('Session no longer retained', '', '<a href="#sessions">All sessions</a>')
  const { r, t, at, started, tokens, cost, duration } = x
  const p = view.Policy
  const limits = [p.USD > 0 && usd(p.USD), p.Tokens > 0 && number(p.Tokens) + ' tokens'].filter(Boolean)
  const issues = view.Lessons.filter((l) => r?.Issues?.[l.ID])
  const findings = issues
    .map(
      (l) => `<article>${icon('alert')}<div><b>${esc(l.Title)} · ${r.Issues[l.ID]}</b>
    <p>${esc(l.ID === 'context' && r.Context >= 95 ? 'Save a handoff and start a fresh session.' : l.Advice)}</p></div></article>`,
    )
    .join('')
  return `<div class="toolbar">${status(r)}<code class="long">${esc(key)}</code>
    ${t ? `<a class="btn" href="#traces/${url(key)}">View session traces ${icon('arrow')}</a>` : ''}</div>
    ${stats([
      ['time', 'Session duration', ms(duration), r?.Ended ? 'Start to end' : 'Awaiting end hook'],
      ['tools', 'Tool calls', number(r?.Tools), r ? number(r.Failures) + ' failures' : 'No hook report'],
      [
        'tokens',
        'Tokens',
        number(tokens),
        r?.LastUsage ? pct(r.Context) + ' context used' : 'No context reported',
      ],
      [
        'cost',
        'Estimated cost',
        estimated(cost, x.unpriced),
        x.unpriced ? x.unpriced + ' unpriced requests' : limits.join(' / ') || 'No budget set',
      ],
    ])}
    <div class="columns">
      <section><div class="heading"><h2>Session activity</h2></div>
        ${line('Project ID', r?.Project?.slice(0, 12) || t?.project || '—')}
        ${line('Started', started ? time(started) : '—')}
        ${line(r?.Ended ? 'Ended' : 'Last event', time(r?.Ended / 1000 || at))}
        ${line('Edits', number(r?.Edits))}${line('Test commands', number(r?.Tests))}
        ${line('Tests after edits', r?.Edits ? r.Verification : 'No edits recorded')}
        ${r?.TopAgent ? line('Largest subagent', r.TopAgent + ' · ' + number(r.AgentTokens) + ' tokens · ' + usd(r.AgentCost)) : ''}
        ${r?.LastUsage ? `<progress aria-label="Context used" max="100" value="${r.Context}"></progress>` : ''}
      </section>
      <section><div class="heading"><h2>Findings</h2>${r ? `<a href="#learning/${url(r.Project)}">Project rules ${icon('arrow')}</a>` : ''}</div>
        ${findings || empty(r ? 'No patterns flagged' : 'No hook report', r ? 'Repeated failures and missing test evidence will appear here.' : 'Check Claude Code plugin settings.')}
      </section>
    </div>`
}

const rate = (hits, n) => (n ? `${hits} of ${n} · ${Math.round((hits * 100) / n)}%` : 'No sessions yet')
export function learning(view, project, formats) {
  const cli = view.companion ? 'claude-observe' : 'observe'
  const projects = new Map()
  for (const r of view.Reports || []) projects.set(r.Project, (projects.get(r.Project) || 0) + 1)
  if (!projects.size)
    return `<section>${empty('Waiting for hook reports', 'Work in one project across two sessions to look for recurring issues.', setupLink)}</section>`
  const current = project || projects.keys().next().value
  const suggestions = view.Trends[current] || []
  const names = Object.fromEntries(
    [...projects].map(([k, n]) => [k, 'Project ' + k.slice(0, 10) + ' · ' + n + ' sessions']),
  )
  return `<div class="toolbar"><select aria-label="Choose project" id="project">${options(names, current)}</select></div>
    <section class="lessons"><div class="heading"><h2>Project improvements</h2></div>
      <p>Review recurring issues across sessions. Each affected session counts once. Only your terminal can approve a change.</p>
      ${
        suggestions
          .map((t) => {
            const formatsForIssue = { rule: 'CLAUDE.md rule', skill: 'Project skill' }
            if (t.ID === 'verify')
              Object.assign(formatsForIssue, { hook: 'Stop hook', script: 'Test script' })
            const mode = formats[t.ID] || 'rule'
            return `<details data-id="${esc(t.ID)}">
          <summary>${next}<b>${esc(t.Title)}</b>${t.Mode ? tag('Active · ' + t.Mode, 'green') : tag(t.BeforeHits >= 2 ? 'Proposed' : 'History', 'rust')}</summary>
          <div class="body"><p>${esc(t.Advice)}</p>
          <div class="compare"><div><small>Without change</small><b>${rate(t.BeforeHits, t.Before)}</b></div>
            <div><small>With change</small><b>${rate(t.AfterHits, t.After)}</b></div></div>
          ${
            !t.Mode && t.BeforeHits >= 2
              ? `<label>Preview format <select data-format="${esc(t.ID)}">${options(formatsForIssue, mode)}</select></label>
            ${command(cli + ' learn preview ' + t.ID + ' ' + mode)}
            <p>From this project’s directory, run the preview. To install it, replace <code>preview</code> with <code>apply</code> and approve in your terminal.</p>`
              : ''
          }</div>
        </details>`
          })
          .join('') ||
        empty(
          'No recurring issues yet',
          'Suggestions appear after the same issue in two eligible sessions.',
        )
      }
    </section>`
}
