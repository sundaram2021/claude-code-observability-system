// Main Application Entrypoint & Tab Orchestrator
const App = {
  async init() {
    this.setupTabs();
    this.setupFilters();
    this.setupModals();
    Simulator.init();
    SessionsView.init();
    $('clear-session').onclick = () => {
      State.activeFilter.sessionId = '';
      $('clear-session').hidden = true;
      this.loadTraces();
    };

    document.getElementById('btn-refresh').addEventListener('click', () => this.refreshAll());
    document.getElementById('btn-clear').addEventListener('click', async () => {
      if (confirm('Clear all recorded traces, scores and measurements?')) {
        await API.clearTraces();
        State.activeFilter.sessionId = '';
        $('clear-session').hidden = true;
        await this.refreshAll();
      }
    });

    const btnExport = document.getElementById('btn-export');
    if (btnExport) {
      btnExport.addEventListener('click', () => {
        window.open('/api/v1/traces/export', '_blank');
      });
    }

    API.connectSSE(
      (type,data) => this.changed(type,data),
      (connected) => {
        const pill = document.getElementById('live-indicator');
        const status = document.getElementById('live-status');
        if (connected) {
          pill.classList.add('connected');
          status.textContent = 'Live';
        } else {
          pill.classList.remove('connected');
          status.textContent = 'Reconnecting';
        }
      }
    );

    document.addEventListener('visibilitychange', () => {
      if (!document.hidden && this.dirty) this.refreshAll();
      if (document.hidden) Replay.pause();
    });
  },

  setupTabs() {
    document.querySelectorAll('.nav-tab').forEach((tab) => {
      tab.addEventListener('click', () => {
        const targetId = tab.getAttribute('data-tab');
        this.switchTab(targetId);
      });
    });
  },

  switchTab(targetId) {
    this.tab = targetId;
    Replay.pause();
    this.renderActive(true);
    document.querySelectorAll('.nav-tab').forEach((t) => {
      t.classList.toggle('active', t.getAttribute('data-tab') === targetId);
    });
    document.querySelectorAll('.tab-pane').forEach((p) => {
      p.classList.toggle('active', p.id === targetId);
    });
  },

  setupFilters() {
    const searchInput = document.getElementById('trace-search');
    const statusSelect = document.getElementById('status-filter');

    let debounceTimer;
    const triggerSearch = () => {
      clearTimeout(debounceTimer);
      debounceTimer = setTimeout(() => {
        this.loadTraces();
      }, 250);
    };

    searchInput.addEventListener('input', triggerSearch);
    statusSelect.addEventListener('change', triggerSearch);

    document.querySelectorAll('.filter-pills .pill').forEach((pill) => {
      pill.addEventListener('click', () => {
        document.querySelectorAll('.filter-pills .pill').forEach((p) => p.classList.remove('active'));
        pill.classList.add('active');
        this.filterTracesByPill(pill.getAttribute('data-filter'));
      });
    });
  },

  filterTracesByPill(filter) {
    let list = State.traces || [];
    if (filter === 'tool') {
      list = list.filter((t) => (t.spans || []).some((s) => s.kind === 'TOOL' || s.tool));
    } else if (filter === 'cache') {
      list = list.filter((t) => {
        const u = t.totalTokens;
        return u && (u.cacheReadInputTokens / Math.max(u.inputTokens + u.cacheReadInputTokens, 1)) >= 0.8;
      });
    } else if (filter === 'slow') {
      list = list.filter((t) => t.durationMs >= 3000);
    }
    this.pill = filter;
    WaterfallView.render(list);
  },

  setupModals() {
    const spanModal = document.getElementById('span-modal');
    document.getElementById('modal-close').addEventListener('click', () => {
      spanModal.classList.add('hidden');
    });

    const scoreModal = document.getElementById('score-modal');
    const scoreClose = document.getElementById('score-close');
    if (scoreClose) {
      scoreClose.addEventListener('click', () => scoreModal.classList.add('hidden'));
    }

    const scoreForm = document.getElementById('score-form');
    if (scoreForm) {
      scoreForm.addEventListener('submit', async (e) => {
        e.preventDefault();
        const traceId = document.getElementById('score-trace-id').value;
        const name = document.getElementById('score-name').value.trim();
        const value = parseFloat(document.getElementById('score-value').value);
        const comment = document.getElementById('score-comment').value.trim();

        try {
          await API.createScore({ traceId, name, value, comment });
          scoreModal.classList.add('hidden');
          await this.loadTraces();
        } catch (err) {
          alert('Failed to save score: ' + err.message);
        }
      });
    }

    window.addEventListener('keydown', (e) => {
      if (e.key === 'Escape') {
        spanModal.classList.add('hidden');
        if (scoreModal) scoreModal.classList.add('hidden');
        document.getElementById('sim-modal').classList.add('hidden');
      }
    });
  },

  tab: 'tab-studio', seq: 0, refreshSeq: 0, dirty: false,
  async get(path, params) {
    const response = await fetch(path, params);
    const payload = await response.json();
    if (!response.ok) throw Error(payload.error || response.statusText);
    return payload.data ?? payload;
  },
  error(err) {
    $('notice').hidden = false;
    $('notice').textContent = err.message;
  },
  changed(type, data) {
    if (document.hidden) { this.dirty = true; return; }
    if (type === 'RESET') return this.refreshAll();
    if (type === 'METRICS' && this.tab !== 'tab-analytics') return;
    if (data.affectedId) {
      const id = data.affectedId;
      State.sessions = data.retained
        ? State.sessions.map(s => s.id === id ? data.retained : s)
        : State.sessions.filter(s => s.id !== id);
      if (id === SessionsView.id) this.reloadSelected = true;
    }
    if (data.session) {
      const s = data.session;
      State.sessions = [s, ...State.sessions.filter(x => x.id !== s.id)].slice(0,this.limit);
      SessionsView.alerts(s,data.message);
      if (s.id === SessionsView.id) this.reloadSelected = true;
    }
    if (!this.timer) this.timer = setTimeout(() => {
      this.timer = null;
      this.renderActive(this.reloadSelected);
      this.reloadSelected = false;
    }, 180);
  },
  renderActive(reload) {
    if (this.tab === 'tab-traces') return this.loadTraces();
    if (this.tab === 'tab-analytics') return this.loadMetrics();
    if (this.tab !== 'tab-studio') return;
    const empty = !State.sessions.length;
    $('studio').hidden = empty;
    $('empty').hidden = !empty;
    SessionsView.list();
    if (empty) {
      SessionsView.clearDetail();
      $('budget').disabled = false;
      SessionsView.request++;
      Replay.pause();
      $('alert').hidden = true;
      $('compare').disabled = true;
      return;
    }
    if (!State.sessions.some(s => s.id === SessionsView.id)) SessionsView.select(State.sessions[0].id);
    else if (reload) SessionsView.select(SessionsView.id);
  },
  async refreshAll() {
    const seq = ++this.refreshSeq;
    this.dirty = false;
    $('notice').hidden = true;
    try {
      const info = await this.get('/api/v1/info');
      $('privacy').textContent = info.capture ? 'Content capture on · Stored locally' : 'Metadata only · Stored locally';
      this.limit = info.maxSessions || 200;
      const res = await API.getSessions({limit:this.limit});
      if (seq !== this.refreshSeq) return;
      State.sessions = res.data || [];
      this.renderActive(true);
    } catch(e) { this.error(e); }
  },
  async loadTraces() {
    const seq = ++this.seq;
    try {
      const res = await API.getTraces({sessionId: State.activeFilter.sessionId, search:$('trace-search').value.trim(),status:$('status-filter').value});
      if (seq !== this.seq) return;
      State.traces = res.data || [];
      this.filterTracesByPill(this.pill || 'all');
    } catch(e) { this.error(e); }
  },
  async loadMetrics() {
    try {
      const [res,list] = await Promise.all([API.getMetrics(),this.get('/api/v1/measurements')]);
      MetricsView.render(res.data);
      $('readings').innerHTML = list.length ?
        '<table class="data-table"><thead><tr><th>Metric</th><th>Session</th><th>Model</th><th>Type</th><th>Value</th></tr></thead><tbody>' +
        list.map(m=>'<tr>'+[m.name,m.sessionId,m.model,m.type,String(m.value)].map(v=>'<td>'+esc(v)+'</td>').join('')+'</tr>').join('')+
        '</tbody></table>' : 'No measurements received yet.';
    } catch(e) { this.error(e); }
  }
};

document.addEventListener('DOMContentLoaded', () => App.init());
