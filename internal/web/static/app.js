// 来自Trae: 前端交互逻辑(卡片风格 + 鉴权流 + 主题切换)
const $ = (s) => document.querySelector(s);
const $$ = (s) => document.querySelectorAll(s);

// 来自Trae: 主题切换(暗色/亮色,localStorage 持久化)
function applyTheme(theme) {
  document.documentElement.setAttribute('data-theme', theme);
  localStorage.setItem('theme', theme);
  $('#themeToggle').textContent = theme === 'light' ? '☀️' : '🌙';
}
applyTheme(localStorage.getItem('theme') || 'dark');
$('#themeToggle').addEventListener('click', () => {
  const cur = document.documentElement.getAttribute('data-theme') || 'dark';
  applyTheme(cur === 'dark' ? 'light' : 'dark');
});

// 来自Trae: 鉴权状态(用于区分遮罩是首次设置还是登录)
let authState = { need_setup: false, mode: 'none', logged_in: false, env_pw: false };

// 来自Trae: Tab 切换
$$('.tab').forEach((btn) => {
  btn.addEventListener('click', () => {
    $$('.tab').forEach((b) => b.classList.remove('active'));
    $$('.panel').forEach((p) => p.classList.remove('active'));
    btn.classList.add('active');
    $('#tab-' + btn.dataset.tab).classList.add('active');
    if (btn.dataset.tab === 'logs') { loadLogSiteFilter(); loadLogs(); }
    if (btn.dataset.tab === 'settings') loadSettings();
  });
});

// 来自Trae: 轻提示
let toastTimer;
function toast(msg, type = '') {
  const el = $('#toast');
  el.textContent = msg;
  el.className = 'toast ' + type;
  el.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => (el.hidden = true), 2600);
}

// 来自Trae: 统一 API 调用——401 时弹出登录遮罩,其他错误抛出
async function api(path, opts = {}) {
  const res = await fetch(path, {
    headers: { 'Content-Type': 'application/json' },
    credentials: 'same-origin',
    ...opts,
  });
  if (res.status === 401) {
    // 会话过期/未登录: 弹出登录遮罩,并标记需要重新登录 来自Trae
    showAuthOverlay({ need_setup: false, mode: authState.mode, logged_in: false, env_pw: authState.env_pw });
    throw new Error('未登录或会话已过期');
  }
  if (!res.ok) {
    const t = await res.text().catch(() => '');
    throw new Error(res.status + ' ' + t);
  }
  return res.status === 204 ? null : res.json();
}

// 来自Trae: 鉴权遮罩控制
const authOverlay = $('#authOverlay');
const authTitle = $('#authTitle');
const authHint = $('#authHint');
const authPw1 = $('#authPw1');
const authPw2 = $('#authPw2');
const authSubmit = $('#authSubmit');
const authMsg = $('#authMsg');

// showAuthOverlay 根据鉴权状态显示登录/首次设置密码遮罩 来自Trae
// st 为 /api/auth/status 返回值,需要 need_setup, mode 字段
function showAuthOverlay(st) {
  authState = st;
  authMsg.textContent = '';
  if (st.need_setup) {
    // 首次访问: 让用户设置访问密码(双输入框确认) 来自Trae
    authTitle.textContent = '设置访问密码';
    authHint.textContent = '首次访问,请设置一个访问密码(至少 6 位)';
    authPw1.placeholder = '设置密码';
    authPw2.hidden = false;
    authPw2.required = true;
    authSubmit.textContent = '保存并登录';
  } else {
    // 已设置密码或环境变量密码: 普通登录 来自Trae
    authTitle.textContent = '登录';
    if (st.env_pw) {
      authHint.textContent = '已通过环境变量 PTSIGNIN_PASSWORD 设置密码,请输入该密码';
    } else {
      authHint.textContent = '请输入访问密码';
    }
    authPw1.placeholder = '密码';
    authPw2.hidden = true;
    authPw2.required = false;
    authPw2.value = '';
    authSubmit.textContent = '登录';
  }
  authOverlay.hidden = false;
  // 退出按钮只在已登录时显示,遮罩弹出时隐藏 来自Trae
  $('#logoutBtn').hidden = true;
  setTimeout(() => authPw1.focus(), 50);
}

