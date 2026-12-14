(() => {
  'use strict';

  const state = {
    meta: null,
    config: null,
    selectedCountries: new Set(),
    selectedRegions: new Set(),
    results: { rows: [], apiCount: 0, resultExists: false, apiExists: false, workDir: '' },
    page: 1,
    pageSize: 50,
    logCursor: 0,
    lastRunId: -1,
    wasRunning: false,
    pollTimer: null,
    snapshot: null,
    toastTimer: null,
  };
  let autoSaveTimer = null;

  const $ = (id) => document.getElementById(id);

  async function api(url, options = {}) {
    const res = await fetch(url, { cache: 'no-store', ...options });
    const text = await res.text();
    let data = null;
    try {
      data = text ? JSON.parse(text) : null;
    } catch (_) {
      data = null;
    }
    if (!res.ok) {
      throw new Error((data && data.error) || text || `HTTP ${res.status}`);
    }
    return data;
  }

  function escapeHtml(value) {
    return String(value ?? '').replace(/[&<>"']/g, (ch) => ({
      '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
    }[ch]));
  }

  function toast(message, type = 'info') {
    const el = $('toast');
    el.textContent = message;
    el.className = 'toast show ' + type;
    clearTimeout(state.toastTimer);
    state.toastTimer = setTimeout(() => {
      el.className = 'toast';
    }, 3200);
  }

  function formatTime(iso) {
    if (!iso) return '';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return iso;
    return d.toLocaleString('zh-CN', { hour12: false });
  }

  function syncPortInput() {
    const random = $('randomPort').checked;
    $('port').disabled = random;
    $('port').title = random ? '随机端口会从 Cloudflare 支持的 HTTPS 端口中随机选择' : '';
  }

  function renderChips(kind, items, selectedSet) {
    const container = $(kind + 'Chips');
    container.innerHTML = '';
    for (const name of items) {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'chip' + (selectedSet.has(name) ? ' active' : '');
      btn.textContent = name;
      btn.addEventListener('click', () => {
        if (selectedSet.has(name)) {
          selectedSet.delete(name);
        } else {
          selectedSet.add(name);
        }
        btn.classList.toggle('active', selectedSet.has(name));
        onFiltersChanged();
      });
      container.appendChild(btn);
    }
  }

  function applyChipFilter(kind) {
    const query = ($(kind + 'Search').value || '').trim().toLowerCase();
    document.querySelectorAll('#' + kind + 'Chips .chip').forEach((btn) => {
      btn.style.display = (!query || btn.textContent.toLowerCase().includes(query)) ? '' : 'none';
    });
  }

  function clearChips(kind) {
    const selected = kind === 'country' ? state.selectedCountries : state.selectedRegions;
    selected.clear();
    renderChips(kind, (state.meta && state.meta[kind === 'country' ? 'countries' : 'regions']) || [], selected);
    applyChipFilter(kind);
    onFiltersChanged();
  }

  function getDisplayRows() {
    const rows = (state.results && state.results.rows) || [];
    const countries = state.selectedCountries;
    const regions = state.selectedRegions;
    if (countries.size === 0 && regions.size === 0) {
      return rows;
    }
    return rows.filter((row) => {
      if (countries.size > 0 && !countries.has(row.country || '')) {
        return false;
      }
      if (regions.size > 0 && !regions.has(row.region || '')) {
        return false;
      }
      return true;
    });
  }

  function onFiltersChanged() {
    state.page = 1;
    renderStats();
    renderTable();
    scheduleAutoSave();
  }

  function scheduleAutoSave() {
    clearTimeout(autoSaveTimer);
    autoSaveTimer = setTimeout(() => {
      saveConfig(true).catch(() => {});
    }, 400);
  }

  function applyConfigToForm(cfg) {
    $('mode').value = cfg.mode || 'httping';
    $('port').value = cfg.port ?? 443;
    $('randomPort').checked = !!cfg.randomPort;
    $('threads').value = cfg.threads ?? 200;
    $('pingTimes').value = cfg.pingTimes ?? 4;
    $('downloadCount').value = cfg.downloadCount ?? 10;
    $('downloadTime').value = cfg.downloadTime ?? 10;
    $('url').value = cfg.url || 'https://cf.xiu2.xyz/url';
    $('disableDownload').checked = !!cfg.disableDownload;
    $('maxTotal').value = cfg.maxTotal ?? 0;
    $('maxCountry').value = cfg.maxCountry ?? 0;
    $('maxRegion').value = cfg.maxRegion ?? 0;
    $('extraArgs').value = cfg.extraArgs || '';
    $('scheduleEnabled').checked = !!cfg.scheduleEnabled;
    $('scheduleInterval').value = cfg.scheduleInterval ?? 60;
    $('gitAutoPush').checked = !!cfg.gitAutoPush;
    $('gitRepo').value = cfg.gitRepo || '';
    $('gitFile').value = cfg.gitFile || 'addressesapi.txt';
    $('gitMessage').value = cfg.gitMessage || 'update addressesapi';

    state.selectedCountries = new Set(cfg.countries || []);
    state.selectedRegions = new Set(cfg.regions || []);
    renderChips('country', (state.meta && state.meta.countries) || [], state.selectedCountries);
    renderChips('region', (state.meta && state.meta.regions) || [], state.selectedRegions);
    applyChipFilter('country');
    applyChipFilter('region');
    syncPortInput();
    renderStats();
    renderTable();
  }

  function collectConfig() {
    const num = (id, fallback) => {
      const raw = $(id).value;
      if (raw === '') return fallback;
      const n = Number(raw);
      return Number.isFinite(n) ? Math.trunc(n) : fallback;
    };
    return {
      mode: $('mode').value,
      port: num('port', 443),
      randomPort: $('randomPort').checked,
      threads: num('threads', 200),
      pingTimes: num('pingTimes', 4),
      downloadCount: num('downloadCount', 10),
      downloadTime: num('downloadTime', 10),
      url: $('url').value.trim(),
      disableDownload: $('disableDownload').checked,
      countries: Array.from(state.selectedCountries),
      regions: Array.from(state.selectedRegions),
      maxTotal: num('maxTotal', 0),
      maxCountry: num('maxCountry', 0),
      maxRegion: num('maxRegion', 0),
      extraArgs: $('extraArgs').value.trim(),
      scheduleEnabled: $('scheduleEnabled').checked,
      scheduleInterval: num('scheduleInterval', 60),
      gitAutoPush: $('gitAutoPush').checked,
      gitRepo: $('gitRepo').value.trim(),
      gitFile: $('gitFile').value.trim(),
      gitMessage: $('gitMessage').value.trim(),
    };
  }

  async function saveConfig(silent) {
    try {
      const resp = await api('/api/config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(collectConfig()),
      });
      state.config = resp.config;
      if (!silent) {
        applyConfigToForm(resp.config);
        toast('设置已保存', 'success');
      }
      schedulePoll(100);
      return resp;
    } catch (err) {
      if (!silent) toast('保存失败: ' + err.message, 'error');
      throw err;
    }
  }

  function appendLogs(lines) {
    const box = $('logBox');
    const nearBottom = box.scrollHeight - box.scrollTop - box.clientHeight < 80;
    const current = box.textContent || '';
    const prefix = current && !current.endsWith('\n') ? '\n' : '';
    box.textContent = current + prefix + lines.join('\n') + '\n';
    if (nearBottom) box.scrollTop = box.scrollHeight;
  }

  function updateStateUI(st) {
    const status = st.running ? 'running' : (st.status || 'idle');
    const badgeMap = {
      idle: ['idle', '空闲'],
      running: ['running', '测速中'],
      success: ['success', '已完成'],
      error: ['error', '失败'],
      stopped: ['stopped', '已停止'],
    };
    const badge = $('statusBadge');
    const [badgeClass, badgeText] = badgeMap[status] || badgeMap.idle;
    badge.className = 'badge ' + badgeClass;
    badge.textContent = badgeText;

    $('runBtn').disabled = !!st.running;
    $('stopBtn').disabled = !st.running;

    const fill = $('progressFill');
    const progressText = $('progressText');
    const progressPercent = $('progressPercent');
    if (st.running) {
      const total = Number(st.progressTotal) || 0;
      const current = Number(st.progressCurrent) || 0;
      const pct = total > 0 ? Math.min(100, Math.max(0, Math.round(current / total * 100))) : 0;
      fill.style.width = pct + '%';
      progressText.textContent = st.progress || '测速中...';
      progressPercent.textContent = total > 0 ? pct + '%' : '';
    } else {
      const finishedMap = {
        idle: '等待开始',
        success: '已完成',
        error: '执行失败',
        stopped: '已停止',
      };
      fill.style.width = st.status === 'success' ? '100%' : '0%';
      progressText.textContent = finishedMap[st.status] || '等待开始';
      progressPercent.textContent = st.status === 'success' ? '100%' : '';
    }

    const runInfo = $('runInfo');
    if (st.running) {
      runInfo.textContent = `端口 ${st.actualPort || '-'} · 开始 ${formatTime(st.startedAt)}`;
    } else if (st.finishedAt) {
      runInfo.textContent = `端口 ${st.actualPort || '-'} · 结束 ${formatTime(st.finishedAt)} · 退出码 ${st.exitCode}`;
    } else {
      runInfo.textContent = '';
    }

    $('nextRunText').textContent = (st.scheduleEnabled && st.nextRun)
      ? `下次定时测速：${formatTime(st.nextRun)}`
      : '未启用';
    $('gitStatus').textContent = st.gitBusy ? '上传中...' : (st.lastGit || '');
    $('gitPushBtn').disabled = !!st.gitBusy;

    state.snapshot = st;
    renderStats();
  }

  function schedulePoll(ms) {
    clearTimeout(state.pollTimer);
    state.pollTimer = setTimeout(pollState, ms);
  }

  async function pollState() {
    try {
      const st = await api('/api/state?log_after=' + state.logCursor);
      if (st.runId !== state.lastRunId) {
        state.lastRunId = st.runId;
        state.logCursor = 0;
        $('logBox').textContent = '';
        state.wasRunning = !!st.running;
        updateStateUI(st);
        if (!st.running) {
          loadResults();
        }
        schedulePoll(80);
        return;
      }
      if (Array.isArray(st.logs) && st.logs.length > 0) {
        appendLogs(st.logs);
      }
      state.logCursor = st.logNext;
      const finished = state.wasRunning && !st.running;
      state.wasRunning = !!st.running;
      updateStateUI(st);
      if (finished) {
        loadResults();
      }
      schedulePoll(st.running ? 500 : 2000);
    } catch (_) {
      schedulePoll(2000);
    }
  }

  function renderStats() {
    const allRows = (state.results && state.results.rows) || [];
    const rows = getDisplayRows();
    const filtering = state.selectedCountries.size > 0 || state.selectedRegions.size > 0;
    const items = [
      filtering
        ? `<span class="stat"><b>${rows.length} / ${allRows.length}</b> 条结果（已按所选国家/地区过滤）</span>`
        : `<span class="stat"><b>${allRows.length}</b> 条结果</span>`,
      `<span class="stat"><b>${(state.results && state.results.apiCount) || 0}</b> 条 addressesapi</span>`,
    ];
    if (state.snapshot && state.snapshot.actualPort) {
      items.push(`<span class="stat">端口 <b>${escapeHtml(state.snapshot.actualPort)}</b></span>`);
    }
    if (state.results && !state.results.resultExists) {
      items.push('<span class="stat warn">暂无 result.csv</span>');
    }
    $('statsRow').innerHTML = items.join('');
    $('apiCount').textContent = state.results && state.results.apiExists
      ? `${state.results.apiCount || 0} 条`
      : '暂无';
    $('workDir').textContent = (state.results && state.results.workDir)
      || (state.meta && state.meta.workDir)
      || '';
  }

  function renderTable() {
    const allRows = (state.results && state.results.rows) || [];
    const rows = getDisplayRows();
    const filtering = state.selectedCountries.size > 0 || state.selectedRegions.size > 0;
    const pages = Math.max(1, Math.ceil(rows.length / state.pageSize));
    if (state.page > pages) state.page = pages;
    if (state.page < 1) state.page = 1;
    const start = (state.page - 1) * state.pageSize;
    const slice = rows.slice(start, start + state.pageSize);
    const tbody = document.querySelector('#resultTable tbody');
    if (slice.length === 0) {
      const message = filtering ? '当前所选国家/地区没有匹配结果；可调整选择后重新测速' : '暂无测速结果';
      tbody.innerHTML = `<tr><td colspan="11" class="empty-row">${message}</td></tr>`;
    } else {
      tbody.innerHTML = slice.map((r, i) => {
        const loss = Number.isFinite(Number(r.loss_rate)) ? (Number(r.loss_rate) * 100).toFixed(2) + '%' : '-';
        const latency = Number.isFinite(Number(r.latency_ms)) ? Number(r.latency_ms).toFixed(2) + ' ms' : '-';
        const speed = Number.isFinite(Number(r.speed_mbps)) ? Number(r.speed_mbps).toFixed(2) + ' MB/s' : '-';
        return `<tr>
          <td class="num">${start + i + 1}</td>
          <td class="mono">${escapeHtml(r.ip)}</td>
          <td class="num">${escapeHtml(r.sent)}</td>
          <td class="num">${escapeHtml(r.received)}</td>
          <td class="num">${loss}</td>
          <td class="num">${latency}</td>
          <td class="num">${speed}</td>
          <td class="mono">${escapeHtml(r.colo || '')}</td>
          <td>${escapeHtml(r.country || '')}</td>
          <td>${escapeHtml(r.region || '')}</td>
          <td>${escapeHtml(r.colo_name || '')}</td>
        </tr>`;
      }).join('');
    }
    $('pageInfo').textContent = rows.length
      ? (filtering
        ? `第 ${state.page} / ${pages} 页 · 筛选显示 ${rows.length} / 共 ${allRows.length} 条`
        : `第 ${state.page} / ${pages} 页 · 共 ${rows.length} 条`)
      : (filtering ? `筛选显示 0 / 共 ${allRows.length} 条` : '共 0 条');
    $('prevPage').disabled = state.page <= 1;
    $('nextPage').disabled = state.page >= pages;
  }

  function updateDownloadLinks() {
    $('downloadCsv').classList.toggle('disabled', !(state.results && state.results.resultExists));
    $('downloadApi').classList.toggle('disabled', !(state.results && state.results.apiExists));
  }

  async function loadApiPreview() {
    const preview = $('apiPreview');
    if (!(state.results && state.results.apiExists)) {
      preview.textContent = '暂无结果';
      return;
    }
    try {
      const res = await fetch('/api/file?name=addressesapi.txt&_=' + Date.now(), { cache: 'no-store' });
      if (!res.ok) throw new Error('HTTP ' + res.status);
      const text = await res.text();
      const lines = text.split('\n').filter((line) => line.trim() !== '');
      const maxPreview = 400;
      preview.textContent = lines.slice(0, maxPreview).join('\n')
        + (lines.length > maxPreview ? `\n... 共 ${lines.length} 条，完整内容请下载或复制` : '');
    } catch (_) {
      preview.textContent = '读取失败';
    }
  }

  async function loadResults() {
    try {
      const data = await api('/api/results');
      state.results = data;
      state.page = 1;
      renderStats();
      renderTable();
      updateDownloadLinks();
      await loadApiPreview();
    } catch (err) {
      toast('读取结果失败: ' + err.message, 'error');
    }
  }

  async function copyApi() {
    try {
      const res = await fetch('/api/file?name=addressesapi.txt&_=' + Date.now(), { cache: 'no-store' });
      if (!res.ok) throw new Error('addressesapi.txt 不存在');
      const text = await res.text();
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(text);
      } else {
        const ta = document.createElement('textarea');
        ta.value = text;
        ta.style.position = 'fixed';
        ta.style.opacity = '0';
        document.body.appendChild(ta);
        ta.select();
        document.execCommand('copy');
        ta.remove();
      }
      toast('已复制 addressesapi.txt', 'success');
    } catch (err) {
      toast('复制失败: ' + err.message, 'error');
    }
  }

  async function startRun() {
    try {
      await api('/api/run', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(collectConfig()),
      });
      $('logBox').textContent = '';
      state.logCursor = 0;
      state.wasRunning = false;
      toast('测速已开始');
      schedulePoll(50);
    } catch (err) {
      toast('启动失败: ' + err.message, 'error');
    }
  }

  async function stopRun() {
    try {
      await api('/api/stop', { method: 'POST' });
      toast('已请求停止');
      schedulePoll(100);
    } catch (err) {
      toast('停止失败: ' + err.message, 'error');
    }
  }

  async function gitPush() {
    const btn = $('gitPushBtn');
    const oldText = btn.textContent;
    btn.disabled = true;
    btn.textContent = '上传中...';
    try {
      await api('/api/git/push', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(collectConfig()),
      });
      toast('Git 上传完成', 'success');
    } catch (err) {
      toast('Git 上传失败: ' + err.message, 'error');
    } finally {
      btn.disabled = false;
      btn.textContent = oldText;
      schedulePoll(100);
    }
  }

  async function openFolder() {
    try {
      await api('/api/open-folder', { method: 'POST' });
    } catch (err) {
      toast('打开目录失败: ' + err.message, 'error');
    }
  }

  function bindEvents() {
    $('saveBtn').addEventListener('click', () => saveConfig(false).catch(() => {}));
    $('runBtn').addEventListener('click', startRun);
    $('stopBtn').addEventListener('click', stopRun);
    $('refreshResultsBtn').addEventListener('click', loadResults);
    $('randomPort').addEventListener('change', syncPortInput);
    $('countrySearch').addEventListener('input', () => applyChipFilter('country'));
    $('regionSearch').addEventListener('input', () => applyChipFilter('region'));
    document.querySelectorAll('.clear-chips').forEach((btn) => {
      btn.addEventListener('click', () => clearChips(btn.dataset.target));
    });
    $('copyApiBtn').addEventListener('click', copyApi);
    $('openFolderBtn').addEventListener('click', openFolder);
    $('gitPushBtn').addEventListener('click', gitPush);
    $('prevPage').addEventListener('click', () => {
      if (state.page > 1) {
        state.page--;
        renderTable();
      }
    });
    $('nextPage').addEventListener('click', () => {
      const pages = Math.max(1, Math.ceil(((state.results && state.results.rows) || []).length / state.pageSize));
      if (state.page < pages) {
        state.page++;
        renderTable();
      }
    });
    ['downloadCsv', 'downloadApi'].forEach((id) => {
      $(id).addEventListener('click', (event) => {
        if ($(id).classList.contains('disabled')) {
          event.preventDefault();
          toast('文件还不存在', 'error');
        }
      });
    });
    ['scheduleEnabled', 'scheduleInterval', 'gitAutoPush', 'gitRepo', 'gitFile', 'gitMessage']
      .forEach((id) => {
        $(id).addEventListener('change', () => {
          saveConfig(true).catch(() => {});
        });
      });
  }

  async function init() {
    startWatch();
    try {
      const [meta, config] = await Promise.all([api('/api/meta'), api('/api/config')]);
      state.meta = meta;
      state.config = config;
      $('version').textContent = 'v' + (meta.version || '');
      $('workDir').textContent = meta.workDir || '';
      bindEvents();
      applyConfigToForm(config);
      await loadResults();
      await pollState();
    } catch (err) {
      toast('面板初始化失败: ' + err.message, 'error');
    }
  }

  // SSE 长连接：浏览器页面关闭后，服务端在宽限期后自动退出面板进程。
  function startWatch() {
    if (!('EventSource' in window)) return;
    try {
      const es = new EventSource('/api/watch');
      window.addEventListener('pagehide', () => {
        es.close();
      }, { once: true });
    } catch (_) {
      // 忽略：不影响面板其他功能
    }
  }

  document.addEventListener('DOMContentLoaded', init);
})();
