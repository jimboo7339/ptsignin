// 来自Trae: popup 逻辑——拉取站点域名清单，按域名读取 Cookie 后批量回传本地服务
const $ = (sel) => document.querySelector(sel);

// 启动时恢复上次的服务地址 来自Trae
chrome.storage.local.get(['server'], (d) => {
  if (d.server) $('#server').value = d.server;
});

/**
 * 读取某域名下全部 Cookie，拼成 "k=v; k2=v2" 形式
 * 用 chrome.cookies.getAll 可拿到 HttpOnly Cookie(页面 JS 取不到的部分) 来自Trae
 */
async function buildCookieString(domain) {
  const cookies = await chrome.cookies.getAll({ domain });
  if (!cookies || cookies.length === 0) return '';
  return cookies.map((c) => `${c.name}=${c.value}`).join('; ');
}

$('#import').onclick = async () => {
  const server = $('#server').value.trim().replace(/\/+$/, '');
  const st = $('#status');
  const setBtn = (disabled) => { $('#import').disabled = disabled; };
  await chrome.storage.local.set({ server });

  st.className = '';
  setBtn(true);
  try {
    st.textContent = '正在获取站点列表...';
    const resp = await fetch(server + '/api/sites/domains');
    if (!resp.ok) throw new Error('获取站点列表失败: HTTP ' + resp.status);
    const sites = await resp.json();
    if (!Array.isArray(sites) || sites.length === 0) {
      st.className = 'warn';
      st.textContent = '服务端还没有站点，请先在页面添加站点(需填站点URL)。';
      setBtn(false);
      return;
    }

    st.textContent = `共 ${sites.length} 个站点，正在读取浏览器 Cookie...`;
    const items = [];
    let emptyCount = 0;
    for (const s of sites) {
      if (!s.domain) continue;
      const cookie = await buildCookieString(s.domain);
      if (!cookie) emptyCount++;
      items.push({ site_id: s.id, domain: s.domain, cookie });
    }

    st.textContent = `读取完成(其中 ${emptyCount} 个未登录)，正在回传 ${items.length} 条...`;
    const post = await fetch(server + '/api/cookies/import', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ items }),
    });
    if (!post.ok) throw new Error('回传失败: HTTP ' + post.status);
    const r = await post.json();

    const upd = r.updated || [];
    const skip = r.skipped || [];
    const fail = r.failed || [];
    st.className = fail.length ? 'warn' : 'ok';
    st.textContent =
      `✅ 已更新 ${upd.length} 个站点` +
      (skip.length ? `\n⏭ 未登录(跳过) ${skip.length}：${skip.join('、')}` : '') +
      (fail.length ? `\n⚠ 未匹配 ${fail.length}：${fail.join('、')}` : '') +
      `\n更新明细：${upd.join('、')}`;
  } catch (e) {
    st.className = 'err';
    st.textContent = '失败：' + (e && e.message ? e.message : e);
  } finally {
    setBtn(false);
  }
};