// hideAuthOverlay 隐藏鉴权遮罩,并显示退出按钮 来自Trae
function hideAuthOverlay() {
  authOverlay.hidden = true;
  authPw1.value = '';
  authPw2.value = '';
  $('#logoutBtn').hidden = false;
}

// 来自Trae: 鉴权表单提交——根据 need_setup 调用不同接口
$('#authForm').addEventListener('submit', async (e) => {
  e.preventDefault();
  authMsg.textContent = '';
  const pw = authPw1.value;
  if (authState.need_setup) {
    // 首次设置: 校验两密码一致并长度 >= 6 来自Trae
    const pw2 = authPw2.value;
    if (pw.length < 6) {
      authMsg.textContent = '密码至少 6 位';
      return;
    }
    if (pw !== pw2) {
      authMsg.textContent = '两次密码不一致';
      return;
    }
    authSubmit.disabled = true;
    authSubmit.textContent = '保存中…';
    try {
      await fetch('/api/auth/setup', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'same-origin',
        body: JSON.stringify({ password: pw }),
      }).then((r) => (r.status === 204 ? null : r.json()));
      toast('密码已设置并登录', 'ok');
      hideAuthOverlay();
      await bootstrap();
    } catch (err) {
      authMsg.textContent = '设置失败: ' + err.message;
    } finally {
      authSubmit.disabled = false;
      authSubmit.textContent = '保存并登录';
    }
  } else {
    // 登录: POST /api/auth/login 来自Trae
    authSubmit.disabled = true;
    authSubmit.textContent = '登录中…';
    try {
      const r = await fetch('/api/auth/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'same-origin',
        body: JSON.stringify({ password: pw }),
      });
      if (!r.ok) {
        const t = await r.text().catch(() => '');
        authMsg.textContent = '登录失败: ' + (t || r.status);
        return;
      }
      toast('已登录', 'ok');
      hideAuthOverlay();
      await bootstrap();
    } catch (err) {
      authMsg.textContent = '登录失败: ' + err.message;
    } finally {
      authSubmit.disabled = false;
      authSubmit.textContent = '登录';
    }
  }
});

// 来自Trae: 退出登录
$('#logoutBtn').addEventListener('click', async () => {
  try {
    await fetch('/api/auth/logout', { method: 'POST', credentials: 'same-origin' });
  } catch (e) {}
  showAuthOverlay({ need_setup: false, mode: authState.mode, logged_in: false, env_pw: authState.env_pw });
  toast('已退出', 'ok');
});

// bootstrap 鉴权通过后加载首屏数据 来自Trae
async function bootstrap() {
  // 重新获取一次鉴权状态,以便正确显示修改密码卡片等 来自Trae
  try {
    const st = await fetch('/api/auth/status', { credentials: 'same-origin' }).then((r) => r.json());
    authState = st;
    applyAuthStateToUI(st);
  } catch (e) {}
  loadSites();
  loadStatus();
  // 日志在切换到日志Tab时再加载,这里不预取 来自Trae
}

// applyAuthStateToUI 根据鉴权状态调整 UI(env 模式禁用修改密码) 来自Trae
function applyAuthStateToUI(st) {
  const pwCard = $('#pwCard');
  const pwModeHint = $('#pwModeHint');
  if (st.env_pw || st.mode === 'env') {
    // 环境变量密码模式: 禁用修改密码卡片并提示修改环境变量 来自Trae
    pwModeHint.textContent = '环境变量密码模式';
    pwCard.querySelectorAll('input,button[type=submit]').forEach((el) => (el.disabled = true));
    const msgEl = $('#pwMsg');
    if (msgEl) msgEl.textContent = '当前密码由环境变量 PTSIGNIN_PASSWORD 控制,请修改该环境变量';
  } else if (st.mode === 'stored') {
    pwModeHint.textContent = '已设置密码';
    pwCard.querySelectorAll('input,button[type=submit]').forEach((el) => (el.disabled = false));
  } else {
    pwModeHint.textContent = '';
    pwCard.querySelectorAll('input,button[type=submit]').forEach((el) => (el.disabled = true));
  }
}

