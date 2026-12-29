const Coach = {
  async load() {
    const response = await fetch('/api/v1/coach');
    if (!response.ok) throw new Error('Could not load session reports');
    this.view = await response.json();
    this.render();
  },

  render() {
    const {Reports: rows, Trends: trends, Policy: policy} = this.view;
    const root = document.getElementById('coach-view');
    const current = rows.find(r => r.Session === this.selected) || rows[0];
    if (!current) {
      root.innerHTML = `<div class="learn-empty"><h2>Learn from your Claude Code sessions</h2>
        <p>Run a task with the plugin enabled. You’ll see missed checks, repeated work and usage here.</p>
        <p>When the same issue appears in two sessions in one project, review a proposed fix here.</p>
        <button class="btn btn-secondary">Set up the plugin</button></div>`;
      root.querySelector('button').onclick = () => App.switchTab('tab-guide');
      return;
    }
    const expanded = new Set([...root.querySelectorAll('details[open]')].map(el=>el.dataset.id));
    const id = escapeHtml(current.Session);
    const project = escapeHtml(current.Project.slice(0,10));
    const options = rows.map((r,i) => `<option value="${i}" ${r===current?'selected':''}>${escapeHtml(r.Session.slice(0,16))} · ${timeAgo(r.Updated/1000)}${r.Finished?'':' · active'}</option>`);
    const findings = Object.entries(current.Issues);
    const changes = trends[current.Project] || [];
    const cap = [policy.USD>0?formatUSD(policy.USD):'',policy.Tokens>0?formatTokens(policy.Tokens)+' tokens':''].filter(Boolean);
    const context = current.Context;
    const level = context>=95?'Save a handoff and start fresh':context>=80?'Consider /compact':'';
    const checks = current.Edits ? current.Verification : 'No edits observed';
    const advice = this.view.Lessons || [];
    const status = current.Finished ? 'Last report' : 'In progress';
    root.innerHTML = `
      <div class="learn-head">
        <div><span class="eyebrow">${status} · Project ${project}</span><h2>Session report</h2></div>
        <select aria-label="Choose a Claude Code session" class="select-input">${options.join('')}</select>
      </div>
      <div class="learn-grid">
        <section>
          <h3>What happened</h3>
          <p class="learn-id" title="${id}">${id}</p>
          <div class="learn-pairs">
            <span>Tool calls<b>${current.Tools} · ${current.Failures} failed</b></span>
            <span>Tests after edits<b>${escapeHtml(checks)}</b></span>
            <span>Known spend<b>${formatUSD(current.Cost)} · ${formatTokens(current.Tokens)} tokens</b></span>
            <span>Alert limits<b>${cap.join(' / ')||'Off'}</b></span>
          </div>
          ${current.Unknown?`<p>${current.Unknown} unpriced requests excluded.</p>`:''}
          <p>Latest context · ${current.LastUsage ? context.toFixed(1)+'%' : 'Awaiting usage'} ${level}</p>
          <progress aria-label="Context used" max="100" value="${context}"></progress>
          ${current.TopAgent?`<p>Largest subagent · ${escapeHtml(current.TopAgent)} · ${formatTokens(current.AgentTokens)} tokens · ${formatUSD(current.AgentCost)}</p>`:''}
          ${findings.map(([key,n])=>{
            const item=advice.find(l=>l.ID===key);
            return item?`<div class="learn-finding"><b>${escapeHtml(item.Title)} · ${n}</b><p>${escapeHtml(item.Advice)}</p></div>`:'';
          }).join('') || '<p class="learn-ok">No patterns flagged in this session.</p>'}
          <button class="btn btn-secondary" id="learn-traces">View session traces</button>
        </section>
        <section>
          <h3>Project improvements</h3>
          <p>Open a suggestion to compare sessions with and without a rule. Each session counts once per issue.</p>
          ${changes.map(t=>this.card(t,expanded.has(t.ID))).join('')||'<p class="learn-quiet">A proposal appears after the same issue in two sessions.</p>'}
        </section>
      </div>`;
    root.querySelector('select').onchange = e => {
      this.selected=rows[Number(e.target.value)].Session;
      this.render();
    };
    document.getElementById('learn-traces').onclick=()=>SessionsView.filterBySession(current.Session);
  },

  card(t, open) {
    const frequency=(hits,n)=>n?`${hits} of ${n} · ${Math.round(hits*100/n)}%`:'No sessions yet';
    return `<details class="learn-change" data-id="${escapeHtml(t.ID)}" ${open?"open":""}><summary>
      <span class="eyebrow">${t.Mode?'Active · '+escapeHtml(t.Mode):'Proposed change'}</span>
      <b>${escapeHtml(t.Title)}</b></summary><p>${escapeHtml(t.Advice)}</p>
      <div class="learn-pairs">
        <span>Without<b>${frequency(t.BeforeHits,t.Before)}</b></span>
        <span>With<b>${frequency(t.AfterHits,t.After)}</b></span>
      </div>
      ${!t.Mode && t.BeforeHits>=2 ? `<p>Run from the project directory. Preview the change, then replace <code>preview</code> with <code>apply</code> to approve in your terminal.</p>
        <code class="learn-command">observe learn preview ${escapeHtml(t.ID)} rule</code>
        <p>Available formats · rule, skill${t.ID==='verify'?', hook, script':''}</p>` : ''}
    </details>`;
  }
};
