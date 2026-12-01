(() => {
  const state = {
    data: null,
    sortKey: 'started_at',
    sortDir: 'desc',
    timelineMetric: 'total_tokens',
    viewMode: 'tree', // 'tree' or 'flat'
    expanded: new Set(),
    facetsLoaded: false,
  };

  const el = {
    coverage: document.getElementById('coverage-line'),
    warnings: document.getElementById('warnings-banner'),
    app: document.getElementById('filter-app'),
    model: document.getElementById('filter-model'),
    subagent: document.getElementById('filter-subagent'),
    from: document.getElementById('filter-from'),
    to: document.getElementById('filter-to'),
    search: document.getElementById('filter-search'),
    telemetry: document.getElementById('filter-telemetry'),
    kpiGrid: document.getElementById('kpi-grid'),
    timelineChart: document.getElementById('timeline-chart'),
    toolsChart: document.getElementById('tools-chart'),
    byAppTable: document.getElementById('by-app-table'),
    byModelTable: document.getElementById('by-model-table'),
    sessionCount: document.getElementById('session-count'),
    sessionsTbody: document.getElementById('sessions-tbody'),
    btnRefresh: document.getElementById('btn-refresh'),
    btnExpandAll: document.getElementById('btn-expand-all'),
    btnCollapseAll: document.getElementById('btn-collapse-all'),
    exportCsv: document.getElementById('export-csv'),
    exportJson: document.getElementById('export-json'),
    exportHtml: document.getElementById('export-html'),
    modal: document.getElementById('session-modal'),
    modalBadges: document.getElementById('modal-badges'),
    modalTitle: document.getElementById('modal-title'),
    modalMeta: document.getElementById('modal-meta'),
    modalBody: document.getElementById('modal-body'),
    modalClose: document.getElementById('modal-close'),
  };

  function sessionKey(s) {
    return `${s.app}:${s.id}`;
  }

  function buildQueryParams() {
    const params = new URLSearchParams();
    if (el.app.value && el.app.value !== 'all') params.set('app', el.app.value);
    if (el.model.value && el.model.value !== 'all') params.set('model', el.model.value);
    if (el.subagent.value && el.subagent.value !== 'all') params.set('subagent', el.subagent.value);
    if (el.from.value) params.set('from', el.from.value);
    if (el.to.value) params.set('to', el.to.value);
    if (el.search.value.trim()) params.set('search', el.search.value.trim());
    params.set('telemetry', el.telemetry.value || 'tokens');
    return params;
  }

  function updateExportLinks() {
    const base = buildQueryParams();
    for (const [fmt, link] of [['csv', el.exportCsv], ['json', el.exportJson], ['html', el.exportHtml]]) {
      const p = new URLSearchParams(base.toString());
      p.set('format', fmt);
      link.href = `/api/export?${p.toString()}`;
    }
  }

  async function fetchStats() {
    updateExportLinks();
    const params = buildQueryParams();
    const res = await fetch(`/api/stats?${params.toString()}`);
    if (!res.ok) {
      el.coverage.textContent = `Erro ao carregar dados (${res.status})`;
      return;
    }
    state.data = await res.json();
    populateFacets(state.data.facets);
    render();
  }

  async function refreshFromDisk() {
    el.btnRefresh.disabled = true;
    el.btnRefresh.textContent = 'Atualizando...';
    try {
      await fetch('/api/refresh', { method: 'POST' });
      state.facetsLoaded = false;
      await fetchStats();
    } finally {
      el.btnRefresh.disabled = false;
      el.btnRefresh.textContent = 'Atualizar dados';
    }
  }

  function populateFacets(facets) {
    if (!facets || state.facetsLoaded) return;
    const prevApp = el.app.value;
    const prevModel = el.model.value;

    el.app.innerHTML = '<option value="all">Todas</option>';
    for (const a of facets.apps || []) {
      const opt = document.createElement('option');
      opt.value = a;
      opt.textContent = a;
      el.app.appendChild(opt);
    }
    if ([...el.app.options].some((o) => o.value === prevApp)) {
      el.app.value = prevApp;
    }

    el.model.innerHTML = '<option value="all">Todos</option>';
    for (const m of facets.models || []) {
      const opt = document.createElement('option');
      opt.value = m;
      opt.textContent = m;
      el.model.appendChild(opt);
    }
    if ([...el.model.options].some((o) => o.value === prevModel)) {
      el.model.value = prevModel;
    }

    state.facetsLoaded = true;
  }

  function fmtNum(v, decimals = 1) {
    return Number(v || 0).toLocaleString('pt-BR', {
      minimumFractionDigits: decimals,
      maximumFractionDigits: decimals,
    });
  }

  function fmtInt(v) {
    return Math.round(Number(v || 0)).toLocaleString('pt-BR');
  }

  function fmtCompact(v) {
    const n = Number(v || 0);
    const abs = Math.abs(n);
    const fmtScaled = (val, suffix) => {
      const decimals = val >= 100 ? 0 : val >= 10 ? 1 : 2;
      return `${val.toLocaleString('pt-BR', {
        minimumFractionDigits: decimals,
        maximumFractionDigits: decimals,
      })}${suffix}`;
    };
    if (abs >= 1e9) return fmtScaled(n / 1e9, 'B');
    if (abs >= 1e6) return fmtScaled(n / 1e6, 'M');
    if (abs >= 1e3) return fmtScaled(n / 1e3, 'K');
    return fmtInt(n);
  }

  function fmtPct(part, total) {
    if (!total || total <= 0) return '0%';
    return `${((part / total) * 100).toLocaleString('pt-BR', {
      minimumFractionDigits: 1,
      maximumFractionDigits: 1,
    })}%`;
  }

  function fmtUSD(v) {
    const n = Number(v || 0);
    return n.toLocaleString('en-US', {
      style: 'currency',
      currency: 'USD',
      minimumFractionDigits: n > 0 && n < 0.01 ? 4 : 2,
      maximumFractionDigits: n > 0 && n < 0.01 ? 4 : 2,
    });
  }

  function fmtDuration(sec) {
    const s = Number(sec || 0);
    if (s <= 0) return '0s';
    if (s < 60) return `${s.toFixed(1)}s`;
    const total = Math.floor(s);
    const h = Math.floor(total / 3600);
    const m = Math.floor((total % 3600) / 60);
    const rem = total % 60;
    if (h > 0) return `${h}h ${String(m).padStart(2, '0')}m ${String(rem).padStart(2, '0')}s`;
    return `${m}m ${String(rem).padStart(2, '0')}s`;
  }

  function fmtDate(iso) {
    if (!iso) return '-';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return '-';
    return d.toLocaleString('pt-BR', {
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
    });
  }

  function escapeHtml(text) {
    return String(text ?? '')
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;');
  }

  function render() {
    const data = state.data;
    if (!data) return;
    const sum = data.summary;

    const nonEmpty = Math.max(0, (data.total_available || sum.total_sessions) - (data.empty_sessions || 0));
    const emptyNote = data.empty_sessions > 0 ? ` · ${data.empty_sessions} vazias ignoradas` : '';
    el.coverage.textContent =
      `${sum.total_sessions} sessões exibidas (${sum.main_sessions} principais, ${sum.subagent_sessions} subagentes) · ` +
      `${nonEmpty} com dados no disco${emptyNote}`;

    if (data.warnings && data.warnings.length > 0) {
      el.warnings.classList.remove('hidden');
      el.warnings.textContent = `Avisos: ${data.warnings.join(' | ')}`;
    } else {
      el.warnings.classList.add('hidden');
      el.warnings.textContent = '';
    }

    const isTree = state.viewMode === 'tree';
    el.btnExpandAll.classList.toggle('hidden', !isTree);
    el.btnCollapseAll.classList.toggle('hidden', !isTree);

    renderKPIs(sum);
    renderTimeline(sum.timeline || []);
    renderToolsChart(sum.top_tools || []);
    renderGroupTable(el.byAppTable, 'Origem', sum.by_app || []);
    renderGroupTable(el.byModelTable, 'Modelo', sum.by_model || []);
    renderSessionsTable(data.sessions || []);
  }

  function renderTokenBar(inTok, cacheTok, outTok) {
    const total = Number(inTok || 0) + Number(cacheTok || 0) + Number(outTok || 0);
    if (total <= 0) {
      return '<svg viewBox="0 0 100 7" class="tok-bar" aria-hidden="true"></svg>';
    }
    const wIn = (inTok / total) * 100;
    const wCache = (cacheTok / total) * 100;
    const wOut = Math.max(0, 100 - wIn - wCache);
    return `
      <svg viewBox="0 0 100 7" preserveAspectRatio="none" class="tok-bar" aria-hidden="true">
        <rect x="0" y="0" width="${wIn.toFixed(2)}" height="7" class="tok-in"></rect>
        <rect x="${wIn.toFixed(2)}" y="0" width="${wCache.toFixed(2)}" height="7" class="tok-cache"></rect>
        <rect x="${(wIn + wCache).toFixed(2)}" y="0" width="${wOut.toFixed(2)}" height="7" class="tok-out"></rect>
      </svg>`;
  }

  function renderKPIs(sum) {
    const totalPromptTok = sum.total_input_tokens + sum.total_cache_read_tokens;
    const cacheHitPct = fmtPct(sum.total_cache_read_tokens, totalPromptTok);
    const telemetryPct = fmtPct(sum.sessions_with_tokens, sum.total_sessions);
    const modelPerUser = sum.total_user_turns > 0
      ? fmtNum(sum.total_model_turns / sum.total_user_turns, 1)
      : '0,0';
    const activePct = fmtPct(sum.total_active_wall_seconds, sum.total_wall_seconds);

    el.kpiGrid.innerHTML = `
      <article class="kpi-card">
        <div class="kpi-head">
          <div class="kpi-label">Tokens Acumulados</div>
          <span class="kpi-tag">${sum.sessions_with_tokens} sessões</span>
        </div>
        <div class="kpi-hero-row">
          <div class="kpi-value" title="${escapeHtml(fmtInt(sum.total_tokens))} tokens">${escapeHtml(fmtCompact(sum.total_tokens))}</div>
          <div class="kpi-cost" title="Valor estimado em API por modelo (${escapeHtml(fmtUSD(sum.total_cache_saved_usd))} economizados via cache)">${escapeHtml(fmtUSD(sum.total_cost_usd))}</div>
        </div>
        ${renderTokenBar(sum.total_input_tokens, sum.total_cache_read_tokens, sum.total_output_tokens)}
        <div class="kv-list">
          <div class="kv-row" title="${escapeHtml(fmtInt(sum.total_input_tokens))}">
            <span class="kv-key"><span class="dot dot-in"></span>Input</span>
            <span class="kv-val">${escapeHtml(fmtCompact(sum.total_input_tokens))} · ${escapeHtml(fmtUSD(sum.total_input_cost_usd))}</span>
          </div>
          <div class="kv-row" title="${escapeHtml(fmtInt(sum.total_cache_read_tokens))}">
            <span class="kv-key"><span class="dot dot-cache"></span>Cache Read</span>
            <span class="kv-val">${escapeHtml(fmtCompact(sum.total_cache_read_tokens))} · ${escapeHtml(fmtUSD(sum.total_cache_read_cost_usd))}</span>
          </div>
          <div class="kv-row" title="${escapeHtml(fmtInt(sum.total_output_tokens))}">
            <span class="kv-key"><span class="dot dot-out"></span>Output</span>
            <span class="kv-val">${escapeHtml(fmtCompact(sum.total_output_tokens))} · ${escapeHtml(fmtUSD(sum.total_output_cost_usd))}</span>
          </div>
          <div class="kv-row">
            <span class="kv-key">Cache Hit (economia)</span>
            <span class="kv-val">${escapeHtml(cacheHitPct)} (${escapeHtml(fmtUSD(sum.total_cache_saved_usd))})</span>
          </div>
        </div>
      </article>

      <article class="kpi-card">
        <div class="kpi-head">
          <div class="kpi-label">Tokens / Sessão (Média)</div>
          <span class="kpi-tag">${escapeHtml(telemetryPct)} cobertura</span>
        </div>
        <div class="kpi-hero-row">
          <div class="kpi-value" title="${escapeHtml(fmtInt(sum.avg_tokens))} tokens/sessão">${escapeHtml(fmtCompact(sum.avg_tokens))}</div>
          <div class="kpi-cost" title="Valor médio estimado por sessão">${escapeHtml(fmtUSD(sum.avg_cost_usd))}</div>
        </div>
        ${renderTokenBar(sum.avg_input_tokens, sum.avg_cache_read_tokens, sum.avg_output_tokens)}
        <div class="kv-list">
          <div class="kv-row" title="${escapeHtml(fmtInt(sum.avg_input_tokens))}">
            <span class="kv-key"><span class="dot dot-in"></span>Input (média)</span>
            <span class="kv-val">${escapeHtml(fmtCompact(sum.avg_input_tokens))}</span>
          </div>
          <div class="kv-row" title="${escapeHtml(fmtInt(sum.avg_cache_read_tokens))}">
            <span class="kv-key"><span class="dot dot-cache"></span>Cache (média)</span>
            <span class="kv-val">${escapeHtml(fmtCompact(sum.avg_cache_read_tokens))}</span>
          </div>
          <div class="kv-row" title="${escapeHtml(fmtInt(sum.avg_output_tokens))}">
            <span class="kv-key"><span class="dot dot-out"></span>Output (média)</span>
            <span class="kv-val">${escapeHtml(fmtCompact(sum.avg_output_tokens))}</span>
          </div>
          <div class="kv-row">
            <span class="kv-key">Com telemetria</span>
            <span class="kv-val">${sum.sessions_with_tokens} / ${sum.total_sessions}</span>
          </div>
        </div>
      </article>

      <article class="kpi-card">
        <div class="kpi-head">
          <div class="kpi-label">Turnos &amp; Tool Calls</div>
          <span class="kpi-tag">${sum.sessions_with_transcript} sessões</span>
        </div>
        <div class="kpi-dual">
          <div class="kpi-dual-item">
            <div class="kpi-dual-value">${escapeHtml(fmtNum(sum.avg_user_turns, 2))}</div>
            <div class="kpi-dual-label">Usuário / sessão</div>
          </div>
          <div class="kpi-dual-item">
            <div class="kpi-dual-value">${escapeHtml(fmtNum(sum.avg_model_turns, 2))}</div>
            <div class="kpi-dual-label">Modelo / sessão</div>
          </div>
        </div>
        <div class="kv-list">
          <div class="kv-row">
            <span class="kv-key">Total turnos (U / M)</span>
            <span class="kv-val">${escapeHtml(fmtInt(sum.total_user_turns))} / ${escapeHtml(fmtInt(sum.total_model_turns))}</span>
          </div>
          <div class="kv-row">
            <span class="kv-key">Tool calls (média)</span>
            <span class="kv-val">${escapeHtml(fmtNum(sum.avg_tool_calls, 2))} / sessão</span>
          </div>
          <div class="kv-row">
            <span class="kv-key">Tool calls (total)</span>
            <span class="kv-val">${escapeHtml(fmtInt(sum.total_tool_calls))}</span>
          </div>
          <div class="kv-row">
            <span class="kv-key">Modelo / turno usuário</span>
            <span class="kv-val">${escapeHtml(modelPerUser)}x</span>
          </div>
        </div>
      </article>

      <article class="kpi-card">
        <div class="kpi-head">
          <div class="kpi-label">Wall Time</div>
          <span class="kpi-tag">${escapeHtml(activePct)} ativo</span>
        </div>
        <div class="kpi-dual">
          <div class="kpi-dual-item">
            <div class="kpi-dual-value">${escapeHtml(fmtDuration(sum.avg_active_wall_seconds))}</div>
            <div class="kpi-dual-label">Ativo (média)</div>
          </div>
          <div class="kpi-dual-item">
            <div class="kpi-dual-value">${escapeHtml(fmtDuration(sum.avg_total_wall_seconds))}</div>
            <div class="kpi-dual-label">Total (média)</div>
          </div>
        </div>
        <div class="kv-list">
          <div class="kv-row">
            <span class="kv-key">Ativo acumulado</span>
            <span class="kv-val">${escapeHtml(fmtDuration(sum.total_active_wall_seconds))}</span>
          </div>
          <div class="kv-row">
            <span class="kv-key">Total acumulado</span>
            <span class="kv-val">${escapeHtml(fmtDuration(sum.total_wall_seconds))}</span>
          </div>
          <div class="kv-row">
            <span class="kv-key">Sessões medidas</span>
            <span class="kv-val">${sum.sessions_with_transcript} / ${sum.total_sessions}</span>
          </div>
        </div>
      </article>`;
  }

  function renderTimeline(buckets) {
    if (!buckets.length) {
      el.timelineChart.innerHTML = '<div class="empty-state">Sem eventos datados no filtro atual.</div>';
      return;
    }

    const slice = buckets.slice(-30);
    const metric = state.timelineMetric;
    const values = slice.map((b) => Number(b[metric] || 0));
    const maxVal = Math.max(...values, 1);

    const w = 640;
    const h = 210;
    const padL = 12;
    const padR = 12;
    const padT = 18;
    const padB = 34;
    const plotW = w - padL - padR;
    const plotH = h - padT - padB;
    const step = plotW / slice.length;
    const barW = Math.max(4, Math.min(28, step * 0.72));

    const bars = slice
      .map((b, i) => {
        const val = Number(b[metric] || 0);
        const bh = Math.max(2, (val / maxVal) * plotH);
        const x = padL + i * step + (step - barW) / 2;
        const y = padT + plotH - bh;
        const label =
          metric === 'active_wall_seconds' ? fmtDuration(val) : fmtInt(val);
        const showLabel = i === 0 || i === slice.length - 1 || slice.length <= 10 || i % Math.ceil(slice.length / 6) === 0;
        const dateTag = showLabel
          ? `<text x="${(x + barW / 2).toFixed(1)}" y="${h - 10}" text-anchor="middle" class="chart-label">${b.date.slice(5)}</text>`
          : '';
        return `
          <g>
            <title>${b.date}: ${label} (${b.sessions} sessões)</title>
            <rect x="${x.toFixed(1)}" y="${y.toFixed(1)}" width="${barW.toFixed(1)}" height="${bh.toFixed(1)}" rx="3" class="chart-bar"></rect>
            ${dateTag}
          </g>`;
      })
      .join('');

    const maxLabel = metric === 'active_wall_seconds' ? fmtDuration(maxVal) : fmtInt(maxVal);
    el.timelineChart.innerHTML = `
      <svg viewBox="0 0 ${w} ${h}" class="chart-svg" role="img" aria-label="Evolução diária">
        <line x1="${padL}" y1="${padT + plotH}" x2="${w - padR}" y2="${padT + plotH}" class="chart-axis"></line>
        <text x="${padL}" y="13" class="chart-label">Máx: ${escapeHtml(maxLabel)} (últimos ${slice.length} dias com atividade)</text>
        ${bars}
      </svg>`;
  }

  function renderToolsChart(tools) {
    if (!tools.length) {
      el.toolsChart.innerHTML = '<div class="empty-state">Sem chamadas de ferramentas registradas.</div>';
      return;
    }

    const top = tools.slice(0, 10);
    const maxVal = Math.max(...top.map((t) => t.count), 1);
    const rowH = 22;
    const h = Math.max(120, top.length * rowH + 12);
    const w = 560;
    const labelW = 165;
    const valW = 55;
    const barArea = w - labelW - valW - 12;

    const rows = top
      .map((t, idx) => {
        const y = idx * rowH + 6;
        const bw = Math.max(3, (t.count / maxVal) * barArea);
        return `
          <g>
            <text x="4" y="${y + 13}" class="chart-label">${escapeHtml(t.name.slice(0, 24))}</text>
            <rect x="${labelW}" y="${y + 3}" width="${bw.toFixed(1)}" height="13" rx="3" class="chart-bar-secondary"></rect>
            <text x="${w - 4}" y="${y + 13}" text-anchor="end" class="chart-value">${fmtInt(t.count)}</text>
          </g>`;
      })
      .join('');

    el.toolsChart.innerHTML = `
      <svg viewBox="0 0 ${w} ${h}" class="chart-svg" role="img" aria-label="Top tool calls">
        ${rows}
      </svg>`;
  }

  function renderGroupTable(container, label, rows) {
    if (!rows.length) {
      container.innerHTML = '<div class="empty-state">Sem dados para agrupar.</div>';
      return;
    }

    container.innerHTML = `
      <table>
        <thead>
          <tr>
            <th>${escapeHtml(label)}</th>
            <th class="num">Sessões</th>
            <th class="num">Turnos (U/M)</th>
            <th class="num">Tools</th>
            <th class="num">Média Tokens</th>
            <th class="num">Valor (USD)</th>
            <th class="num">Wall Ativo</th>
            <th class="num">Wall Total</th>
          </tr>
        </thead>
        <tbody>
          ${rows
            .map(
              (r) => `
              <tr>
                <td><strong>${escapeHtml(r.key)}</strong></td>
                <td class="num">${r.sessions}</td>
                <td class="num">${fmtNum(r.avg_user_turns, 1)} / ${fmtNum(r.avg_model_turns, 1)}</td>
                <td class="num">${fmtNum(r.avg_tool_calls, 1)}</td>
                <td class="num">${r.sessions_with_tokens > 0 ? fmtInt(r.avg_tokens) : '-'}</td>
                <td class="num cost-val">${r.sessions_with_tokens > 0 ? fmtUSD(r.total_cost_usd) : '-'}</td>
                <td class="num">${fmtDuration(r.avg_active_wall_seconds)}</td>
                <td class="num">${fmtDuration(r.avg_total_wall_seconds)}</td>
              </tr>`
            )
            .join('')}
        </tbody>
      </table>`;
  }

  function getSortVal(s, key, useSubtree) {
    if (key === 'started_at') {
      const iso = s.started_at || s.last_modified_at || '';
      return iso ? new Date(iso).getTime() : 0;
    }
    if (useSubtree && s.subtree) {
      return Number(s.subtree[key] ?? s[key] ?? 0);
    }
    return Number(s[key] || 0);
  }

  function buildHierarchyRows(sessions) {
    const byKey = new Map();
    const byId = new Map();
    for (const s of sessions) {
      byKey.set(sessionKey(s), s);
      if (!byId.has(s.id)) byId.set(s.id, []);
      byId.get(s.id).push(s);
    }

    const childrenMap = new Map();
    const roots = [];

    for (const s of sessions) {
      let parent = null;
      if (s.parent_conversation_id) {
        const sameAppKey = `${s.app}:${s.parent_conversation_id}`;
        if (byKey.has(sameAppKey)) {
          parent = byKey.get(sameAppKey);
        } else if (byId.has(s.parent_conversation_id)) {
          parent = byId.get(s.parent_conversation_id)[0];
        }
      }
      if (parent && sessionKey(parent) !== sessionKey(s)) {
        const pk = sessionKey(parent);
        if (!childrenMap.has(pk)) childrenMap.set(pk, []);
        childrenMap.get(pk).push(s);
      } else {
        roots.push(s);
      }
    }

    const sortList = (list, useSubtree) =>
      [...list].sort((a, b) => {
        const va = getSortVal(a, state.sortKey, useSubtree);
        const vb = getSortVal(b, state.sortKey, useSubtree);
        return state.sortDir === 'asc' ? va - vb : vb - va;
      });

    const rows = [];
    const walk = (s, depth) => {
      const key = sessionKey(s);
      const kids = sortList(childrenMap.get(key) || [], false);
      rows.push({ session: s, depth, visibleChildren: kids });
      if (kids.length > 0 && state.expanded.has(key)) {
        for (const child of kids) {
          walk(child, depth + 1);
        }
      }
    };

    for (const r of sortList(roots, true)) {
      walk(r, 0);
    }
    return rows;
  }

  function renderSessionRow(row) {
    const s = row.session;
    const depth = Math.min(row.depth, 3);
    const key = sessionKey(s);
    const hasVisibleKids = row.visibleChildren.length > 0;
    const isExpanded = state.expanded.has(key);
    const useRollup = state.viewMode === 'tree' && s.subtree && s.descendant_count > 0;

    const appBadge = s.app === 'antigravity-cli' ? 'badge-cli' : 'badge-app';
    let typeHtml = '';
    if (s.is_subagent) {
      const agent = s.agent_name ? ` (${escapeHtml(s.agent_name)})` : '';
      const parentInfo = s.parent_title
        ? `<div class="sub-note">Pai: ${escapeHtml(s.parent_title)}</div>`
        : '';
      typeHtml = `<span class="badge badge-sub">Subagente${agent}</span>${parentInfo}`;
    } else if (s.descendant_count > 0) {
      const label = s.child_count === 1 ? '1 filha' : `${s.child_count} filhas`;
      const extra = s.descendant_count > s.child_count ? ` (${s.descendant_count} total)` : '';
      typeHtml = `<span class="badge badge-parent">Principal · ${label}${extra}</span>`;
    } else {
      typeHtml = '<span class="badge">Principal</span>';
    }

    let toggleHtml = '';
    if (state.viewMode === 'tree' && hasVisibleKids) {
      toggleHtml = `<button type="button" class="tree-toggle" data-toggle="${escapeHtml(key)}" aria-label="${isExpanded ? 'Recolher' : 'Expandir'}">${isExpanded ? '▼' : '▶'}</button>`;
    } else if (depth > 0) {
      toggleHtml = '<span class="tree-branch" aria-hidden="true">↳</span>';
    }

    const userTurns = useRollup ? s.subtree.user_turns : s.user_turns;
    const modelTurns = useRollup ? s.subtree.model_turns : s.model_turns;
    const toolCalls = useRollup ? s.subtree.tool_calls : s.tool_calls;
    const totalTokens = useRollup ? s.subtree.total_tokens : s.total_tokens;
    const inTok = useRollup ? s.subtree.input_tokens : s.input_tokens;
    const cacheTok = useRollup ? s.subtree.cache_read_tokens : s.cache_read_tokens;
    const outTok = useRollup ? s.subtree.output_tokens : s.output_tokens;
    const costUSD = useRollup ? s.subtree.estimated_cost_usd : s.estimated_cost_usd;
    const activeWall = useRollup ? s.subtree.active_wall_seconds : s.active_wall_seconds;
    const totalWall = useRollup ? s.subtree.total_wall_seconds : s.total_wall_seconds;

    const turnsCell = s.has_transcript
      ? `${userTurns} / ${modelTurns}` + (useRollup ? `<div class="sub-note">pai: ${s.user_turns}/${s.model_turns}</div>` : '')
      : `<span class="mono" title="Apenas metadados do banco (step_count); sem transcript.jsonl para calcular turnos, tools ou tokens">sem log (${s.step_count} steps)</span>`;

    const toolsCell = s.has_transcript
      ? `${fmtInt(toolCalls)}` + (useRollup && toolCalls !== s.tool_calls ? `<div class="sub-note">pai: ${fmtInt(s.tool_calls)}</div>` : '')
      : '-';

    const hasAnyTokens = s.has_token_telemetry || (useRollup && totalTokens > 0);
    const tokensCell = hasAnyTokens
      ? `<strong>${fmtInt(totalTokens)}</strong><div class="mono">${fmtInt(inTok)} / ${fmtInt(cacheTok)} / ${fmtInt(outTok)}</div>` +
        (useRollup && totalTokens !== s.total_tokens ? `<div class="sub-note">pai: ${fmtInt(s.total_tokens)}</div>` : '')
      : '<span class="mono">sem telemetria</span>';

    const costCell = hasAnyTokens
      ? `<span class="cost-val">${escapeHtml(fmtUSD(costUSD))}</span>` +
        (useRollup && Math.abs(costUSD - s.estimated_cost_usd) > 0.0001 ? `<div class="sub-note">pai: ${escapeHtml(fmtUSD(s.estimated_cost_usd))}</div>` : '')
      : '-';

    const activeCell = s.has_transcript
      ? fmtDuration(activeWall) + (useRollup && activeWall !== s.active_wall_seconds ? `<div class="sub-note">pai: ${fmtDuration(s.active_wall_seconds)}</div>` : '')
      : '-';

    const totalCell = s.has_transcript
      ? fmtDuration(totalWall) + (useRollup && totalWall !== s.total_wall_seconds ? `<div class="sub-note">pai: ${fmtDuration(s.total_wall_seconds)}</div>` : '')
      : '-';

    const ws = (s.workspaces || []).join(', ') || '-';
    const started = s.started_at || s.last_modified_at;
    const rowClasses = [
      'session-row-clickable',
      depth > 0 ? `row-child tree-depth-${depth}` : '',
    ]
      .filter(Boolean)
      .join(' ');

    return `
      <tr class="${rowClasses}" data-open-id="${escapeHtml(s.id)}" data-open-app="${escapeHtml(s.app)}">
        <td class="title-cell">
          <div class="tree-row-wrap">
            ${toggleHtml}
            <div>
              <button type="button" class="session-link" data-open-id="${escapeHtml(s.id)}" data-open-app="${escapeHtml(s.app)}">${escapeHtml(s.title)}</button>
              <div class="mono">${escapeHtml(s.id)}</div>
            </div>
          </div>
        </td>
        <td><span class="badge ${appBadge}">${escapeHtml(s.app)}</span></td>
        <td>${typeHtml}</td>
        <td>${escapeHtml(s.primary_model || (s.models && s.models.join(', ')) || '-')}</td>
        <td class="num">${escapeHtml(fmtDate(started))}</td>
        <td class="num">${turnsCell}</td>
        <td class="num">${toolsCell}</td>
        <td class="num">${tokensCell}</td>
        <td class="num">${costCell}</td>
        <td class="num">${activeCell}</td>
        <td class="num">${totalCell}</td>
        <td class="workspace-cell mono">${escapeHtml(ws)}</td>
      </tr>`;
  }

  function renderSessionsTable(sessions) {
    el.sessionCount.textContent = String(sessions.length);
    if (!sessions.length) {
      el.sessionsTbody.innerHTML = '<tr><td colspan="12" class="empty-state">Nenhuma sessão encontrada com os filtros atuais.</td></tr>';
      return;
    }

    let rows;
    if (state.viewMode === 'tree') {
      rows = buildHierarchyRows(sessions);
    } else {
      const sorted = [...sessions].sort((a, b) => {
        const va = getSortVal(a, state.sortKey, false);
        const vb = getSortVal(b, state.sortKey, false);
        return state.sortDir === 'asc' ? va - vb : vb - va;
      });
      rows = sorted.map((s) => ({ session: s, depth: 0, visibleChildren: [] }));
    }

    el.sessionsTbody.innerHTML = rows.map(renderSessionRow).join('');
  }

  async function openSessionDetail(app, id) {
    el.modalTitle.textContent = 'Carregando detalhes...';
    el.modalBadges.innerHTML = '';
    el.modalMeta.textContent = id;
    el.modalBody.innerHTML = '<div class="empty-state">Carregando transcrição e hierarquia...</div>';
    if (!el.modal.open) {
      el.modal.showModal();
    }

    const params = new URLSearchParams({ id });
    if (app) params.set('app', app);
    const res = await fetch(`/api/session?${params.toString()}`);
    if (!res.ok) {
      el.modalTitle.textContent = 'Erro ao carregar sessão';
      el.modalBody.innerHTML = `<div class="empty-state">HTTP ${res.status}</div>`;
      return;
    }
    const detail = await res.json();
    renderSessionModal(detail);
  }

  function renderSessionModal(detail) {
    const s = detail.session;
    const appBadge = s.app === 'antigravity-cli' ? 'badge-cli' : 'badge-app';
    const badges = [`<span class="badge ${appBadge}">${escapeHtml(s.app)}</span>`];
    if (s.is_subagent) {
      badges.push(`<span class="badge badge-sub">Subagente${s.agent_name ? ` (${escapeHtml(s.agent_name)})` : ''}</span>`);
    } else if (s.descendant_count > 0) {
      badges.push(`<span class="badge badge-parent">Sessão Pai · ${s.descendant_count} subagente(s)</span>`);
    } else {
      badges.push('<span class="badge">Sessão Principal</span>');
    }
    if (s.primary_model) {
      badges.push(`<span class="badge">${escapeHtml(s.primary_model)}</span>`);
    }

    el.modalBadges.innerHTML = badges.join('');
    el.modalTitle.textContent = s.title || s.id;

    const metaParts = [
      `ID: ${s.id}`,
      `Início: ${fmtDate(s.started_at || s.last_modified_at)}`,
    ];
    if (s.ended_at) metaParts.push(`Fim: ${fmtDate(s.ended_at)}`);
    if (s.workspaces && s.workspaces.length) metaParts.push(`Workspace: ${s.workspaces.join(', ')}`);
    if (s.parse_errors > 0) metaParts.push(`${s.parse_errors} linha(s) JSON ignorada(s)`);
    el.modalMeta.textContent = metaParts.join(' · ');

    const sections = [];

    if (detail.parent) {
      sections.push(`
        <section class="modal-section">
          <h3>Sessão Pai</h3>
          <div>
            <button type="button" class="link-btn" data-modal-open-id="${escapeHtml(detail.parent.id)}" data-modal-open-app="${escapeHtml(detail.parent.app)}">
              ${escapeHtml(detail.parent.title || detail.parent.id)}
            </button>
            <span class="mono">(${escapeHtml(detail.parent.id)})</span>
          </div>
        </section>`);
    } else if (s.parent_conversation_id) {
      sections.push(`
        <section class="modal-section">
          <h3>Sessão Pai</h3>
          <div class="mono">${escapeHtml(s.parent_conversation_id)}</div>
        </section>`);
    }

    if (s.subtree && s.descendant_count > 0) {
      const sub = s.subtree;
      const diffUser = sub.user_turns - s.user_turns;
      const diffModel = sub.model_turns - s.model_turns;
      const diffTools = sub.tool_calls - s.tool_calls;
      const diffIn = sub.input_tokens - s.input_tokens;
      const diffCache = sub.cache_read_tokens - s.cache_read_tokens;
      const diffOut = sub.output_tokens - s.output_tokens;
      const diffTot = sub.total_tokens - s.total_tokens;
      const diffCost = Math.max(0, sub.estimated_cost_usd - s.estimated_cost_usd);
      const diffActive = Math.max(0, sub.active_wall_seconds - s.active_wall_seconds);
      const diffTotalWall = Math.max(0, sub.total_wall_seconds - s.total_wall_seconds);

      sections.push(`
        <section class="modal-section">
          <h3>Resumo Consolidado (Pai + ${s.descendant_count} Subagente${s.descendant_count > 1 ? 's' : ''})</h3>
          <div class="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Escopo</th>
                  <th class="num">Turnos (U / M)</th>
                  <th class="num">Tool Calls</th>
                  <th class="num">Tokens In / Cache / Out</th>
                  <th class="num">Total Tokens</th>
                  <th class="num">Valor (USD)</th>
                  <th class="num">Wall Ativo</th>
                  <th class="num">Wall Total</th>
                </tr>
              </thead>
              <tbody>
                <tr>
                  <td><strong>Sessão Pai (própria)</strong></td>
                  <td class="num">${s.user_turns} / ${s.model_turns}</td>
                  <td class="num">${fmtInt(s.tool_calls)}</td>
                  <td class="num">${fmtInt(s.input_tokens)} / ${fmtInt(s.cache_read_tokens)} / ${fmtInt(s.output_tokens)}</td>
                  <td class="num">${fmtInt(s.total_tokens)}</td>
                  <td class="num cost-val">${fmtUSD(s.estimated_cost_usd)}</td>
                  <td class="num">${fmtDuration(s.active_wall_seconds)}</td>
                  <td class="num">${fmtDuration(s.total_wall_seconds)}</td>
                </tr>
                <tr>
                  <td><strong>Subagentes (${s.descendant_count})</strong></td>
                  <td class="num">${diffUser} / ${diffModel}</td>
                  <td class="num">${fmtInt(diffTools)}</td>
                  <td class="num">${fmtInt(diffIn)} / ${fmtInt(diffCache)} / ${fmtInt(diffOut)}</td>
                  <td class="num">${fmtInt(diffTot)}</td>
                  <td class="num cost-val">${fmtUSD(diffCost)}</td>
                  <td class="num">${fmtDuration(diffActive)}</td>
                  <td class="num">${fmtDuration(diffTotalWall)}</td>
                </tr>
                <tr>
                  <td><strong>Total da Árvore</strong></td>
                  <td class="num"><strong>${sub.user_turns} / ${sub.model_turns}</strong></td>
                  <td class="num"><strong>${fmtInt(sub.tool_calls)}</strong></td>
                  <td class="num"><strong>${fmtInt(sub.input_tokens)} / ${fmtInt(sub.cache_read_tokens)} / ${fmtInt(sub.output_tokens)}</strong></td>
                  <td class="num"><strong>${fmtInt(sub.total_tokens)}</strong></td>
                  <td class="num cost-val"><strong>${fmtUSD(sub.estimated_cost_usd)}</strong></td>
                  <td class="num"><strong>${fmtDuration(sub.active_wall_seconds)}</strong></td>
                  <td class="num"><strong>${fmtDuration(sub.total_wall_seconds)}</strong></td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>`);
    } else {
      sections.push(`
        <section class="modal-section">
          <h3>Métricas da Sessão</h3>
          <div class="kpi-grid">
            <article class="kpi-card">
              <div class="kpi-label">Turnos (U / M)</div>
              <div class="kpi-value">${s.user_turns} / ${s.model_turns}</div>
              <div class="kpi-sub">Steps totais: ${s.step_count}</div>
            </article>
            <article class="kpi-card">
              <div class="kpi-label">Tool Calls</div>
              <div class="kpi-value">${fmtInt(s.tool_calls)}</div>
            </article>
            <article class="kpi-card">
              <div class="kpi-label">Tokens &amp; Valor</div>
              <div class="kpi-hero-row">
                <div class="kpi-value">${s.has_token_telemetry ? fmtCompact(s.total_tokens) : '-'}</div>
                <div class="kpi-cost">${s.has_token_telemetry ? fmtUSD(s.estimated_cost_usd) : '-'}</div>
              </div>
              <div class="kpi-sub">In ${fmtInt(s.input_tokens)} · Cache ${fmtInt(s.cache_read_tokens)} · Out ${fmtInt(s.output_tokens)}</div>
            </article>
            <article class="kpi-card">
              <div class="kpi-label">Wall Time (Ativo / Total)</div>
              <div class="kpi-value">${fmtDuration(s.active_wall_seconds)}</div>
              <div class="kpi-sub">Total sessão: ${fmtDuration(s.total_wall_seconds)}</div>
            </article>
          </div>
        </section>`);
    }

    if (detail.children && detail.children.length > 0) {
      sections.push(`
        <section class="modal-section">
          <h3>Subagentes Filhos (${detail.children.length})</h3>
          <div class="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Subagente</th>
                  <th>Agente</th>
                  <th>Modelo</th>
                  <th class="num">Turnos (U / M)</th>
                  <th class="num">Tools</th>
                  <th class="num">Tokens</th>
                  <th class="num">Valor (USD)</th>
                  <th class="num">Wall Ativo</th>
                  <th class="num">Wall Total</th>
                </tr>
              </thead>
              <tbody>
                ${detail.children
                  .map(
                    (c) => `
                    <tr>
                      <td>
                        <button type="button" class="link-btn" data-modal-open-id="${escapeHtml(c.id)}" data-modal-open-app="${escapeHtml(c.app)}">${escapeHtml(c.title || c.id)}</button>
                        <div class="mono">${escapeHtml(c.id)}</div>
                      </td>
                      <td>${escapeHtml(c.agent_name || '-')}</td>
                      <td>${escapeHtml(c.primary_model || '-')}</td>
                      <td class="num">${c.has_transcript ? `${c.user_turns} / ${c.model_turns}` : `steps: ${c.step_count}`}</td>
                      <td class="num">${c.has_transcript ? fmtInt(c.tool_calls) : '-'}</td>
                      <td class="num">${c.has_token_telemetry ? fmtInt(c.total_tokens) : '-'}</td>
                      <td class="num cost-val">${c.has_token_telemetry ? fmtUSD(c.estimated_cost_usd) : '-'}</td>
                      <td class="num">${c.has_transcript ? fmtDuration(c.active_wall_seconds) : '-'}</td>
                      <td class="num">${c.has_transcript ? fmtDuration(c.total_wall_seconds) : '-'}</td>
                    </tr>`
                  )
                  .join('')}
              </tbody>
            </table>
          </div>
        </section>`);
    }

    const toolEntries = Object.entries(s.tool_breakdown || {}).sort((a, b) => b[1] - a[1]);
    if (toolEntries.length > 0) {
      sections.push(`
        <section class="modal-section">
          <h3>Ferramentas Utilizadas nesta Sessão</h3>
          <div class="tool-pills">
            ${toolEntries
              .map(([name, count]) => `<span class="badge">${escapeHtml(name)}: <strong>${fmtInt(count)}</strong></span>`)
              .join('')}
          </div>
        </section>`);
    }

    if (detail.turns && detail.turns.length > 0) {
      sections.push(`
        <section class="modal-section">
          <h3>Detalhamento por Turno (${detail.turns.length})</h3>
          <div class="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>#</th>
                  <th>Prompt / Contexto</th>
                  <th>Modelo(s)</th>
                  <th class="num">Chamadas</th>
                  <th class="num">Tools</th>
                  <th class="num">Tokens (In / Cache / Out)</th>
                  <th class="num">Valor (USD)</th>
                  <th class="num">Duração Ativa</th>
                </tr>
              </thead>
              <tbody>
                ${detail.turns
                  .map((t) => {
                    const toolsList = Object.entries(t.tool_breakdown || {})
                      .sort((a, b) => b[1] - a[1])
                      .map(([k, v]) => `${k} (${v})`)
                      .join(', ');
                    return `
                      <tr>
                        <td class="num"><strong>#${t.index}</strong><div class="mono">${escapeHtml(t.kind)}</div></td>
                        <td class="prompt-preview">${escapeHtml(t.prompt_preview || '-')}</td>
                        <td>${escapeHtml((t.models || []).join(', ') || '-')}</td>
                        <td class="num">${t.model_turns}</td>
                        <td class="num">${t.tool_calls}${toolsList ? `<div class="sub-note">${escapeHtml(toolsList)}</div>` : ''}</td>
                        <td class="num">${t.total_tokens > 0 ? `<strong>${fmtInt(t.total_tokens)}</strong><div class="mono">${fmtInt(t.input_tokens)} / ${fmtInt(t.cache_read_tokens)} / ${fmtInt(t.output_tokens)}</div>` : '-'}</td>
                        <td class="num cost-val">${t.total_tokens > 0 ? fmtUSD(t.estimated_cost_usd) : '-'}</td>
                        <td class="num">${fmtDuration(t.active_wall_seconds)}</td>
                      </tr>`;
                  })
                  .join('')}
              </tbody>
            </table>
          </div>
        </section>`);
    }

    el.modalBody.innerHTML = sections.join('');
  }

  for (const input of [el.app, el.model, el.subagent, el.from, el.to, el.telemetry]) {
    input.addEventListener('change', fetchStats);
  }

  let searchTimer = null;
  el.search.addEventListener('input', () => {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(fetchStats, 200);
  });

  document.querySelectorAll('.btn-chip[data-days]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const days = btn.dataset.days;
      if (days === 'all') {
        el.from.value = '';
        el.to.value = '';
      } else {
        const end = new Date();
        const start = new Date();
        start.setDate(end.getDate() - Number(days));
        el.from.value = start.toISOString().slice(0, 10);
        el.to.value = end.toISOString().slice(0, 10);
      }
      fetchStats();
    });
  });

  document.querySelectorAll('#timeline-metric-tabs .tab').forEach((tab) => {
    tab.addEventListener('click', () => {
      document.querySelectorAll('#timeline-metric-tabs .tab').forEach((t) => t.classList.remove('active'));
      tab.classList.add('active');
      state.timelineMetric = tab.dataset.metric;
      if (state.data) renderTimeline(state.data.summary.timeline || []);
    });
  });

  document.querySelectorAll('#view-mode-tabs .tab').forEach((tab) => {
    tab.addEventListener('click', () => {
      document.querySelectorAll('#view-mode-tabs .tab').forEach((t) => t.classList.remove('active'));
      tab.classList.add('active');
      state.viewMode = tab.dataset.view;
      render();
    });
  });

  el.btnExpandAll.addEventListener('click', () => {
    if (!state.data) return;
    for (const s of state.data.sessions || []) {
      if (s.child_count > 0) state.expanded.add(sessionKey(s));
    }
    renderSessionsTable(state.data.sessions || []);
  });

  el.btnCollapseAll.addEventListener('click', () => {
    state.expanded.clear();
    if (state.data) renderSessionsTable(state.data.sessions || []);
  });

  el.sessionsTbody.addEventListener('click', (ev) => {
    const toggleBtn = ev.target.closest('[data-toggle]');
    if (toggleBtn) {
      const key = toggleBtn.dataset.toggle;
      if (state.expanded.has(key)) {
        state.expanded.delete(key);
      } else {
        state.expanded.add(key);
      }
      if (state.data) renderSessionsTable(state.data.sessions || []);
      return;
    }

    const rowTarget = ev.target.closest('[data-open-id]');
    if (rowTarget) {
      openSessionDetail(rowTarget.dataset.openApp || '', rowTarget.dataset.openId);
    }
  });

  el.modalBody.addEventListener('click', (ev) => {
    const navBtn = ev.target.closest('[data-modal-open-id]');
    if (navBtn) {
      openSessionDetail(navBtn.dataset.modalOpenApp || '', navBtn.dataset.modalOpenId);
    }
  });

  el.modalClose.addEventListener('click', () => el.modal.close());
  el.modal.addEventListener('click', (ev) => {
    if (ev.target === el.modal) el.modal.close();
  });

  document.querySelectorAll('#sessions-table th.sortable').forEach((th) => {
    th.addEventListener('click', () => {
      const key = th.dataset.sort;
      if (state.sortKey === key) {
        state.sortDir = state.sortDir === 'desc' ? 'asc' : 'desc';
      } else {
        state.sortKey = key;
        state.sortDir = 'desc';
      }
      if (state.data) renderSessionsTable(state.data.sessions || []);
    });
  });

  el.btnRefresh.addEventListener('click', refreshFromDisk);
  fetchStats();
})();