// 来自Trae: 修改密码表单
$('#pwForm').addEventListener('submit', async (e) => {
  e.preventDefault();
  const fd = new FormData(e.target);
  const old = fd.get('old');
  const ne = fd.get('new');
  const msg = $('#pwMsg');
  if (!old || !ne) {
    msg.textContent = '请填写原密码和新密码';
    return;
  }
  if (ne.length < 6) {
    msg.textContent = '新密码至少 6 位';
    return;
  }
  msg.textContent = '修改中…';
  try {
    await api('/api/auth/password', { method: 'POST', body: JSON.stringify({ old, new: ne }) });
    msg.textContent = '已修改并重新登录';
    toast('密码已修改', 'ok');
    e.target.reset();
  } catch (err) {
    msg.textContent = '失败: ' + err.message;
  }
});

// 来自Trae: API 令牌复制/重新生成
$('#copyTokenBtn').addEventListener('click', async () => {
  const tok = $('#apiTokenText').textContent.trim();
  if (!tok || tok === '—') {
    toast('暂无令牌', 'err');
    return;
  }
  try {
    await navigator.clipboard.writeText(tok);
    toast('已复制令牌', 'ok');
  } catch (e) {
    // 复制失败回退: 选中并提示手动复制 来自Trae
    const r = document.createRange();
    r.selectNodeContents($('#apiTokenText'));
    const sel = window.getSelection();
    sel.removeAllRanges();
    sel.addRange(r);
    toast('请按 Ctrl+C 复制', '');
  }
});
$('#regenTokenBtn').addEventListener('click', async () => {
  if (!confirm('重新生成令牌后,浏览器扩展需重新填入,确认?')) return;
  try {
    const r = await api('/api/auth/regenerate-token', { method: 'POST' });
    $('#apiTokenText').textContent = r.api_token || '—';
    toast('已重新生成', 'ok');
  } catch (err) {
    toast('生成失败: ' + err.message, 'err');
  }
});

// ------------------- 站点管理 -------------------
// 来自Trae: 加载站点列表并渲染为卡片网格(含favicon图标+操作按钮)
async function loadSites() {
  try {
    const list = await api('/api/sites');
    const body = $('#sitesBody');
    body.innerHTML = '';
    if (!list || list.length === 0) {
      body.innerHTML = '<div class="empty">暂无站点，点击右上角"新增站点"或"导入MP站点"开始</div>';
      return;
    }
    (list || []).forEach((s) => {
      const card = document.createElement('div');
      card.className = 'site-card' + (s.enabled ? '' : ' disabled');
      // favicon: 从站点URL拼接 /favicon.ico,加载失败显示站名首字 来自Trae
      let favSrc = '';
      try { favSrc = new URL(s.url).origin + '/favicon.ico'; } catch (e) {}
      const initial = esc((s.name || '?').charAt(0).toUpperCase());
      card.innerHTML = `
        <div class="site-card-head">
          <div class="site-icon">
            ${favSrc ? `<img src="${esc(favSrc)}" alt="" onerror="this.style.display='none';this.nextElementSibling.style.display='flex'"><span class="site-icon-fallback" style="display:none">${initial}</span>` : `<span class="site-icon-fallback">${initial}</span>`}
          </div>
          <div class="site-info">
            <div class="site-name"><a href="${esc(s.url)}" target="_blank" rel="noopener noreferrer" title="点击打开站点">${esc(s.name)}</a></div>
            <div class="site-url" title="${esc(s.url)}">${esc(s.url)}</div>
          </div>
          <label class="switch"><input type="checkbox" ${s.enabled ? 'checked' : ''} data-id="${s.id}" class="en"/><span class="slider"></span></label>
        </div>
        <div class="site-card-meta">
          ${s.signin_url ? `<span class="meta-tag">签到: ${esc(s.signin_url)}</span>` : '<span class="meta-tag muted">默认 /attendance.php</span>'}
          ${s.remark ? `<span class="meta-tag" title="${esc(s.remark)}">${esc(s.remark)}</span>` : ''}
        </div>
        <div class="site-card-actions">
          <button class="btn" data-act="test" data-id="${s.id}">签到</button>
          <button class="btn" data-act="edit" data-id="${s.id}">编辑</button>
          <button class="btn danger" data-act="del" data-id="${s.id}">删除</button>
        </div>`;
      body.appendChild(card);
    });
  } catch (err) {
    // 401 已被 api 拦截,其他错误给出轻提示 来自Trae
    if (!/未登录/.test(err.message)) toast('站点加载失败: ' + err.message, 'err');
  }
}

