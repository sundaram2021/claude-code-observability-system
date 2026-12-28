const SessionsView = {
  id: '', data: null, request: 0, compareRequest: 0, lastAlert: '',
  init() {
    Replay.init();
    $('run-search').oninput = () => this.list();
    $('budget').value = localStorage.getItem('sessionBudget') || '';
    $('budget').oninput = () => {
      if (!$('budget').validity.valid) return;
      localStorage.setItem('sessionBudget',$('budget').value);
      this.list();
      if (this.data) this.budget(this.data.session);
    };
    $('compare').onclick = () => {
      $('other').innerHTML = State.sessions.filter(s=>s.id !== this.id).map(s=>
        `<option value="${esc(s.id)}">${esc(s.project || 'Session')} · ${esc(s.id)}</option>`).join('');
      $('comparison').showModal();
      this.compare();
    };
    $('close-compare').onclick = () => $('comparison').close();
    $('other').onchange = () => this.compare();
    $('diagnose').onclick = () => this.ask();
    $('open-traces').onclick = () => {
      State.activeFilter.sessionId = this.id;
      $('trace-search').value = $('status-filter').value = '';
      $('clear-session').hidden = false;
      App.switchTab('tab-traces');
    };
    $('demo').onclick = () => $('btn-simulate').click();
    $('connect').onclick = () => App.switchTab('tab-guide');
  },
  elapsed(s) {
    return formatDuration(Date.parse(s.updatedAt) - Date.parse(s.createdAt));
  },
  cost(s) {
    if (s.usageUnavailable) return 'Unavailable';
    if (s.unpriced && !s.totalCost) return 'Unpriced';
    return formatUSD(s.totalCost) + (s.unpriced ? ' + unknown' : '');
  },
  list() {
    const query = $('run-search').value.toLowerCase().trim();
    const limit = Number($('budget').value);
    const list = State.sessions.filter(s => `${s.project} ${s.id}`.toLowerCase().includes(query));
    $('count').textContent = list.length;
    $('runs').innerHTML = list.map(s => `<button data-id="${esc(s.id)}" class="run ${this.id===s.id?'selected':''}">
      <span><i class="${s.status==='ERROR'?'failed':''}"></i><strong>${esc(s.project||'Workspace')}</strong>
      <b class="${limit>0 && s.totalCost>=limit*.8?'warn':''}">${s.usageUnavailable ? this.elapsed(s) : this.cost(s)}</b></span>
      <code>${esc(s.id)}</code>
      <small>${s.totalTurns} ${s.totalTurns===1?'turn':'turns'} · ${s.usageUnavailable ? '' : formatTokens(s.totalTokens)+' tokens · '}${timeAgo(s.updatedAt)}</small>
    </button>`).join('') || '<p class="muted">No matching sessions</p>';
    $('runs').onclick = e => {
      const btn = e.target.closest('[data-id]');
      if (btn) this.select(btn.dataset.id);
    };
    $('compare').disabled = State.sessions.length < 2 || !this.data;
  },
  clearDetail() {
    this.id = '';
    this.data = null;
    this.compareRequest++;
    $('comparison').close();
    Replay.pause();
    Replay.load([], true);
    for (const id of ['summary','identity','project','diagnosis','spending','answer','difference']) $(id).textContent = '';
    $('open-traces').disabled = $('diagnose').disabled = $('compare').disabled = true;
    $('budget').disabled = false;
    $('alert').hidden = true;
  },
  async select(id) {
    if (!id) return;
    const seq = ++this.request;
    const changed = this.data?.session.id !== id;
    if (changed) {
      this.clearDetail();
      this.id = id;
      this.list();
    }
    try {
      const data = await this.detail(id);
      if (seq !== this.request) return;
      this.data = data;
      $('open-traces').disabled = $('diagnose').disabled = false;
      const {session:s,traces,diagnosis:d} = data;
      $('compare').disabled = State.sessions.length < 2;
      $('identity').textContent = s.id;
      $('project').textContent = s.project || 'Workspace';
      const summary = s.usageUnavailable
        ? [['Elapsed',this.elapsed(s)],['Tool calls',traces.reduce((n,t)=>n+t.toolCount,0)]]
        : [['Known spend',this.cost(s)],['Tokens',formatTokens(s.tokens.totalTokens)]];
      summary.push(['Turns',s.totalTurns],['Failed steps',d.failures]);
      $('summary').innerHTML = summary.map(([k,v])=>`<div><span>${k}</span><strong>${v}</strong></div>`).join('');
      $('diagnosis').innerHTML = `<h3 class="${d.failures?'warn':''}">${esc(d.loop || d.cause)}</h3>
        <p>${esc(d.advice)}</p>${d.hotspot?`<p>${esc(d.hotspot)}</p>`:''}
        ${d.rule?`<div class="rule"><strong>Suggested project rule</strong><p>${esc(d.rule)}</p><button class="btn btn-secondary" id="copy-rule">Copy rule</button></div>`:''}`;
      if (d.rule) $('copy-rule').onclick = async e => {
        const btn = e.currentTarget;
        try { await navigator.clipboard.writeText(d.rule); btn.textContent = 'Copied'; }
        catch { btn.textContent = 'Select the text above to copy'; }
      };
      this.budget(s);
      Replay.load(traces,changed);
    } catch(err) {
      if (seq !== this.request) return;
      this.clearDetail();
      this.list();
      App.error(err);
    }
  },
  budget(s) {
    $('budget').disabled = !!s.usageUnavailable;
    if (s.usageUnavailable) {
      $('spending').innerHTML = '<strong>Usage unavailable</strong><p>Antigravity IDE hooks omit tokens and cost. Budget alerts are off for this session.</p>';
      return this.alerts(s,this.data.diagnosis.loop);
    }
    const cap = +$('budget').value;
    const ratio = cap>0 ? s.totalCost/cap : 0;
    const text = ratio >= 1 ? 'Budget reached' : ratio >= .8 ? 'Approaching budget' : cap>0 ? 'Within budget' : 'Alerts off';
    $('spending').innerHTML = `<div><strong>Session spend</strong><span class="${ratio>=.8?'warn':''}">${text}</span></div>
      <progress max="1" value="${Math.min(1,ratio)}"></progress>
      <p>${this.cost(s)} ${cap>0?'of '+formatUSD(cap):'· Set a USD budget to get alerts at 80% and 100%.'}</p>
      ${s.unpriced?'<p>Missing prices are excluded. Alerts cover known spend only.</p>':''}`;
    this.alerts(s,this.data.diagnosis.loop);
  },
  alerts(s,loop) {
    const cap = +$('budget').value;
    const warning = cap>0 && s.totalCost>=cap*.8 ? `${s.totalCost>=cap?'Budget reached':'80% budget warning'} · ${formatUSD(s.totalCost)} of ${formatUSD(cap)}` : '';
    const text = [loop,warning].filter(Boolean).join(' · ');
    if (text) {
      $('alert').hidden = false;
      $('alert').textContent = `${s.project || s.id} — ${text}`;
    } else if (s.id===this.id) $('alert').hidden = true;
  },
  async detail(id) {
    return App.get(`/api/v1/sessions/${encodeURIComponent(id)}`);
  },
  async ask() {
    const id = this.id;
    $('diagnose').disabled = true;
    $('answer').textContent = 'Analyzing local measurements…';
    try {
      const answer = await App.get(`/api/v1/sessions/${encodeURIComponent(id)}/diagnose`,{method:'POST'});
      if (this.id===id) $('answer').textContent = answer;
    } catch(err) { if (this.id===id) $('answer').textContent = err.message; }
    finally { if (this.id===id) $('diagnose').disabled = false; }
  },
  async compare() {
    const seq = ++this.compareRequest;
    $('difference').textContent = 'Loading comparison…';
    try {
      const other = await this.detail($('other').value);
      if (seq!==this.compareRequest) return;
      const values = ({session:s,traces,diagnosis:d}) => {
        const spans = traces.flatMap(t=>t.spans||[]);
        const scores = traces.flatMap(t=>t.scores||[]).filter(a=>a.name==='quality');
        return [s.project||s.id, [...new Set(spans.map(p=>p.model).filter(Boolean))].join(', ')||'Unreported',
          traces.map(t=>t.userPrompt).filter(Boolean).reverse().join('\n')||'Not recorded',
          this.cost(s),s.usageUnavailable ? 'Unavailable' : formatTokens(s.tokens.totalTokens),this.elapsed(s),
          s.totalTurns,spans.filter(p=>p.tool).length,d.failures,
          scores.length ? (scores.reduce((n,x)=>n+x.value,0)/scores.length).toFixed(2) : 'Unrated'];
      };
      const a=values(this.data),b=values(other);
      $('difference').innerHTML = `<table class="data-table"><thead><tr><th>Metric</th><th>Selected</th><th>Comparison</th></tr></thead><tbody>`+
        ['Project','Models','Prompts','Spend','Tokens','Elapsed','Turns','Tool calls','Failed steps','Avg quality'].map((key,i)=>
          `<tr><th>${key}</th><td>${esc(String(a[i]))}</td><td>${esc(String(b[i]))}</td></tr>`).join('')+'</tbody></table>';
    } catch(err) { $('difference').textContent = err.message; }
  }
};
