(() => {
  const STORAGE_THEME = 'ag_stats_theme';
  const STORAGE_LANG = 'ag_stats_lang';

  function detectInitialLang() {
    try {
      const saved = localStorage.getItem(STORAGE_LANG);
      if (saved === 'pt-BR' || saved === 'en') return saved;
    } catch (_) {}
    const nav = (navigator.language || '').toLowerCase();
    return nav.startsWith('en') ? 'en' : 'pt-BR';
  }

  function detectInitialTheme() {
    try {
      const saved = localStorage.getItem(STORAGE_THEME);
      if (saved === 'light' || saved === 'dark') return saved;
    } catch (_) {}
    if (window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches) {
      return 'dark';
    }
    return 'light';
  }

  const STORAGE_PROJECTS = 'ag_stats_projects';
  const STORAGE_PROJECTS_OPEN = 'ag_stats_projects_open';
  const STORAGE_FILTERS_OPEN = 'ag_stats_filters_open';
  const PROJECTS_COLLAPSED = 12;
  const MODELS_COLLAPSED = 12;

  function loadFiltersPanelOpen() {
    try {
      return localStorage.getItem(STORAGE_FILTERS_OPEN) === 'true';
    } catch (_) {
      return false;
    }
  }

  function loadProjectsPanelOpen() {
    try {
      return localStorage.getItem(STORAGE_PROJECTS_OPEN) === 'true';
    } catch (_) {
      return false;
    }
  }

  function loadSelectedProjects() {
    try {
      const saved = JSON.parse(localStorage.getItem(STORAGE_PROJECTS) || '[]');
      if (Array.isArray(saved)) return new Set(saved.filter((k) => typeof k === 'string'));
    } catch (_) {}
    return new Set();
  }

  function saveSelectedProjects() {
    try {
      localStorage.setItem(STORAGE_PROJECTS, JSON.stringify([...state.projects]));
    } catch (_) {}
  }

  const state = {
    data: null,
    sortKey: 'started_at',
    sortDir: 'desc',
    timelineMetric: 'total_tokens',
    modelsMetric: 'total_tokens',
    viewMode: 'tree', // 'tree' or 'flat'
    expanded: new Set(),
    facetsLoaded: false,
    apps: new Set(),
    models: new Set(),
    allApps: [],
    allModels: [],
    modelsQuery: '',
    modelsExpanded: false,
    filtersPanelOpen: loadFiltersPanelOpen(),
    projects: loadSelectedProjects(),
    projectSort: 'cost',
    projectQuery: '',
    projectsExpanded: false,
    projectsPanelOpen: loadProjectsPanelOpen(),
    projectItems: [],
    lang: detectInitialLang(),
    theme: detectInitialTheme(),
    lastModalDetail: null,
  };

  const el = {
    coverage: document.getElementById('coverage-line'),
    warnings: document.getElementById('warnings-banner'),
    filtersSection: document.getElementById('filters-panel'),
    filtersToggle: document.getElementById('filters-toggle'),
    filtersExpandBtn: document.getElementById('filters-expand-btn'),
    filtersBadges: document.getElementById('filters-badges'),
    filtersSummary: document.getElementById('filters-summary'),
    filtersClearInline: document.getElementById('filters-clear-inline'),
    appsList: document.getElementById('filter-apps-list'),
    appsClear: document.getElementById('filter-apps-clear'),
    modelsList: document.getElementById('filter-models-list'),
    modelsSearch: document.getElementById('filter-models-search'),
    modelsClear: document.getElementById('filter-models-clear'),
    modelsCount: document.getElementById('filter-models-count'),
    modelsMore: document.getElementById('filter-models-more'),
    projectsSection: document.getElementById('projects-panel'),
    projectsToggle: document.getElementById('projects-toggle'),
    projectsExpandBtn: document.getElementById('projects-expand-btn'),
    projectsBadges: document.getElementById('projects-badges'),
    projectsClearInline: document.getElementById('projects-clear-inline'),
    projectsList: document.getElementById('projects-list'),
    projectsSearch: document.getElementById('projects-search'),
    projectsSummary: document.getElementById('projects-summary'),
    projectsSort: document.getElementById('projects-sort-tabs'),
    projectsClear: document.getElementById('projects-clear'),
    projectsVisible: document.getElementById('projects-select-visible'),
    projectsMore: document.getElementById('projects-more'),
    projectsCount: document.getElementById('projects-count'),
    btnResetFilters: document.getElementById('btn-reset-filters'),
    subagent: document.getElementById('filter-subagent'),
    from: document.getElementById('filter-from'),
    to: document.getElementById('filter-to'),
    search: document.getElementById('filter-search'),
    telemetry: document.getElementById('filter-telemetry'),
    kpiGrid: document.getElementById('kpi-grid'),
    timelineStats: document.getElementById('timeline-stats'),
    timelineChart: document.getElementById('timeline-chart'),
    toolsChart: document.getElementById('tools-chart'),
    modelsChart: document.getElementById('models-chart'),
    chartTooltip: document.getElementById('chart-tooltip'),
    byModelTable: document.getElementById('by-model-table'),
    sessionCount: document.getElementById('session-count'),
    sessionsList: document.getElementById('sessions-list'),
    sessionSortKey: document.getElementById('session-sort-key'),
    sessionSortDir: document.getElementById('session-sort-dir'),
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

  function tr(key, vars) {
    return window.AGStatsI18n.t(state.lang, key, vars);
  }

  function numberLocale() {
    return state.lang === 'en' ? 'en-US' : 'pt-BR';
  }

  function applyTheme(theme) {
    state.theme = theme === 'dark' ? 'dark' : 'light';
    document.documentElement.setAttribute('data-theme', state.theme);
    try {
      localStorage.setItem(STORAGE_THEME, state.theme);
    } catch (_) {}
    document.querySelectorAll('#theme-switcher .seg-btn').forEach((btn) => {
      btn.classList.toggle('active', btn.dataset.themeVal === state.theme);
    });
  }

  function applyStaticTranslations() {
    document.documentElement.lang = state.lang;
    document.title = tr('page_title');

    document.querySelectorAll('[data-i18n]').forEach((node) => {
      node.textContent = tr(node.dataset.i18n);
    });
    document.querySelectorAll('[data-i18n-placeholder]').forEach((node) => {
      node.placeholder = tr(node.dataset.i18nPlaceholder);
    });
    document.querySelectorAll('[data-i18n-title]').forEach((node) => {
      node.title = tr(node.dataset.i18nTitle);
    });

    // Sync sort controls with current sort state.
    updateSortHeaders();
  }

  function applyLanguage(lang) {
    state.lang = lang === 'en' ? 'en' : 'pt-BR';
    try {
      localStorage.setItem(STORAGE_LANG, state.lang);
    } catch (_) {}
    document.querySelectorAll('#lang-switcher .seg-btn').forEach((btn) => {
      btn.classList.toggle('active', btn.dataset.lang === state.lang);
    });
    applyStaticTranslations();
    if (state.data) {
      render();
    }
    if (el.modal.open && state.lastModalDetail) {
      renderSessionModal(state.lastModalDetail);
    }
  }

  function updateSortHeaders() {
    if (el.sessionSortKey) {
      el.sessionSortKey.value = state.sortKey;
    }
    if (el.sessionSortDir) {
      el.sessionSortDir.textContent = state.sortDir === 'asc' ? '↑' : '↓';
    }
  }

  function sessionKey(s) {
    return `${s.app}:${s.id}`;
  }

  function buildQueryParams() {
    const params = new URLSearchParams();
    for (const a of state.apps) params.append('app', a);
    for (const m of state.models) params.append('model', m);
    for (const key of state.projects) params.append('project', key);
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
      el.coverage.textContent = tr('load_error', { status: res.status });
      return;
    }
    state.data = await res.json();
    populateFacets(state.data.facets);
    render();
  }

  async function refreshFromDisk() {
    el.btnRefresh.disabled = true;
    el.btnRefresh.textContent = tr('btn_refreshing');
    try {
      await fetch('/api/refresh', { method: 'POST' });
      state.facetsLoaded = false;
      await fetchStats();
    } finally {
      el.btnRefresh.disabled = false;
      el.btnRefresh.textContent = tr('btn_refresh');
    }
  }

  function populateFacets(facets) {
    if (!facets) return;
    if (!state.facetsLoaded) {
      state.allApps = [...(facets.apps || [])];
      state.allModels = [...(facets.models || [])];
      state.facetsLoaded = true;
    }
    renderFilterMultiLists();
  }

  function renderFilterMultiLists() {
    if (el.appsList) {
      el.appsList.innerHTML = state.allApps
        .map((a) => {
          const checked = state.apps.has(a);
          return `
            <label class="filter-chip${checked ? ' selected' : ''}">
              <input type="checkbox" data-filter-app="${escapeHtml(a)}" ${checked ? 'checked' : ''} />
              <span class="filter-chip-check" aria-hidden="true">✓</span>
              <span>${escapeHtml(a)}</span>
            </label>`;
        })
        .join('');
    }
    if (el.appsClear) {
      el.appsClear.classList.toggle('hidden', state.apps.size === 0);
    }

    if (el.modelsCount) {
      el.modelsCount.textContent = state.models.size > 0
        ? tr('models_count_sel', { sel: state.models.size, n: state.allModels.length })
        : tr('models_count_all', { n: state.allModels.length });
    }

    if (el.modelsList) {
      const q = state.modelsQuery.trim().toLowerCase();
      const filtered = state.allModels.filter((m) => !q || m.toLowerCase().includes(q));
      const collapsed = !state.modelsExpanded && !q;
      const visible = collapsed
        ? filtered.filter((m, idx) => idx < MODELS_COLLAPSED || state.models.has(m))
        : filtered;

      if (!visible.length) {
        el.modelsList.innerHTML = `<span class="subtitle">${escapeHtml(tr('models_no_match'))}</span>`;
      } else {
        el.modelsList.innerHTML = visible
          .map((m) => {
            const checked = state.models.has(m);
            return `
              <label class="filter-chip${checked ? ' selected' : ''}">
                <input type="checkbox" data-filter-model="${escapeHtml(m)}" ${checked ? 'checked' : ''} />
                <span class="filter-chip-check" aria-hidden="true">✓</span>
                <span>${escapeHtml(m)}</span>
              </label>`;
          })
          .join('');
      }

      if (el.modelsMore) {
        const hiddenCount = filtered.length - visible.length;
        const showToggle = hiddenCount > 0 || (state.modelsExpanded && filtered.length > MODELS_COLLAPSED && !q);
        el.modelsMore.classList.toggle('hidden', !showToggle);
        el.modelsMore.textContent = hiddenCount > 0
          ? tr('projects_show_all', { count: hiddenCount })
          : tr('projects_show_less');
      }
    }
    if (el.modelsClear) {
      el.modelsClear.classList.toggle('hidden', state.models.size === 0);
    }
  }

  function fmtNum(v, decimals = 1) {
    return Number(v || 0).toLocaleString(numberLocale(), {
      minimumFractionDigits: decimals,
      maximumFractionDigits: decimals,
    });
  }

  function fmtInt(v) {
    return Math.round(Number(v || 0)).toLocaleString(numberLocale());
  }

  function fmtCompact(v) {
    const n = Number(v || 0);
    const abs = Math.abs(n);
    const fmtScaled = (val, suffix) => {
      const decimals = val >= 100 ? 0 : val >= 10 ? 1 : 2;
      return `${val.toLocaleString(numberLocale(), {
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
    return `${((part / total) * 100).toLocaleString(numberLocale(), {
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
    if (s < 60) {
      return `${Number(s.toFixed(1)).toLocaleString(numberLocale(), {
        minimumFractionDigits: 1,
        maximumFractionDigits: 1,
      })}s`;
    }
    const total = Math.floor(s);
    const h = Math.floor(total / 3600);
    const m = Math.floor((total % 3600) / 60);
    const rem = total % 60;
    if (h > 0) return `${h}h ${String(m).padStart(2, '0')}m ${String(rem).padStart(2, '0')}s`;
    return `${m}m ${String(rem).padStart(2, '0')}s`;
  }

  function fmtSessionCount(n) {
    const count = Number(n || 0);
    return tr(count === 1 ? 'kpi_sessions_count_one' : 'kpi_sessions_count', { n: fmtInt(count) });
  }

  function fmtDayCount(n) {
    const count = Number(n || 0);
    return tr(count === 1 ? 'timeline_days_one' : 'timeline_days_many', { n: fmtInt(count) });
  }

  function shortUUID(id) {
    const s = String(id || '');
    if (s.length <= 16) return s;
    return `${s.slice(0, 8)}…${s.slice(-4)}`;
  }

  function fmtDate(iso) {
    if (!iso) return '-';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return '-';
    return d.toLocaleString(numberLocale(), {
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

  function hasPanelFilters() {
    return (
      state.apps.size > 0 ||
      state.models.size > 0 ||
      (el.subagent.value && el.subagent.value !== 'all') ||
      (el.telemetry.value && el.telemetry.value !== 'tokens') ||
      Boolean(el.from.value) ||
      Boolean(el.to.value) ||
      Boolean(el.search.value.trim())
    );
  }

  function hasActiveFilters() {
    return hasPanelFilters() || state.projects.size > 0;
  }

  function setFiltersPanelOpen(open) {
    state.filtersPanelOpen = Boolean(open);
    try {
      localStorage.setItem(STORAGE_FILTERS_OPEN, state.filtersPanelOpen ? 'true' : 'false');
    } catch (_) {}
    if (el.filtersSection) {
      el.filtersSection.classList.toggle('collapsed', !state.filtersPanelOpen);
    }
    if (el.filtersToggle) {
      el.filtersToggle.setAttribute('aria-expanded', state.filtersPanelOpen ? 'true' : 'false');
      const chev = el.filtersToggle.querySelector('.panel-chevron');
      if (chev) chev.textContent = state.filtersPanelOpen ? '▾' : '▸';
    }
    if (el.filtersExpandBtn) {
      el.filtersExpandBtn.textContent = tr(state.filtersPanelOpen ? 'filters_collapse' : 'filters_expand');
    }
  }

  function renderFiltersHeader() {
    setFiltersPanelOpen(state.filtersPanelOpen);
    const items = [];
    for (const a of state.apps) {
      items.push({ kind: 'app', val: a, label: tr('badge_origin', { val: a }) });
    }
    for (const m of state.models) {
      items.push({ kind: 'model', val: m, label: tr('badge_model', { val: m }) });
    }
    if (el.subagent.value && el.subagent.value !== 'all') {
      const opt = el.subagent.options[el.subagent.selectedIndex];
      items.push({ kind: 'subagent', val: el.subagent.value, label: tr('badge_subagent', { val: opt ? opt.textContent : el.subagent.value }) });
    }
    if (el.telemetry.value && el.telemetry.value !== 'tokens') {
      const opt = el.telemetry.options[el.telemetry.selectedIndex];
      items.push({ kind: 'telemetry', val: el.telemetry.value, label: tr('badge_telemetry', { val: opt ? opt.textContent : el.telemetry.value }) });
    }
    if (el.from.value) {
      items.push({ kind: 'from', val: el.from.value, label: tr('badge_from', { val: el.from.value }) });
    }
    if (el.to.value) {
      items.push({ kind: 'to', val: el.to.value, label: tr('badge_to', { val: el.to.value }) });
    }
    if (el.search.value.trim()) {
      items.push({ kind: 'search', val: el.search.value.trim(), label: tr('badge_search', { val: el.search.value.trim() }) });
    }

    if (el.filtersBadges) {
      if (!items.length) {
        el.filtersBadges.innerHTML = `<span class="proj-badge proj-badge-all">${escapeHtml(tr('filters_default_badge'))}</span>`;
      } else {
        el.filtersBadges.innerHTML = items
          .map((item) => {
            const rmLabel = tr('filter_remove_badge', { name: item.label });
            return `
              <span class="proj-badge">
                <span>${escapeHtml(item.label)}</span>
                <button type="button" class="proj-badge-remove" data-remove-filter-kind="${escapeHtml(item.kind)}" data-remove-filter-val="${escapeHtml(item.val)}" aria-label="${escapeHtml(rmLabel)}" title="${escapeHtml(rmLabel)}">×</button>
              </span>`;
          })
          .join('');
      }
    }

    if (el.filtersClearInline) {
      el.filtersClearInline.classList.toggle('hidden', !hasPanelFilters());
    }
    if (el.filtersSummary) {
      if (items.length === 0) {
        el.filtersSummary.textContent = tr('filters_summary_none');
      } else if (items.length === 1) {
        el.filtersSummary.textContent = tr('filters_summary_one');
      } else {
        el.filtersSummary.textContent = tr('filters_summary_many', { n: items.length });
      }
    }
  }

  function updateResetFiltersButton() {
    if (el.btnResetFilters) {
      el.btnResetFilters.classList.toggle('hidden', !hasActiveFilters());
    }
    renderFiltersHeader();
  }

  function render() {
    const data = state.data;
    if (!data) return;
    const sum = data.summary;

    updateResetFiltersButton();

    const nonEmpty = Math.max(0, (data.total_available || sum.total_sessions) - (data.empty_sessions || 0));
    const emptyNote = data.empty_sessions > 0
      ? tr('coverage_empty_note', { count: data.empty_sessions })
      : '';
    el.coverage.textContent = tr(sum.total_sessions === 1 ? 'coverage_line_one' : 'coverage_line', {
      total: sum.total_sessions,
      main: sum.main_sessions,
      sub: sum.subagent_sessions,
      nonEmpty,
      emptyNote,
    });

    if (data.warnings && data.warnings.length > 0) {
      el.warnings.classList.remove('hidden');
      el.warnings.textContent = `${tr('warnings_prefix')}${data.warnings.join(' | ')}`;
    } else {
      el.warnings.classList.add('hidden');
      el.warnings.textContent = '';
    }

    renderProjects(data.facets.projects || []);

    const isTree = state.viewMode === 'tree';
    el.btnExpandAll.classList.toggle('hidden', !isTree);
    el.btnCollapseAll.classList.toggle('hidden', !isTree);

    renderKPIs(sum);
    renderModelsRanking(sum.by_model || []);
    renderTimeline(sum.timeline || []);
    renderToolsChart(sum.top_tools || []);
    renderGroupTable(el.byModelTable, tr('grp_model'), sum.by_model || []);
    renderSessionsTable(data.sessions || []);
  }

  function renderTokenBar(inTok, cacheTok, outTok) {
    const total = Number(inTok || 0) + Number(cacheTok || 0) + Number(outTok || 0);
    if (total <= 0) {
      return '<svg viewBox="0 0 100 8" class="tok-bar" aria-hidden="true"></svg>';
    }
    const wIn = (inTok / total) * 100;
    const wCache = (cacheTok / total) * 100;
    const wOut = Math.max(0, 100 - wIn - wCache);
    return `
      <svg viewBox="0 0 100 8" preserveAspectRatio="none" class="tok-bar" aria-hidden="true">
        <rect x="0" y="0" width="${wIn.toFixed(2)}" height="8" class="tok-in"></rect>
        <rect x="${wIn.toFixed(2)}" y="0" width="${wCache.toFixed(2)}" height="8" class="tok-cache"></rect>
        <rect x="${(wIn + wCache).toFixed(2)}" y="0" width="${wOut.toFixed(2)}" height="8" class="tok-out"></rect>
      </svg>`;
  }

  function renderKPIs(sum) {
    const totalPromptTok = sum.total_input_tokens + sum.total_cache_read_tokens;
    const cacheHitPct = fmtPct(sum.total_cache_read_tokens, totalPromptTok);
    const telemetryPct = fmtPct(sum.sessions_with_tokens, sum.total_sessions);
    const modelPerUser = sum.total_user_turns > 0
      ? fmtNum(sum.total_model_turns / sum.total_user_turns, 1)
      : fmtNum(0, 1);
    const avgTurnSec = sum.total_user_turns > 0
      ? sum.total_active_wall_seconds / sum.total_user_turns
      : 0;

    el.kpiGrid.innerHTML = `
      <article class="kpi-card">
        <div class="kpi-head">
          <div class="kpi-label">${escapeHtml(tr('kpi_tokens_acc'))}</div>
          <span class="kpi-tag kpi-pill-ok">${escapeHtml(fmtSessionCount(sum.sessions_with_tokens))}</span>
        </div>
        <div class="kpi-hero-row">
          <div class="kpi-value" title="${escapeHtml(tr('kpi_tokens_title', { n: fmtInt(sum.total_tokens) }))}">${escapeHtml(fmtCompact(sum.total_tokens))}</div>
          <div class="kpi-cost" title="${escapeHtml(tr('kpi_cost_title', { saved: fmtUSD(sum.total_cache_saved_usd) }))}">${escapeHtml(fmtUSD(sum.total_cost_usd))}</div>
        </div>
        ${renderTokenBar(sum.total_input_tokens, sum.total_cache_read_tokens, sum.total_output_tokens)}
        <div class="kv-list">
          <div class="kv-row" title="${escapeHtml(fmtInt(sum.total_input_tokens))}">
            <span class="kv-key"><span class="dot dot-in"></span>${escapeHtml(tr('kpi_input'))}</span>
            <span class="kv-val">${escapeHtml(fmtCompact(sum.total_input_tokens))} · ${escapeHtml(fmtUSD(sum.total_input_cost_usd))}</span>
          </div>
          <div class="kv-row" title="${escapeHtml(fmtInt(sum.total_cache_read_tokens))}">
            <span class="kv-key"><span class="dot dot-cache"></span>${escapeHtml(tr('kpi_cache_read'))}</span>
            <span class="kv-val">${escapeHtml(fmtCompact(sum.total_cache_read_tokens))} · ${escapeHtml(fmtUSD(sum.total_cache_read_cost_usd))}</span>
          </div>
          <div class="kv-row" title="${escapeHtml(fmtInt(sum.total_output_tokens))}">
            <span class="kv-key"><span class="dot dot-out"></span>${escapeHtml(tr('kpi_output'))}</span>
            <span class="kv-val">${escapeHtml(fmtCompact(sum.total_output_tokens))} · ${escapeHtml(fmtUSD(sum.total_output_cost_usd))}</span>
          </div>
          <div class="kv-row">
            <span class="kv-key">${escapeHtml(tr('kpi_cache_hit'))}</span>
            <span class="kv-val">${escapeHtml(cacheHitPct)} · ${escapeHtml(tr('kpi_saved_short', { saved: fmtUSD(sum.total_cache_saved_usd) }))}</span>
          </div>
        </div>
      </article>

      <article class="kpi-card">
        <div class="kpi-head">
          <div class="kpi-label">${escapeHtml(tr('kpi_tokens_avg'))}</div>
          <span class="kpi-tag">${escapeHtml(tr('kpi_coverage', { pct: telemetryPct }))}</span>
        </div>
        <div class="kpi-hero-row">
          <div class="kpi-value" title="${escapeHtml(tr('kpi_avg_tokens_title', { n: fmtInt(sum.avg_tokens) }))}">${escapeHtml(fmtCompact(sum.avg_tokens))}</div>
          <div class="kpi-cost" title="${escapeHtml(tr('kpi_avg_cost_title'))}">${escapeHtml(fmtUSD(sum.avg_cost_usd))}</div>
        </div>
        ${renderTokenBar(sum.avg_input_tokens, sum.avg_cache_read_tokens, sum.avg_output_tokens)}
        <div class="kv-list">
          <div class="kv-row" title="${escapeHtml(fmtInt(sum.avg_input_tokens))}">
            <span class="kv-key"><span class="dot dot-in"></span>${escapeHtml(tr('kpi_input_avg'))}</span>
            <span class="kv-val">${escapeHtml(fmtCompact(sum.avg_input_tokens))} (${escapeHtml(fmtPct(sum.avg_input_tokens, sum.avg_tokens))})</span>
          </div>
          <div class="kv-row" title="${escapeHtml(fmtInt(sum.avg_cache_read_tokens))}">
            <span class="kv-key"><span class="dot dot-cache"></span>${escapeHtml(tr('kpi_cache_avg'))}</span>
            <span class="kv-val">${escapeHtml(fmtCompact(sum.avg_cache_read_tokens))} (${escapeHtml(fmtPct(sum.avg_cache_read_tokens, sum.avg_tokens))})</span>
          </div>
          <div class="kv-row" title="${escapeHtml(fmtInt(sum.avg_output_tokens))}">
            <span class="kv-key"><span class="dot dot-out"></span>${escapeHtml(tr('kpi_output_avg'))}</span>
            <span class="kv-val">${escapeHtml(fmtCompact(sum.avg_output_tokens))} (${escapeHtml(fmtPct(sum.avg_output_tokens, sum.avg_tokens))})</span>
          </div>
          <div class="kv-row">
            <span class="kv-key">${escapeHtml(tr('kpi_with_telemetry'))}</span>
            <span class="kv-val">${fmtInt(sum.sessions_with_tokens)} / ${fmtInt(sum.total_sessions)}</span>
          </div>
        </div>
      </article>

      <article class="kpi-card">
        <div class="kpi-head">
          <div class="kpi-label">${escapeHtml(tr('kpi_turns_tools'))}</div>
          <span class="kpi-tag">${escapeHtml(fmtSessionCount(sum.sessions_with_transcript))}</span>
        </div>
        <div class="kpi-dual">
          <div class="kpi-dual-item">
            <div class="kpi-dual-value">${escapeHtml(fmtNum(sum.avg_user_turns, 2))}</div>
            <div class="kpi-dual-label">${escapeHtml(tr('kpi_user_per_session'))}</div>
          </div>
          <div class="kpi-dual-item">
            <div class="kpi-dual-value">${escapeHtml(fmtNum(sum.avg_model_turns, 2))}</div>
            <div class="kpi-dual-label">${escapeHtml(tr('kpi_model_per_session'))}</div>
          </div>
        </div>
        <div class="kv-list">
          <div class="kv-row">
            <span class="kv-key">${escapeHtml(tr('kpi_total_turns'))}</span>
            <span class="kv-val">${escapeHtml(fmtInt(sum.total_user_turns))} / ${escapeHtml(fmtInt(sum.total_model_turns))}</span>
          </div>
          <div class="kv-row">
            <span class="kv-key">${escapeHtml(tr('kpi_tools_avg'))}</span>
            <span class="kv-val">${escapeHtml(fmtNum(sum.avg_tool_calls, 2))} ${escapeHtml(tr('kpi_per_session_unit'))}</span>
          </div>
          <div class="kv-row">
            <span class="kv-key">${escapeHtml(tr('kpi_tools_total'))}</span>
            <span class="kv-val">${escapeHtml(fmtInt(sum.total_tool_calls))}</span>
          </div>
          <div class="kv-row">
            <span class="kv-key">${escapeHtml(tr('kpi_model_per_user'))}</span>
            <span class="kv-val">${escapeHtml(modelPerUser)}x</span>
          </div>
        </div>
      </article>

      <article class="kpi-card">
        <div class="kpi-head">
          <div class="kpi-label">${escapeHtml(tr('kpi_wall_time'))}</div>
          <span class="kpi-tag kpi-pill-ok">${escapeHtml(fmtSessionCount(sum.sessions_with_transcript))}</span>
        </div>
        <div class="kpi-dual">
          <div class="kpi-dual-item">
            <div class="kpi-dual-value">${escapeHtml(fmtDuration(sum.total_active_wall_seconds))}</div>
            <div class="kpi-dual-label">${escapeHtml(tr('kpi_runtime_total'))}</div>
          </div>
          <div class="kpi-dual-item">
            <div class="kpi-dual-value">${escapeHtml(fmtDuration(sum.avg_active_wall_seconds))}</div>
            <div class="kpi-dual-label">${escapeHtml(tr('kpi_runtime_avg_session'))}</div>
          </div>
        </div>
        <div class="kv-list">
          <div class="kv-row">
            <span class="kv-key">${escapeHtml(tr('kpi_runtime_avg_turn'))}</span>
            <span class="kv-val">${escapeHtml(fmtDuration(avgTurnSec))}</span>
          </div>
          <div class="kv-row">
            <span class="kv-key">${escapeHtml(tr('kpi_measured_sessions'))}</span>
            <span class="kv-val">${fmtInt(sum.sessions_with_transcript)} / ${fmtInt(sum.total_sessions)}</span>
          </div>
        </div>
      </article>`;
  }

  function formatTimelineVal(metric, val) {
    if (metric === 'active_wall_seconds') return fmtDuration(val);
    if (metric === 'estimated_cost_usd') return fmtUSD(val);
    if (metric === 'total_tokens') return fmtCompact(val);
    return fmtInt(val);
  }

  function bucketTimeline(buckets, maxBars) {
    if (buckets.length <= maxBars) {
      return buckets.map((b) => ({ ...b, rangeLabel: b.date }));
    }
    const binSize = Math.ceil(buckets.length / maxBars);
    const out = [];
    for (let i = 0; i < buckets.length; i += binSize) {
      const chunk = buckets.slice(i, i + binSize);
      const first = chunk[0];
      const last = chunk[chunk.length - 1];
      const agg = {
        date: first.date,
        rangeLabel: first.date === last.date ? first.date : `${first.date} → ${last.date}`,
        sessions: 0,
        total_tokens: 0,
        estimated_cost_usd: 0,
        active_wall_seconds: 0,
      };
      for (const b of chunk) {
        agg.sessions += Number(b.sessions || 0);
        agg.total_tokens += Number(b.total_tokens || 0);
        agg.estimated_cost_usd += Number(b.estimated_cost_usd || 0);
        agg.active_wall_seconds += Number(b.active_wall_seconds || 0);
      }
      out.push(agg);
    }
    return out;
  }

  function renderTimeline(buckets) {
    if (!buckets.length) {
      el.timelineStats.innerHTML = '';
      el.timelineStats.classList.add('hidden');
      el.timelineChart.innerHTML = `<div class="empty-state">${escapeHtml(tr('empty_timeline'))}</div>`;
      return;
    }

    const metric = state.timelineMetric;
    const dailyValues = buckets.map((b) => Number(b[metric] || 0));
    const totalVal = dailyValues.reduce((a, b) => a + b, 0);
    const avgVal = totalVal / buckets.length;
    let peakIdx = 0;
    for (let i = 1; i < dailyValues.length; i++) {
      if (dailyValues[i] > dailyValues[peakIdx]) peakIdx = i;
    }

    el.timelineStats.classList.remove('hidden');
    el.timelineStats.innerHTML = `
      <span class="chart-stat-item">${escapeHtml(tr('timeline_total', { val: '' }))}<strong>${escapeHtml(formatTimelineVal(metric, totalVal))}</strong></span>
      <span class="chart-stat-item">${escapeHtml(tr('timeline_avg', { val: '' }))}<strong>${escapeHtml(formatTimelineVal(metric, avgVal))}</strong></span>
      <span class="chart-stat-item">${escapeHtml(tr('timeline_peak', { val: formatTimelineVal(metric, dailyValues[peakIdx]), date: buckets[peakIdx].date.slice(5) }))}</span>
      <span class="chart-stat-item">${escapeHtml(fmtDayCount(buckets.length))}</span>
    `;

    const series = bucketTimeline(buckets, 180);
    const values = series.map((b) => Number(b[metric] || 0));
    const maxVal = Math.max(...values, metric === 'estimated_cost_usd' ? 0.0001 : 1);

    // Ensure #timeline-chart has an SVG placeholder so flex-grow resolves its full height before measuring.
    if (!el.timelineChart.querySelector('svg')) {
      el.timelineChart.innerHTML = '<svg class="chart-svg" aria-hidden="true"></svg>';
    }
    const w = Math.max(480, Math.round(el.timelineChart.clientWidth || 920));
    const h = Math.max(260, Math.round(el.timelineChart.clientHeight || 290));
    const padL = 66;
    const padR = 20;
    const padT = 22;
    const padB = 64;
    const plotW = w - padL - padR;
    const plotH = h - padT - padB;
    const step = plotW / series.length;
    const barW = Math.max(1.5, Math.min(34, step * 0.7));
    const barRx = barW >= 4 ? 4 : 1;

    const gridLines = [0, 0.5, 1].map((frac) => {
      const gy = padT + plotH * (1 - frac);
      const tickVal = maxVal * frac;
      const tickLabel = frac === 0 ? '0' : formatTimelineVal(metric, tickVal);
      const cls = frac === 0 ? 'chart-axis' : 'chart-gridline';
      return `
        <line x1="${padL}" y1="${gy.toFixed(1)}" x2="${w - padR}" y2="${gy.toFixed(1)}" class="${cls}"></line>
        <text x="${padL - 6}" y="${(gy + 3.5).toFixed(1)}" text-anchor="end" class="chart-label">${escapeHtml(tickLabel)}</text>`;
    }).join('');

    const bars = series
      .map((b, i) => {
        const val = Number(b[metric] || 0);
        const bh = Math.max(val > 0 ? 3 : 0, (val / maxVal) * plotH);
        const x = padL + i * step + (step - barW) / 2;
        const y = padT + plotH - bh;
        const label = formatTimelineVal(metric, val);
        const tip = tr('timeline_tooltip', {
          date: b.rangeLabel,
          val: label,
          sessions: fmtSessionCount(b.sessions),
          cost: fmtUSD(b.estimated_cost_usd || 0),
        });
        const maxLabels = w >= 720 ? 12 : 6;
        const labelStep = Math.ceil(series.length / maxLabels);
        const showLabel =
          i === 0 ||
          i === series.length - 1 ||
          series.length <= 12 ||
          (i % labelStep === 0 && series.length - 1 - i >= Math.max(2, Math.ceil(labelStep * 0.5)));
        const lx = x + barW / 2;
        const ly = padT + plotH + 10;
        const dateTag = showLabel
          ? `<text x="${lx.toFixed(1)}" y="${ly.toFixed(1)}" transform="rotate(-45 ${lx.toFixed(1)} ${ly.toFixed(1)})" text-anchor="end" class="chart-label">${escapeHtml(b.date)}</text>`
          : '';
        const valTag = series.length <= 10 && val > 0
          ? `<text x="${(x + barW / 2).toFixed(1)}" y="${Math.max(12, y - 5).toFixed(1)}" text-anchor="middle" class="chart-bar-val">${escapeHtml(label)}</text>`
          : '';
        return `
          <g class="chart-bar-hit" data-tooltip="${escapeHtml(tip)}">
            <rect x="${x.toFixed(1)}" y="${y.toFixed(1)}" width="${barW.toFixed(1)}" height="${bh.toFixed(1)}" rx="${barRx}" class="chart-bar"></rect>
            ${valTag}
            ${dateTag}
          </g>`;
      })
      .join('');

    el.timelineChart.innerHTML = `
      <svg viewBox="0 0 ${w} ${h}" class="chart-svg" role="img" aria-label="${escapeHtml(tr('panel_timeline'))}">
        ${gridLines}
        ${bars}
      </svg>`;
  }

  let timelineResizeTimer = null;
  window.addEventListener('resize', () => {
    clearTimeout(timelineResizeTimer);
    timelineResizeTimer = setTimeout(() => {
      if (state.data) renderTimeline(state.data.summary.timeline || []);
    }, 150);
  });

  function projectLabel(p) {
    return p.key === 'none' ? tr('proj_none') : p.label;
  }

  function sortedProjects(items) {
    const q = state.projectQuery.trim().toLowerCase();
    const list = items.filter((p) => {
      if (!q) return true;
      return `${projectLabel(p)} ${p.path || ''}`.toLowerCase().includes(q);
    });
    const by = {
      cost: (a, b) => b.cost_usd - a.cost_usd,
      tokens: (a, b) => b.total_tokens - a.total_tokens,
      sessions: (a, b) => b.sessions - a.sessions,
      name: (a, b) => projectLabel(a).localeCompare(projectLabel(b)),
    }[state.projectSort] || ((a, b) => b.cost_usd - a.cost_usd);
    // "none" always last, regardless of the sort.
    return list.sort((a, b) => (a.key === 'none') - (b.key === 'none') || by(a, b));
  }

  function setProjectsPanelOpen(open) {
    state.projectsPanelOpen = Boolean(open);
    try {
      localStorage.setItem(STORAGE_PROJECTS_OPEN, state.projectsPanelOpen ? 'true' : 'false');
    } catch (_) {}
    if (el.projectsSection) {
      el.projectsSection.classList.toggle('collapsed', !state.projectsPanelOpen);
    }
    if (el.projectsToggle) {
      el.projectsToggle.setAttribute('aria-expanded', state.projectsPanelOpen ? 'true' : 'false');
      const chev = el.projectsToggle.querySelector('.panel-chevron');
      if (chev) chev.textContent = state.projectsPanelOpen ? '▾' : '▸';
    }
    if (el.projectsExpandBtn) {
      el.projectsExpandBtn.textContent = tr(state.projectsPanelOpen ? 'projects_collapse' : 'projects_expand');
    }
  }

  function renderProjectBadges(items) {
    if (!el.projectsBadges) return;
    if (state.projects.size === 0) {
      el.projectsBadges.innerHTML = `<span class="proj-badge proj-badge-all">${escapeHtml(tr('projects_all_badge'))}</span>`;
      if (el.projectsClearInline) el.projectsClearInline.classList.add('hidden');
      return;
    }

    const byKey = new Map(items.map((p) => [p.key, p]));
    const badges = [...state.projects].map((key) => {
      const p = byKey.get(key);
      const label = p ? projectLabel(p) : (key === 'none' ? tr('proj_none') : key);
      const removeLabel = tr('projects_remove_badge', { name: label });
      return `
        <span class="proj-badge">
          <span>${escapeHtml(label)}</span>
          <button type="button" class="proj-badge-remove" data-remove-project="${escapeHtml(key)}" aria-label="${escapeHtml(removeLabel)}" title="${escapeHtml(removeLabel)}">×</button>
        </span>`;
    });
    el.projectsBadges.innerHTML = badges.join('');
    if (el.projectsClearInline) el.projectsClearInline.classList.remove('hidden');
  }

  function renderProjects(items) {
    state.projectItems = items;
    setProjectsPanelOpen(state.projectsPanelOpen);
    renderProjectBadges(items);

    const maxCost = Math.max(...items.map((p) => p.cost_usd), 0.0001);
    const sorted = sortedProjects([...items]);
    const hiddenByCollapse = !state.projectsExpanded && !state.projectQuery.trim();
    const visible = hiddenByCollapse
      ? sorted.filter((p, idx) => idx < PROJECTS_COLLAPSED || state.projects.has(p.key))
      : sorted;

    if (el.projectsCount) {
      el.projectsCount.textContent = state.projects.size > 0
        ? tr('models_count_sel', { sel: state.projects.size, n: items.length })
        : tr('models_count_all', { n: items.length });
    }

    if (!items.length) {
      el.projectsList.innerHTML = `<div class="empty-state">${escapeHtml(tr('empty_projects'))}</div>`;
    } else if (!visible.length) {
      el.projectsList.innerHTML = `<div class="empty-state">${escapeHtml(tr('projects_no_match'))}</div>`;
    } else {
      el.projectsList.innerHTML = visible
        .map((p) => {
          const checked = state.projects.has(p.key);
          const w = Math.max(p.cost_usd > 0 ? 2 : 0, (p.cost_usd / maxCost) * 100);
          const tip = [p.path || p.key, p.aliased ? tr('proj_aliased') : ''].filter(Boolean).join(' · ');
          return `
            <label class="project-card${checked ? ' selected' : ''}" title="${escapeHtml(tip)}">
              <input type="checkbox" class="project-check" data-project="${escapeHtml(p.key)}" ${checked ? 'checked' : ''} />
              <span class="filter-chip-check" aria-hidden="true">✓</span>
              <span class="project-main">
                <span class="project-name">${escapeHtml(projectLabel(p))}${p.aliased ? ` <span class="badge">${escapeHtml(tr('proj_alias_badge'))}</span>` : ''}</span>
                <span class="project-path">${escapeHtml('\u200E' + (p.key === 'none' ? tr('proj_none_hint') : p.path || p.key))}</span>
                <svg class="project-bar" viewBox="0 0 100 4" preserveAspectRatio="none" aria-hidden="true">
                  <rect class="project-bar-bg" x="0" y="0" width="100" height="4"></rect>
                  <rect class="project-bar-fill" x="0" y="0" width="${w.toFixed(1)}" height="4"></rect>
                </svg>
                <span class="project-meta">${escapeHtml(fmtCompact(p.total_tokens))} · ${escapeHtml(tr(p.sessions === 1 ? 'proj_sessions_one' : 'proj_sessions', { n: fmtInt(p.sessions) }))}</span>
              </span>
              <span class="project-cost">${escapeHtml(fmtUSD(p.cost_usd))}</span>
            </label>`;
        })
        .join('');
    }

    const hiddenCount = sorted.length - visible.length;
    el.projectsMore.classList.toggle('hidden', !(hiddenCount > 0 || (state.projectsExpanded && sorted.length > PROJECTS_COLLAPSED && !state.projectQuery.trim())));
    el.projectsMore.textContent = hiddenCount > 0
      ? tr('projects_show_all', { count: hiddenCount })
      : tr('projects_show_less');

    const selected = items.filter((p) => state.projects.has(p.key));
    el.projectsClear.disabled = state.projects.size === 0;
    if (state.projects.size === 0) {
      const countLabel = tr(items.length === 1 ? 'projects_count_one' : 'projects_count_many', { n: fmtInt(items.length) });
      el.projectsSummary.textContent = tr('projects_summary_all', { countLabel });
    } else {
      const cost = selected.reduce((a, p) => a + p.cost_usd, 0);
      const tokens = selected.reduce((a, p) => a + p.total_tokens, 0);
      el.projectsSummary.textContent = tr('projects_summary_selected', {
        count: state.projects.size,
        cost: fmtUSD(cost),
        tokens: fmtCompact(tokens),
      });
    }
  }

  function setProjectSelection(mutator) {
    mutator(state.projects);
    saveSelectedProjects();
    fetchStats();
  }

  function renderToolsChart(tools) {
    if (!tools.length) {
      el.toolsChart.innerHTML = `<div class="empty-state">${escapeHtml(tr('empty_tools'))}</div>`;
      return;
    }

    const slice = tools.slice(0, 10);
    const totalCalls = tools.reduce((a, t) => a + Number(t.count || 0), 0);
    const maxVal = Math.max(...slice.map((t) => t.count), 1);

    el.toolsChart.innerHTML = `
      <div class="rank-list" role="list" aria-label="${escapeHtml(tr('panel_tools'))}">
        ${slice
          .map((t, idx) => {
            const pctMax = (t.count / maxVal) * 100;
            const share = fmtPct(t.count, totalCalls);
            const tip = tr('tools_tooltip', { name: t.name, count: fmtInt(t.count), pct: share });
            return `
              <div class="rank-row" role="listitem" data-tooltip="${escapeHtml(tip)}">
                <div class="rank-top">
                  <div class="rank-name-wrap">
                    <span class="rank-idx">#${idx + 1}</span>
                    <span class="rank-name">${escapeHtml(t.name)}</span>
                  </div>
                  <div class="rank-vals">
                    <span class="rank-pct">${escapeHtml(share)}</span>
                    <span class="rank-main-val">${escapeHtml(fmtInt(t.count))}</span>
                  </div>
                </div>
                <div class="rank-track" aria-hidden="true">
                  <div class="rank-fill rank-fill-ok" style="width:${pctMax.toFixed(1)}%"></div>
                </div>
              </div>`;
          })
          .join('')}
      </div>`;
  }

  function renderModelsRanking(models) {
    if (!models.length) {
      el.modelsChart.innerHTML = `<div class="empty-state">${escapeHtml(tr('empty_models_ranking'))}</div>`;
      return;
    }

    const metric = state.modelsMetric;
    const sorted = [...models]
      .sort((a, b) => {
        const va = Number(a[metric] || 0);
        const vb = Number(b[metric] || 0);
        if (vb !== va) return vb - va;
        if (b.sessions !== a.sessions) return b.sessions - a.sessions;
        return String(a.key).localeCompare(String(b.key));
      })
      .slice(0, 10);

    const totalMetric = models.reduce((a, m) => a + Number(m[metric] || 0), 0);
    const maxVal = Math.max(...sorted.map((m) => Number(m[metric] || 0)), metric === 'total_cost_usd' ? 0.0001 : 1);

    const formatMetric = (m) => {
      const val = Number(m[metric] || 0);
      if (metric === 'total_tokens') return fmtCompact(val);
      if (metric === 'total_cost_usd') return fmtUSD(val);
      if (metric === 'total_active_wall_seconds') return fmtDuration(val);
      return fmtInt(val);
    };

    el.modelsChart.innerHTML = `
      <div class="rank-list" role="list" aria-label="${escapeHtml(tr('panel_models_ranking'))}">
        ${sorted
          .map((m, idx) => {
            const val = Number(m[metric] || 0);
            const pctMax = (val / maxVal) * 100;
            const share = fmtPct(val, totalMetric);
            const tip = tr('models_ranking_tooltip', {
              model: m.key,
              tokens: fmtCompact(m.total_tokens),
              sessions: fmtSessionCount(m.sessions),
              active: fmtDuration(m.total_active_wall_seconds),
              cost: m.sessions_with_tokens > 0 ? fmtUSD(m.total_cost_usd) : '-',
            });

            let barHtml = `<div class="rank-fill" style="width:${pctMax.toFixed(1)}%"></div>`;
            if (metric === 'total_tokens' && m.total_tokens > 0) {
              const inW = ((m.input_tokens || 0) / m.total_tokens) * pctMax;
              const cacheW = ((m.cache_read_tokens || 0) / m.total_tokens) * pctMax;
              const outW = Math.max(0, pctMax - inW - cacheW);
              barHtml = `
                <div class="rank-seg-in" style="width:${inW.toFixed(1)}%"></div>
                <div class="rank-seg-cache" style="width:${cacheW.toFixed(1)}%"></div>
                <div class="rank-seg-out" style="width:${outW.toFixed(1)}%"></div>`;
            }

            const costTag = m.sessions_with_tokens > 0 && metric !== 'total_cost_usd'
              ? `<span class="cost-val">${escapeHtml(fmtUSD(m.total_cost_usd))}</span>`
              : '';

            return `
              <div class="rank-row" role="listitem" data-tooltip="${escapeHtml(tip)}">
                <div class="rank-top">
                  <div class="rank-name-wrap">
                    <span class="rank-idx">#${idx + 1}</span>
                    <span class="rank-name" title="${escapeHtml(m.key)}">${escapeHtml(m.key)}</span>
                  </div>
                  <div class="rank-vals">
                    ${costTag}
                    <span class="rank-pct">${escapeHtml(share)}</span>
                    <span class="rank-main-val">${escapeHtml(formatMetric(m))}</span>
                  </div>
                </div>
                <div class="rank-track" aria-hidden="true">${barHtml}</div>
              </div>`;
          })
          .join('')}
      </div>`;
  }

  function renderGroupTable(container, label, rows) {
    if (!rows.length) {
      container.innerHTML = `<div class="empty-state">${escapeHtml(tr('empty_groups'))}</div>`;
      return;
    }

    container.innerHTML = `
      <table>
        <thead>
          <tr>
            <th>${escapeHtml(label)}</th>
            <th class="num">${escapeHtml(tr('grp_sessions'))}</th>
            <th class="num">${escapeHtml(tr('grp_turns'))}</th>
            <th class="num">${escapeHtml(tr('grp_tools'))}</th>
            <th class="num">${escapeHtml(tr('grp_avg_tokens'))}</th>
            <th class="num">${escapeHtml(tr('grp_cost'))}</th>
            <th class="num">${escapeHtml(tr('grp_active_wall'))}</th>
          </tr>
        </thead>
        <tbody>
          ${rows
            .map(
              (r) => `
              <tr>
                <td class="model-cell" title="${escapeHtml(r.key)}"><strong>${escapeHtml(r.key)}</strong></td>
                <td class="num">${r.sessions}</td>
                <td class="num">${fmtNum(r.avg_user_turns, 1)} / ${fmtNum(r.avg_model_turns, 1)}</td>
                <td class="num">${fmtNum(r.avg_tool_calls, 1)}</td>
                <td class="num">${r.sessions_with_tokens > 0 ? fmtInt(r.avg_tokens) : '-'}</td>
                <td class="num cost-val">${r.sessions_with_tokens > 0 ? fmtUSD(r.total_cost_usd) : '-'}</td>
                <td class="num">${fmtDuration(r.avg_active_wall_seconds)}</td>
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

  function appBadgeClass(app) {
    if (app === 'antigravity-cli') return 'badge-cli';
    if (app === 'antigravity-sdk') return 'badge-sdk';
    return 'badge-app';
  }

  function renderSessionRow(row) {
    const s = row.session;
    const depth = Math.min(row.depth, 3);
    const key = sessionKey(s);
    const hasVisibleKids = row.visibleChildren.length > 0;
    const isExpanded = state.expanded.has(key);
    const useRollup = state.viewMode === 'tree' && s.subtree && s.descendant_count > 0;

    const appBadge = appBadgeClass(s.app);
    let typeHtml = '';
    if (s.is_subagent) {
      const agent = s.agent_name ? ` (${escapeHtml(s.agent_name)})` : '';
      const parentInfo = s.parent_title
        ? `<div class="sub-note">${escapeHtml(tr('parent_prefix'))}${escapeHtml(s.parent_title)}</div>`
        : '';
      typeHtml = `<span class="badge badge-sub">${escapeHtml(tr('badge_subagent'))}${agent}</span>${parentInfo}`;
    } else if (s.descendant_count > 0) {
      const label = s.child_count === 1 ? tr('child_one') : tr('child_many', { n: s.child_count });
      const extra = s.descendant_count > s.child_count ? tr('descendant_total', { n: s.descendant_count }) : '';
      typeHtml = `<span class="badge badge-parent">${escapeHtml(tr('badge_principal'))} · ${escapeHtml(label)}${escapeHtml(extra)}</span>`;
    } else {
      typeHtml = `<span class="badge">${escapeHtml(tr('badge_principal'))}</span>`;
    }

    let subagentsBtnHtml = '';
    if (state.viewMode === 'tree' && hasVisibleKids) {
      const nKids = row.visibleChildren.length;
      const btnText = isExpanded
        ? tr('hide_subagents')
        : tr(nKids === 1 ? 'show_subagents_one' : 'show_subagents_many', { n: nKids });
      subagentsBtnHtml = `<button type="button" class="btn-chip btn-chip-xs session-subagents-btn${isExpanded ? ' active' : ''}" data-toggle="${escapeHtml(key)}" aria-expanded="${isExpanded ? 'true' : 'false'}">${isExpanded ? '▼' : '▶'} ${escapeHtml(btnText)}</button>`;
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

    const hasAnyTokens = s.has_token_telemetry || (useRollup && totalTokens > 0);
    const tokTitle = hasAnyTokens
      ? `${fmtInt(totalTokens)} (${fmtInt(inTok)} / ${fmtInt(cacheTok)} / ${fmtInt(outTok)})`
      : tr('no_telemetry');
    const tokensMetric = hasAnyTokens
      ? `<div class="session-metric-val" title="${escapeHtml(tokTitle)}">${escapeHtml(fmtCompact(totalTokens))}</div>
         <div class="session-tok-bar">${renderTokenBar(inTok, cacheTok, outTok)}</div>` +
        (useRollup && totalTokens !== s.total_tokens ? `<div class="session-metric-sub">${escapeHtml(tr('parent_note', { val: fmtCompact(s.total_tokens) }))}</div>` : '')
      : `<div class="session-metric-val mono">${escapeHtml(tr('no_telemetry'))}</div>`;

    const costMetric = hasAnyTokens
      ? `<div class="session-metric-val cost-val">${escapeHtml(fmtUSD(costUSD))}</div>` +
        (useRollup && Math.abs(costUSD - s.estimated_cost_usd) > 0.0001 ? `<div class="session-metric-sub">${escapeHtml(tr('parent_note', { val: fmtUSD(s.estimated_cost_usd) }))}</div>` : '')
      : `<div class="session-metric-val">-</div>`;

    const activeMetric = s.has_transcript
      ? `<div class="session-metric-val">${escapeHtml(fmtDuration(activeWall))}</div>` +
        (useRollup && activeWall !== s.active_wall_seconds ? `<div class="session-metric-sub">${escapeHtml(tr('parent_note', { val: fmtDuration(s.active_wall_seconds) }))}</div>` : '')
      : `<div class="session-metric-val">-</div>`;

    const activityMetric = s.has_transcript
      ? `<div class="session-metric-val">${userTurns}/${modelTurns} ${escapeHtml(tr('session_turns_short'))}</div>
         <div class="session-metric-sub">${fmtInt(toolCalls)} ${escapeHtml(tr('session_tools_short'))}</div>` +
        (useRollup && (toolCalls !== s.tool_calls || modelTurns !== s.model_turns)
          ? `<div class="session-metric-sub">${escapeHtml(tr('parent_note', { val: `${s.user_turns}/${s.model_turns} · ${fmtInt(s.tool_calls)}` }))}</div>`
          : '')
      : `<div class="session-metric-val mono" title="${escapeHtml(tr('no_log_title'))}">${escapeHtml(tr('no_log_label', { n: s.step_count }))}</div>`;

    const ws = (s.workspaces || []).join(', ') || '';
    const started = s.started_at || s.last_modified_at;
    const cardClasses = [
      'session-card',
      depth > 0 ? `session-card-child session-card-depth-${depth}` : '',
    ]
      .filter(Boolean)
      .join(' ');

    const hasTitle = Boolean(s.title && s.title !== s.id);
    const titleLabel = hasTitle ? s.title : shortUUID(s.id);
    const modelName = s.primary_model || (s.models && s.models.join(', ')) || '-';

    return `
      <article class="${cardClasses}" data-open-id="${escapeHtml(s.id)}" data-open-app="${escapeHtml(s.app)}">
        <div class="session-card-main">
          <div class="session-card-head">
            <button type="button" class="session-card-title" data-open-id="${escapeHtml(s.id)}" data-open-app="${escapeHtml(s.app)}" title="${escapeHtml(s.title || s.id)}">${escapeHtml(titleLabel)}</button>
            <span class="badge ${appBadge}">${escapeHtml(s.app)}</span>
            ${typeHtml}
          </div>
          <div class="session-card-meta">
            <span>${escapeHtml(modelName)}</span>
            <span>·</span>
            <span>${escapeHtml(fmtDate(started))}</span>
            ${ws ? `<span>·</span><span class="session-card-ws" title="${escapeHtml(ws)}">${escapeHtml(ws)}</span>` : ''}
            <span>·</span>
            <span class="mono" title="${escapeHtml(s.id)}">${escapeHtml(shortUUID(s.id))}</span>
            ${subagentsBtnHtml}
          </div>
        </div>
        <div class="session-card-metrics">
          <div class="session-metric">${tokensMetric}</div>
          <div class="session-metric">${activityMetric}</div>
          <div class="session-metric">${activeMetric}</div>
          <div class="session-metric">${costMetric}</div>
        </div>
      </article>`;
  }

  function renderSessionsTable(sessions) {
    el.sessionCount.textContent = String(sessions.length);
    if (!sessions.length) {
      el.sessionsList.innerHTML = `<div class="empty-state">${escapeHtml(tr('empty_sessions_table'))}</div>`;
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

    el.sessionsList.innerHTML = rows.map(renderSessionRow).join('');
  }

  async function openSessionDetail(app, id) {
    state.lastModalDetail = null;
    el.modalTitle.textContent = tr('modal_loading_title');
    el.modalBadges.innerHTML = '';
    el.modalMeta.textContent = id;
    el.modalBody.innerHTML = `<div class="empty-state">${escapeHtml(tr('modal_loading_body'))}</div>`;
    if (!el.modal.open) {
      el.modal.showModal();
    }

    const params = new URLSearchParams({ id });
    if (app) params.set('app', app);
    const res = await fetch(`/api/session?${params.toString()}`);
    if (!res.ok) {
      el.modalTitle.textContent = tr('modal_error_title');
      el.modalBody.innerHTML = `<div class="empty-state">HTTP ${res.status}</div>`;
      return;
    }
    const detail = await res.json();
    state.lastModalDetail = detail;
    renderSessionModal(detail);
  }

  function renderSessionModal(detail) {
    const s = detail.session;
    const appBadge = appBadgeClass(s.app);
    const badges = [`<span class="badge ${appBadge}">${escapeHtml(s.app)}</span>`];
    if (s.is_subagent) {
      badges.push(`<span class="badge badge-sub">${escapeHtml(tr('badge_subagent'))}${s.agent_name ? ` (${escapeHtml(s.agent_name)})` : ''}</span>`);
    } else if (s.descendant_count > 0) {
      badges.push(`<span class="badge badge-parent">${escapeHtml(tr('modal_badge_parent', { n: s.descendant_count }))}</span>`);
    } else {
      badges.push(`<span class="badge">${escapeHtml(tr('modal_badge_main'))}</span>`);
    }
    if (s.primary_model) {
      badges.push(`<span class="badge">${escapeHtml(s.primary_model)}</span>`);
    }

    el.modalBadges.innerHTML = badges.join('');
    el.modalTitle.textContent = s.title || s.id;

    const metaParts = [
      tr('modal_meta_id', { id: s.id }),
      tr('modal_meta_start', { date: fmtDate(s.started_at || s.last_modified_at) }),
    ];
    if (s.ended_at) metaParts.push(tr('modal_meta_end', { date: fmtDate(s.ended_at) }));
    if (s.workspaces && s.workspaces.length) metaParts.push(tr('modal_meta_ws', { ws: s.workspaces.join(', ') }));
    if (s.parse_errors > 0) metaParts.push(tr('modal_meta_err', { n: s.parse_errors }));
    el.modalMeta.textContent = metaParts.join(' · ');

    const sections = [];

    if (detail.parent) {
      sections.push(`
        <section class="modal-section">
          <h3>${escapeHtml(tr('modal_parent_section'))}</h3>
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
          <h3>${escapeHtml(tr('modal_parent_section'))}</h3>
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

      sections.push(`
        <section class="modal-section">
          <h3>${escapeHtml(tr('modal_consolidated', { n: s.descendant_count, plural: s.descendant_count > 1 ? 's' : '' }))}</h3>
          <div class="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>${escapeHtml(tr('modal_scope'))}</th>
                  <th class="num">${escapeHtml(tr('col_turns'))}</th>
                  <th class="num">${escapeHtml(tr('col_tools'))}</th>
                  <th class="num">${escapeHtml(tr('modal_tokens_short'))}</th>
                  <th class="num">${escapeHtml(tr('modal_total_tokens'))}</th>
                  <th class="num">${escapeHtml(tr('col_cost'))}</th>
                  <th class="num">${escapeHtml(tr('col_active_wall'))}</th>
                </tr>
              </thead>
              <tbody>
                <tr>
                  <td><strong>${escapeHtml(tr('modal_parent_own'))}</strong></td>
                  <td class="num">${s.user_turns} / ${s.model_turns}</td>
                  <td class="num">${fmtInt(s.tool_calls)}</td>
                  <td class="num">${fmtInt(s.input_tokens)} / ${fmtInt(s.cache_read_tokens)} / ${fmtInt(s.output_tokens)}</td>
                  <td class="num">${fmtInt(s.total_tokens)}</td>
                  <td class="num cost-val">${fmtUSD(s.estimated_cost_usd)}</td>
                  <td class="num">${fmtDuration(s.active_wall_seconds)}</td>
                </tr>
                <tr>
                  <td><strong>${escapeHtml(tr('modal_subagents_n', { n: s.descendant_count }))}</strong></td>
                  <td class="num">${diffUser} / ${diffModel}</td>
                  <td class="num">${fmtInt(diffTools)}</td>
                  <td class="num">${fmtInt(diffIn)} / ${fmtInt(diffCache)} / ${fmtInt(diffOut)}</td>
                  <td class="num">${fmtInt(diffTot)}</td>
                  <td class="num cost-val">${fmtUSD(diffCost)}</td>
                  <td class="num">${fmtDuration(diffActive)}</td>
                </tr>
                <tr>
                  <td><strong>${escapeHtml(tr('modal_tree_total'))}</strong></td>
                  <td class="num"><strong>${sub.user_turns} / ${sub.model_turns}</strong></td>
                  <td class="num"><strong>${fmtInt(sub.tool_calls)}</strong></td>
                  <td class="num"><strong>${fmtInt(sub.input_tokens)} / ${fmtInt(sub.cache_read_tokens)} / ${fmtInt(sub.output_tokens)}</strong></td>
                  <td class="num"><strong>${fmtInt(sub.total_tokens)}</strong></td>
                  <td class="num cost-val"><strong>${fmtUSD(sub.estimated_cost_usd)}</strong></td>
                  <td class="num"><strong>${fmtDuration(sub.active_wall_seconds)}</strong></td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>`);
    } else {
      sections.push(`
        <section class="modal-section">
          <h3>${escapeHtml(tr('modal_session_metrics'))}</h3>
          <div class="kpi-grid">
            <article class="kpi-card">
              <div class="kpi-label">${escapeHtml(tr('col_turns'))}</div>
              <div class="kpi-value">${s.user_turns} / ${s.model_turns}</div>
              <div class="kpi-sub">${escapeHtml(tr('modal_total_steps', { n: s.step_count }))}</div>
            </article>
            <article class="kpi-card">
              <div class="kpi-label">${escapeHtml(tr('col_tools'))}</div>
              <div class="kpi-value">${fmtInt(s.tool_calls)}</div>
            </article>
            <article class="kpi-card">
              <div class="kpi-label">${escapeHtml(tr('modal_tokens_cost'))}</div>
              <div class="kpi-hero-row">
                <div class="kpi-value">${s.has_token_telemetry ? fmtCompact(s.total_tokens) : '-'}</div>
                <div class="kpi-cost">${s.has_token_telemetry ? fmtUSD(s.estimated_cost_usd) : '-'}</div>
              </div>
              <div class="kpi-sub">In ${fmtInt(s.input_tokens)} · Cache ${fmtInt(s.cache_read_tokens)} · Out ${fmtInt(s.output_tokens)}</div>
            </article>
            <article class="kpi-card">
              <div class="kpi-label">${escapeHtml(tr('col_active_wall'))}</div>
              <div class="kpi-value">${fmtDuration(s.active_wall_seconds)}</div>
            </article>
          </div>
        </section>`);
    }

    if (detail.children && detail.children.length > 0) {
      sections.push(`
        <section class="modal-section">
          <h3>${escapeHtml(tr('modal_children_section', { n: detail.children.length }))}</h3>
          <div class="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>${escapeHtml(tr('modal_col_subagent'))}</th>
                  <th>${escapeHtml(tr('modal_col_agent'))}</th>
                  <th>${escapeHtml(tr('col_model'))}</th>
                  <th class="num">${escapeHtml(tr('col_turns'))}</th>
                  <th class="num">${escapeHtml(tr('grp_tools'))}</th>
                  <th class="num">${escapeHtml(tr('modal_col_tokens_short'))}</th>
                  <th class="num">${escapeHtml(tr('col_cost'))}</th>
                  <th class="num">${escapeHtml(tr('col_active_wall'))}</th>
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
          <h3>${escapeHtml(tr('modal_tools_used'))}</h3>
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
          <h3>${escapeHtml(tr('modal_turns_section', { n: detail.turns.length }))}</h3>
          <div class="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>#</th>
                  <th>${escapeHtml(tr('modal_col_prompt'))}</th>
                  <th>${escapeHtml(tr('modal_col_models'))}</th>
                  <th class="num">${escapeHtml(tr('modal_col_calls'))}</th>
                  <th class="num">${escapeHtml(tr('grp_tools'))}</th>
                  <th class="num">${escapeHtml(tr('col_tokens'))}</th>
                  <th class="num">${escapeHtml(tr('col_cost'))}</th>
                  <th class="num">${escapeHtml(tr('modal_col_active_dur'))}</th>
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

  for (const input of [el.subagent, el.from, el.to, el.telemetry]) {
    input.addEventListener('change', () => {
      if (input === el.from || input === el.to) {
        document.querySelectorAll('.btn-chip[data-days]').forEach((b) => b.classList.remove('active'));
      }
      fetchStats();
    });
  }

  function resetPanelFilters() {
    state.apps.clear();
    state.models.clear();
    state.modelsQuery = '';
    if (el.modelsSearch) el.modelsSearch.value = '';
    el.subagent.value = 'all';
    el.telemetry.value = 'tokens';
    el.from.value = '';
    el.to.value = '';
    el.search.value = '';
    document.querySelectorAll('.btn-chip[data-days]').forEach((b) => {
      b.classList.toggle('active', b.dataset.days === 'all');
    });
    renderFilterMultiLists();
  }

  if (el.filtersToggle) {
    el.filtersToggle.addEventListener('click', () => setFiltersPanelOpen(!state.filtersPanelOpen));
  }
  if (el.filtersExpandBtn) {
    el.filtersExpandBtn.addEventListener('click', () => setFiltersPanelOpen(!state.filtersPanelOpen));
  }
  if (el.filtersClearInline) {
    el.filtersClearInline.addEventListener('click', () => {
      resetPanelFilters();
      fetchStats();
    });
  }
  if (el.filtersBadges) {
    el.filtersBadges.addEventListener('click', (ev) => {
      const rmBtn = ev.target.closest('[data-remove-filter-kind]');
      if (rmBtn) {
        ev.stopPropagation();
        const kind = rmBtn.dataset.removeFilterKind;
        const val = rmBtn.dataset.removeFilterVal;
        switch (kind) {
          case 'app':
            state.apps.delete(val);
            renderFilterMultiLists();
            break;
          case 'model':
            state.models.delete(val);
            renderFilterMultiLists();
            break;
          case 'subagent':
            el.subagent.value = 'all';
            break;
          case 'telemetry':
            el.telemetry.value = 'tokens';
            break;
          case 'from':
            el.from.value = '';
            document.querySelectorAll('.btn-chip[data-days]').forEach((b) => b.classList.remove('active'));
            break;
          case 'to':
            el.to.value = '';
            document.querySelectorAll('.btn-chip[data-days]').forEach((b) => b.classList.remove('active'));
            break;
          case 'search':
            el.search.value = '';
            break;
        }
        fetchStats();
        return;
      }
      if (!state.filtersPanelOpen) {
        setFiltersPanelOpen(true);
      }
    });
  }

  if (el.appsList) {
    el.appsList.addEventListener('change', (ev) => {
      const cb = ev.target.closest('[data-filter-app]');
      if (!cb) return;
      const val = cb.dataset.filterApp;
      if (cb.checked) state.apps.add(val);
      else state.apps.delete(val);
      renderFilterMultiLists();
      fetchStats();
    });
  }
  if (el.appsClear) {
    el.appsClear.addEventListener('click', () => {
      state.apps.clear();
      renderFilterMultiLists();
      fetchStats();
    });
  }
  if (el.modelsList) {
    el.modelsList.addEventListener('change', (ev) => {
      const cb = ev.target.closest('[data-filter-model]');
      if (!cb) return;
      const val = cb.dataset.filterModel;
      if (cb.checked) state.models.add(val);
      else state.models.delete(val);
      renderFilterMultiLists();
      fetchStats();
    });
  }
  if (el.modelsClear) {
    el.modelsClear.addEventListener('click', () => {
      state.models.clear();
      renderFilterMultiLists();
      fetchStats();
    });
  }
  if (el.modelsSearch) {
    let modelsSearchTimer = null;
    el.modelsSearch.addEventListener('input', () => {
      clearTimeout(modelsSearchTimer);
      modelsSearchTimer = setTimeout(() => {
        state.modelsQuery = el.modelsSearch.value;
        renderFilterMultiLists();
      }, 120);
    });
  }
  if (el.modelsMore) {
    el.modelsMore.addEventListener('click', () => {
      state.modelsExpanded = !state.modelsExpanded;
      renderFilterMultiLists();
    });
  }

  if (el.projectsToggle) {
    el.projectsToggle.addEventListener('click', () => setProjectsPanelOpen(!state.projectsPanelOpen));
  }
  if (el.projectsExpandBtn) {
    el.projectsExpandBtn.addEventListener('click', () => setProjectsPanelOpen(!state.projectsPanelOpen));
  }
  if (el.projectsBadges) {
    el.projectsBadges.addEventListener('click', (ev) => {
      const rmBtn = ev.target.closest('[data-remove-project]');
      if (rmBtn) {
        ev.stopPropagation();
        const key = rmBtn.dataset.removeProject;
        setProjectSelection((set) => set.delete(key));
        return;
      }
      if (!state.projectsPanelOpen) {
        setProjectsPanelOpen(true);
      }
    });
  }
  if (el.projectsClearInline) {
    el.projectsClearInline.addEventListener('click', () => setProjectSelection((set) => set.clear()));
  }

  if (el.btnResetFilters) {
    el.btnResetFilters.addEventListener('click', () => {
      resetPanelFilters();
      state.projects.clear();
      saveSelectedProjects();
      fetchStats();
    });
  }

  if (el.chartTooltip) {
    const positionTooltip = (ev) => {
      const pad = 12;
      const rect = el.chartTooltip.getBoundingClientRect();
      let left = ev.clientX + pad;
      let top = ev.clientY - rect.height - pad;
      if (left + rect.width > window.innerWidth - 8) left = ev.clientX - rect.width - pad;
      if (top < 8) top = ev.clientY + pad;
      el.chartTooltip.style.left = `${left}px`;
      el.chartTooltip.style.top = `${top}px`;
    };
    document.addEventListener('mouseover', (ev) => {
      const target = ev.target.closest('[data-tooltip]');
      if (!target) return;
      el.chartTooltip.textContent = target.dataset.tooltip;
      el.chartTooltip.classList.remove('hidden');
      positionTooltip(ev);
    });
    document.addEventListener('mousemove', (ev) => {
      if (!el.chartTooltip.classList.contains('hidden')) {
        positionTooltip(ev);
      }
    });
    document.addEventListener('mouseout', (ev) => {
      const target = ev.target.closest('[data-tooltip]');
      if (!target) return;
      if (!target.contains(ev.relatedTarget)) {
        el.chartTooltip.classList.add('hidden');
      }
    });
  }

  el.projectsList.addEventListener('change', (ev) => {
    const box = ev.target.closest('.project-check');
    if (!box) return;
    setProjectSelection((set) => {
      if (box.checked) set.add(box.dataset.project);
      else set.delete(box.dataset.project);
    });
  });

  el.projectsClear.addEventListener('click', () => setProjectSelection((set) => set.clear()));

  el.projectsVisible.addEventListener('click', () => {
    const shown = [...el.projectsList.querySelectorAll('.project-check')].map((b) => b.dataset.project);
    setProjectSelection((set) => shown.forEach((k) => set.add(k)));
  });

  el.projectsMore.addEventListener('click', () => {
    state.projectsExpanded = !state.projectsExpanded;
    renderProjects(state.projectItems);
  });

  let projectsSearchTimer = null;
  el.projectsSearch.addEventListener('input', () => {
    clearTimeout(projectsSearchTimer);
    projectsSearchTimer = setTimeout(() => {
      state.projectQuery = el.projectsSearch.value;
      renderProjects(state.projectItems);
    }, 120);
  });

  el.projectsSort.querySelectorAll('.tab').forEach((tab) => {
    tab.addEventListener('click', () => {
      el.projectsSort.querySelectorAll('.tab').forEach((t) => t.classList.remove('active'));
      tab.classList.add('active');
      state.projectSort = tab.dataset.sort;
      renderProjects(state.projectItems);
    });
  });

  let searchTimer = null;
  el.search.addEventListener('input', () => {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(fetchStats, 200);
  });

  function toLocalISODate(d) {
    const y = d.getFullYear();
    const m = String(d.getMonth() + 1).padStart(2, '0');
    const day = String(d.getDate()).padStart(2, '0');
    return `${y}-${m}-${day}`;
  }

  document.querySelectorAll('.btn-chip[data-days]').forEach((btn) => {
    btn.addEventListener('click', () => {
      document.querySelectorAll('.btn-chip[data-days]').forEach((b) => b.classList.remove('active'));
      btn.classList.add('active');
      const days = btn.dataset.days;
      if (days === 'all') {
        el.from.value = '';
        el.to.value = '';
      } else {
        const end = new Date();
        const start = new Date(end.getFullYear(), end.getMonth(), end.getDate() - Number(days));
        el.from.value = toLocalISODate(start);
        el.to.value = toLocalISODate(end);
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

  document.querySelectorAll('#models-metric-tabs .tab').forEach((tab) => {
    tab.addEventListener('click', () => {
      document.querySelectorAll('#models-metric-tabs .tab').forEach((t) => t.classList.remove('active'));
      tab.classList.add('active');
      state.modelsMetric = tab.dataset.metric;
      if (state.data) renderModelsRanking(state.data.summary.by_model || []);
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

  document.querySelectorAll('#theme-switcher .seg-btn').forEach((btn) => {
    btn.addEventListener('click', () => applyTheme(btn.dataset.themeVal));
  });

  document.querySelectorAll('#lang-switcher .seg-btn').forEach((btn) => {
    btn.addEventListener('click', () => applyLanguage(btn.dataset.lang));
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

  el.sessionsList.addEventListener('click', (ev) => {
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

  if (el.sessionSortKey) {
    el.sessionSortKey.addEventListener('change', () => {
      state.sortKey = el.sessionSortKey.value;
      updateSortHeaders();
      if (state.data) renderSessionsTable(state.data.sessions || []);
    });
  }
  if (el.sessionSortDir) {
    el.sessionSortDir.addEventListener('click', () => {
      state.sortDir = state.sortDir === 'desc' ? 'asc' : 'desc';
      updateSortHeaders();
      if (state.data) renderSessionsTable(state.data.sessions || []);
    });
  }

  el.btnRefresh.addEventListener('click', refreshFromDisk);

  applyTheme(state.theme);
  applyLanguage(state.lang);
  fetchStats();
})();