function esc(s) {
  return String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}

$('#sitesBody').addEventListener('click', async (e) => {
  const btn = e.target.closest('button[data-act]');
  if (!btn) return;
  const id = btn.dataset.id;
  if (btn.dataset.act === 'edit') {
    try {
      const s = await api('/api/sites/' + id);
      openModal(s);
    } catch (err) {
      toast('读取失败: ' + err.message, 'err');
    }
  } else if (btn.dataset.act === 'del') {
    if (!confirm('确认删除该站点？')) return;
    try {
      await api('/api/sites/' + id, { method: 'DELETE' });
      toast('已删除', 'ok');
      loadSites();
      loadStatus();
    } catch (err) {
      toast('删除失败: ' + err.message, 'err');
    }
  } else if (btn.dataset.act === 'test') {
    toast('正在签到…');
    try {
      const log = await api('/api/sites/' + id + '/run', { method: 'POST' });
      toast(log.message, log.success ? 'ok' : 'err');
      loadStatus();
    } catch (err) {
      toast('测试失败: ' + err.message, 'err');
    }
  }
});

// 启用开关切换
$('#sitesBody').addEventListener('change', async (e) => {
  const cb = e.target.closest('input.en');
  if (!cb) return;
  const id = cb.dataset.id;
  try {
    const s = await api('/api/sites/' + id);
    s.enabled = cb.checked;
    await api('/api/sites/' + id, { method: 'PUT', body: JSON.stringify(s) });
    toast('已' + (cb.checked ? '启用' : '禁用'), 'ok');
    loadStatus();
  } catch (err) {
    toast('更新失败: ' + err.message, 'err');
    loadSites();
  }
});

// 新增/编辑弹窗
$('#addSiteBtn').addEventListener('click', () => openModal(null));
// 来自Trae: 引导用户使用浏览器扩展一键导入Cookie
$('#importCookieBtn').addEventListener('click', () => {
  alert('一键导入Cookie 请用浏览器扩展：\n\n1) Chrome/Edge 地址栏访问 chrome://extensions\n2) 打开右上角“开发者模式”\n3) 点“加载已解压的扩展程序”，选择项目根目录下的 extension 文件夹\n4) 点击浏览器工具栏的扩展图标，确认服务地址后点“一键导入全部 Cookie”\n\n(需先在本页面添加好站点，扩展按站点URL的域名读取浏览器Cookie)');
});
// 来自Trae: 从 MoviePilot site 表 JSON 导入站点
const mpModal = $('#mpModal');
const mpJsonEl = $('#mpJson');
const mpMsgEl = $('#mpMsg');
function openMP() { mpJsonEl.value = ''; mpMsgEl.textContent = ''; mpModal.hidden = false; }
function closeMP() { mpModal.hidden = true; }
$('#importMPBtn').addEventListener('click', openMP);
$('#closeMpModal').addEventListener('click', closeMP);
$('#cancelMpModal').addEventListener('click', closeMP);
mpModal.addEventListener('click', (e) => { if (e.target.id === 'mpModal') closeMP(); });
$('#doImportMP').addEventListener('click', async () => {
  const raw = mpJsonEl.value.trim();
  if (!raw) { mpMsgEl.textContent = '请粘贴 JSON'; return; }
  mpMsgEl.textContent = '导入中…';
  try {
    const res = await api('/api/sites/import-mp', { method: 'POST', body: raw });
    mpMsgEl.textContent = `完成：新建 ${res.created} 更新 ${res.updated} 跳过 ${res.skipped}`;
    toast(`MP 导入完成：新建${res.created} 更新${res.updated}`, 'ok');
    loadSites();
  } catch (err) {
    mpMsgEl.textContent = '失败：' + err.message;
    toast('MP 导入失败: ' + err.message, 'err');
  }
});
$('#closeModal').addEventListener('click', closeModal);
$('#cancelModal').addEventListener('click', closeModal);
$('#siteModal').addEventListener('click', (e) => { if (e.target.id === 'siteModal') closeModal(); });

