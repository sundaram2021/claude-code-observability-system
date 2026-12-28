const $ = id => document.getElementById(id);
const esc = escapeHtml;
const Replay = {
  steps: [], pos: 0, timer: null, graph: false,
  init() {
    $('play').onclick = () => {
      if (this.timer) return this.pause();
      if (this.pos === this.steps.length - 1) this.seek(0);
      $('play').classList.add('playing');
      this.advance();
    };
    $('scrub').oninput = () => { this.pause(); this.seek(+$('scrub').value); };
    for (const mode of ['graph', 'timeline']) $(mode).onclick = () => {
      this.graph = mode === 'graph';
      $('graph').setAttribute('aria-pressed', String(this.graph));
      $('timeline').setAttribute('aria-pressed', String(!this.graph));
      this.render();
    };
    $('flow').onclick = e => {
      const row = e.target.closest('[data-step]');
      if (row) { this.pause(); this.seek(+row.dataset.step); }
    };
  },
  pause() {
    clearTimeout(this.timer);
    this.timer = null;
    $('play').classList.remove('playing');
  },
  advance() {
    if (this.pos >= this.steps.length - 1) return this.pause();
    const gap = Date.parse(this.steps[this.pos + 1].startTime) - Date.parse(this.steps[this.pos].startTime);
    const delay = Math.max(450, Math.min(2000, gap || 450)) / Number($('speed').value);
    this.timer = setTimeout(() => { this.seek(this.pos + 1); this.advance(); }, delay);
  },
  load(traces, changed) {
    const previous = this.steps[this.pos];
    const follow = changed || (!this.timer && this.pos === this.steps.length - 1);
    if (changed) this.pause();
    this.steps = traces.flatMap(t => (t.spans || []).map(p => ({ ...p, traceId: t.id, usageUnavailable: t.usageUnavailable })))
      .sort((a,b) => Date.parse(a.startTime) - Date.parse(b.startTime));
    const last = Math.max(0, this.steps.length - 1);
    $('scrub').max = last;
    $('play').disabled = $('scrub').disabled = !last;
    this.pos = follow ? last : Math.max(0, this.steps.findIndex(p => previous?.id === p.id && p.traceId === previous.traceId));
    this.render();
  },
  render() {
    const view = $('flow');
    if (!this.steps.length) {
      view.textContent = 'Waiting for the first step.';
      $('step-detail').textContent = $('step-count').textContent = '';
      return;
    }
    const first = Date.parse(this.steps[0].startTime);
    const duration = this.steps.reduce((n,p) => Math.max(n, Date.parse(p.endTime)-first), 1);
    const key = (p,id) => JSON.stringify([p.traceId,id]);
    const map = new Map(this.steps.map((p,i) => [key(p,p.id), i]));
    const nested = new Map();
    this.steps.forEach((p,i) => {
      const parent = map.get(key(p,p.parentId));
      if (!nested.has(parent)) nested.set(parent, []);
      nested.get(parent).push(i);
    });
    const row = i => {
      const p = this.steps[i];
      const name = p.tool?.name || p.model || p.name || p.kind;
      const start = Math.max(0, Math.min(98, (Date.parse(p.startTime)-first)*100/duration));
      const width = Math.min(100-start, Math.max(1, p.durationMs*100/duration));
      const kind = p.status === 'ERROR' ? 'error' : p.tool ? 'tool' : p.kind === 'GENERATION' ? 'model' : 'agent';
      return `<button class="step ${kind}" data-step="${i}">
        <span class="num">${String(i+1).padStart(2,'0')}</span><i></i>
        <span class="name" title="${esc(name)}">${esc(name)}</span>
        ${this.graph ? `<small>${esc(p.kind)}</small>` : `<span class="track"><b style="left:${start}%;width:${width}%"></b></span>`}
        <span class="time">${p.status === 'ERROR' ? 'Failed' : p.status === 'RUNNING' ? 'Running' : formatDuration(p.durationMs)}</span></button>`;
    };
    // Cap DOM work for long sessions and flatten cycles/orphans.
    const seen = new Set();
    const branch = (i, depth) => {
      if (seen.has(i) || depth > 12 || i < this.from || i >= this.to) return '';
      seen.add(i);
      const children = (nested.get(i) || []).map(j => branch(j, depth+1)).join('');
      return `<li>${row(i)}${children ? `<ul>${children}</ul>` : ''}</li>`;
    };
    this.from = Math.max(0, Math.min(this.steps.length - 200, this.pos - 100));
    this.to = Math.min(this.from + 200, this.steps.length);
    const indexes = Array.from({length:this.to-this.from},(_,i)=>this.from+i);
    const roots = indexes.filter(i => {
      const p = this.steps[i], parent = map.get(key(p,p.parentId));
      return parent === undefined || parent < this.from || parent >= this.to;
    });
    view.innerHTML = this.graph ? `<ul class="graph">${[...roots,...indexes].map(i => branch(i,0)).join('')}</ul>` : indexes.map(row).join('');
    this.seek(this.pos);
  },
  seek(i) {
    const p = this.steps[i];
    if (!p) return this.pause();
    this.pos = i;
    if (i < this.from || i >= this.to) return this.render();
    $('scrub').value = i;
    $('step-count').textContent = `Step ${i+1} / ${this.steps.length}`;
    const flow = $('flow');
    for (const el of flow.querySelectorAll('.step')) {
      el.classList.toggle('current', Number(el.dataset.step) === i);
      el.classList.toggle('future', Number(el.dataset.step) > i);
    }
    const row = flow.querySelector('.current');
    if (row) {
      const offset = row.getBoundingClientRect().top - flow.getBoundingClientRect().top;
      if (offset < 0 || offset + row.offsetHeight > flow.clientHeight) flow.scrollTop += offset - flow.clientHeight/2;
    }
    const text = [p.message,p.errorMsg,p.tool?.input,p.tool?.output].filter(Boolean).join('\n');
    $('step-detail').innerHTML = `<strong>${esc(p.name || p.kind)}</strong>
      <span>${esc(p.status)} · ${formatDuration(p.durationMs)}${p.usageUnavailable ? '' : ' · '+formatTokens(p.tokens?.totalTokens)+' tokens'}${p.tool?.exitCode ? ` · Exit ${p.tool.exitCode}` : ''}</span>
      ${text ? `<pre>${esc(text)}</pre>` : ''}`;
  }
};