function openModal(s) {
  const form = $('#siteForm');
  form.reset();
  $('#modalTitle').textContent = s ? '编辑站点' : '新增站点';
  if (s) {
    Object.keys(s).forEach((k) => {
      const el = form.elements[k];
      if (!el) return;
      if (el.type === 'checkbox') el.checked = !!s[k];
      else el.value = s[k] ?? '';
    });
  }
  $('#siteModal').hidden = false;
}
function closeModal() { $('#siteModal').hidden = true; }

$('#siteForm').addEventListener('submit', async (e) => {
  e.preventDefault();
  const fd = new FormData(e.target);
  const obj = {};
  fd.forEach((v, k) => (obj[k] = v));
  obj.enabled = !!formEnabled(e.target);
  obj.timeout = parseInt(obj.timeout || '0', 10) || 0;
  const id = obj.id;
  delete obj.id;
  try {
    if (id) {
      obj.id = parseInt(id, 10);
      await api('/api/sites/' + id, { method: 'PUT', body: JSON.stringify(obj) });
    } else {
      await api('/api/sites', { method: 'POST', body: JSON.stringify(obj) });
    }
    toast('已保存', 'ok');
    closeModal();
    loadSites();
    loadStatus();
  } catch (err) {
    toast('保存失败: ' + err.message, 'err');
  }
});
function formEnabled(form) {
  return form.elements['enabled'] ? form.elements['enabled'].checked : false;
}

// 立即全部签到
$('#runAllBtn').addEventListener('click', async () => {
  toast('正在执行批量签到…');
  try {
    const sum = await api('/api/run', { method: 'POST' });
    toast(`成功${sum.success} 已签${sum.already} 失败${sum.failed} 异常${sum.error}`, sum.failed + sum.error > 0 ? 'err' : 'ok');
    loadStatus();
  } catch (err) {
    toast('执行失败: ' + err.message, 'err');
  }
});

// ------------------- 日志 -------------------
let logsPage = 1;
let logsPages = 1; // 总页数,由 loadLogs 更新,供翻页按钮判断边界 来自Trae
const logsSize = 15;
// 来自Trae: 加载日志(支持状态/日期/站点过滤)
async function loadLogs() {
  try {
    // 拼接过滤参数 来自Trae
    const params = new URLSearchParams();
    params.set('page', logsPage);
    params.set('size', logsSize);
    const result = $('#logFilterResult').value;
    const date = $('#logFilterDate').value;
    const siteID = $('#logFilterSite').value;
    if (result) params.set('result', result);
    if (date) params.set('date', date);
    if (siteID) params.set('site_id', siteID);
    const data = await api('/api/logs?' + params.toString());
    logsPages = Math.max(1, Math.ceil(data.total / logsSize));
    // 过滤后当前页超出范围:钳制到最后一页并重新加载(仅一次) 来自Trae
    if (logsPage > logsPages) {
      logsPage = logsPages;
      return loadLogs();
    }
    const body = $('#logsBody');
    body.innerHTML = '';
    (data.items || []).forEach((l) => {
      const tr = document.createElement('tr');
      tr.innerHTML = `
      <td>${fmtTime(l.created_at)}</td>
      <td>${esc(l.site_name)}</td>
      <td><span class="tag ${tagClass(l.result)}">${tagText(l.result, l.success)}</span></td>
      <td>${esc(l.source)}</td>
      <td class="cell-mono">${esc(l.message)}</td>`;
      body.appendChild(tr);
    });
    $('#logsPage').textContent = `第 ${logsPage} / ${logsPages} 页 (共${data.total}条)`;
    // 禁用边界按钮:第一页禁用上一页,最后一页禁用下一页 来自Trae
    $('#prevLogs').disabled = logsPage <= 1;
    $('#nextLogs').disabled = logsPage >= logsPages;
  } catch (err) {
    if (!/未登录/.test(err.message)) toast('日志加载失败: ' + err.message, 'err');
  }
}
// 过滤控件:选择即触发查询(无需点查询按钮) 来自Trae
['logFilterResult', 'logFilterDate', 'logFilterSite'].forEach((id) => {
  $('#' + id).addEventListener('change', () => { logsPage = 1; loadLogs(); });
});
$('#logFilterReset').addEventListener('click', () => {
  $('#logFilterResult').value = '';
  $('#logFilterDate').value = '';
  $('#logFilterSite').value = '';
  logsPage = 1;
  loadLogs();
});
// 填充站点过滤下拉(从站点列表加载) 来自Trae
async function loadLogSiteFilter() {
  try {
    const list = await api('/api/sites');
    const sel = $('#logFilterSite');
    const cur = sel.value;
    sel.innerHTML = '<option value="">全部站点</option>';
    (list || []).forEach((s) => {
      const opt = document.createElement('option');
      opt.value = s.id;
      opt.textContent = s.name;
      sel.appendChild(opt);
    });
    sel.value = cur;
  } catch (e) {}
}
// 翻页按钮:到达边界时不可再翻(按钮也会被 disabled,这是双保险) 来自Trae
$('#prevLogs').addEventListener('click', () => { if (logsPage > 1) { logsPage--; loadLogs(); } });
$('#nextLogs').addEventListener('click', () => { if (logsPage < logsPages) { logsPage++; loadLogs(); } });
$('#clearLogs').addEventListener('click', async () => {
  if (!confirm('确认清空全部日志？')) return;
  try {
    await api('/api/logs', { method: 'DELETE' });
    logsPage = 1;
    loadLogs();
    toast('已清空', 'ok');
  } catch (err) {
    toast('清空失败: ' + err.message, 'err');
  }
});

function tagClass(r) { return { success: 'ok', already: 'already', failed: 'failed', error: 'error' }[r] || 'failed'; }
function tagText(r, ok) {
  const m = { success: '成功', already: '已签到', failed: '失败', error: '异常' };
  return m[r] || (ok ? '成功' : '失败');
}
function fmtTime(s) {
  const d = new Date(s);
  if (isNaN(d)) return s;
  const p = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
}

// ------------------- 设置 -------------------
// 通知通道类型清单(与后端 model.NotifyType* 保持一致) 来自Trae
const NOTIFY_TYPES = [
  { v: 'wecom', t: '企微机器人' },
  { v: 'feishu', t: '飞书机器人' },
  { v: 'dingtalk', t: '钉钉机器人' },
  { v: 'bark', t: 'Bark(iOS推送)' },
  { v: 'telegram', t: 'Telegram' },
  { v: 'webhook', t: '通用Webhook' },
];
// notifyChannels 当前编辑中的通道列表(已保存的会带 id,新增的无 id) 来自Trae
let notifyChannels = [];

async function loadSettings() {
  try {
    const s = await api('/api/settings');
    const form = $('#settingsForm');
    form.cron.value = s.cron || '';
    form.timezone.value = s.timezone || '';
    form.concurrency.value = s.concurrency || 5;
    form.retry_times.value = s.retry_times || 0;
    form.ocr_url.value = s.ocr_url || '';
    form.notify.checked = !!s.notify;
    // API 令牌回填(浏览器扩展需复制此令牌) 来自Trae
    $('#apiTokenText').textContent = s.api_token || '—';
    // 通知通道与触发条件回填 来自Trae
    notifyChannels = Array.isArray(s.notify_channels) ? s.notify_channels.map((c) => ({ ...c })) : [];
    $('#notifyOnSel').value = s.notify_on || 'failed';
    renderNotify();
  } catch (err) {
    if (!/未登录/.test(err.message)) toast('设置加载失败: ' + err.message, 'err');
  }
}

// renderNotify 渲染通知通道表格(每行可直接编辑字段) 来自Trae
function renderNotify() {
  const body = $('#notifyBody');
  body.innerHTML = '';
  notifyChannels.forEach((c, i) => {
    const tr = document.createElement('tr');
    const opts = NOTIFY_TYPES.map((o) => `<option value="${o.v}" ${o.v === c.type ? 'selected' : ''}>${o.t}</option>`).join('');
    tr.innerHTML = `
      <td><label class="switch"><input type="checkbox" class="nc-en" data-i="${i}" ${c.enabled ? 'checked' : ''}><span class="slider"></span></label></td>
      <td><input class="nc-name" data-i="${i}" value="${esc(c.name)}" placeholder="通道名称"/></td>
      <td><select class="nc-type" data-i="${i}">${opts}</select></td>
      <td><input class="nc-url" data-i="${i}" value="${esc(c.webhook_url)}" placeholder="Webhook/Bot Token"/></td>
      <td><input class="nc-secret" data-i="${i}" value="${esc(c.secret)}" placeholder="加签/签名secret"/></td>
      <td><input class="nc-chatid" data-i="${i}" value="${esc(c.chat_id)}" placeholder="TG会话ID"/></td>
      <td>
        <button class="btn" data-act="test-notify" data-i="${i}">测试</button>
        <button class="btn danger" data-act="del-notify" data-i="${i}">删除</button>
      </td>`;
    body.appendChild(tr);
  });
}

// collectNotify 从表格收集最新通道数组(同步内存,不保存到后端) 来自Trae
function collectNotify() {
  const rows = document.querySelectorAll('#notifyBody tr');
  const arr = [];
  rows.forEach((tr, i) => {
    arr.push({
      id: notifyChannels[i] ? notifyChannels[i].id || '' : '',
      name: tr.querySelector('.nc-name').value.trim(),
      type: tr.querySelector('.nc-type').value,
      webhook_url: tr.querySelector('.nc-url').value.trim(),
      secret: tr.querySelector('.nc-secret').value.trim(),
      chat_id: tr.querySelector('.nc-chatid').value.trim(),
      enabled: tr.querySelector('.nc-en').checked,
    });
  });
  notifyChannels = arr;
  return arr;
}

// 新增通道(本地编辑,未保存;保存时统一提交) 来自Trae
$('#addNotifyBtn').addEventListener('click', () => {
  collectNotify();
  notifyChannels.push({ id: '', name: '', type: 'wecom', webhook_url: '', secret: '', chat_id: '', enabled: true });
  renderNotify();
  // 滚动并聚焦最后一行名称输入框 来自Trae
  const inputs = document.querySelectorAll('#notifyBody .nc-name');
  if (inputs.length > 0) {
    const last = inputs[inputs.length - 1];
    last.focus();
    last.scrollIntoView({ behavior: 'smooth', block: 'center' });
  }
});

// 通道行操作: 测试/删除 来自Trae
$('#notifyBody').addEventListener('click', async (e) => {
  const btn = e.target.closest('button[data-act]');
  if (!btn) return;
  const i = parseInt(btn.dataset.i, 10);
  collectNotify();
  const ch = notifyChannels[i];
  if (!ch) return;
  if (btn.dataset.act === 'del-notify') {
    notifyChannels.splice(i, 1);
    renderNotify();
    return;
  }
  if (btn.dataset.act === 'test-notify') {
    if (!ch.webhook_url && ch.type !== 'webhook') {
      toast('请先填写 Webhook/Token', 'err');
      return;
    }
    btn.disabled = true;
    btn.textContent = '发送中…';
    try {
      await api('/api/notify/test', { method: 'POST', body: JSON.stringify(ch) });
      toast('测试通知已发出', 'ok');
    } catch (err) {
      toast('测试失败: ' + err.message, 'err');
    } finally {
      btn.disabled = false;
      btn.textContent = '测试';
    }
  }
});

// 保存通知设置(连同触发条件一起 PUT /api/settings) 来自Trae
$('#saveNotifyBtn').addEventListener('click', async () => {
  collectNotify();
  // 校验:已启用的通道必须有名称和 webhook(tg除外需 chat_id) 来自Trae
  for (const c of notifyChannels) {
    if (!c.enabled) continue;
    if (!c.name) { toast('启用通道需填写名称', 'err'); return; }
    if (!c.webhook_url && c.type !== 'webhook') { toast(`通道 ${c.name} 需填写 Webhook/Token`, 'err'); return; }
    if (c.type === 'telegram' && !c.chat_id) { toast(`通道 ${c.name} 需填写 ChatID`, 'err'); return; }
  }
  const msg = $('#notifyMsg');
  msg.textContent = '保存中…';
  try {
    const cur = await api('/api/settings');
    cur.notify_on = $('#notifyOnSel').value;
    cur.notify_channels = notifyChannels;
    await api('/api/settings', { method: 'PUT', body: JSON.stringify(cur) });
    msg.textContent = '已保存';
    toast('通知设置已保存', 'ok');
    // 重新加载以拿后端生成的 ID 来自Trae
    await loadSettings();
    setTimeout(() => (msg.textContent = ''), 2000);
  } catch (err) {
    msg.textContent = '失败: ' + err.message;
    toast('保存失败: ' + err.message, 'err');
  }
});

$('#cronPreset').addEventListener('change', (e) => { if (e.target.value) $('#cronInput').value = e.target.value; });
$('#settingsForm').addEventListener('submit', async (e) => {
  e.preventDefault();
  const fd = new FormData(e.target);
  // 保存基础设置时连带通道一起提交(避免覆盖清空) 来自Trae
  collectNotify();
  try {
    const cur = await api('/api/settings');
    cur.cron = fd.get('cron');
    cur.timezone = fd.get('timezone');
    cur.concurrency = parseInt(fd.get('concurrency'), 10) || 5;
    cur.retry_times = parseInt(fd.get('retry_times'), 10) || 0;
    cur.ocr_url = fd.get('ocr_url') || '';
    cur.notify = !!$('#settingsForm').notify.checked;
    cur.notify_on = $('#notifyOnSel').value;
    cur.notify_channels = notifyChannels;
    await api('/api/settings', { method: 'PUT', body: JSON.stringify(cur) });
    $('#saveSettingsMsg').textContent = '已保存';
    toast('设置已保存并重新调度', 'ok');
    loadStatus();
    setTimeout(() => ($('#saveSettingsMsg').textContent = ''), 2000);
  } catch (err) {
    toast('保存失败: ' + err.message, 'err');
  }
});

// ------------------- 运行状态 -------------------
async function loadStatus() {
  try {
    const st = await api('/api/status');
    const parts = [];
    if (st.scheduling) {
      parts.push('下次: ' + fmtTime(st.next_run));
    } else {
      parts.push('定时未启用');
    }
    // 过滤零值 last_run(Go time.Time{} 格式化出的 0001 年) 来自Trae
    if (st.last_run) {
      const d = new Date(st.last_run);
      if (!isNaN(d) && d.getFullYear() > 2000) parts.push('上次: ' + fmtTime(st.last_run));
    }
    parts.push(`启用 ${st.enabled_sites}/${st.total_sites} 站`);
    $('#statusText').textContent = parts.join(' · ');
    const dot = $('#runDot');
    dot.className = 'dot ' + (st.running ? 'run' : (st.scheduling ? 'ok' : ''));
  } catch (e) {
    // 401 已被 api 拦截并弹出登录遮罩,这里仅置空文本避免覆盖提示 来自Trae
    if (/未登录/.test(e.message)) {
      $('#statusText').textContent = '请先登录';
    } else {
      $('#statusText').textContent = '状态获取失败';
    }
  }
}

// ------------------- 启动入口 -------------------
// 来自Trae: 首屏先查鉴权状态:未登录/首次访问则弹遮罩,已登录则进入主界面
(async function init() {
  try {
    const st = await fetch('/api/auth/status', { credentials: 'same-origin' }).then((r) => r.json());
    authState = st;
    if (!st.logged_in) {
      // 未登录或首次访问: 弹出鉴权遮罩 来自Trae
      showAuthOverlay(st);
      return;
    }
    // 已登录: 调整 UI 并加载数据 来自Trae
    applyAuthStateToUI(st);
    $('#logoutBtn').hidden = false;
    loadSites();
    loadStatus();
    setInterval(loadStatus, 15000);
  } catch (e) {
    // 状态接口失败: 默认弹登录遮罩防止越权访问 来自Trae
    showAuthOverlay({ need_setup: false, mode: 'none', logged_in: false, env_pw: false });
    $('#statusText').textContent = '鉴权状态获取失败,请刷新';
  }
})();
