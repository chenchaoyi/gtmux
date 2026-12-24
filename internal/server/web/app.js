/* gtmux browser mirror. Pairs via a one-time #c=<code> link, then polls /api/agents
 * (radar, app-styled) and /api/pane (live terminal, xterm.js, Ghostty colors).
 * Incremental writes (append the new tail, not a full reset) so the terminal doesn't
 * flash. Input goes through the shared composer where this page may type: the owner
 * everywhere, a guest only on panes the host allowed (GET /api/share). */
(function () {
  'use strict';
  var TOKEN_KEY = 'gtmux.token';
  var COLORS = {waiting: '#EF4444', working: '#06B6D4', idle: '#22C55E', running: '#8E8E93'};
  // 'errored' is a SECTION, not a status: the state language has four states, and errored
  // says how an idle turn ENDED. It sits right after "needs you" because a session stopped
  // on a failure needs a person — but NOT inside it, because that section means an agent is
  // asking something you can answer, and an error is not a question.
  var ORDER = ['waiting', 'errored', 'working', 'idle'];
  // A quiet presentation group does not rewrite lifecycle evidence on the row.
  function sectionStatus(status) { return status === 'waiting' || status === 'working' ? status : 'idle'; }
  var LABEL; // the section and status words, in the reader's language: set beside T below
  // terminal defaults taken from the user's Ghostty config (Hack 15, #17171a/#d4d2cc).
  var GHOSTTY = {bg: '#17171a', fg: '#d4d2cc', cursor: '#bbc1ff', sel: '#2a2a33', font: 'Hack, Menlo, Monaco, "Courier New", monospace', size: 15};
  var MARKS = {'deepseek harness':'DS', dsh:'DS', 'claude code': 'CC', claude: 'CC', codex: 'Cx', gemini: 'G', antigravity: 'Ag', agy: 'Ag', aider: 'Ai', opencode: 'oc', cursor: 'Cu', crush: 'Cr', amp: 'Am', cline: 'Cl'};

  var $ = function (id) { return document.getElementById(id); };
  function isDocHidden() { return typeof document !== 'undefined' && !!document.hidden; }
  var UNCHANGED_CHAT = {};
  var token = null, radarTimer = null, paneTimer = null, selIdx = -1;
  var viewEpoch = 0, readSeq = {}, appliedSeq = {};
  // A response belongs to the view and credential that requested it. A newer read
  // of the same resource wins, even if the network delivers replies out of order.
  function currentRead(kind, signal) {
    var epoch = viewEpoch, credential = token, seq = (readSeq[kind] || 0) + 1;
    readSeq[kind] = seq;
    return function (apply) {
      if ((signal && signal.aborted) || epoch !== viewEpoch || credential !== token || seq < (appliedSeq[kind] || 0)) return false;
      if (apply) appliedSeq[kind] = seq;
      return true;
    };
  }
  // Read lanes belong to one view and credential. Mutations never enter a lane.
  var readLanes = new Map();
  function cancelRead(key) {
    var lane = readLanes.get(key);
    if (!lane) return;
    readLanes.delete(key); lane.cancel();
  }
  function cancelReads() { Array.from(readLanes.keys()).forEach(cancelRead); }
  function runRead(key, work, timeoutMs, onTimeout, onSettled) {
    var held = readLanes.get(key);
    if (held && held.epoch === viewEpoch && held.credential === token) return;
    cancelRead(key);
    var controller = new AbortController(), timer, rejectRead;
    var lane = {epoch: viewEpoch, credential: token, cancel: function () {
      clearTimeout(timer); controller.abort(); rejectRead(new Error('read retired'));
    }};
    var deadline = new Promise(function (_, reject) {
      rejectRead = reject;
      timer = setTimeout(function () {
        controller.abort(); reject(new Error('read deadline exceeded'));
        if (readLanes.get(key) === lane && lane.epoch === viewEpoch && lane.credential === token && onTimeout) onTimeout();
      }, timeoutMs || 15000);
    });
    readLanes.set(key, lane);
    var request;
    try { request = work(controller.signal); } catch (error) { request = Promise.reject(error); }
    Promise.race([request, deadline]).catch(function () {}).finally(function () {
      clearTimeout(timer);
      if (readLanes.get(key) === lane) { readLanes.delete(key); if (onSettled) onSettled(); }
    });
  }
  var term = null, fit = null, lastText = '', curPane = null, lastSig = '', lastTreeSig = '', theme = null;
  var curAgent = null, chatTimer = null, chatSig = '', lastTurns = [], chatLoaded = false, chatExpanded = {};
  var chatHistory = null;
  function isFocusPaneActive(id) {
    return !WB.on && !!id && curPane === id;
  }
  var chatLive = {}, serverClock = 0, serverClockAt = 0;
  var pendingPrompts = {};
  var commandReceipts = {}, commandReceiptTimers = {}, COMMAND_RECEIPT_DONE_TTL_MS = 8000;
  function clearAllCommandReceipts() {
    Object.keys(commandReceiptTimers).forEach(function (k) { clearTimeout(commandReceiptTimers[k]); });
    commandReceiptTimers = {};
    commandReceipts = {};
  }
  var lastAgents = [], optTimer = null; // for focus prev/next + the waiting reply bar
  var interactionAnsweredAt = 0;
  var lastInteraction = null, interactionQuestion = '', interactionFailed = false, interactionPeek = false, interactionCollapsed = false, interactionRenderSig = '';
  var lastOpts = [], lastOptsSig = ''; // waiting options, shared by reply bar (term) + approval card (chat)
  var userScrolling = false, scrollIdle = null, pendingText = null, resizeIdle = null;
  var iconCache = {}; // agentName -> objectURL | 'none' | Promise
  var BUNDLED = ['Hack', 'JetBrains Mono', 'Fira Code', 'IBM Plex Mono'];
  function lsGet(k, d) { try { return localStorage.getItem(k) || d; } catch (e) { return d; } }
  function safeStorageGet(k) { try { return localStorage.getItem(k); } catch (e) { return null; } }
  function safeStorageRemove(k) { try { localStorage.removeItem(k); } catch (e) {} }
  var fontPref = lsGet('gtmux.fontPref', 'auto');          // 'auto' | 'system' | a bundled family
  var appearancePref = lsGet('gtmux.appearance', 'system');
  if (!['system', 'light', 'dark'].includes(appearancePref)) appearancePref = 'system';
  var systemAppearance = null;
  var sizePref = parseInt(lsGet('gtmux.fontSize', '0'), 10) || 0; // 0 follows the host terminal/default.
  if (sizePref) sizePref = Math.max(10, Math.min(22, sizePref));
  var chatSizePref = Math.max(12, Math.min(24, parseInt(lsGet('gtmux.chatFontSize', '14'), 10) || 14));
  var preferredPaneMode = lsGet('gtmux.paneMode', 'chat');
  if (preferredPaneMode !== 'chat' && preferredPaneMode !== 'term') preferredPaneMode = 'chat';
  var activeSessionTool = null;
  var paneMode = preferredPaneMode;          // pane view tab: 'term' | 'chat'

  // ---- auth -------------------------------------------------------------
  // BASE is the path prefix this mirror is served under. The multi-tenant Direct
  // tunnel routes each Mac at https://host/p<port>/…, so the page loads at /p<port>/
  // and every /api/… call must carry that prefix — an absolute /api/… would hit the
  // VPS's legacy fallback (the WRONG Mac) and pairing would fail. Empty for a plain
  // serve/Cloudflare tunnel served at the root.
  var BASE = typeof window !== 'undefined' && typeof window.GTMUX_WEB_BASE === 'string'
    ? window.GTMUX_WEB_BASE
    : (location.pathname || '/').replace(/\/index\.html$/, '').replace(/\/+$/, '');
  var COMPOSE_GENERATION_KEY = 'gtmux.compose-generation:' + BASE;
  var LOCAL_SERVER_NAME = '';
  var REMOTES = [];
  var ACTIVE_REMOTE_ID = '';
  var PENDING_REMOTE_PANE = '';
  function remoteApiPrefix(path) {
    if (!ACTIVE_REMOTE_ID) return '';
    if (!path || path.indexOf('/api/') !== 0) return '';
    if (path === '/api/remotes' || path.indexOf('/api/remotes?') === 0 || path.indexOf('/api/remote/') === 0) return '';
    return '/api/remote/' + encodeURIComponent(ACTIVE_REMOTE_ID);
  }
  function activeRemoteEntry() {
    if (!ACTIVE_REMOTE_ID) return null;
    for (var i = 0; i < REMOTES.length; i++) {
      if (REMOTES[i].id === ACTIVE_REMOTE_ID) return REMOTES[i];
    }
    return null;
  }
  function activeServerLabel() {
    var r = activeRemoteEntry();
    if (r) return r.name || r.id;
    return LOCAL_SERVER_NAME || T('This machine', '本机');
  }
  function isOwnerScope() { return !!token && (!SHARE || !SHARE.known || !!SHARE.all); }
  function authHeaders() { return token ? {Authorization: 'Bearer ' + token} : {}; }
  function api(path, opts) {
    if (/^\/api\/(?:session\/)?transcript\?/.test(path)) path += '&context=1';
    opts = opts || {};
    opts.headers = Object.assign({}, opts.headers || {}, authHeaders());
    return fetch(BASE + remoteApiPrefix(path) + path, opts);
  }
  var remotesProbeTimer = null;
  var remotesInitialProbed = false;
  function otherServersWaitingCount() {
    var total = 0;
    for (var i = 0; i < REMOTES.length; i++) {
      var r = REMOTES[i];
      if (!r || r.id === ACTIVE_REMOTE_ID) continue;
      if (r.online && r.waiting > 0) total += r.waiting;
    }
    return total;
  }
  function syncRemotesProbeTimer() {
    var want = isOwnerScope() && REMOTES.length > 0;
    if (!want) {
      if (remotesProbeTimer) { clearInterval(remotesProbeTimer); remotesProbeTimer = null; }
      remotesInitialProbed = false;
      return;
    }
    if (!remotesInitialProbed && !REMOTES.some(function (r) { return r && r.probed; })) {
      remotesInitialProbed = true;
      setTimeout(function () {
        if (typeof isDocHidden === 'function' && isDocHidden()) return;
        if (isOwnerScope() && REMOTES.length) fetchRemotes(true);
      }, 1200);
    }
    if (!remotesProbeTimer) {
      remotesProbeTimer = setInterval(function () {
        if (typeof isDocHidden === 'function' && isDocHidden()) return;
        if (!isOwnerScope() || !REMOTES.length) { syncRemotesProbeTimer(); return; }
        fetchRemotes(true);
      }, 30000);
    }
  }
  function renderServerSwitcher() {
    var show = isOwnerScope() && REMOTES.length > 0;
    var label = activeServerLabel();
    var otherWaiting = show ? otherServersWaitingCount() : 0;
    ['server-switcher', 'wb-server-switcher'].forEach(function (id) {
      var btn = $(id);
      if (!btn) return;
      btn.hidden = !show;
      if (!show) return;
      btn.innerHTML = '';
      btn.textContent = label;
      var chev = el('span', 'server-switcher-chev', '');
      chev.setAttribute('aria-hidden', 'true');
      chev.innerHTML = uiIcon('chevron');
      btn.appendChild(chev);
      if (otherWaiting > 0) {
        var badge = el('span', 'server-switcher-badge', String(otherWaiting));
        badge.setAttribute('data-testid', 'server-switcher-waiting');
        btn.appendChild(badge);
      }
      btn.setAttribute('data-remote-id', ACTIVE_REMOTE_ID || 'local');
      btn.setAttribute('data-other-waiting', String(otherWaiting));
      var aria = T('Switch server: ', '切换服务器：') + label + (otherWaiting > 0 ? T(' (' + otherWaiting + ' waiting on other servers)', '（其他服务器有 ' + otherWaiting + ' 个待处理）') : '');
      btn.setAttribute('aria-label', aria);
      btn.title = aria;
      btn.classList.toggle('is-remote', !!ACTIVE_REMOTE_ID);
      btn.classList.toggle('has-other-waiting', otherWaiting > 0);
      btn.onclick = function (e) { if (e && e.stopPropagation) e.stopPropagation(); openServerSwitcherDialog(); };
    });
  }
  function syncServerQueryParam() {
    try {
      var u = new URL(location.href);
      if (ACTIVE_REMOTE_ID) u.searchParams.set('server', ACTIVE_REMOTE_ID);
      else u.searchParams.delete('server');
      history.replaceState(null, '', u.pathname + u.search + u.hash);
    } catch (e) {}
  }
  function switchServer(remoteId) {
    var next = remoteId ? String(remoteId) : '';
    if (next && !REMOTES.some(function (r) { return r.id === next; })) next = '';
    if (typeof cancelReads === 'function') cancelReads();
    retireKnowledgeWorkspace();
    if (activeHQHub && activeHQHub.sheet && activeHQHub.sheet.el && activeHQHub.sheet.el.retire) {
      activeHQHub.sheet.el.retire();
    }
    if (composeCache) {
      flushCompose(composeCache);
      composeCache.revoked = true;
      clearTimeout(composeCache.timer);
      composeCache.requests.forEach(function (r) { try { r.abort(); } catch (e) {} });
      composeCache.requests.clear();
      composeCache.urls.forEach(function (url) { try { URL.revokeObjectURL(url); } catch (e) {} });
      composeCache.urls.clear();
      composeCache = null;
    }
    viewEpoch++;
    if (typeof WB !== 'undefined' && WB && Array.isArray(WB.tiles)) {
      WB.tiles.slice().forEach(function (t) { if (typeof removeTile === 'function') removeTile(t, true); });
      WB.agents = [];
    }
    ACTIVE_REMOTE_ID = next;
    syncServerQueryParam();
    curPane = ''; curAgent = null; lastAgents = []; lastSig = ''; lastTreeSig = ''; chatSig = ''; panesSig = '';
    chatLive = {}; pendingPrompts = {}; clearAllCommandReceipts(); chatExpanded = {}; chatHistory = null; lastTurns = []; chatLoaded = false; panesRows = null;
    resetPin();
    if (typeof wbLoad === 'function') wbLoad();
    renderServerSwitcher();
    renderSettingsRemotes();
    if (typeof updateIdentity === 'function') updateIdentity();
    if (typeof syncSettings === 'function') syncSettings();
    fetchTheme();
    fetchShare();
    home();
  }
  function fetchRemotes(probe) {
    if (!isOwnerScope()) {
      REMOTES = []; ACTIVE_REMOTE_ID = '';
      renderServerSwitcher(); renderSettingsRemotes();
      return Promise.resolve();
    }
    return api('/api/remotes' + (probe ? '?probe=1' : '')).then(function (r) {
      return r && r.ok ? r.json() : null;
    }).then(function (j) {
      if (!j) return;
      LOCAL_SERVER_NAME = (j.local && j.local.name) ? String(j.local.name) : LOCAL_SERVER_NAME;
      REMOTES = Array.isArray(j.remotes) ? j.remotes : [];
      if (ACTIVE_REMOTE_ID && !REMOTES.some(function (r) { return r.id === ACTIVE_REMOTE_ID; })) {
        switchServer('');
        syncRemotesProbeTimer();
        return;
      }
      renderServerSwitcher();
      renderSettingsRemotes();
      syncRemotesProbeTimer();
    }).catch(function () {});
  }
  function openRenameRemoteDialog(remote) {
    if (!remote || !remote.id) return;
    var sheet = browserDialog(T('Rename server', '重命名服务器'));
    var form = document.createElement('form'); form.className = 'remote-dialog-form';
    var nameInput = document.createElement('input');
    nameInput.type = 'text';
    nameInput.className = 'cmd-palette-search';
    nameInput.value = remote.name || remote.id;
    nameInput.placeholder = T('Display name', '显示名称');
    nameInput.setAttribute('data-testid', 'remote-rename-input');
    var errEl = el('p', 'dialog-error', ''); errEl.hidden = true;
    var row = document.createElement('div'); row.className = 'dialog-actions';
    var cancelBtn = el('button', 'dialog-secondary', T('Cancel', '取消')); cancelBtn.type = 'button'; cancelBtn.onclick = function () { sheet.close(); };
    var saveBtn = el('button', 'dialog-primary', T('Save', '保存')); saveBtn.type = 'submit'; saveBtn.setAttribute('data-testid', 'remote-rename-submit');
    function submitRename(e) {
      if (e && e.preventDefault) e.preventDefault();
      if (saveBtn.disabled) return;
      var nextName = (nameInput.value || '').trim();
      if (!nextName) { errEl.textContent = T('Enter a display name.', '请输入显示名称。'); errEl.hidden = false; return; }
      errEl.hidden = true; saveBtn.disabled = true;
      api('/api/remotes', {
        method: 'PATCH',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({id: remote.id, name: nextName}),
      }).then(function (r) {
        return r.json().catch(function () { return {}; }).then(function (j) {
          if (!r.ok) throw new Error(j.error || T('Rename failed', '重命名失败'));
          return j;
        });
      }).then(function () {
        sheet.close();
        fetchRemotes(false);
      }).catch(function (err) {
        saveBtn.disabled = false;
        errEl.textContent = (err && err.message) || T('Rename failed', '重命名失败');
        errEl.hidden = false;
      });
    }
    saveBtn.onclick = submitRename;
    form.onsubmit = submitRename;
    row.appendChild(cancelBtn); row.appendChild(saveBtn);
    form.appendChild(nameInput); form.appendChild(errEl); form.appendChild(row);
    sheet.body.appendChild(form);
    nameInput.focus();
  }
  function openConnectRemoteDialog() {
    var sheet = browserDialog(T('Connect another server', '连接其他服务器'));
    var form = document.createElement('form'); form.className = 'remote-dialog-form';
    var hint = el('p', 'dialog-hint', T('Paste a pairing link from another gtmux host (for example from gtmux pair).', '粘贴另一台 gtmux 机器的配对链接（来自 gtmux pair 或菜单栏配对窗口）。'));
    var targetInput = document.createElement('input'); targetInput.type = 'text'; targetInput.className = 'cmd-palette-search'; targetInput.placeholder = 'https://tunnel…/pXXXXX/#c=…'; targetInput.setAttribute('data-testid', 'remote-connect-target');
    var nameInput = document.createElement('input'); nameInput.type = 'text'; nameInput.className = 'cmd-palette-search'; nameInput.placeholder = T('Optional display name (defaults to server name)', '可选显示名称（默认使用服务器名称）'); nameInput.setAttribute('data-testid', 'remote-connect-name');
    var errEl = el('p', 'dialog-error', ''); errEl.hidden = true;
    var row = document.createElement('div'); row.className = 'dialog-actions';
    var cancelBtn = el('button', 'dialog-secondary', T('Cancel', '取消')); cancelBtn.type = 'button'; cancelBtn.onclick = function () { sheet.close(); };
    var addBtn = el('button', 'dialog-primary', T('Connect', '连接')); addBtn.type = 'submit'; addBtn.setAttribute('data-testid', 'remote-connect-submit');
    function submitConnect(e) {
      if (e && e.preventDefault) e.preventDefault();
      if (addBtn.disabled) return;
      var targetVal = (targetInput.value || '').trim();
      if (!targetVal) { errEl.textContent = T('Enter a pairing link or URL.', '请输入配对链接或服务器地址。'); errEl.hidden = false; return; }
      errEl.hidden = true; addBtn.disabled = true; addBtn.textContent = T('Connecting…', '连接中…');
      api('/api/remotes', {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({target: targetVal, name: (nameInput.value || '').trim()}),
      }).then(function (r) {
        return r.json().catch(function () { return {}; }).then(function (j) {
          if (!r.ok) throw new Error(j.error || T('Connection failed', '连接失败'));
          return j;
        });
      }).then(function (j) {
        sheet.close();
        fetchRemotes(true).then(function () {
          if (j && j.remote && j.remote.id) switchServer(j.remote.id);
        });
      }).catch(function (err) {
        addBtn.disabled = false; addBtn.textContent = T('Connect', '连接');
        errEl.textContent = (err && err.message) || T('Connection failed', '连接失败');
        errEl.hidden = false;
      });
    }
    addBtn.onclick = submitConnect;
    form.onsubmit = submitConnect;
    row.appendChild(cancelBtn); row.appendChild(addBtn);
    form.appendChild(hint); form.appendChild(targetInput); form.appendChild(nameInput); form.appendChild(errEl); form.appendChild(row);
    sheet.body.appendChild(form);
    targetInput.focus();
  }
  function openServerSwitcherDialog() {
    var sheet = browserDialog(T('Switch server', '切换服务器'));
    sheet.el.classList.add('server-switch-dialog');
    var list = document.createElement('div'); list.className = 'server-switch-list';
    function drawList() {
      list.innerHTML = '';
      var localBtn = document.createElement('button'); localBtn.type = 'button'; localBtn.className = 'server-switch-item' + (!ACTIVE_REMOTE_ID ? ' is-active' : '');
      localBtn.setAttribute('data-testid', 'server-option-local');
      localBtn.appendChild(el('span', 'server-switch-dot is-online', ''));
      localBtn.appendChild(el('span', 'server-switch-name', (LOCAL_SERVER_NAME || T('This machine', '本机')) + ' · ' + T('Local', '本机')));
      if (!ACTIVE_REMOTE_ID) localBtn.appendChild(el('span', 'server-switch-check', '✓'));
      localBtn.onclick = function () { sheet.close(); switchServer(''); };
      list.appendChild(localBtn);

      REMOTES.forEach(function (r) {
        var btn = document.createElement('button'); btn.type = 'button'; btn.className = 'server-switch-item' + (ACTIVE_REMOTE_ID === r.id ? ' is-active' : '');
        btn.setAttribute('data-testid', 'server-option-' + r.id);
        var dotCls = 'server-switch-dot ' + (r.probed ? (r.online ? (r.waiting > 0 ? 'is-waiting' : 'is-online') : 'is-offline') : 'is-online');
        btn.appendChild(el('span', dotCls, ''));
        btn.appendChild(el('span', 'server-switch-name', r.name || r.id));
        if (r.probed) {
          var metaText = r.online
            ? (r.waiting > 0 ? (r.waiting + T(' waiting', ' 等候')) : (r.total + T(' panes', ' 窗格')))
            : T('Offline', '离线');
          btn.appendChild(el('span', 'server-switch-meta', metaText));
        }
        if (ACTIVE_REMOTE_ID === r.id) btn.appendChild(el('span', 'server-switch-check', '✓'));
        btn.onclick = function () { sheet.close(); switchServer(r.id); };
        list.appendChild(btn);
      });
    }
    drawList();
    var footer = document.createElement('div'); footer.className = 'dialog-actions';
    var addBtn = el('button', 'dialog-secondary', T('+ Connect server', '+ 连接其他服务器')); addBtn.type = 'button'; addBtn.setAttribute('data-testid', 'server-switch-add');
    addBtn.onclick = function () { sheet.close(); openConnectRemoteDialog(); };
    footer.appendChild(addBtn);
    sheet.body.appendChild(list); sheet.body.appendChild(footer);
    fetchRemotes(true).then(drawList);
  }
  function renderSettingsRemotes() {
    var sec = $('settings-remotes-section'), list = $('settings-remotes-list'), title = $('settings-remotes-title'), addBtn = $('settings-remotes-add');
    if (!sec || !list) return;
    var show = isOwnerScope();
    sec.hidden = !show;
    if (!show) return;
    if (title) title.textContent = T('Connected servers', '已连接的服务器');
    if (addBtn) {
      addBtn.textContent = T('+ Connect server', '+ 连接服务器');
      addBtn.onclick = function (e) { if (e && e.stopPropagation) e.stopPropagation(); setSettingsOpen(false); openConnectRemoteDialog(); };
    }
    list.innerHTML = '';
    if (!REMOTES.length) {
      list.appendChild(el('p', 'settings-hint', T('No remote servers connected yet.', '尚未连接其他服务器。')));
      return;
    }
    REMOTES.forEach(function (r) {
      var row = document.createElement('div'); row.className = 'settings-remote-row';
      row.appendChild(el('span', 'settings-remote-name', r.name || r.id));
      var sw = el('button', 'dialog-secondary', ACTIVE_REMOTE_ID === r.id ? T('Active', '当前') : T('Switch', '切换'));
      sw.type = 'button'; sw.disabled = ACTIVE_REMOTE_ID === r.id;
      sw.onclick = function () { setSettingsOpen(false); switchServer(r.id); };
      var rn = el('button', 'dialog-secondary', T('Rename', '重命名'));
      rn.type = 'button'; rn.setAttribute('data-testid', 'settings-remote-rename-' + r.id);
      rn.onclick = function () { setSettingsOpen(false); openRenameRemoteDialog(r); };
      var rm = el('button', 'dialog-secondary', T('Remove', '移除'));
      rm.type = 'button'; rm.setAttribute('data-testid', 'settings-remote-remove-' + r.id);
      rm.onclick = function () {
        var wasActive = ACTIVE_REMOTE_ID === r.id;
        rm.disabled = true;
        var existingErr = list.querySelector ? list.querySelector('[data-testid="settings-remotes-error"]') : null;
        if (existingErr && existingErr.remove) existingErr.remove();
        api('/api/remotes?id=' + encodeURIComponent(r.id), {method: 'DELETE'}).then(function (resp) {
          if (!resp || !resp.ok) {
            return (resp && typeof resp.json === 'function' ? resp.json().catch(function () { return {}; }) : Promise.resolve({})).then(function (j) {
              throw new Error((j && j.error) || T('Failed to remove server.', '移除服务器失败。'));
            });
          }
          return fetchRemotes(false).then(function () {
            if (wasActive) switchServer('');
          });
        }).catch(function (err) {
          rm.disabled = false;
          var errMsg = (err && err.message) || T('Failed to remove server.', '移除服务器失败。');
          var errNode = list.querySelector ? list.querySelector('[data-testid="settings-remotes-error"]') : null;
          if (!errNode) {
            errNode = el('p', 'dialog-error settings-remotes-error', errMsg);
            errNode.setAttribute('role', 'alert');
            errNode.setAttribute('data-testid', 'settings-remotes-error');
            list.appendChild(errNode);
          } else {
            errNode.textContent = errMsg;
            errNode.hidden = false;
          }
        });
      };
      row.appendChild(sw); row.appendChild(rn); row.appendChild(rm);
      list.appendChild(row);
    });
  }
  function pair(code) {
    return fetch(BASE + '/api/enroll', {
      method: 'POST', headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({enrollCode: code, name: 'Browser'}),
    }).then(function (r) { if (!r.ok) throw new Error('pair'); return r.json(); })
      .then(function (j) { token = j.token; try { localStorage.setItem(TOKEN_KEY, token); } catch (e) {} });
  }

  // ---- the code box ------------------------------------------------------
  //
  // A share link IS a short code: the address, then eight characters. Pasted whole it
  // arrives as `#code=`, and where nothing can be pasted (a TV browser, a locked-down
  // machine, someone else's laptop you are reading your own screen into) the same two
  // lines are read out and typed here. Either way it redeems through the endpoint a
  // pairing code uses, so there is one door and one kind of credential behind it.
  function parsePastedGateInput(raw) {
    var trimmed = String(raw || '').trim();
    if (!trimmed) return null;
    if (trimmed.indexOf('#') !== -1 || /^https?:\/\//i.test(trimmed) || trimmed.indexOf('code=') !== -1 || trimmed.indexOf('c=') !== -1) {
      var mc = /(?:^|[#&?])(?:code|c)=([0-9a-z][0-9a-z-]{3,})/i.exec(trimmed);
      if (mc && mc[1]) return {kind: 'code', code: mc[1]};
      var mt = /(?:^|[#&?])[gt]=([0-9a-z_-]{16,})/i.exec(trimmed);
      if (mt && mt[1]) return {kind: 'token', token: mt[1]};
    }
    return {kind: 'code', code: trimmed};
  }
  function setupCodeBox() {
    var form = $('gate-code'), input = $('gate-code-input'), go = $('gate-code-go'), why = $('gate-code-why');
    if (!form || form.dataset.ready) return;
    form.dataset.ready = '1';
    $('gate-code-label').textContent = T('Enter a pairing or share code', '输入配对码或分享码');
    input.placeholder = 'XXXX-XXXX';
    go.textContent = T('Open', '打开');
    form.addEventListener('submit', function (ev) {
      ev.preventDefault();
      var parsed = parsePastedGateInput(input.value);
      if (!parsed || (!parsed.code && !parsed.token)) return;
      why.hidden = true;
      go.disabled = true;
      go.textContent = T('Opening…', '正在打开…');
      var attempt = parsed.kind === 'token'
        ? fetch(BASE + '/api/share', {headers: {Authorization: 'Bearer ' + parsed.token}})
            .then(function (r) { if (!r || !r.ok) throw new Error('token'); })
            .then(function () { token = parsed.token; try { localStorage.setItem(TOKEN_KEY, token); } catch (e) {} })
        : pair(parsed.code);
      attempt.then(function () {
        // It opened. The browser keeps the token from here on, so the box empties and the
        // code is not left sitting on screen.
        input.value = '';
        go.disabled = false; go.textContent = T('Open', '打开');
        fetchTheme(); fetchShare(); fetchRemotes(false); setupSettings(); home(); openPendingDocument();
      }).catch(function () {
        go.disabled = false;
        go.textContent = T('Open', '打开');
        why.textContent = T('Could not use this code. Check it or request a new one.',
                            '未能使用此验证码，请检查或重新获取。');
        why.hidden = false;
        input.select();
      });
    });
  }

  // ---- language ---------------------------------------------------------
  //
  // The browser mirror is the ONE surface you hand to someone else: a share link goes to
  // a guest, who is the person least likely to read the host's language. It had drifted
  // into Chinese-only chrome anyway — the gate screen and the connection tooltip were
  // bilingual, everything else was not — so an English reader opening a guest link met a
  // page they could not operate.
  //
  // It follows the BROWSER's language, the way the phone follows the device's. There is
  // no gtmux setting to read here: the page is opened by someone who may have no gtmux
  // install at all. The gate screen keeps showing BOTH languages on purpose — it is the
  // screen you photograph and send to whoever can fix it.
  var langPref = lsGet('gtmux.lang', 'system');
  if (!['system', 'en', 'zh'].includes(langPref)) langPref = 'system';
  function resolveZH(pref) {
    if (pref === 'zh') return true;
    if (pref === 'en') return false;
    return /^zh\b/i.test((navigator.languages && navigator.languages[0]) || navigator.language || '');
  }
  var ZH = resolveZH(langPref);
  function T(en, zh) { return ZH ? zh : en; }
  function refreshLabels() {
    LABEL = {waiting: T('needs attention', '待处理'), errored: T('errored', '出错'), working: T('working', '运行中'), idle: T('idle', '空闲'), running: T('idle', '空闲')};
  }
  refreshLabels();

  // Chrome that lives in index.html, labelled at boot and on language switches.
  function buildChrome() {
  var CHROME = [
    ['back', {html: uiIcon('back'), title: T('Back to workspace', '返回工作区'), label: T('Back to workspace', '返回工作区')}],
    ['panes-btn', {html: uiIcon('layout'), title: T('All panes', '所有窗格'), label: T('All panes', '所有窗格')}],
    ['panes-title', {text: T('All panes', '所有窗格')}],
    ['panes-search', {placeholder: T('Session, command or directory', '搜索会话、命令或目录')}],
    ['panes-filters', {label: T('Filter panes', '窗格筛选')}],
    ['cmdk-input', {placeholder: T('Search by name, agent or %id', '搜索名称、Agent 或 %id'), label: T('Find a session', '查找会话')}],
    ['jump', {html: uiIcon('down') + T('Latest messages', '最新消息') + '<span class="jdot" hidden></span>'}],
    ['chat-ro', {text: T('Read-only · ask the owner to enable input for this pane.', '只读 · 可请分享者开启此窗格的输入。')}],
    ['pane-ro', {text: T('🔒 Input is not allowed in this pane', '🔒 此窗格不允许输入')}],
    ['wb-snap', {html: '<span class="wb-sw"></span>' + T('Snap to grid', '对齐网格'), title: T('Snap to grid', '对齐网格')}],
    ['wb-panes', {html: uiIcon('layout') + T('All panes', '所有窗格'), title: T('All panes', '所有窗格'), label: T('All panes', '所有窗格')}],
    ['wb-preset', {html: uiIcon('layout') + T('Layout', '布局') + '<span id="wb-preset-cur"></span>' + uiIcon('chevron'), title: T('Layout presets', '布局预设')}],
    // The focus bar, the appearance panel and the workbench rail (%12, 2026-10-06: these
    // stayed English on a Chinese page; the test above only caught the other direction).
    ['pane-prev', {html: uiIcon('left'), title: T('Previous pane', '上一个窗格'), label: T('Previous pane', '上一个窗格')}],
    ['pane-next', {html: uiIcon('right'), title: T('Next pane', '下一个窗格'), label: T('Next pane', '下一个窗格')}],
    ['copy-screen', {html: uiIcon('copy'), title: T('Copy visible screen', '复制屏幕内容'), label: T('Copy visible screen', '复制屏幕内容')}],
    ['gear', {html: uiIcon('settings'), title: T('Settings', '设置'), label: T('Settings', '设置')}],
    ['wb-gear', {html: uiIcon('settings'), title: T('Settings', '设置'), label: T('Settings', '设置')}],
    ['wb-knowledge', {text: T('Knowledge', '知识库'), title: T('Knowledge Base', '知识库'), label: T('Knowledge Base', '知识库')}],
    ['kb-btn', {text: T('Knowledge', '知识库'), title: T('Knowledge Base', '知识库'), label: T('Knowledge Base', '知识库')}],
    ['wb-conn', {title: T('Connection', '连接')}],
    ['font-lbl', {text: T('Font', '字体')}],
    ['font-auto', {text: T('Match terminal', '跟随终端')}],
    ['font-system', {text: T('System', '系统')}],
    ['appearance-lbl', {text: T('Appearance', '外观')}],
    ['appearance-system', {text: T('System', '跟随系统')}],
    ['appearance-light', {text: T('Light', '浅色')}],
    ['appearance-dark', {text: T('Dark', '深色')}],
    ['lang-lbl', {text: T('Language', '语言')}],
    ['lang-system', {text: T('System', '跟随系统')}],
    ['lang-en', {text: 'English'}],
    ['lang-zh', {text: '中文'}],
    ['default-mode-lbl', {text: T('Default mode', '默认模式')}],
    ['default-mode-chat', {text: T('Chat', '对话')}],
    ['default-mode-term', {text: T('Terminal', '终端')}],
    ['return-send-lbl', {text: T('Enter to send', '回车发送')}],
    ['settings-title', {text: T('Settings', '设置')}],
    ['settings-chat', {text: T('Chat', '对话')}],
    ['settings-terminal', {text: T('Terminal', '终端')}],
    ['settings-scope', {text: T('Saved in this browser. Changes apply immediately.', '仅影响当前浏览器，即时生效。')}],
    ['settings-navigation', {label: T('Settings categories', '设置分类')}],
    ['settings-nav-appearance', {html: uiIcon('sun') + T('Appearance', '外观')}],
    ['settings-nav-chat', {html: uiIcon('snippets') + T('Chat', '对话')}],
    ['settings-nav-terminal', {html: uiIcon('terminal') + T('Terminal', '终端')}],
    ['settings-chat-hint', {text: T('Default view, reading size, and keyboard sending behavior.', '调整默认视图、阅读字号和键盘发送方式。')}],
    ['settings-terminal-hint', {text: T('Font and size for the terminal display.', '字体和字号仅用于终端画面。')}],
    ['settings-close', {html: uiIcon('close'), label: T('Close settings', '关闭设置'), title: T('Close settings', '关闭设置')}],
    ['settings-reset', {text: T('Reset', '恢复默认')}],
    ['settings-disconnect', {text: T('Disconnect this browser', '断开此浏览器')}],
    ['settings-disconnect-note', {text: T('Clears this browser’s saved credential and unsent drafts, and returns to the access screen. Other devices are unaffected.', '将清除当前浏览器保存的凭证与未发送草稿，并返回配对页面。不影响其他已配对设备。')}],
    ['settings-disconnect-yes', {text: T('Confirm disconnect', '确认断开')}],
    ['settings-disconnect-no', {text: T('Cancel', '取消')}],
    ['settings-remotes-title', {text: T('Connected servers', '已连接的服务器')}],
    ['settings-remotes-add', {text: T('+ Connect server', '+ 连接服务器')}],
    ['chat-size-lbl', {text: T('Text size', '正文字号')}],
    ['session-trace', {title: T('Trace', '轨迹'), html: uiIcon('trace') + T('Trace', '轨迹')}],
    ['session-diff', {title: 'Diff', html: uiIcon('diff') + 'Diff'}],

    ['size-lbl', {text: T('Text size', '字号')}],
    ['rail-title', {text: T('Sessions', '会话')}],
    ['rail-search', {placeholder: T('Search sessions', '搜索会话')}],
    ['rail-collapse', {html: uiIcon('sidebarClose'), title: T('Collapse sidebar', '收起侧栏'), label: T('Collapse sidebar', '收起侧栏')}],
    ['rail-resize', {title: T('Drag to resize', '拖动调整宽度')}],
    ['rail-tab', {html: uiIcon('sidebarOpen') + '<span id="rail-tab-n"></span>', title: T('Show sidebar', '显示侧栏'), label: T('Show sidebar', '显示侧栏')}],
    ['panes-back', {html: uiIcon('back'), title: T('Back', '返回'), label: T('Back', '返回')}],
  ];
  return CHROME;
  }
  function labelChrome() {
    // The page's language is the reader's, so screen readers, hyphenation and fonts pick
    // the right one (it was fixed at "en").
    document.documentElement.lang = ZH ? 'zh-CN' : 'en';
    buildChrome().forEach(function (row) {
      var e = $(row[0]); if (!e) return;
      var v = row[1];
      if (v.html != null) e.innerHTML = v.html;
      else if (v.text != null) e.textContent = v.text;
      if (v.placeholder != null) e.placeholder = v.placeholder;
      if (v.title != null) e.title = v.title;
      if (v.label != null) e.setAttribute('aria-label', v.label);
    });
    document.querySelectorAll('#mode button').forEach(function (b) {
      b.textContent = b.dataset.mode === 'term' ? T('Terminal', '终端') : b.dataset.mode === 'trace' ? T('Trace', '轨迹') : T('Chat', '对话');
    });
    var hint = document.querySelector('.rail-hint');
    // A double-click on a row ADDS it to the board (treeRow.ondblclick → addTile); it never
    // opened full screen, which is the tile's ⤢ (%12, 2026-10-06).
    if (hint) hint.textContent = T('Double-click a session to open it, or drag it into the workspace', '双击打开会话，或拖入工作区');
    $('rail-search').setAttribute('aria-label', T('Search sessions', '搜索会话'));
    $('panes-search').setAttribute('aria-label', T('Search panes', '搜索窗格'));
    var lead = document.querySelector('.rb-lead');
    if (lead) lead.textContent = T('Read-only · awaiting reply:', '只读 · 等待回复：');
    var rhint = document.querySelector('.rb-hint');
    // Only shown where this page may not type. It used to say "or scan to take over":
    // there is no scan here, and the same link on a phone is still view-only (%12,
    // 2026-10-06). What does work is the sharer allowing input, or another device.
    if (rhint) rhint.textContent = T('Read-only. Ask the owner to enable input, or reply from a device with access.', '当前为只读。请联系分享者开启输入，或在已授权的设备上回复。');
    $('cmdk').setAttribute('aria-label', T('Find a session', '查找会话'));
    $('cmdk-list').setAttribute('aria-label', T('Sessions', '会话'));
  }

  // ---- helpers ----------------------------------------------------------
  function show(which) {
    if (which !== 'workbench') {
      document.querySelectorAll('.tile-actions-dialog').forEach(function (dialog) { dialog.retire(); });
    }
    if (activeSessionTool) activeSessionTool.sheet.el.retire(); $('session-toolbar').hidden = which !== 'chat' && which !== 'pane'; $('session-trace').hidden = !(curAgent && (curAgent.agent || readableConversation(curAgent))); $('session-diff').hidden = !hasPane(curAgent); if (which !== 'chat') $('chat-interaction').hidden = true; retireDocumentReaders(); cancelReads(); viewEpoch++; ['gate', 'radar', 'panes', 'pane', 'chat', 'workbench', 'kb-workspace'].forEach(function (id) { var n = $(id); if (n) n.hidden = id !== which; }); if ($('chat-input')) $('chat-input').hidden = true; if (which !== 'workbench') WB.on = false; updatePageTitle(which); syncFocusSessionHeader(which === 'chat' || which === 'pane'); }
  function updatePageTitle(view) {
    view = view || ['gate', 'radar', 'panes', 'pane', 'chat', 'workbench', 'kb-workspace'].find(function (id) { var n = $(id); return n && !n.hidden; });
    var title = T('Agent workspace', 'Agent 工作台');
    if (view === 'kb-workspace') title = T('Knowledge Base', '知识库');
    if (activeSessionTool && !activeSessionTool.closed) title = primary(activeSessionTool.agent) + ' · ' + (activeSessionTool.kind === 'trace' ? T('Trace', '轨迹') : 'Diff');
    else if (view === 'gate') title = T('Connect', '连接');
    else if (view === 'panes') title = T('All panes', '所有窗格');
    else if ((view === 'chat' || view === 'pane') && curAgent) {
      var mode = paneMode === 'chat' ? T('Chat', '对话') : T('Terminal', '终端');
      title = primary(curAgent) + ' · ' + mode;
    }
    document.title = title + ' · gtmux';
  }
  // GATE states. Each says what the situation IS and the one thing to do about it, in
  // both languages — the old screen was a single English sentence with no subject, and it
  // pointed at a phone-app affordance ("open on computer") that does not exist. The
  // instruction below is the one `gtmux pair` actually prints.
  // Who actually lands here decides the order of these words.
  //
  // This page is reached by two people. The owner, who typed their own tunnel address and
  // needs `gtmux pair`. And a GUEST, whose share link stopped working — the token their
  // browser kept was revoked, or the browser dropped it (Safari clears script storage for
  // a site nobody has visited in a week). The copy used to lead with "this browser isn't
  // paired with YOUR Mac" over an instruction to run a command on a Mac a guest does not
  // own, with their own way in as a footnote. On a URL whose whole purpose is being handed
  // to someone else, that is the wrong reader first.
  //
  // So both paths are on the page, the shared one first, and neither pretends to know
  // which person is reading.
  var SHARED_STEP = {
    zh: '收到分享链接：打开完整链接，或在下方输入链接末尾的分享码。',
    en: 'Have a share link? Open the full link or enter its code below.'
  };
  var OWN_STEP = {
    zh: '连接自己的服务器：在服务器上运行 gtmux pair，然后打开输出中的浏览器链接。',
    en: 'Connecting to your own server? Run gtmux pair on the server, then open the browser link it prints.',
    code: 'gtmux pair'
  };
  var GATE = {
    unpaired: {
      zh: '这个浏览器尚未获得访问权限。',
      en: 'This browser does not have access yet.',
      steps: [SHARED_STEP, OWN_STEP]
    },
    expired: {
      zh: '这个浏览器的访问权限已失效。',
      en: 'This browser’s access is no longer valid.',
      steps: [SHARED_STEP, OWN_STEP],
      note: {zh: '可能是访问已被撤销、分享链接已过期，或浏览器清除了保存的凭证。',
             en: 'Access may have been revoked, the share link may have expired, or the browser may have cleared its saved credentials.'}
    }
  };

  // gate renders one of those states. Built as DOM (not a string) so a command renders as
  // a command — the old copy carried markdown backticks into a rendered page, where they
  // showed up as literal ` characters.
  function gate(which) {
    if (fullInputCache) fullInputCache.clear();
    retireComposeData();
    retireKnowledgeWorkspace();
    if (remotesProbeTimer) { clearInterval(remotesProbeTimer); remotesProbeTimer = null; }
    if (which === 'expired') {
      token = null;
      try { localStorage.removeItem(TOKEN_KEY); } catch (e) {}
      clearSavedComposeData();
    }
    document.querySelectorAll('.browser-dialog').forEach(function (dialog) { if (dialog.retire) dialog.retire(); else { dialog.close(); dialog.remove(); } });
    var g = GATE[which] || GATE.unpaired;
    var state = $('gate-state'), steps = $('gate-steps');
    state.textContent = g.zh;
    state.appendChild(el('span', 'en', g.en));
    steps.textContent = '';
    g.steps.forEach(function (st) {
      steps.appendChild(el('p', '', st.zh));
      steps.appendChild(el('p', 'en', st.en));
      if (st.code) steps.appendChild(el('code', '', st.code));
    });
    if (g.note) {
      var n = el('p', 'note', g.note.zh);
      n.appendChild(el('span', 'en', g.note.en));
      steps.appendChild(n);
    }
    setupCodeBox();
    $('gate-code').hidden = false;
    show('gate');
    $('bar').hidden = false; $('title').textContent = 'gtmux'; $('sub').textContent = '';
    $('conn').hidden = true;
    $('mode').hidden = true; $('back').hidden = true; $('gear').hidden = false; $('panes-btn').hidden = true; if ($('kb-btn')) $('kb-btn').hidden = true; if ($('wb-knowledge')) $('wb-knowledge').hidden = true;
    setSettingsOpen(false); hidePresetMenu(); closeCmdk(); $('cmdk-list').textContent = ''; hideFocusChrome();
    ['identity', 'wb-identity', 'guest-scope'].forEach(function (id) { var n = $(id); if (n) n.hidden = true; });
    REMOTES = []; ACTIVE_REMOTE_ID = ''; renderServerSwitcher();
    SHARE = {known: false, input: false, all: false, panes: {}};
    curPane = null; curAgent = null; lastAgents = []; panesFromWB = false;
    lastTurns = []; chatLoaded = false; lastSig = ''; lastTreeSig = ''; chatSig = ''; chatHistory = null; chatExpanded = {}; chatLive = {}; pendingPrompts = {}; clearAllCommandReceipts(); if($('chat').conversationMapDispose){$('chat').conversationMapDispose();$('chat').conversationMapDispose=null;} $('chat').innerHTML = '';
    if (paneComposer) paneComposer.reset();
    WB.agents = [];
    clearInterval(radarTimer); clearInterval(paneTimer); clearInterval(chatTimer); clearInterval(panesTimer);
    radarTimer = paneTimer = chatTimer = panesTimer = null;
    // Preserve the layout, but discard cached contents and stop all tile requests.
    // The next successful pairing restores only panes in its authorized roster.
    if (WB.tiles.length) {
      WB.saved = WB.tiles.map(function (t) { return {id: t.id, x: t.x, y: t.y, w: t.w, h: t.h, mode: t.mode}; });
      WB.tiles.forEach(function (t) { clearInterval(t.timer); clearTimeout(t.scrollIdle); t.scrollIdle = null; t.removed = true; if(t.conversationMapDispose) t.conversationMapDispose(); if (t.inputDispose) t.inputDispose(); if (t.termBoundsDispose) t.termBoundsDispose(); if (t.term) disposeTerminal(t.term); t.el.remove(); });
      WB.tiles = []; maxedTile = null; $('board').classList.remove('maximized');
      var exit = $('board').querySelector('.max-exit'); if (exit) exit.remove();
    }
  }

  // el builds a text node element (no innerHTML anywhere in the gate).
  function el(tag, cls, text) {
    var e = document.createElement(tag);
    if (cls) e.className = cls;
    e.textContent = text;
    return e;
  }
  // Connection indicator (the rule: server name + a status dot, never the word "live"). 3 states:
  // connected green / reconnecting amber (first failure) / offline red (persistent). Both the radar/pane bar
  // (#conn) and the workbench bar (#wb-conn) render the same shared state.
  function serverLabel() {
    var r = activeRemoteEntry();
    if (r) {
      if (r.name) return r.name;
      try {
        var rh = new URL(r.url).hostname;
        if (rh) return rh;
      } catch (e) {}
      return r.id;
    }
    var h = location.hostname || 'server';
    if (h === 'localhost' || /^[0-9.]+$/.test(h) || h.indexOf(':') !== -1) return h; // IP / localhost as-is
    return h.split('.')[0]; // gtmux-qclyu2s2.ccy.dev → gtmux-qclyu2s2
  }
  var connFails = 0;
  function connStateFor(ok) { if (ok) { connFails = 0; return 'live'; } connFails++; return connFails === 1 ? 'retry' : 'off'; }
  var CONN_TITLE = {live: T('connected', '已连接'), retry: T('reconnecting…', '重连中'), off: T('offline', '离线')};
  function renderConn(el, st) { el.hidden = false; el.className = 'conn ' + st; el.textContent = serverLabel(); el.title = CONN_TITLE[st] || ''; }
  function setConn(ok) { renderConn($('conn'), connStateFor(ok)); }
  function isNative(a) { return a.source === 'native'; }
  function readableConversation(a) { return !!a && isNative(a) && a.can_read_conversation === true && !!a.session_id; }
  function hasPane(a) { return !!a && !isNative(a) && !!a.pane_id; }
  function primary(a) {
    if (a.task) return a.task;
    if (isNative(a)) return a.project || a.terminal || '';
    return a.session || a.loc || a.pane_id || '';
  }
  function launchHost(a) {
    var h = a && a.launch_host;
    return h && typeof h.name === 'string' && h.name && Array.from(h.name).length <= 80 && (h.kind === 'app' || h.kind === 'process') && Number.isSafeInteger(h.observed_at) && h.observed_at > 0 ? h : null;
  }
  function nativeSourceLabel(a) {
    var h = launchHost(a);
    if (h) return a.agent + ' · ' + h.name;
    if (a.current_client === 'unconfirmed') return a.agent + ' · ' + T('External session', '外部会话');
    if (a.client === 'chatgpt_desktop') return a.agent + ' · ' + T('ChatGPT desktop', 'ChatGPT 桌面版');
    if (a.client === 'terminal') return a.agent + ' · ' + (a.terminal || T('terminal', '终端'));
    return a.terminal || a.agent;
  }
  function nativeEvidenceLabel(a) {
    if (observedReadOnly(a)) return T('Association pending · history read only', '会话关联待确认 · 历史只读');
    var h = launchHost(a), parts = [];
    if (h) parts.push(T('Launch host: ', '启动宿主：') + h.name + T(' · observed ', ' · 记录于 ') + new Date(h.observed_at * 1000).toLocaleString(ZH ? 'zh' : 'en'));
    if (a && a.current_client === 'unconfirmed') parts.push(T('Current input client unconfirmed', '当前输入客户端未确认'));
    return parts.join(' · ');
  }
  function secondary(a) {
    if (isNative(a)) return nativeSourceLabel(a); // sensed agent, no pane locator
    var b = a.session || a.loc || '';
    var location = a.pane_id ? b + ' · ' + a.pane_id : b;
    return observedReadOnly(a) ? location + ' · ' + T('Association pending', '关联待确认') : location;
  }

  function agentMark(name) {
    var k = (name || '').trim().toLowerCase();
    if (MARKS[k]) return MARKS[k];
    for (var key in MARKS) { if (k.indexOf(key) !== -1) return MARKS[key]; }
    var c = (name || '').trim();
    // A pane with NO coding agent (a plain shell, opened from the all-panes browser)
    // shows a terminal glyph, not '?' — a plain pane is first-class, not an unknown
    // agent (tiered-pane-control; matches the mobile agentMark).
    return c ? c.slice(0, 2) : '$_';
  }
  function relTime(since) {
    if (!since) return '';
    var s = Math.max(0, Math.floor(Date.now() / 1000) - since);
    if (s < 60) return s + T('s', '秒');
    if (s < 3600) return Math.floor(s / 60) + T('m', '分');
    if (s < 86400) return Math.floor(s / 3600) + T('h', '小时');
    return Math.floor(s / 86400) + T('d', '天');
  }
  // status badge — the triple-encoded mark (color+shape+glyph), same as the app.
  function badgeSVG(st, errored, bg) {
    if (errored) return '<svg width="14" height="14" viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="7" fill="#F59E0B"/><path d="M8 4v5" stroke="#fff" stroke-width="1.8" stroke-linecap="round"/><circle cx="8" cy="11.5" r="1" fill="#fff"/></svg>';
    if (st === 'idle' && bg) return '<svg width="14" height="14" viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="7" fill="#F59E0B"/><path d="M5.1 4.3 H10.9 M5.1 11.7 H10.9 M5.7 4.3 L8 7.7 L10.3 4.3 M5.7 11.7 L8 8.3 L10.3 11.7" stroke="#fff" stroke-width="1.35" fill="none" stroke-linecap="round" stroke-linejoin="round"/></svg>';
    var c = COLORS[st] || COLORS.running, W = '#fff', shape, glyph = '';
    if (st === 'waiting') {
      shape = '<rect x="1" y="1" width="14" height="14" rx="4" fill="' + c + '"/>';
      glyph = '<rect x="5.1" y="4.6" width="1.7" height="6.8" rx="0.85" fill="' + W + '"/><rect x="9.2" y="4.6" width="1.7" height="6.8" rx="0.85" fill="' + W + '"/>';
    } else {
      shape = '<circle cx="8" cy="8" r="7" fill="' + c + '"/>';
      // The working ring TURNS (DESIGN §10, 2026-08-13). The class carries the
      // animation so CSS can stop it under prefers-reduced-motion.
      if (st === 'working') glyph = '<circle class="spin" cx="8" cy="8" r="3.4" stroke="' + W + '" stroke-width="1.5" fill="none" stroke-linecap="round" stroke-dasharray="13 6"/>';
      else if (st === 'idle') glyph = '<path d="M4.8 8.3 L7 10.5 L11.2 5.6" stroke="' + W + '" stroke-width="1.7" fill="none" stroke-linecap="round" stroke-linejoin="round"/>';
      else glyph = '<circle cx="8" cy="8" r="1.9" fill="' + W + '"/>';
    }
    return '<svg width="14" height="14" viewBox="0 0 16 16">' + shape + glyph + '</svg>';
  }
  // Conversation headers share the roster's badge language.
  function sessionHeaderState(agent, conversation) {
    if (!agent) return 'unknown';
    if (!agent.agent && !conversation) return 'terminal';
    if (agent.error) return 'errored';
    return Object.prototype.hasOwnProperty.call(COLORS, agent.status) ? agent.status : 'unknown';
  }
  function withoutRosterState(agent) {
    return Object.assign({}, agent, {status: '', error: false});
  }
  function paintSessionHeader(root, caption, agent, conversation) {
    if (!root || !caption) return;
    if (!agent) {
      delete root.dataset.sessionState;
      delete caption.dataset.sessionState;
      caption.hidden = true;
      caption.textContent = ''; caption.title = '';
      return;
    }
    var state = sessionHeaderState(agent, conversation);
    var bgIdle = state === 'idle' && !!agent.bg && !agent.error;
    var bgCount = agent.bg_count && agent.bg_count > 1 ? String(agent.bg_count) : '';
    var allSubagents = !!(agent.bg_items && agent.bg_items.length > 0 && agent.bg_items.every(function (it) { return it && it.kind === 'subagent'; }));
    var bgShort = allSubagents
      ? (bgCount ? T('⧗' + bgCount + ' subagents running', '⧗' + bgCount + ' 子代理运行中') : T('⧗ subagent running', '⧗ 子代理运行中'))
      : T('⧗' + bgCount + ' in the background', '⧗' + bgCount + ' 后台运行中');
    var label = state === 'terminal' ? T('terminal', '终端')
      : state === 'unknown' ? T('status unavailable', '状态未知')
      : bgIdle ? bgShort
      : LABEL[state];
    root.dataset.sessionState = state;
    caption.hidden = false;
    if (bgIdle || (agent.bg && !agent.error)) caption.dataset.bg = '1'; else delete caption.dataset.bg;
    var detailTip = agent.error && agent.error_text ? ' · ' + agent.error_text
      : agent.bg && agent.bg_text ? ' · ⧗ ' + agent.bg_text : '';
    var titleText = T('Session status: ', '会话状态：') + label + detailTip;
    if (caption.dataset.sessionState !== state || caption.textContent !== label || caption.title !== titleText) {
      caption.dataset.sessionState = state;
      caption.textContent = label;
      var symbol = document.createElement('i'); symbol.className = 'session-state-symbol'; symbol.setAttribute('aria-hidden', 'true'); caption.appendChild(symbol);
      caption.title = titleText;
    }
    return state;
  }
  function syncFocusSessionHeader(active) {
    var agent = active ? curAgent : null;
    paintSessionHeader($('bar'), $('session-state'), agent, readableConversation(agent));
    var focusRev = $('focus-review-btn');
    if (focusRev && typeof syncReviewToggleButton === 'function') syncReviewToggleButton(focusRev, active ? agent : null);
  }
  // official icon via /api/icon (authed → blob), cached; falls back to a monogram.
  function loadIcon(name, img, mono) {
    var key = name || '', v = iconCache[key];
    if (v === 'none') return;
    if (typeof v === 'string') { img.src = v; img.style.display = ''; mono.style.display = 'none'; return; }
    if (v && v.then) { v.then(function () { loadIcon(key, img, mono); }); return; }
    var p = api('/api/icon?agent=' + encodeURIComponent(key)).then(function (r) {
      if (!r.ok) throw new Error('noicon'); return r.blob();
    }).then(function (b) { iconCache[key] = URL.createObjectURL(b); }).catch(function () { iconCache[key] = 'none'; });
    iconCache[key] = p;
    p.then(function () { loadIcon(key, img, mono); });
  }

  // avatarEl builds the rounded-square avatar (official icon → monogram fallback),
  // optionally with the status badge. Shared by the radar rows + the chat view.
  function avatarEl(a, size, withBadge) {
    var av = document.createElement('div'); av.className = 'avatar';
    if (size) { av.style.width = size + 'px'; av.style.height = size + 'px'; }
    var img = document.createElement('img'); img.alt = ''; img.style.display = 'none';
    var mono = document.createElement('span'); mono.className = 'mono'; mono.textContent = agentMark(a.agent);
    av.appendChild(img); av.appendChild(mono);
    if (withBadge) { var stKey = COLORS[a.status] ? a.status : 'running'; var bdg = document.createElement('span'); bdg.className = 'badge'; bdg.innerHTML = badgeSVG(stKey, a.error, a.bg); bdg.setAttribute('role', 'img'); bdg.setAttribute('aria-label', a.error ? LABEL.errored : (stKey === 'idle' && a.bg ? chatBackgroundLabel(a) : (LABEL[a.status] || LABEL.running))); av.appendChild(bdg); }
    if (a.role === 'supervisor') {
      av.classList.add('avatar-hq'); av.title = 'gtmux HQ'; mono.hidden = true;
      var mark = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
      mark.setAttribute('viewBox', '0 0 100 100'); mark.setAttribute('aria-hidden', 'true'); mark.classList.add('hq-brand-mark');
      mark.innerHTML = '<rect x="8" y="8" width="40" height="40" rx="9" fill="currentColor"/><rect x="52" y="8" width="40" height="40" rx="9" fill="#06B6D4"/><rect x="8" y="52" width="84" height="40" rx="9" fill="currentColor"/>';
      av.appendChild(mark);
    }
    else if (a.agent) loadIcon(a.agent, img, mono);
    return av;
  }

  // userAvatarEl — the human's "人形电池 / person-battery" avatar (WEB.md §6): a
  // person inside a battery on a cyan gradient disc. Same mark as the mobile
  // UserAvatar. Static SVG (no user data) so innerHTML is safe; unique gradient id.
  var uaSeq = 0;
  function userAvatarEl(size) {
    var id = 'ua' + (++uaSeq), el = document.createElement('div'); el.className = 'user-avatar';
    if (size) { el.style.width = size + 'px'; el.style.height = size + 'px'; }
    el.innerHTML = '<svg viewBox="0 0 40 40" width="100%" height="100%">' +
      '<defs><linearGradient id="' + id + '" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#22D3EE"/><stop offset="1" stop-color="#0E7490"/></linearGradient></defs>' +
      '<circle cx="20" cy="20" r="20" fill="url(#' + id + ')"/>' +
      '<rect x="9" y="7" width="22" height="28" rx="4" stroke="#fff" stroke-width="2.4" fill="none"/>' +
      '<rect x="15.5" y="4" width="9" height="4" rx="1.5" fill="#fff"/>' +
      '<circle cx="20" cy="17" r="3.4" fill="#fff"/>' +
      '<path d="M13.5 30 Q13.5 23 20 23 Q26.5 23 26.5 30 Z" fill="#fff"/></svg>';
    return el;
  }

  // ---- chat time separators (chat-time-separator) -----------------------
  //
  // The mark where the conversation STOPPED and started again: the first turn with a
  // clock, a calendar day change, or a gap of SEP_GAP_MIN or more. Never once a minute —
  // a timestamp above nearly every turn marks nothing to a reader scrolling back.
  var SEP_GAP_MIN = 15;

  function sepTime(d) {
    var hm = String(d.getHours()).padStart(2, '0') + ':' + String(d.getMinutes()).padStart(2, '0');
    var now = new Date();
    var sameDay = function (a, b) {
      return a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate();
    };
    if (sameDay(d, now)) return T('Today ', '今天 ') + hm;
    var y = new Date(now); y.setDate(now.getDate() - 1);
    if (sameDay(d, y)) return T('Yesterday ', '昨天 ') + hm;
    if (ZH) {
      var md = (d.getMonth() + 1) + '月' + d.getDate() + '日';
      return (d.getFullYear() === now.getFullYear() ? md : d.getFullYear() + '年' + md) + ' ' + hm;
    }
    var mon = ['Jan','Feb','Mar','Apr','May','Jun','Jul','Aug','Sep','Oct','Nov','Dec'][d.getMonth()];
    return (d.getFullYear() === now.getFullYear()
      ? mon + ' ' + d.getDate() + ', ' + hm
      : mon + ' ' + d.getDate() + ' ' + d.getFullYear() + ', ' + hm);
  }

  // sepLabels mirrors the phone's time.separatorLabels: one entry per turn, '' for most.
  // A turn with no usable clock is INVISIBLE to it — it neither marks nor breaks the
  // comparison for the turns around it.
  function sepLabels(turns) {
    var out = turns.map(function () { return ''; });
    var prev = null;
    turns.forEach(function (t, i) {
      if (!t.time) return;
      var d = new Date(t.time);
      if (isNaN(d.getTime())) return;
      var sameDay = prev && d.getFullYear() === prev.getFullYear() &&
        d.getMonth() === prev.getMonth() && d.getDate() === prev.getDate();
      var gapped = prev && d.getTime() - prev.getTime() >= SEP_GAP_MIN * 60000;
      if (!prev || !sameDay || gapped) out[i] = sepTime(d);
      prev = d;
    });
    return out;
  }

  // The separator itself: the label centred between two wavy rules. The wave is a
  // repeating background rather than a measured SVG — the browser can tile it.
  function sepEl(label) {
    var row = document.createElement('div'); row.className = 'csep';
    var l = document.createElement('span'); l.className = 'csep-rule';
    var t = document.createElement('span'); t.className = 'csep-label'; t.textContent = label;
    var r = document.createElement('span'); r.className = 'csep-rule';
    row.appendChild(l); row.appendChild(t); row.appendChild(r);
    return row;
  }

  // senderAvatarEl — whose words a prompt is, when they are not the reader's.
  //
  // Every prompt wore the person-battery, because a session log records what ARRIVED in a
  // pane and never who caused it to arrive. gtmux performed the delivery and now says so
  // (`from` on a turn), so HQ's relay stops appearing under the reader's own face.
  // HQ is a role and wears a word; another session wears its agent's icon.
  function isSystemWakePrompt(prompt, from) {
    if (from && from.kind === 'system') return true;
    if (from) return false;
    var raw = String(prompt || '').replace(/<\/?pasted_content(?:\s+id="[^"]*")?\s*>/g, '').trim();
    if (!raw || raw.indexOf('[gtmux workspace message ') === 0) return false;
    raw = raw.replace(/<(system-reminder|task-notification)\b[^>]*>[\s\S]*?<\/(system-reminder|task-notification)>/g, '');
    raw = raw.replace(/<(system-reminder|task-notification)\b[^>]*>[\s\S]*/g, '').trim();
    if (!raw || raw.indexOf('[gtmux workspace message ') === 0) return false;
    var coordPrefixes = [
      '[gtmux HQ inbox notice ',
      '[gtmux HQ coordination]',
      '[gtmux HQ reply to agent request ',
      '[gtmux agent note]',
      '[gtmux goal-step ',
      '[gtmux relay '
    ];
    for (var c = 0; c < coordPrefixes.length; c++) {
      if (raw.indexOf(coordPrefixes[c]) === 0) return true;
    }
    var bindingRe = /^\[gtmux session binding\] [0-9a-f]{32}$/;
    var matched = false, inQuote = false;
    var lines = raw.split('\n');
    for (var i = 0; i < lines.length; i++) {
      var t = lines[i].trim();
      if (!t || bindingRe.test(t)) continue;
      if (inQuote) {
        var q2 = t.match(/"/g);
        if (q2 && q2.length % 2 === 1) inQuote = false;
        continue;
      }
      for (var j = 0; j < coordPrefixes.length; j++) {
        if (t.indexOf(coordPrefixes[j]) === 0) return true;
      }
      var isWake = t.indexOf('[CONTROL gtmux:') === 0 ||
        t.indexOf('[SYSTEM NOTIFICATION') === 0 ||
        t.indexOf('[gtmux]') === 0 ||
        t.indexOf('» ') === 0 ||
        (t.indexOf('»') === 0 && t.indexOf('gtmux·') >= 0);
      if (isWake) {
        matched = true;
        var q = t.match(/"/g);
        inQuote = !!(q && q.length % 2 === 1);
        continue;
      }
      return false;
    }
    return matched;
  }

  function senderAvatarEl(from, size) {
    if (from.kind === 'agent') {
      var av = avatarEl({agent: from.agent || '', icon: !!from.agent}, size, false);
      av.title = from.label || '';
      return av;
    }
    var el = document.createElement('div');
    el.className = from.kind === 'system' ? 'sender-hq sender-system' : 'sender-hq';
    if (size) { el.style.width = size + 'px'; el.style.height = size + 'px'; }
    el.textContent = from.kind === 'system' ? 'SYS' : 'HQ';
    el.title = from.label || (from.kind === 'system' ? 'gtmux' : 'HQ');
    return el;
  }

  // senderNoteEl names the sender under the bubble, so the mark is not the only cue.
  function senderNoteEl(from) {
    var p = document.createElement('div');
    p.className = 'sender-note';
    p.textContent = from.kind === 'hq'
      ? T('from HQ', '来自 HQ')
      : from.kind === 'system'
        ? T('gtmux · System wake', 'gtmux · 系统唤醒')
        : T('from ' + (from.label || 'another session'), '来自 ' + (from.label || '其他会话'));
    return p;
  }

  var collapsedSections = new Set();
  try { JSON.parse(lsGet('gtmux.collapsedSections', '[]')).forEach(function (key) { if (['hq', 'waiting', 'errored', 'working', 'idle', 'native', 'external'].includes(key)) collapsedSections.add(key); }); } catch (e) {}
  function canUseReviewFlags() { return isOwnerScope(); }
  function applyLocalReviewMutation(a, pane, action) {
    if (!a) return;
    if (action === 'clear_all') {
      if (a.needs_review) { a.needs_review = false; a.review_source = ''; }
      return;
    }
    if (!pane || a.pane_id !== pane) return;
    if (action === 'mark') {
      a.needs_review = true;
      a.review_source = 'manual';
      a.review_at = Math.floor(Date.now() / 1000);
    } else if (action === 'clear') {
      a.needs_review = false;
      a.review_source = '';
    } else if (action === 'auto_clear' && a.review_source === 'auto') {
      a.needs_review = false;
      a.review_source = '';
    }
  }
  function syncReviewToggleButton(btn, a) {
    if (!btn) return;
    var showBtn = canUseReviewFlags() && !!a && hasPane(a);
    btn.hidden = !showBtn;
    if (!showBtn) {
      btn.classList.remove('is-flagged');
      if (btn.removeAttribute) btn.removeAttribute('data-review-toggle');
      else if (btn.dataset) delete btn.dataset.reviewToggle;
      btn.onclick = null;
      return;
    }
    var flagged = !!a.needs_review;
    btn.classList.toggle('is-flagged', flagged);
    btn.dataset.reviewToggle = a.pane_id;
    var label = flagged ? T('Mark as read', '标为已看') : T('Mark as unread', '标为待回看');
    btn.title = label;
    btn.setAttribute('aria-label', label);
    btn.setAttribute('aria-pressed', String(flagged));
    if (!btn.dataset.iconReady) {
      btn.innerHTML = uiIcon('bookmark');
      btn.dataset.iconReady = '1';
    }
    var targetPane = a.pane_id;
    btn.onclick = function (e) {
      if (e && e.stopPropagation) e.stopPropagation();
      if (e && e.preventDefault) e.preventDefault();
      postReviewFlag(targetPane, flagged ? 'clear' : 'mark');
    };
  }
  function postReviewFlag(pane, action) {
    if (!canUseReviewFlags()) return Promise.resolve(false);
    var body = pane ? {pane: pane, action: action} : {action: action};
    return api('/api/review-flag', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify(body),
    }).then(function (r) {
      if (!r || !r.ok) return false;
      applyLocalReviewMutation(curAgent, pane, action);
      if (Array.isArray(lastAgents)) lastAgents.forEach(function (a) { applyLocalReviewMutation(a, pane, action); });
      if (WB && Array.isArray(WB.agents)) WB.agents.forEach(function (a) { applyLocalReviewMutation(a, pane, action); });
      if (WB && Array.isArray(WB.tiles)) {
        WB.tiles.forEach(function (t) {
          if (t && t.agent) {
            applyLocalReviewMutation(t.agent, pane, action);
            updateTileHead(t);
          }
        });
      }
      var focusActive = !WB.on && !!curAgent && (($('chat') && !$('chat').hidden) || ($('pane') && !$('pane').hidden));
      syncFocusSessionHeader(focusActive);
      lastSig = ''; lastTreeSig = '';
      if (typeof pollRadar === 'function' && $('radar') && !$('radar').hidden) pollRadar();
      if (typeof pollWB === 'function' && $('workbench') && !$('workbench').hidden) pollWB();
      return true;
    }).catch(function () { return false; });
  }
  function reviewBadgeEl(a) {
    if (!canUseReviewFlags() || !a || !a.needs_review) return null;
    if (a.review_source === 'manual') {
      var bm = el('span', 'review-badge manual');
      bm.innerHTML = uiIcon('bookmark');
      bm.title = T('Marked for review', '已手动标为待回看');
      bm.setAttribute('aria-label', bm.title);
      return bm;
    }
    var dot = el('span', 'review-badge auto');
    dot.title = T('Finished while away', '后台完成待回看');
    dot.setAttribute('aria-hidden', 'true');
    return dot;
  }
  function reviewToggleBtn(a) {
    if (!canUseReviewFlags() || !a || !hasPane(a)) return null;
    var btn = el('button', 'review-toggle-btn');
    btn.type = 'button';
    syncReviewToggleButton(btn, a);
    return btn;
  }
  function rowSummary(a, node) {
    var message = a.error && a.error_text || a.bg && a.bg_text || '';
    node.textContent = message || secondary(a); node.title = node.textContent;
    node.classList.toggle('row-alert', !!message);
  }
  function rosterSection(root, key, label, count, tree, className, showClearAll) {
    var section = el('section', className || 'roster-section');
    var button = el('button', (tree ? 'tree-group' : 'group-label') + ' section-toggle ' + key);
    button.type = 'button'; button.dataset.section = key;
    var id = (tree ? 'tree-' : 'radar-') + key + '-rows', body = el('div', 'section-rows'); body.id = id;
    button.setAttribute('aria-controls', id);
    // Match the App's CollapseBar headings without uppercasing inline status labels.
    button.appendChild(el('span', 'section-name', label.toUpperCase())); button.appendChild(el('span', 'section-count', String(count)));
    var action = el('span', 'section-action'), chevron = el('span', 'section-chevron'); chevron.innerHTML = uiIcon('chevron'); button.appendChild(action); button.appendChild(chevron);
    function sync() { var open = !collapsedSections.has(key); body.hidden = !open; button.setAttribute('aria-expanded', String(open)); action.textContent = open ? T('Hide', '收起') : T('Show', '展开'); }
    button.onclick = function () {
      if (collapsedSections.has(key)) collapsedSections.delete(key); else collapsedSections.add(key);
      try { localStorage.setItem('gtmux.collapsedSections', JSON.stringify(Array.from(collapsedSections))); } catch (e) {}
      sync(); lastSig = ''; lastTreeSig = ''; // Other entry point must pick up the same preference on its next poll.
    };
    sync();
    if (showClearAll && canUseReviewFlags()) {
      var headWrap = el('div', 'section-head-wrap ' + key);
      headWrap.appendChild(button);
      var clearBtn = el('button', 'review-clear-all', T('Clear all', '全部已看'));
      clearBtn.type = 'button';
      clearBtn.dataset.action = 'clear-all-review';
      clearBtn.setAttribute('aria-label', T('Clear all review flags', '清除全部待回看标记'));
      clearBtn.onclick = function (e) {
        if (e && e.stopPropagation) e.stopPropagation();
        postReviewFlag(null, 'clear_all');
      };
      headWrap.appendChild(clearBtn);
      section.appendChild(headWrap);
    } else {
      section.appendChild(button);
    }
    section.appendChild(body); root.appendChild(section); return body;
  }

  // ---- radar ------------------------------------------------------------
  function rowEl(a) {
    var st = COLORS[a.status] ? a.status : 'running';
    var row = document.createElement('div');
    row.className = 'row' + (st === 'waiting' ? ' waiting' : '');

    var av = avatarEl(a, 0, true);

    var text = document.createElement('div'); text.className = 'text';
    var p = document.createElement('div'); p.className = 'primary';
    var pLabel = el('span', 'primary-label', primary(a));
    p.appendChild(pLabel);
    var rb = reviewBadgeEl(a);
    if (rb) p.appendChild(rb);
    var s = document.createElement('div'); s.className = 'secondary'; s.textContent = secondary(a);
    rowSummary(a, s);
    text.appendChild(p); text.appendChild(s);

    var right = document.createElement('div'); right.className = 'right';
    // An unknown completion must not be dated by a window repaint.
    var t = a.since_uncertain === true ? '' : relTime(a.since || (a.status !== 'idle' ? a.activity_at : 0));
    if (t) { var tm = document.createElement('span'); tm.className = 'time'; tm.textContent = t; right.appendChild(tm); }
    var ag = document.createElement('span'); ag.className = 'agent'; ag.textContent = a.agent || ''; ag.hidden = isNative(a); right.appendChild(ag);
    var rt = reviewToggleBtn(a);
    if (rt) right.appendChild(rt);
    // Native (non-tmux) agents are SENSED read-only: no pane to open → a "native" tag
    // instead of the chevron, and no click target (mirrors the app/menu-bar).
    if (isNative(a)) {
      var nt = document.createElement('span'); nt.className = 'native-tag'; nt.textContent = readableConversation(a) ? T('Read only', '只读') : (a.current_client === 'unconfirmed' || a.client === 'chatgpt_desktop') ? (a.follow && a.follow.hq ? T('HQ following', 'HQ 跟进中') : T('Status only', '仅显示状态')) : T('native', '原生'); right.appendChild(nt);
      row.classList.add('native');
      if (readableConversation(a)) { row.onclick = function () { openConversation(a); }; row.tabIndex=0; row.setAttribute('role','button'); row.onkeydown=function(e){if(e.key==='Enter'||e.key===' '){e.preventDefault();openConversation(a);}}; }
    } else {
      var ch = document.createElement('span'); ch.className = 'chev'; ch.innerHTML = uiIcon('right'); right.appendChild(ch);
      row.onclick = function () { openAgent(a); };
      keyboardLink(row, row.onclick);
    }

    row.appendChild(av); row.appendChild(text); row.appendChild(right);
    return row;
  }

  function renderRadar(agents) {
    // only repaint when something actually changed (avoids list flicker every poll)
    var owner = canUseReviewFlags();
    var sig = JSON.stringify([owner, agents.map(function (a) { return [a.pane_id, a.source, a.session_id, a.home_id, a.current_client, a.observed_conversation, a.launch_host, a.client, a.follow, a.project, a.terminal, a.session, a.loc, a.agent, a.role, a.activity_at, a.status, a.task, a.since, a.since_uncertain, a.icon, a.error, a.error_text, a.bg, a.bg_count, a.bg_text, a.bg_items, a.queued_prompts, a.needs_review, a.review_source, a.review_at]; })]);
    if (sig === lastSig) return;
    lastSig = sig;
    // tmux agents bucket by status; native (non-tmux) agents are SENSED read-only, so
    // they get their own "Elsewhere" section at the end (mirrors the app / menu-bar).
    var by = {waiting: [], errored: [], working: [], idle: []};
    var natives = [], desktops = [], supervisors = [];
    agents.forEach(function (a) {
      if (a.role === 'supervisor') { supervisors.push(a); return; }
      if (isNative(a)) { ((a.current_client === 'unconfirmed' || a.client === 'chatgpt_desktop') ? desktops : natives).push(a); return; }
      // An idle turn that ended on a failure is not "finished" — it was sitting under a
      // green tick among the completed ones.
      if (a.status === 'idle' && a.error) { by.errored.push(a); return; }
      var st = sectionStatus(a.status);
      by[st].push(a);
    });
    if (owner) {
      by.idle.sort(function (x, y) {
        var xu = !!x.needs_review, yu = !!y.needs_review;
        if (xu !== yu) return xu ? -1 : 1;
        if (xu) {
          var diff = (y.review_at || y.since || 0) - (x.review_at || x.since || 0);
          if (diff !== 0) return diff;
        }
        return (y.since || 0) - (x.since || 0);
      });
    }
    var root = $('radar'); root.innerHTML = '';
    function section(key, label, list) {
      if (!list.length) return;
      var hasUnread = key === 'idle' && owner && list.some(function (a) { return !!(a && a.needs_review); });
      var body = rosterSection(root, key, label, list.length, false, '', hasUnread);
      list.forEach(function (a) { body.appendChild(rowEl(a)); });
    }
    section('hq', T('Headquarters', 'HQ'), supervisors);
    if (supervisors.length && SHARE.all) {
      var hqHead = root.querySelector('[data-section="hq"]');
      if (hqHead && hqHead.parentElement) hqHead.parentElement.appendChild(hqMattersButton());
    }
    ORDER.forEach(function (st) { section(st, LABEL[st], by[st]); });
    section('native', T('Elsewhere', '不在 tmux'), natives);
    section('external', T('External conversations', '外部会话'), desktops);
    if (!root.children.length) { var e = document.createElement('div'); e.className = 'group-label'; e.textContent = emptyAgentsText(); root.appendChild(e); }
    if (selIdx >= 0) { selIdx = Math.min(selIdx, radarRows().length - 1); highlightSel(); }
  }

  // ---- desktop keyboard nav (j/k or ↑↓ select · Enter open · Esc back) -----
  function radarRows() { return Array.prototype.slice.call($('radar').querySelectorAll('.row')).filter(function (row) { return !row.closest('[hidden]'); }); }
  function highlightSel() {
    var rows = radarRows();
    rows.forEach(function (r, i) { r.classList.toggle('kbd-sel', i === selIdx); });
    if (selIdx >= 0 && rows[selIdx]) rows[selIdx].scrollIntoView({block: 'nearest'});
  }
  function moveSel(d) {
    var rows = radarRows(); if (!rows.length) return;
    selIdx = Math.max(0, Math.min(rows.length - 1, (selIdx < 0 ? 0 : selIdx) + d));
    highlightSel();
  }
  function setupKeyboard() {
    document.addEventListener('keydown', function (e) {
      if (e.defaultPrevented || e.isComposing || e.altKey) return;
      var tag = (e.target && e.target.tagName) || '';
      if (tag === 'INPUT' || tag === 'SELECT' || tag === 'TEXTAREA') return;
      if (isSettingsPanelOpen()) return;
      if (document.querySelectorAll && document.querySelectorAll('.tk-backdrop').length > 0) return;
      if (!$('workbench').hidden && (e.metaKey || e.ctrlKey) && !e.shiftKey && (e.key === 'k' || e.key === 'K') && !(e.target && e.target.closest && e.target.closest('[contenteditable]:not([contenteditable="false"]), [role="textbox"]'))) { e.preventDefault(); openCmdk(); return; }
      if ($('kb-workspace') && !$('kb-workspace').hidden && (e.metaKey || e.ctrlKey) && !e.shiftKey && (e.key === 'f' || e.key === 'F') && !(e.target && e.target.closest && e.target.closest('[contenteditable]:not([contenteditable="false"]), [role="textbox"]'))) {
        e.preventDefault();
        var kbSearchEarly = $('kb-workspace').querySelector('[data-testid="kb-ws-search"]');
        if (kbSearchEarly && kbSearchEarly.focus) kbSearchEarly.focus();
        return;
      }
      // Native controls own their activation keys; editable regions own typing.
      // Inspect ancestors too: focus can sit on a child inside a custom control.
      if (e.target && e.target.closest && e.target.closest('button, summary, .step-input, .live-output, .live-resize, a[href], [role="button"], [role="textbox"], [contenteditable]:not([contenteditable="false"])')) return;
      if (!$('cmdk').hidden) { return; } // cmdk has its own input handler
      // Keep browser/OS combinations (especially Copy) out of plain-key navigation.
      // The workbench palette and knowledge search are explicit modified page shortcuts.
      if (e.metaKey || e.ctrlKey) {
        if (!$('workbench').hidden && !e.shiftKey && (e.key === 'k' || e.key === 'K')) { e.preventDefault(); openCmdk(); }
        else if ($('kb-workspace') && !$('kb-workspace').hidden && !e.shiftKey && (e.key === 'f' || e.key === 'F')) {
          e.preventDefault();
          var kbSearchMod = $('kb-workspace').querySelector('[data-testid="kb-ws-search"]');
          if (kbSearchMod && kbSearchMod.focus) kbSearchMod.focus();
        }
        return;
      }
      if (!$('workbench').hidden) {
        if (e.key === 'Escape' && maxedTile) { e.preventDefault(); restoreBoard(); }
        else if (e.key === '/') {
          e.preventDefault();
          if (WB.railCollapsed) { WB.railCollapsed = false; applyRail(); wbSave(); }
          $('rail-search').focus();
        }
        else if (e.key === 'g') { e.preventDefault(); $('wb-snap').click(); }
        else if (e.key === 'f') { e.preventDefault(); focusTopTile(); }
        else if (e.key === '[') { e.preventDefault(); cyclePreset(-1); }
        else if (e.key === ']') { e.preventDefault(); cyclePreset(1); }
        else if (e.key >= '1' && e.key <= '9') { e.preventDefault(); var ti = WB.tiles[parseInt(e.key, 10) - 1]; if (ti) maximizeTile(ti); }
      } else if (!$('radar').hidden) {
        if (e.key === 'j' || e.key === 'ArrowDown') { e.preventDefault(); moveSel(1); }
        else if (e.key === 'k' || e.key === 'ArrowUp') { e.preventDefault(); moveSel(-1); }
        else if (e.key === 'Enter') { var rows = radarRows(); if (rows[selIdx]) { e.preventDefault(); rows[selIdx].click(); } }
        else if (e.key === 'p') { e.preventDefault(); openPanes(); }
      } else if ($('kb-workspace') && !$('kb-workspace').hidden) {
        if (e.key === 'Escape') { e.preventDefault(); closeKnowledgeWorkspace(); }
        else if (e.key === '/') {
          e.preventDefault();
          var kbInp = $('kb-workspace').querySelector('[data-testid="kb-ws-search"]');
          if (kbInp && kbInp.focus) kbInp.focus();
        }
      } else if (!$('panes').hidden) {
        if (e.key === 'Escape') { e.preventDefault(); $('panes-back').click(); }
        else if (e.key === '/') { e.preventDefault(); $('panes-search').focus(); }
      } else if (!$('pane').hidden || !$('chat').hidden) {
        var inChat = !$('chat').hidden;
        if (e.key === 'Escape') { e.preventDefault(); $('back').click(); }
        else if (e.key === 't') { e.preventDefault(); setMode('term'); }
        // in chat: c = collapse all step groups (mockup §03); in term: c = switch to chat.
        else if (e.key === 'c') { e.preventDefault(); if (inChat) collapseAllSteps(); else setMode('chat'); }
        // in chat: j/k/Arrow walks the turn outline; in term: j/k cycles panes (Arrow scrolls terminal).
        else if (e.key === 'j' || (inChat && e.key === 'ArrowDown')) { e.preventDefault(); inChat ? selectTurn(curTurnIdx + 1, true) : cyclePane(1); }
        else if (e.key === 'k' || (inChat && e.key === 'ArrowUp')) { e.preventDefault(); inChat ? selectTurn(curTurnIdx - 1, true) : cyclePane(-1); }
      }
    });
  }

  // An unreadable roster must never suggest that an owner start a new session.
  // Keep cached rows usable while the existing polling lane reconnects.
  function rosterFailure(tree) {
    if (tree) setWbConn(false); else setConn(false);
    var root = $(tree ? 'tree' : 'radar');
    if (!root || (tree ? WB.agents : lastAgents).length) return;
    if (tree) lastTreeSig = ''; else lastSig = '';
    var existing = root.querySelector('.conversation-reload');
    if (existing) {
      existing.disabled = false;
      existing.textContent = T('Retry', '重试');
      return;
    }
    root.replaceChildren(reconnectPanel(T('Could not load sessions', '暂时无法加载会话'), tree ? pollWB : pollRadar));
  }
  function reconnectPanel(title, retry) {
    var box = recoveryPanel(title, 'monitor');
    box.appendChild(el('span', '', T('Reconnecting automatically…', '正在自动重试…')));
    var button = el('button', 'conversation-reload', T('Retry', '重试'));
    button.type = 'button';
    button.onclick = function () {
      button.disabled = true;
      button.textContent = T('Loading…', '加载中…');
      retry();
    };
    box.appendChild(button);
    return box;
  }
  function pollRadar() {
    if (isDocHidden()) return;
    runRead('radar', function (signal) {
      var current = currentRead('radar', signal);
      return api('/api/agents', {signal: signal}).then(function (r) {
        if (!current()) return null;
        if (r.status === 401) { token = null; safeStorageRemove(TOKEN_KEY); gate('expired'); return null; }
        if (!r.ok) throw new Error('agents'); rememberServerClock(r); return r.json();
      }).then(function (agents) {
        if (!current(true)) return;
        if (!Array.isArray(agents)) throw new Error('agents');
        setConn(true); lastAgents = agents; renderRadar(agents); fetchShare();
        if (PENDING_REMOTE_PANE) {
          var targetPane = PENDING_REMOTE_PANE; PENDING_REMOTE_PANE = '';
          var matched = agents.find(function (a) { return a.pane_id === targetPane; });
          openAgent(matched || {pane_id: targetPane, name: targetPane});
        }
      })
        .catch(function () { if (current()) rosterFailure(false); });
    }, 15000, function () { rosterFailure(false); });
  }

  function startRadar() {
    show('radar'); $('bar').hidden = false; $('back').hidden = true; $('mode').hidden = true; hideFocusChrome(); $('title').textContent = 'gtmux'; $('sub').textContent = '';
    $('gear').hidden = false;
    $('panes-btn').hidden = false; // the Browse-all-panes entry lives on the radar only
    if ($('kb-btn')) $('kb-btn').hidden = !SHARE.all;
    curPane = null; curAgent = null; chatLoaded = false; lastSig = '';
    clearInterval(paneTimer); paneTimer = null; clearInterval(chatTimer); chatTimer = null;
    clearInterval(panesTimer); panesTimer = null;
    if (!$('radar').children.length) $('radar').appendChild(brandLoaderEl(T('Loading sessions…', '正在加载会话…')));
    pollRadar(); clearInterval(radarTimer); radarTimer = setInterval(pollRadar, 2000);
  }

  // ---- all-panes browser (tiered-pane-control) --------------------------
  // The radar is agent-first; THIS lists EVERY tmux pane (agent + plain) grouped
  // session → window, so a pane in a session with no coding agent is one tap away.
  // Tapping any row opens it in the same pane mirror as an agent (view + type where
  // allowed). Fed by GET /api/panes (guest-scoped server-side, so no leak).
  // panesRows is null until a read of the list lands: "no panes" is a statement about the
  // Mac, and before the first read nothing is known. panesFailed: the last read failed.
  var panesTimer = null, panesRows = null, panesSig = '', panesFailed = false;
  // Folded sessions, by name, kept across openings in this browser.
  var PANES_FOLD_KEY = 'gtmux.panes.folded';
  var panesFolded = (function () {
    try { var v = JSON.parse(localStorage.getItem(PANES_FOLD_KEY) || '[]'); return Array.isArray(v) ? v : []; } catch (e) { return []; }
  })();
  function setFolded(names) {
    panesFolded = names;
    try { localStorage.setItem(PANES_FOLD_KEY, JSON.stringify(names)); } catch (e) {}
    panesSig = ''; renderPanes();
  }
  // Adapt a PaneRow → the shape openAgent/pollPane consume. A plain pane invents no
  // agent status (status 'running' = the neutral bucket); its label follows the same plainLabel chain as the roster.
  function isHQPane(p) {
    if (!p || p.tier && p.tier !== 'agent') return false;
    var live = p.pane_id && byId(lastAgents, p.pane_id);
    return (p.role == null ? (live && live.role) : p.role) === 'supervisor';
  }
  function paneSessionTitle(session, hq) {
    return hq && session.trim().toLowerCase() === 'hq' ? 'Gtmux HQ' : session;
  }
  function paneToAgent(p) {
    return {
      pane_id: p.pane_id, session: p.session, window: p.window, pane: p.pane, loc: p.loc,
      win_id: p.win_id || '', win_name: p.win_name || '',
      agent: p.tier === 'agent' ? (p.agent || '') : '', status: 'running',
      task: isHQPane(p) ? 'Gtmux HQ' : p.tier === 'agent' ? (p.title || p.command) : plainLabel(p), source: 'tmux', project: p.cwd,
      role: isHQPane(p) ? 'supervisor' : undefined,
      // an agent pane shows its OFFICIAL icon (avatarEl → loadIcon via /api/icon); a
      // plain pane has none → the $_ monogram.
      icon: p.tier === 'agent' ? p.icon : undefined,
    };
  }
  var panesFromWB = false;
  var panesFilter = 'all';
  function openPanes() {
    panesFromWB = !!WB.on;
    panesFilter = 'all';
    show('panes'); $('bar').hidden = true;
    clearInterval(radarTimer); radarTimer = null;
    clearInterval(paneTimer); paneTimer = null; clearInterval(chatTimer); chatTimer = null;
    $('panes-search').value = '';
    panesSig = ''; panesRows = null; panesFailed = false;
    renderPanes(); // the reading state, at once
    pollPanes(); clearInterval(panesTimer); panesTimer = setInterval(pollPanes, 3000);
    $('panes-search').focus();
  }
  function pollPanes() {
    if (isDocHidden()) return;
    runRead('panes', function (signal) {
      var current = currentRead('panes', signal);
      return Promise.all([
      // The radar stops polling while this view is up, and an agent row's status and task
      // come from it, so they are read here too: a pane that started waiting after the
      // browser opened used to keep the status it had when the radar stopped.
      api('/api/agents', {signal: signal}).then(function (r) { return r.ok ? r.json() : null; })
        .then(function (agents) { if (current() && Array.isArray(agents)) { lastAgents = agents; renderPanes(); } })
        .catch(function () {}),
      api('/api/panes', {signal: signal}).then(function (r) {
        if (!current()) return null;
        if (r.status === 401) { token = null; safeStorageRemove(TOKEN_KEY); gate('expired'); return null; }
        if (!r.ok) throw new Error('panes'); return r.json();
      }).then(function (rows) {
        if (!rows || !current(true)) return;
        if (!Array.isArray(rows)) throw new Error('panes');
        setConn(true); panesRows = rows; panesFailed = false; renderPanes(); fetchShare();
      }).catch(function () { if (current()) { setConn(false); panesFailed = true; renderPanes(); } })
      ]);
    }, 15000, function () { setConn(false); panesFailed = true; renderPanes(); }, function () {
      if (panesRows === null && panesFailed) renderPanes();
    });
  }
  // The live radar status of an agent-tier row ('' when the radar has not listed it).

  function paneStatus(p) {
    if (p.tier !== 'agent') return '';
    var live = byId(lastAgents, p.pane_id);
    return live && COLORS[live.status] ? live.status : '';
  }
  function renderPanes() {
    var q = ($('panes-search').value || '').trim().toLowerCase();
    var root = $('panes-list');
    if (panesRows === null) {
      // Nothing has landed yet: say so, never "no panes" or a zero. A failed first read
      // is not an empty Mac either (the same rule as the phone's browser).
      var pending = 'pending|' + panesFailed;
      if (panesSig === pending) {
        var retry = root.querySelector('.conversation-reload');
        if (retry && retry.disabled && !readLanes.has('panes')) {
          retry.disabled = false;
          retry.textContent = T('Retry', '重试');
        }
        return;
      }
      panesSig = pending;
      $('panes-count').textContent = panesFailed ? T('Unable to load', '加载失败') : T('reading…', '正在读取…');
      $('panes-fold-all').hidden = true;
      if ($('panes-filters')) $('panes-filters').hidden = true;
      root.innerHTML = '';
      if (panesFailed) {
        root.appendChild(reconnectPanel(T('Unable to load panes', '无法加载窗格列表'), function () {
          pollPanes();
        }));
      } else {
        root.appendChild(brandLoaderEl(T('Reading the panes on this server…', '正在读取这台服务器上的窗格…')));
      }
      return;
    }
    var match = function (p) {
      // The IDs are searchable: `%23` is what the tab title, `gtmux focus %23` and HQ
      // all use, so it is what someone types — and it was not in the haystack at all.
      return !q || [p.session, p.window, p.command, p.title, p.cwd, p.agent, p.loc,
                    p.pane_id, p.win_id, p.win_name, isHQPane(p) ? 'Gtmux HQ' : '']
        .some(function (v) { return String(v || '').toLowerCase().indexOf(q) !== -1; });
    };
    var matchFilter = function (p) {
      if (panesFilter === 'agent') return p.tier === 'agent';
      if (panesFilter === 'shell') return p.tier !== 'agent';
      if (panesFilter === 'waiting') return paneStatus(p) === 'waiting';
      return true;
    };
    // group session → (first-seen order), preserving pane order within
    var order = [], byS = {}, shown = 0;
    panesRows.forEach(function (p) {
      if (!matchFilter(p) || !match(p)) return;
      shown++;
      if (!byS[p.session]) { byS[p.session] = []; order.push(p.session); }
      byS[p.session].push(p);
    });
    var sig = q + '|' + panesFilter + '|' + panesFailed + '|' + panesFolded.join('\u0000') + '|' + JSON.stringify(panesRows.map(function (p) {
      var live = byId(lastAgents, p.pane_id);
      return [p.pane_id, p.tier, p.agent, p.title, p.command, p.active, p.cwd, p.session, p.win_id, p.win_name, isHQPane(p),
        paneStatus(p), live ? live.task : ''];
    }));
    if (sig === panesSig) return; // avoid repaint (+ losing focus) every poll
    panesSig = sig;
    var agentTotal = panesRows.filter(function (p) { return p.tier === 'agent'; }).length;
    var shellTotal = panesRows.length - agentTotal;
    var needYou = panesRows.filter(function (p) { return paneStatus(p) === 'waiting'; }).length;
    var filterBar = $('panes-filters');
    if (filterBar) {
      filterBar.innerHTML = '';
      filterBar.hidden = panesRows.length === 0;
      filterBar.setAttribute('aria-label', T('Filter panes', '窗格筛选'));
      if (panesRows.length > 0) {
        var defs = [
          {id: 'all', label: T('All', '全部'), count: panesRows.length},
          {id: 'agent', label: T('Agents', 'Agent'), count: agentTotal},
          {id: 'shell', label: T('Shell', '终端'), count: shellTotal},
        ];
        if (needYou > 0 || panesFilter === 'waiting') {
          defs.push({id: 'waiting', label: T('Needs attention', '待处理'), count: needYou, waiting: true});
        }
        defs.forEach(function (def) {
          var b = document.createElement('button');
          b.type = 'button';
          b.className = 'pb-filter' + (panesFilter === def.id ? ' is-active' : '') + (def.waiting ? ' is-waiting' : '');
          b.setAttribute('aria-pressed', String(panesFilter === def.id));
          b.setAttribute('data-testid', 'panes-filter-' + def.id);
          b.innerHTML = '<span>' + esc(def.label) + '</span><span class="pb-filter-n">' + def.count + '</span>';
          b.onclick = function () {
            if (panesFilter === def.id) return;
            panesFilter = def.id;
            panesSig = '';
            renderPanes();
          };
          filterBar.appendChild(b);
        });
      }
    }
    var count = $('panes-count'); count.innerHTML = '';
    var ct = document.createElement('span');
    var filtered = !!(q || panesFilter !== 'all');
    var paneCount = filtered ? shown : panesRows.length;
    ct.textContent = (filtered ? shown + '/' + panesRows.length : String(panesRows.length)) +
      (ZH ? ' 个窗格 · ' : (paneCount === 1 ? ' pane · ' : ' panes · ')) +
      order.length + (ZH ? ' 个会话' : (order.length === 1 ? ' session' : ' sessions')) +
      (panesFailed ? T(' · not refreshed', ' · 刷新失败') : '');
    count.appendChild(ct);
    if (needYou) {
      var ny = document.createElement('span'); ny.className = 'pb-needyou';
      ny.textContent = T(' · ' + needYou + ' need attention', ' · ' + needYou + ' 个待处理');
      count.appendChild(ny);
    }
    var allFolded = order.length > 0 && order.every(function (s) { return panesFolded.indexOf(s) >= 0; });
    var fa = $('panes-fold-all');
    fa.hidden = order.length === 0;
    fa.textContent = allFolded ? T('Expand all', '展开全部') : T('Collapse all', '折叠全部');
    fa.onclick = function () {
      setFolded(allFolded ? panesFolded.filter(function (s) { return order.indexOf(s) < 0; })
        : panesFolded.concat(order.filter(function (s) { return panesFolded.indexOf(s) < 0; })));
    };
    root.innerHTML = '';
    if (!order.length) {
      var e = document.createElement('div'); e.className = 'pb-empty';
      e.textContent = filtered ? T('No matching panes', '未找到匹配的窗格')
        : T('No panes. Open a tmux pane on the server to begin.', '暂无窗格。在服务器上新建 tmux 窗格后即可查看。');
      root.appendChild(e); return;
    }
    order.forEach(function (sess) {
      var list = byS[sess];
      var nAgent = list.filter(function (p) { return p.tier === 'agent'; }).length;
      // Search or an active category filter reveals matches inside folded sessions.
      var folded = !q && panesFilter === 'all' && panesFolded.indexOf(sess) >= 0;
      var roll = {waiting: 0, working: 0, idle: 0, running: 0};
      list.forEach(function (p) { var st = paneStatus(p); if (roll[st] != null) roll[st]++; });
      var hd = document.createElement('button'); hd.type = 'button'; hd.className = 'pb-session' + (folded ? ' folded' : '');
      hd.setAttribute('aria-expanded', String(!folded));
      hd.onclick = function () {
        setFolded(panesFolded.indexOf(sess) >= 0 ? panesFolded.filter(function (s) { return s !== sess; }) : panesFolded.concat([sess]));
      };
      // Every window id, rendered as compact mono pills so a collapsed session says
      // what it holds at a glance without visually merging into the session title.
      var wids = [];
      list.forEach(function (p) { if (p.win_id && wids.indexOf(p.win_id) < 0) wids.push(p.win_id); });
      var widHTML = '';
      if (wids.length > 0) {
        var shownWids = wids.length <= 6 ? wids : wids.slice(0, 5);
        var extraWids = wids.length > 6 ? (wids.length - 5) : 0;
        widHTML = '<span class="pb-swins">' +
          shownWids.map(function (wid) { return '<span class="pb-wid-pill">' + esc(wid) + '</span>'; }).join('') +
          (extraWids ? '<span class="pb-wid-pill pb-wid-more">+' + extraWids + '</span>' : '') +
          '</span>';
      }
      var hq = panesRows.some(function (p) { return p.session === sess && isHQPane(p); });
      // The rollup stays on the header when the group is folded: folding must not hide
      // that something inside is waiting on the reader.
      // Every non-zero agent state, running included: its rows carry the grey badge, and
      // a header that left it out undercounted the session (%12's review of b8503f6b).
      var pips = ['waiting', 'working', 'idle', 'running'].filter(function (st) { return roll[st]; }).map(function (st) {
        return '<span class="pb-pip" style="color:' + COLORS[st] + '">' + badgeSVG(st) + roll[st] + '</span>';
      }).join('');
      hd.innerHTML = '<span class="pb-chev-fold" aria-hidden="true">' + uiIcon('right') + '</span>' +
        '<span class="pb-sname">' + esc(paneSessionTitle(sess, hq)) + '</span>' +
        (hq ? '<span class="pb-hq">HQ</span>' : '') +
        widHTML +
        '<span class="pb-smeta">' + list.length +
        (nAgent ? ' · ' + nAgent + T(nAgent === 1 ? ' agent' : ' agents', ' 个 agent') : '') + '</span>' + pips;
      root.appendChild(hd);
      if (folded) return;
      // Divide on the STABLE window id, not the index: on a real fleet most of a
      // server's windows sit at index 0, so an index-keyed divider merges windows that
      // have nothing to do with each other. The label leads with the id because the id
      // is the anchor — the name drifts with `automatic-rename` and can be shared.
      //
      // A single-window session gets no divider: the levels coincide there, and the id
      // rides on the session header instead.
      var wins = [];
      list.forEach(function (p) {
        var k = p.win_id || 'idx:' + p.window;
        var w = wins.filter(function (x) { return x.k === k; })[0];
        if (!w) { w = {k: k, id: p.win_id || '', name: p.win_name || '', rows: []}; wins.push(w); }
        w.rows.push(p);
      });
      // EVERY session draws its window bands, including one holding a single window: the
      // band used to be conditional, so a single-window session put its panes at the same
      // indent that elsewhere means "window" and the same shape meant two things.
      wins.forEach(function (w) {
        {
          var wl = document.createElement('div'); wl.className = 'pb-win';
          wl.innerHTML = (w.id ? '<span class="pb-win-id">' + esc(w.id) + '</span>' : '') +
            (w.name ? '<span class="pb-win-name">' + esc(w.name) + '</span>' : '') +
            '<span class="pb-win-n">' + w.rows.length + '</span>';
          root.appendChild(wl);
        }
        w.rows.forEach(function (p) { root.appendChild(paneRowEl(p)); });
      });
    });
  }
  // Label for a PLAIN pane — a shell, an editor, a log tail — for a reader choosing
  // between rows.
  //
  // Ending at the command made every shell on a machine read "bash": true, and it
  // identifies nothing. The order is "what does this say that the previous did not", and
  // it is the SAME chain the other two surfaces use (macapp PaneLabels.plain, mobile
  // api/types paneLabel). Three copies of one rule is exactly how these drifted before,
  // so DESIGN §16 carries the chain and says all three move together.
  //
  // A title that is a whole path is not a name: many shells set the title to the cwd,
  // sometimes colon-prefixed, and the later rules produce its meaningful part anyway.
  function plainLabel(p) {
    var cmd = String((p && p.command) || '').trim();
    var t = String((p && p.title) || '').replace(/^:+\s*/, '').trim();
    if (t && t !== cmd && t.charAt(0) !== '/' && t.charAt(0) !== '~') return t;
    // tmux's automatic-rename writes the command into the window name.
    var win = String((p && p.win_name) || '').trim();
    if (win && win !== cmd) return win;
    // The repo it sits in: stable across its subdirectories, and how people refer to a
    // shell out loud.
    var project = String((p && p.project) || '').trim();
    if (project) return project;
    var cwd = String((p && p.cwd) || '').replace(/\/+$/, '');
    var leaf = cwd.slice(cwd.lastIndexOf('/') + 1);
    if (leaf) return leaf;
    return cmd;
  }
  // The command a pane id turns into — same shape as the menu-bar's `PaneCommands.focus`
  // and the mobile `paneFocusCommand`. Surfacing `%N` is only worth it if the token means
  // the same thing on every surface.
  function paneFocusCommand(id) { return 'gtmux focus ' + id; }

  // navigator.clipboard needs a SECURE context. The web surface is reached over the
  // https tunnel (fine) but also over a plain `http://<lan-ip>:8765`, where the API is
  // simply absent — so the old execCommand path is the fallback, not a legacy leftover.
  function copyText(s) {
    try {
      if (navigator.clipboard && navigator.clipboard.writeText)
        return Promise.resolve(navigator.clipboard.writeText(s)).then(function () { return true; }, function () { return legacyCopy(s); });
    } catch (e) { /* Some browsers throw before returning a promise. */ }
    return Promise.resolve(legacyCopy(s));
  }
  function legacyCopy(s) {
    var active = document.activeElement, selection = window.getSelection && window.getSelection();
    var ranges = [], start = active && active.selectionStart, end = active && active.selectionEnd;
    if (selection) for (var i = 0; i < selection.rangeCount; i++) ranges.push(selection.getRangeAt(i).cloneRange());
    var ta = document.createElement('textarea');
    ta.value = s; ta.setAttribute('readonly', ''); ta.style.position = 'fixed'; ta.style.opacity = '0';
    document.body.appendChild(ta); ta.select();
    var ok = false;
    try { ok = document.execCommand('copy'); } catch (e) { /* Nothing else to try. */ }
    document.body.removeChild(ta);
    if (active && active.isConnected) {
      active.focus({preventScroll: true});
      if (typeof start === 'number' && active.setSelectionRange) active.setSelectionRange(start, end);
    }
    if (selection && ranges.length) { selection.removeAllRanges(); ranges.forEach(function (r) { selection.addRange(r); }); }
    return !!ok;
  }

  function paneRowEl(p) {
    var a = paneToAgent(p), isAgent = p.tier === 'agent';
    // An agent row leads with what it is DOING (from the live radar join), not its
    // NAME, which repeats down the whole list while the distinguishing text hides in the
    // sub-line. The avatar already carries identity.
    var live = byId(lastAgents, p.pane_id);
    var task = (live && live.task ? String(live.task) : '').trim();
    var hq = isHQPane(p);
    var label = hq ? 'Gtmux HQ' : isAgent ? (task || p.agent || p.command) : plainLabel(p);
    var row = document.createElement('div'); row.className = 'pb-row';
    row.appendChild(avatarEl(a, 30, false));
    var tx = document.createElement('div'); tx.className = 'pb-text';
    var nm = document.createElement('div'); nm.className = 'pb-name';
    var nt = document.createElement('span'); nt.className = 'pb-nm-text'; nt.textContent = label; nm.appendChild(nt);
    if (hq) { var badge = document.createElement('span'); badge.className = 'pb-hq'; badge.textContent = 'HQ'; nm.appendChild(badge); }
    // An agent row shows its REAL status from the radar join (the triple-encoded badge);
    // it used to carry an "on radar" tag, which said nothing about a pane waiting on you.
    var st = paneStatus(p);
    if (st) {
      var sb = document.createElement('span'); sb.className = 'pb-status'; sb.innerHTML = badgeSVG(st);
      sb.setAttribute('aria-label', LABEL[st] || LABEL.running);
      nm.appendChild(sb);
    }
    if (p.active) { var ad = document.createElement('span'); ad.className = 'pb-active'; nm.appendChild(ad); }
    var sub = document.createElement('div'); sub.className = 'pb-sub';
    // The PANE ID, not the `w.p` coordinate: stable, unique, and the token every other
    // surface names. The coordinate changes whenever panes are reordered.
    var dir = (p.cwd || '').replace(/\/+$/, '').split('/').pop() || '';
    // The id is its own element, not part of the joined text, because it is CLICKABLE:
    // it copies `gtmux focus %N`, turning a token you can read into one you can run.
    // The click stops there — the row itself still opens the pane.
    var pid = document.createElement('button'); pid.type = 'button'; pid.className = 'pb-pid'; pid.textContent = p.pane_id;
    pid.title = T('Copy ', '复制 ') + paneFocusCommand(p.pane_id);
    pid.setAttribute('aria-label', pid.title);
    pid.onclick = function (e) {
      e.stopPropagation();
      copyText(paneFocusCommand(p.pane_id)).then(function (ok) {
        pid.textContent = ok ? T('Copied', '已复制') : T('Copy failed', '复制失败'); pid.classList.toggle('ok', ok);
        setTimeout(function () { pid.textContent = p.pane_id; pid.classList.remove('ok'); }, 1600);
      });
    };
    sub.appendChild(pid);
    // No agent name here — the icon at the head of the row already says it.
    var bits = [];
    if (dir) bits.push(dir);
    if (!isAgent && p.command && p.command !== label) bits.push(p.command);
    if (bits.length) sub.appendChild(document.createTextNode('  ·  ' + bits.join('  ·  ')));
    tx.appendChild(nm); tx.appendChild(sub); row.appendChild(tx);
    var ch = document.createElement('span'); ch.className = 'pb-chev'; ch.innerHTML = uiIcon('right'); row.appendChild(ch);
    row.onclick = function () {
      var target = byId(lastAgents, p.pane_id) || a;
      if (panesFromWB && isWide()) {
        panesFromWB = false;
        startWorkbench();
        var tile = addTile(target);
        flashTile(tile);
      } else {
        openAgent(target);
      }
    };
    keyboardLink(row, row.onclick);
    return row;
  }

  // ---- pane mirror ------------------------------------------------------
  // Build an xterm theme from /api/theme (the user's real terminal), falling back
  // to the GHOSTTY defaults. palette[0..15] → the 16 named xterm color keys.
  var PKEYS = ['black','red','green','yellow','blue','magenta','cyan','white','brightBlack','brightRed','brightGreen','brightYellow','brightBlue','brightMagenta','brightCyan','brightWhite'];
  function xtermTheme() {
    var t = theme || {};
    var o = {
      background: t.background || GHOSTTY.bg,
      foreground: t.foreground || GHOSTTY.fg,
      cursor: t.cursor || GHOSTTY.cursor,
      selectionBackground: GHOSTTY.sel,
    };
    if (t.palette) { for (var i = 0; i < 16 && i < t.palette.length; i++) { if (t.palette[i]) o[PKEYS[i]] = t.palette[i]; } }
    return o;
  }
  function normFont(s) { return s.toLowerCase().replace(/[\s_-]/g, ''); }
  // resolveFont: an explicit picker choice wins; 'system' = SF Mono; 'auto' = the
  // terminal's font mapped to a bundled family (else default chain).
  function resolveFont() {
    if (fontPref === 'system') return 'ui-monospace, Menlo, Monaco, monospace';
    if (fontPref && fontPref !== 'auto') return '"' + fontPref + '", ' + GHOSTTY.font;
    if (theme && theme.fontFamily) {
      var n = normFont(theme.fontFamily), m = null;
      for (var i = 0; i < BUNDLED.length; i++) { if (normFont(BUNDLED[i]) === n) { m = BUNDLED[i]; break; } }
      return '"' + (m || theme.fontFamily) + '", ' + GHOSTTY.font;
    }
    return GHOSTTY.font;
  }
  function termSize() { return sizePref || (theme && theme.fontSize) || 14; }
  function applyAppearance() {
    document.documentElement.style.setProperty('--chat-text-size', chatSizePref + 'px');
    document.documentElement.style.setProperty('--term-font-family', resolveFont());
    document.documentElement.style.setProperty('--term-font-size', termSize() + 'px');
    var preview = document.querySelector('.terminal-font-preview'); if (preview) { preview.style.fontFamily = resolveFont(); preview.style.fontSize = termSize() + 'px'; }
    applyLiveColors(document.documentElement, liveColors);
    if (term) {
      term.options.theme = xtermTheme();
      term.options.fontFamily = resolveFont();
      term.options.fontSize = termSize();
      try { fit.fit(); } catch (e) {}
    }
    // tiles each own a smaller xterm — keep them in step with the picker.
    if (WB && WB.tiles) WB.tiles.forEach(function (t) {
      if (!t.term) return;
      t.term.options.theme = xtermTheme();
      t.term.options.fontFamily = resolveFont();
      t.term.options.fontSize = termSize();
      try { t.fit.fit(); } catch (e) {}
    });
  }
  // Browser chrome follows its own appearance; terminal colors remain authentic.
  function applyWebAppearance() {
    var dark = appearancePref === 'dark' || (appearancePref === 'system' && systemAppearance && systemAppearance.matches);
    document.documentElement.dataset.theme = dark ? 'dark' : 'light';
    document.documentElement.style.colorScheme = dark ? 'dark' : 'light';
    document.querySelectorAll('#appearance-options input').forEach(function (radio) { radio.checked = radio.value === appearancePref; });
  }
  function setupWebAppearance() {
    systemAppearance = window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)') : null;
    applyWebAppearance();
    if (systemAppearance) {
      var changed = function () { if (appearancePref === 'system') applyWebAppearance(); };
      if (systemAppearance.addEventListener) systemAppearance.addEventListener('change', changed);
      else if (systemAppearance.addListener) systemAppearance.addListener(changed);
    }
  }
  function fetchTheme() {
    return api('/api/theme').then(function (r) { return r.ok ? r.json() : null; }).then(function (j) {
      if (!j) return;
      var panels = document.querySelectorAll('.chat-live[open]');
      panels.forEach(function (panel) {
        var state = chatLive[panel.dataset.pane];
        if (state && panel.liveState === state) freezeLiveSelection(panel, state);
      });
      theme = j; liveColors = terminalLiveColors(j); applyAppearance(); syncSettings();
      panels.forEach(function (panel) {
        var state = chatLive[panel.dataset.pane];
        if (state && panel.liveState === state) paintLive(panel, state);
      });
    }).catch(function () {});
  }

  // Fit after the host changes (composer, pinned prompt, maximization, fonts),
  // not only after window resize. Padding belongs to xterm, as FitAddon expects.
  function observeTerminalBounds(host, terminal, addon) {
    if (typeof ResizeObserver === 'undefined') return function () {};
    var frame = 0;
    var observer = new ResizeObserver(function () {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(function () {
        if (!host.isConnected || !host.clientWidth || !host.clientHeight) return;
        try { addon.fit(); } catch (e) { return; }
      });
    });
    observer.observe(host);
    return function () { observer.disconnect(); cancelAnimationFrame(frame); };
  }

  function disposeTerminal(terminal) {
    if (!terminal) return;
    // xterm 5.5 reset schedules a viewport sync without a disposable RAF.
    // Stop that instance's late sync before its render service is destroyed.
    var viewport = terminal._core && terminal._core.viewport;
    if (viewport && typeof viewport.syncScrollArea === 'function') viewport.syncScrollArea = function () {};
    terminal.dispose();
  }

  function ensureTerm() {
    if (term) return;
    term = new Terminal({
      convertEol: true, cursorBlink: false, disableStdin: true, cursorInactiveStyle: 'none',
      scrollback: 5000, allowProposedApi: true,
      fontFamily: resolveFont(), fontSize: termSize(),
      theme: xtermTheme(),
    });
    fit = new FitAddon.FitAddon(); term.loadAddon(fit);
    try { var u = new Unicode11Addon.Unicode11Addon(); term.loadAddon(u); term.unicode.activeVersion = '11'; } catch (e) {}
    term.open($('term'));
    observeTerminalBounds($('term'), term, fit);
    // Hold repaints while the reader is actively scrolling (wheel/drag), so a poll
    // mid-gesture doesn't yank the view; flush the held frame once they settle.
    var el = $('term');
    var mark = function () {
      userScrolling = true; clearTimeout(scrollIdle);
      scrollIdle = setTimeout(function () {
        userScrolling = false;
        if (pendingText !== null) { var t = pendingText; pendingText = null; writePane(t); }
      }, 900);
    };
    el.addEventListener('wheel', mark, {passive: true});
    el.addEventListener('touchmove', mark, {passive: true});
    term.onScroll(function () { updateJump(false); }); // §02 jump-to-latest pill
    // On window resize: refit cols/rows, then re-render the current frame so long
    // lines re-wrap to the new browser width (dynamic 折行), debounced.
    window.addEventListener('resize', function () {
      clearTimeout(resizeIdle);
      resizeIdle = setTimeout(function () {
        if ($('pane').hidden) return;
        try { refitTerm(); } catch (e) {} // the bar may have rewrapped: place the terminal under it, then fit
        try { fit.fit(); } catch (e) {}
        if (lastText) { var t = lastText; lastText = ''; writePane(t); }
      }, 120);
    });
  }
  // ---- Codex's pinned prompt --------------------------------------------------------
  // A JavaScript copy of mobileapp/src/ui/codexPinned.ts, rules unchanged. Codex pins the
  // prompt of the turn on screen to row 0 as ONE row: "› ", the prompt with its newlines
  // joined, cut at the pane's width and ended with "…". Codex runs in the alternate screen,
  // so the rest of the prompt is not in the capture; the conversation log has it. Both copies
  // run mobileapp/src/ui/codexPinnedCases.json, and app.test.cjs checks that the width tables
  // below are the phone's, so neither copy can change alone.
  var PIN_MARK = '\u203A ', PIN_CUT = '\u2026', PIN_MIN_HEAD = 6, PIN_RECENT = 10, PIN_SLACK = 2;
  var PIN_REFRESH_MS = 4000; // the terminal's log fetch while a cut row is unexplained

  // Cell widths as tmux draws them (term.ts WIDE_SYMBOLS / NARROW_EMOJI, measured on tmux 3.7b).
  var WIDE_SYMBOLS = [
  [0x231a, 0x231b], [0x2329, 0x232a], [0x23e9, 0x23ec], [0x23f0, 0x23f0], [0x23f3, 0x23f3],
  [0x25fd, 0x25fe], [0x2614, 0x2615], [0x261d, 0x261d], [0x2630, 0x2637], [0x2648, 0x2653],
  [0x267f, 0x267f], [0x268a, 0x268f], [0x2693, 0x2693], [0x26a1, 0x26a1], [0x26aa, 0x26ab],
  [0x26bd, 0x26be], [0x26c4, 0x26c5], [0x26ce, 0x26ce], [0x26d4, 0x26d4], [0x26ea, 0x26ea],
  [0x26f2, 0x26f3], [0x26f5, 0x26f5], [0x26f9, 0x26fa], [0x26fd, 0x26fd], [0x2705, 0x2705],
  [0x270a, 0x270d], [0x2728, 0x2728], [0x274c, 0x274c], [0x274e, 0x274e], [0x2753, 0x2755],
  [0x2757, 0x2757], [0x2795, 0x2797], [0x27b0, 0x27b0], [0x27bf, 0x27bf], [0x2b1b, 0x2b1c],
  [0x2b50, 0x2b50], [0x2b55, 0x2b55], [0x1f004, 0x1f004], [0x1f0cf, 0x1f0cf], [0x1f18e, 0x1f18e],
  [0x1f191, 0x1f19a], [0x1f200, 0x1f202], [0x1f210, 0x1f23b], [0x1f240, 0x1f248],
  [0x1f250, 0x1f251], [0x1f260, 0x1f265],
  ];
  var NARROW_EMOJI = [
  [0x1f321, 0x1f32c], [0x1f336, 0x1f336], [0x1f37d, 0x1f37d], [0x1f394, 0x1f39f],
  [0x1f3cd, 0x1f3ce], [0x1f3d4, 0x1f3df], [0x1f3f1, 0x1f3f3], [0x1f3f5, 0x1f3f7],
  [0x1f43f, 0x1f43f], [0x1f441, 0x1f441], [0x1f4fd, 0x1f4fe], [0x1f53e, 0x1f54a],
  [0x1f54f, 0x1f54f], [0x1f568, 0x1f573], [0x1f576, 0x1f579], [0x1f57b, 0x1f58f],
  [0x1f591, 0x1f594], [0x1f597, 0x1f5a3], [0x1f5a5, 0x1f5fa], [0x1f650, 0x1f67f],
  [0x1f6c6, 0x1f6cb], [0x1f6cd, 0x1f6cf], [0x1f6d3, 0x1f6d4], [0x1f6e0, 0x1f6ea],
  [0x1f6f0, 0x1f6f3], [0x1f700, 0x1f7d9], [0x1f800, 0x1f80b],
  [0x1f810, 0x1f847], [0x1f850, 0x1f859], [0x1f860, 0x1f887], [0x1f890, 0x1f8ad],
  [0x1f8b0, 0x1f8bb], [0x1f8c0, 0x1f8c1], [0x1f8d0, 0x1f8d8], [0x1f900, 0x1f90b], [0x1f93b, 0x1f93b], [0x1f946, 0x1f946],
  [0x1fa00, 0x1fa57], [0x1fa60, 0x1fa6d],
  ];
  function inRanges(cp, t) {
    var lo = 0, hi = t.length - 1;
    while (lo <= hi) {
      var mid = Math.floor((lo + hi) / 2);
      if (cp < t[mid][0]) hi = mid - 1;
      else if (cp > t[mid][1]) lo = mid + 1;
      else return true;
    }
    return false;
  }
  // charCells is term.ts charCells: 2 for CJK and the emoji tmux draws wide, 0 for variation
  // selectors and ZWJ, else 1.
  function charCells(cp) {
    if (cp === 0xfe0e || cp === 0xfe0f || cp === 0x200d) return 0;
    if ((cp >= 0x1100 && cp <= 0x115f) || (cp >= 0x2e80 && cp <= 0x303e) || (cp >= 0x3041 && cp <= 0x33ff) ||
        (cp >= 0x3400 && cp <= 0x4dbf) || (cp >= 0x4e00 && cp <= 0x9fff) || (cp >= 0xa000 && cp <= 0xa4cf) ||
        (cp >= 0xac00 && cp <= 0xd7a3) || (cp >= 0xf900 && cp <= 0xfaff) || (cp >= 0xfe30 && cp <= 0xfe4f) ||
        (cp >= 0xff00 && cp <= 0xff60) || (cp >= 0xffe0 && cp <= 0xffe6) ||
        (cp >= 0x1f300 && cp <= 0x1faff && !inRanges(cp, NARROW_EMOJI)) ||
        (cp >= 0x20000 && cp <= 0x3fffd) || inRanges(cp, WIDE_SYMBOLS)) return 2;
    return 1;
  }
  function cellsOf(s) {
    var n = 0;
    for (var i = 0; i < s.length; i++) {
      var cp = s.codePointAt(i);
      if (cp > 0xffff) i++;
      n += charCells(cp);
    }
    return n;
  }
  // The text of one captured row, escape sequences removed (the capture keeps SGR colours).
  function plainRow(line) {
    return String(line || '').replace(/\x1b\[[0-?]*[ -\/]*[@-~]/g, '').replace(/\x1b\][^\x07\x1b]*(\x07|\x1b\\)/g, '');
  }
  // Whitespace-free and without variation selectors, so a prompt matches however Codex joined it.
  function pinSkeleton(s) { return String(s).replace(/[\s\uFE0E\uFE0F]+/g, ''); }

  // codexCutRow is the row's shape before any prompt is consulted: Codex's pane, row 0 a
  // "› " row ending in "…" at the pane's right edge, the composer's "› " further down.
  function codexCutRow(text, agent, cols) {
    if (String(agent || '').trim().toLowerCase() !== 'codex' || !text || !cols) return null;
    var lines = text.split('\n');
    var first = plainRow(lines[0]).replace(/\s+$/, '');
    if (first.indexOf(PIN_MARK) !== 0 || first.slice(-PIN_CUT.length) !== PIN_CUT) return null;
    var w = cellsOf(first);
    if (w > cols || w < cols - PIN_SLACK) return null;
    var head = pinSkeleton(first.slice(PIN_MARK.length, -PIN_CUT.length));
    if (head.length < PIN_MIN_HEAD) return null;
    var rest = lines.slice(1);
    if (!rest.some(function (l) { return plainRow(l).indexOf(PIN_MARK) === 0; })) return null;
    return {head: head, next: pinSkeleton(plainRow(lines[1] || '')), rest: rest};
  }
  // splitCodexPinned returns {text, prompt} — the capture without the row and the full prompt
  // — when exactly one of the recent logged prompts explains the row; else null, and the
  // capture is shown as it is.
  function splitCodexPinned(text, agent, prompts, cols) {
    var row = codexCutRow(text, agent, cols);
    if (!row) return null;
    var recent = (prompts || []).filter(function (q) { return q && String(q).trim(); }).slice(-PIN_RECENT).reverse();
    var found = null, seen = {}, n = 0;
    for (var i = 0; i < recent.length; i++) {
      var full = pinSkeleton(recent[i]);
      if (full.indexOf(row.head) !== 0 || full === row.head + PIN_CUT || full.length <= row.head.length) continue;
      if (row.next && full.indexOf(row.head + PIN_CUT + row.next) === 0) return null;
      if (!seen[full]) { seen[full] = true; n++; }
      if (n > 1) return null;
      if (found === null) found = String(recent[i]).trim();
    }
    return found === null ? null : {text: row.rest.join('\n'), prompt: found};
  }

  // The bar above the single-pane terminal. Fed by renderPane; the prompts come from the
  // conversation log, fetched while a cut row is on screen and unexplained.
  var pinPrompts = [], pinFetchedAt = 0, pinFetching = false, pinShown = '', lastRaw = '', paneCols = 0, pinEtag = '';
  function resetPin() {
    pinPrompts = []; pinFetchedAt = 0; pinShown = ''; lastRaw = ''; paneCols = 0; pinEtag = '';
    showPin(null);
  }
  function fetchPinPrompts() {
    if (pinFetching || !curPane || Date.now() - pinFetchedAt < PIN_REFRESH_MS) return;
    pinFetching = true; pinFetchedAt = Date.now();
    var pane = curPane;
    // Conditional on the last ETag: an unchanged log answers 304 with no body, as on the phone.
    api('/api/transcript?id=' + encodeURIComponent(pane), pinEtag ? {headers: {'If-None-Match': pinEtag}} : {})
      .then(function (r) {
        if (!r.ok) return null; // a 304 is not ok: nothing new
        var tag = r.headers && r.headers.get && r.headers.get('ETag');
        if (tag && pane === curPane) pinEtag = tag;
        return r.json();
      })
      .then(function (turns) {
        if (pane !== curPane || !turns) return;
        pinPrompts = turns.map(function (t) { return t.prompt || ''; });
        if (lastRaw) renderPane(lastRaw, paneCols);
      })
      .catch(function () {})
      .then(function () { pinFetching = false; });
  }
  function showPin(prompt) {
    var bar = $('pinned');
    if (!bar) return;
    if (!prompt) {
      if (!bar.hidden) { bar.hidden = true; $('pane').classList.remove('has-pin'); pinShown = ''; refitTerm(); }
      return;
    }
    if (prompt === pinShown && !bar.hidden) return;
    pinShown = prompt;
    bar.classList.remove('open');
    bar.querySelector('.pin-body').textContent = prompt;
    var flat = prompt.replace(/\s+/g, ' ');
    var chars = Array.from(flat);
    var toggle = bar.querySelector('.pin-toggle');
    toggle.setAttribute('aria-expanded', 'false');
    toggle.setAttribute('aria-label', T("This turn's prompt: ", '本轮提示：') +
      (chars.length > 160 ? chars.slice(0, 160).join('') + '\u2026' : flat));
    bar.hidden = false; $('pane').classList.add('has-pin');
    refitTerm();
  }
  // In flex flow #pinned stacks directly above #term; refit xterm whenever #pinned toggles or resizes.
  function refitTerm() {
    try { if (fit) fit.fit(); } catch (e) {}
  }
  function setupPin() {
    var bar = $('pinned');
    if (!bar) return;
    var copy = bar.querySelector('.pin-copy');
    var toggleBtn = bar.querySelector('.pin-toggle');
    copy.innerHTML = uiIcon('copy'); copy.title = T('Copy prompt', '复制本轮消息'); copy.setAttribute('aria-label', copy.title);
    toggleBtn.innerHTML = uiIcon('chevron');
    // Keyboard and screen readers use the two buttons, each with its own native Enter and
    // Space; no key handler sits on the bar to swallow theirs (#1290 W1).
    var toggle = function () {
      bar.classList.toggle('open');
      toggleBtn.setAttribute('aria-expanded', bar.classList.contains('open') ? 'true' : 'false');
      refitTerm();
    };
    bar.addEventListener('click', toggle);
    toggleBtn.addEventListener('click', function (e) { e.stopPropagation(); toggle(); });
    // The bar's height follows its text, which rewraps when the window narrows: the terminal
    // must move with it, or the bar covers its top rows (#1290 W2).
    if (typeof ResizeObserver !== 'undefined') {
      new ResizeObserver(function () { if (!bar.hidden) refitTerm(); }).observe(bar);
    }
    copy.addEventListener('click', function (e) {
      e.stopPropagation();
      copyWithFeedback(copy, pinShown, T('Copy prompt', '复制本轮消息'), 'copy', bar.querySelector('.pin-status'));
    });
  }
  // renderPane takes a fresh capture: the cut row, when recognised, goes to the bar and the
  // rest to the terminal; anything else reaches the terminal as captured.
  function renderPane(text, cols) {
    lastRaw = text || ''; if (cols) paneCols = cols;
    if (curPane) reconcileUnconfirmedDraft(curPane, null, lastRaw);
    var agent = curAgent && curAgent.agent;
    var pin = paneMode === 'chat' ? null : splitCodexPinned(lastRaw, agent, pinPrompts, paneCols);
    showPin(pin && pin.prompt);
    if (!pin && paneMode !== 'chat' && codexCutRow(lastRaw, agent, paneCols)) fetchPinPrompts();
    writePane(pin ? pin.text : lastRaw);
  }

  function normalize(t) { return t.indexOf('⏺') === -1 ? t : t.split('⏺').join('●'); }

  // Incremental write that preserves the reader's position (matches the mobile
  // xterm bridge). Append-only growth writes just the new tail (no reset → no
  // flash, scroll untouched). A full change (TUI redraw / scrolled-off) repaints
  // but keeps the reader's DISTANCE FROM THE BOTTOM, so a manual scroll-up isn't
  // snapped back to the bottom every poll.
  function writePane(text) {
    text = normalize(text || '');
    if (text === lastText) return;
    if (userScrolling) { pendingText = text; return; }
    var prev = lastText; lastText = text;
    if (prev && text.length > prev.length && text.lastIndexOf(prev, 0) === 0) {
      term.write(text.slice(prev.length), function () { updateJump(true); });
      return;
    }
    var b = term.buffer.active;
    var wasBottom = b.viewportY >= b.baseY;
    var fromBottom = b.baseY - b.viewportY;
    term.reset();
    term.write(text, function () {
      var nb = term.buffer.active;
      if (wasBottom) term.scrollToBottom();
      else { try { term.scrollToLine(Math.max(0, nb.baseY - fromBottom)); } catch (e) {} }
      updateJump(true);
    });
  }

  // Branded loading placeholder (fixed panes with a moving cyan focus) over a pane/
  // chat/tile before its first frame arrives — so opening a session reads as
  // "loading…", not a long black screen (mirrors the phone's BrandLoader).
  function brandLoaderEl(label) {
    var w = document.createElement('div'); w.className = 'brandload';
    var m = document.createElement('div'); m.className = 'brandload-mark';
    m.setAttribute('aria-hidden', 'true');
    m.innerHTML = '<i></i><i class="lit"></i><i class="wide"></i>';
    w.appendChild(m);
    if (label) { w.setAttribute('role', 'status'); var l = document.createElement('div'); l.className = 'brandload-label'; l.textContent = label; w.appendChild(l); }
    else w.setAttribute('aria-hidden', 'true');
    return w;
  }
  function showPaneLoader() {
    hidePaneLoader();
    var el = brandLoaderEl(T('Loading the screen…', '正在加载屏幕…')); el.id = 'pane-load';
    $('pane').appendChild(el);
  }
  function hidePaneLoader() { var e = $('pane-load'); if (e) e.remove(); }
  function showChatLoader() {
    hideChatLoader();
    var el = brandLoaderEl(T('Loading the conversation…', '正在加载对话…')); el.id = 'chat-load';
    $('chat').appendChild(el);
  }
  function hideChatLoader() { var e = $('chat-load'); if (e) e.remove(); }

  // --- shared input (web-shared-input) -----------------------------------
  // The server gate is authoritative; this only mirrors it. GET /api/share tells us,
  // for THIS caller, whether input is on and which panes are allowed (or all, for the
  // owner). We show the input bar ONLY for an allowed pane; a blocked send still 403s.
  var SHARE = {input: false, all: false, stale: false, panes: {}, viewCount: 0, typeCount: 0};
  function shareStaleText() {
    return T('Share access has expired. Ask the owner to grant access again.', '分享授权已失效，请联系所有者重新授权。');
  }
  function emptyAgentsText() {
    if (SHARE.known && !SHARE.all) return SHARE.stale ? shareStaleText() : T('No shared agents to view yet.', '还没有可查看的共享 agent。');
    return T('no agents yet · start one in a tmux pane', '还没有 agent · 在 tmux 窗格中启动一个');
  }
  function fetchShare() {
    runRead('share', function (signal) {
      var current = currentRead('share', signal);
      return api('/api/share', {signal: signal}).then(function (r) { return r && r.ok ? r.json() : null; }).then(function (j) {
        if (!j || !current(true)) return;
        var previous = JSON.stringify(SHARE);
        SHARE = {input: !!j.input, all: !!j.all, stale: !!j.stale, panes: {},
                 viewCount: (j.view_panes || []).length, typeCount: (j.panes || []).length};
        (j.panes || []).forEach(function (p) { SHARE.panes[p] = true; });
        SHARE.known = true;
        updateInputBar();
        updateGuestScopeStrip();
        updateIdentity();
        syncSettings();
        renderServerSwitcher();
        renderSettingsRemotes();
        if (previous !== JSON.stringify(SHARE)) {
          lastSig = ''; lastTreeSig = ''; renderRadar(lastAgents); renderTree(WB.agents);
          if (!$('cmdk').hidden) renderCmdk($('cmdk-input').value);
        }
      }).catch(function () {});
    });
  }

  // Identity chips (WEB §11): owner and guest top bars must read differently —
  // owner = 全权 (full, every pane typable), guest = 协作视图 (this link's scope).
  function updateIdentity() {
    ['identity', 'wb-identity'].forEach(function (id) {
      var el = document.getElementById(id); if (!el) return;
      el.hidden = !SHARE.known;
      if (!SHARE.known) return;
      el.classList.toggle('id-owner', !!SHARE.all);
      el.textContent = SHARE.all ? (ACTIVE_REMOTE_ID ? T('remote workspace', '远端工作台') : ((location.hostname === '127.0.0.1' || location.hostname === 'localhost') ? T('local workspace', '本机工作台') : T('full access · ', '全权 · ') + (location.hostname || 'local'))) : T('shared view · guest', '协作视图 · 访客');
    });
    if ($('wb-knowledge')) $('wb-knowledge').hidden = !SHARE.all;
    if ($('kb-btn')) $('kb-btn').hidden = !SHARE.all || $('radar').hidden;
  }

  // "Your access" strip (pair-share-model S4): a GUEST sees what this link grants —
  // N sessions visible, M typable — so the page never feels arbitrarily empty. The
  // owner (all:true) shows nothing.
  function updateGuestScopeStrip() {
    var el = document.getElementById('guest-scope');
    if (!el) {
      el = document.createElement('div');
      el.id = 'guest-scope';
      document.body.insertBefore(el, document.body.firstChild);
    }
    if (SHARE.all) { el.hidden = true; return; }
    el.hidden = false;
    if (SHARE.stale) { el.textContent = shareStaleText(); return; }
    // Both halves spelled out rather than assembled from T() fragments: the counts sit
    // INSIDE the sentence, and the two languages put them in different places.
    el.textContent = ZH
      ? '协作视图 · 访客 · 可查看 ' + SHARE.viewCount + ' 个会话 · 可输入 ' + SHARE.typeCount + ' 个。分享者可随时撤销访问。'
      : 'shared view · guest · ' + SHARE.viewCount + ' visible · ' + SHARE.typeCount + ' open for input. The person who shared the link can revoke access at any time.';
  }
  function observedReadOnly(a) { return !!(a && (a.observed_conversation || a.history_read_only)); }
  function paneCanInput(id) {
    if (curAgent && curPane === id && paneMode === 'chat' && observedReadOnly(curAgent)) return false;
    if (WB && WB.tiles.some(function(t){ return !t.removed && t.id === id && t.mode === 'chat' && observedReadOnly(t.agent); })) return false;
    return !!id && SHARE.input && (SHARE.all || (!SHARE.stale && !!SHARE.panes[id])); }
  // The composer makes input capability visible. Only read-only needs a label.
  function setCapChip(el, can) {
    if (!el) return;
    el.classList.toggle('cap-in', can);
    el.classList.toggle('cap-ro', !can);
    el.innerHTML = can ? '' : uiIcon('eye') + T('Read-only', '只读');
  }
  var paneComposer = null;
  function updateInputBar() {
    var bar = $('pane-input'); if (!bar) return;
    var inPaneTerm = !$('pane').hidden && paneMode === 'term';
    var inChat = !$('chat').hidden;
    var can = paneCanInput(curPane);
    var inPaneChat = !!curPane && inChat && paneMode === 'chat';
    var chatInput = $('chat-input');
    if (chatInput) {
      chatInput.hidden = !(inChat && paneMode === 'chat' && SHARE.known);
      var note = $('chat-ro');
      if (note) note.hidden = can || !SHARE.known;
    }
    bar.hidden = !(inPaneTerm && can);
    if (paneComposer) {
      var mount = inPaneChat ? chatInput : bar;
      if (paneComposer.el.parentNode !== mount) mount.appendChild(paneComposer.el);
      if (paneComposer.sync) paneComposer.sync((inPaneTerm || inPaneChat) && can);
      paneComposer.el.hidden = !can;
    }
    renderChatInteraction();
    // read-only panes state WHY there is no input row (one line, no empty textbox)
    var ro = $('pane-ro'); if (ro) ro.hidden = !(inPaneTerm && SHARE.known && !can);
    $('pane').classList.toggle('has-input', inPaneTerm && SHARE.known);
    // Read-only is explicit; the composer itself identifies writable panes.
    var cap = $('cap');
    if (cap) {
      var focused = !!curPane && (!$('pane').hidden || !$('chat').hidden);
      cap.hidden = !(focused && SHARE.known && !can);
      setCapChip(cap, can);
    }
    if (WB && WB.tiles) WB.tiles.forEach(tileInputSync); // the workbench tiles too
  }
  // postSend is the shared /api/send call used by BOTH the single-pane bar and the
  // workbench tiles. The server gate (guest consent + allowlist) is authoritative.
  function postSend(id, body) {
    body.id = id;
    if (!body.send_id) body.send_id = newSendId();
    return api('/api/send', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify(body)});
  }
  function postCommand(id, body) {
    body.id = id;
    if (!body.send_id) body.send_id = newSendId();
    return api('/api/command', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify(body)});
  }
  function newSendId() { return window.crypto && window.crypto.randomUUID ? window.crypto.randomUUID() : Date.now().toString(36) + '-' + Math.random().toString(36).slice(2); }
  function sendPane(body) {
    var pin = $('pin');
    return postSend(curPane, body).then(function (r) {
      if (!r) return;
      if (r.status === 403) { if (pin) { pin.value = ''; pin.placeholder = T('Input is not allowed in this pane', '此窗格不允许输入'); } return; }
      if (r.status === 401) { token = null; try { localStorage.removeItem(TOKEN_KEY); } catch (e) {} gate('expired'); return; }
      if (!r.ok) return;
      return r.json();
    }).then(function (j) { if (j && typeof j.text === 'string') { renderPane(j.text, j.cols); hidePaneLoader(); } });
  }
  // tileInputSync shows a tile's input row iff it is in term mode and the host allowed
  // this pane — and keeps the head's ⌨/👁 capability chip + the read-only note in
  // sync; tileSendThen renders the post-send echo into the tile's own terminal.
  function tileInputSync(t) {
    if (!t) return;
    var can = hasPane(t.agent) && paneCanInput(t.agent.pane_id);
    if (t.inputEl) t.inputEl.hidden = !((t.mode === 'chat' || t.mode === 'term') && can);
    if (t.composer && !t.inputEl.hidden) t.composer.sync();
    if (t.roEl) t.roEl.hidden = !((t.mode === 'chat' || t.mode === 'term') && (SHARE.known || readableConversation(t.agent)) && !can);
    if (t.capEl) { t.capEl.hidden = !SHARE.known && !readableConversation(t.agent) || can; setCapChip(t.capEl, can); }
  }
  function tileSendThen(t, pin) {
    return function (r) {
      if (!r) return;
      if (r.status === 403) { if (pin) { pin.value = ''; pin.placeholder = T('Input not allowed', '不允许输入'); } return; }
      if (!r.ok) return;
      r.json().then(function (j) { if (j && typeof j.text === 'string' && t.term) tileWrite(t, j.text); });
    };
  }

  function pollPane() {
    if (isDocHidden()) return;
    if (curAgent && (curAgent.agent || readableConversation(curAgent))) pollConversationStatus();
    runRead('pane', function (signal) {
      if (!curPane) return;
      var current = currentRead('pane', signal);
      return api('/api/pane?id=' + encodeURIComponent(curPane), {signal: signal}).then(function (r) {
        if (!current()) return null;
        if (r.status === 401) { token = null; safeStorageRemove(TOKEN_KEY); gate('expired'); return null; }
        if (!r.ok) throw new Error('pane'); return r.json();
      }).then(function (j) { if (!j || !current(true)) return; setConn(true); renderPane(j.text, j.cols); hidePaneLoader(); })
        .catch(function () { if (current()) setConn(false); });
    }, 15000, function () { setConn(false); });
  }

  // makeComposer builds the shared web composer (WEB §11, aligned with the mobile app's
  // Composer): a multiline auto-grow textarea (⏎ send · ⇧⏎/⌥⏎ newline), an attach button
  // that uploads an image/file via /api/upload and inserts its saved path, a send button,
  // and a subtle key strip (⇥/esc/^C/↑/↓) on its OWN row below — so the keys no longer
  // crowd the text field. `getId()` yields the target pane; `echo(text)` renders the
  // post-send screen. `small` = the compact workbench-tile variant.

  function annotateImage(attachment, context, onChange) {
    if (context.revoked) return;
    var sheet = browserDialog(T('Annotate image', '标注图片')); sheet.el.classList.add('image-editor');
    var toolbar = document.createElement('div'); toolbar.className = 'markup-tools'; sheet.body.appendChild(toolbar);
    var canvas = document.createElement('canvas'); canvas.className = 'markup-canvas'; canvas.setAttribute('aria-label', T('Image annotation canvas', '图片标注画布')); sheet.body.appendChild(canvas);
    var message = document.createElement('p'); message.className = 'markup-note'; message.setAttribute('role', 'status'); message.textContent = T('Draw on the image, then choose Done.', '在图片上拖动画出标记，完成后保存。'); sheet.body.appendChild(message);
    var image = new Image(), strokes = [], current = null, tool = 'pen', color = '#ef4444', loaded = false;
    function button(icon, label, action) { var b = document.createElement('button'); b.type = 'button'; b.className = 'markup-tool'; b.innerHTML = uiIcon(icon); b.title = label; b.setAttribute('aria-label', label); b.onclick = action; toolbar.appendChild(b); return b; }
    var tools = [];
    [['pen', T('Draw', '画笔')], ['arrow', T('Arrow', '箭头')], ['square', T('Box', '方框')], ['redact', T('Redact', '打码')]].forEach(function (item) { var b = button(item[0], item[1], function () { tool = item[0]; tools.forEach(function (entry) { entry.button.setAttribute('aria-pressed', String(entry.tool === tool)); }); }); tools.push({button: b, tool: item[0]}); b.setAttribute('aria-pressed', String(item[0] === tool)); });
    var colors = document.createElement('input'); colors.type = 'color'; colors.value = color; colors.setAttribute('aria-label', T('Annotation color', '标注颜色')); colors.oninput = function () { color = colors.value; }; toolbar.appendChild(colors);
    button('undo', T('Undo', '撤销'), function () { strokes.pop(); draw(); });
    button('clear', T('Clear marks', '清除标注'), function () { strokes = []; current = null; draw(); });
    function line(ctx, stroke) {
      var from = stroke.points[0], to = stroke.points[stroke.points.length - 1]; ctx.strokeStyle = stroke.color; ctx.lineWidth = Math.max(3, Math.max(canvas.width, canvas.height) / 250); ctx.lineCap = 'round'; ctx.lineJoin = 'round'; ctx.beginPath();
      if (stroke.tool === 'redact') { ctx.fillStyle = '#000000'; ctx.fillRect(Math.min(from.x, to.x), Math.min(from.y, to.y), Math.abs(to.x - from.x), Math.abs(to.y - from.y)); return; }
      if (stroke.tool === 'square') ctx.rect(from.x, from.y, to.x - from.x, to.y - from.y);
      else { ctx.moveTo(from.x, from.y); stroke.points.slice(1).forEach(function (p) { ctx.lineTo(p.x, p.y); }); }
      ctx.stroke();
      if (stroke.tool === 'arrow') { var angle = Math.atan2(to.y - from.y, to.x - from.x), size = ctx.lineWidth * 5; ctx.beginPath(); ctx.moveTo(to.x - size * Math.cos(angle - Math.PI / 6), to.y - size * Math.sin(angle - Math.PI / 6)); ctx.lineTo(to.x, to.y); ctx.lineTo(to.x - size * Math.cos(angle + Math.PI / 6), to.y - size * Math.sin(angle + Math.PI / 6)); ctx.stroke(); }
    }
    function draw() { if (!loaded) return; var ctx = canvas.getContext('2d'); ctx.fillStyle = '#ffffff'; ctx.fillRect(0, 0, canvas.width, canvas.height); ctx.drawImage(image, 0, 0, canvas.width, canvas.height); strokes.forEach(function (s) { line(ctx, s); }); if (current) line(ctx, current); }
    function point(e) { var r = canvas.getBoundingClientRect(); return {x: (e.clientX - r.left) * canvas.width / r.width, y: (e.clientY - r.top) * canvas.height / r.height}; }
    canvas.onpointerdown = function (e) { if (!loaded) return; e.preventDefault(); canvas.setPointerCapture(e.pointerId); current = {tool: tool, color: color, points: [point(e)]}; };
    canvas.onpointermove = function (e) { if (!current) return; var p = point(e); if (current.tool === 'pen') current.points.push(p); else current.points = [current.points[0], p]; draw(); };
    canvas.onpointerup = function () { if (current) { strokes.push(current); current = null; draw(); } }; canvas.onpointercancel = function () { current = null; draw(); };
    sheet.foot.hidden = false; var original = document.createElement('button'); original.type = 'button'; original.className = 'dialog-secondary'; original.textContent = T('Use original', '使用原图'); original.onclick = sheet.close; sheet.foot.appendChild(original);
    var scale = document.createElement('button'); scale.type = 'button'; scale.className = 'dialog-secondary'; scale.textContent = T('Scale to 4096 px', '缩小至 4096 像素'); scale.hidden = true; sheet.foot.appendChild(scale);
    scale.onclick = function () { var ratio = 4096 / Math.max(canvas.width, canvas.height); if (ratio >= 1) return; strokes.forEach(function (stroke) { stroke.points.forEach(function (point) { point.x *= ratio; point.y *= ratio; }); }); canvas.width = Math.round(canvas.width * ratio); canvas.height = Math.round(canvas.height * ratio); loaded = true; done.disabled = false; scale.hidden = true; message.textContent = T('Export size: ', '导出尺寸：') + canvas.width + ' × ' + canvas.height; draw(); };
    function exportFailure() { message.textContent = T('Export failed. Your marks are kept. Try a smaller size.', '导出失败，标注已保留。可缩小后重试。'); scale.hidden = Math.max(canvas.width, canvas.height) <= 4096; done.disabled = false; }
    var done = document.createElement('button'); done.type = 'button'; done.className = 'dialog-primary'; done.textContent = T('Done', '完成'); done.disabled = true; sheet.foot.appendChild(done);
    done.onclick = function () {
      if (!strokes.length) { sheet.close(); return; } done.disabled = true;
      try { canvas.toBlob(function (blob) {
        if (context.revoked) return;
        if (!blob || blob.size > 30 * 1024 * 1024) { exportFailure(); return; }
        var name = attachment.name.replace(/(-marked)?\.[^.]+$/, '') + '-marked.jpg';
        if (attachment.url) { URL.revokeObjectURL(attachment.url); context.urls.delete(attachment.url); }
        attachment.file = new File([blob], name, {type: 'image/jpeg'}); attachment.name = name; attachment.url = URL.createObjectURL(attachment.file); context.urls.add(attachment.url); delete attachment.path; attachment.progress = null; attachment.phase = null; onChange(); sheet.close();
      }, 'image/jpeg', .92); } catch (e) { exportFailure(); }
    };
    image.onload = function () { if (context.revoked) return; canvas.width = image.naturalWidth; canvas.height = image.naturalHeight; loaded = true; done.disabled = false; try { draw(); message.textContent = T('Original size: ', '原始尺寸：') + canvas.width + ' × ' + canvas.height + T(' · JPEG export', ' · JPEG 导出'); } catch (e) { exportFailure(); } };
    image.onerror = function () { message.textContent = T('This image cannot be previewed here. You can still send the original file.', '此图片无法预览，仍可发送原文件。'); }; image.src = attachment.url;
  }

  var composeCache = null, composeAttachmentSeq = 0;
  // An explicit workspace purge (including a site clear) ends all old writers,
  // even if the browser subsequently pairs again with the same credential.
  function composeGeneration() {
    try {
      if (!token || localStorage.getItem(TOKEN_KEY) !== token) return null;
      var generation = localStorage.getItem(COMPOSE_GENERATION_KEY);
      if (!generation) {
        generation = newSendId();
        localStorage.setItem(COMPOSE_GENERATION_KEY, generation);
      }
      return generation;
    } catch (e) { return null; }
  }
  function composeNamespace() {
    var one = 2166136261, two = 5381, value = token || 'anonymous';
    for (var i = 0; i < value.length; i++) { one = Math.imul(one ^ value.charCodeAt(i), 16777619); two = Math.imul(two, 33) ^ value.charCodeAt(i); }
    return 'gtmux.compose:' + BASE + ':' + (one >>> 0).toString(36) + (two >>> 0).toString(36) + (ACTIVE_REMOTE_ID ? ':srv:' + ACTIVE_REMOTE_ID : '');
  }
  function mapOptions(agent,state) {
    var credential = token, generation = composeGeneration();
    return {state:state,storageKey:composeNamespace().replace('gtmux.compose:','gtmux.bookmarks:'),bookmarkIcon:uiIcon('bookmark'),context:agent||{},
      canSave: function () { return canWriteCompose(credential, generation); }};
  }
  function composeData() {
    var key = composeNamespace();
    if (composeCache && composeCache.key === key && !composeCache.revoked) return composeCache;
    var saved = {}; try { saved = JSON.parse(localStorage.getItem(key) || '{}'); } catch (e) {}
    if (!saved || typeof saved !== 'object' || Array.isArray(saved)) saved = {};
    var data = {key: key, credential: token, generation: composeGeneration(), drafts: Object.create(null), history: Object.create(null), recent: [], snippets: [], urls: new Set(), requests: new Set(), timer: null, dirty: false, revoked: false};
    Object.keys(saved.drafts || {}).forEach(function (id) { var d = saved.drafts[id]; if (d && typeof d.text === 'string') data.drafts[id] = {text: d.text, files: [], version: 0, lastAttempt: d.attempt && typeof d.attempt.id === 'string' && typeof d.attempt.payload === 'string' ? d.attempt : null, error: [typeof d.error === 'string' ? d.error : '', d.fileCount ? T('Attachments need to be selected again after reloading.', '页面已重新加载，请重新选择附件。') : ''].filter(Boolean).join(' ')}; });
    Object.keys(saved.history || {}).forEach(function (scope) { if (Array.isArray(saved.history[scope])) data.history[scope] = saved.history[scope].filter(function (s) { return typeof s === 'string'; }).slice(0, 50); });
    data.recent = Array.isArray(saved.recent) ? saved.recent.filter(function (s) { return typeof s === 'string'; }).slice(0, 30) : [];
    data.snippets = Array.isArray(saved.snippets) ? saved.snippets.filter(function (s) { return typeof s === 'string'; }).slice(0, 30) : [];
    composeCache = data; return data;
  }
  function canWriteCompose(credential, generation) {
    try {
      return !!credential && !!generation && localStorage.getItem(TOKEN_KEY) === credential &&
        localStorage.getItem(COMPOSE_GENERATION_KEY) === generation;
    } catch (e) { return false; }
  }
  function saveCompose(data, immediate) {
    if (!data || data.revoked) return;
    data.dirty = true;
    clearTimeout(data.timer);
    if (immediate) flushCompose(data);
    else data.timer = setTimeout(function () { flushCompose(data); }, 400);
  }
  function flushCompose(data, replacement) {
    if (!data || data.revoked || !data.dirty) return;
    clearTimeout(data.timer);
    data.timer = null;
    if (!canWriteCompose(replacement || data.credential, data.generation)) return;
    var drafts = Object.create(null);
    Object.keys(data.drafts).slice(-50).forEach(function (id) {
      var draft = data.drafts[id];
      if (draft.text || draft.files.length) drafts[id] = {text: draft.text, fileCount: draft.files.length, attempt: draft.lastAttempt, error: draft.error};
    });
    try {
      localStorage.setItem(data.key, JSON.stringify({drafts: drafts, history: data.history, recent: data.recent, snippets: data.snippets}));
      data.dirty = false;
    } catch (e) {}
  }
  function retireComposeData() {
    var data = composeCache;
    if (data) {
      data.revoked = true; clearTimeout(data.timer); data.requests.forEach(function (r) { r.abort(); }); data.urls.forEach(function (url) { URL.revokeObjectURL(url); }); data.urls.clear();
      Object.keys(data.drafts).forEach(function (id) { var draft = data.drafts[id]; draft.text = ''; draft.files = []; draft.recovery = null; });
    }
    if (window.GtmuxConversationMap && window.GtmuxConversationMap.clearBookmarks) window.GtmuxConversationMap.clearBookmarks('gtmux.bookmarks:' + BASE + ':');
    composeCache = null;
  }
  function clearSavedComposeData() {
    var composePrefix = 'gtmux.compose:' + BASE + ':', bookmarkPrefix = 'gtmux.bookmarks:' + BASE + ':';
    try {
      localStorage.removeItem(COMPOSE_GENERATION_KEY);
      for (var i = localStorage.length - 1; i >= 0; i--) {
        var key = localStorage.key(i);
        if (key && (key.startsWith(composePrefix) || key.startsWith(bookmarkPrefix))) localStorage.removeItem(key);
      }
    } catch (e) {}
  }

  function composeScope(id) { var a = byId(lastAgents, id) || (curAgent && curAgent.pane_id === id ? curAgent : {}); return a.project || a.session || (a.loc || '').split(':')[0] || id || 'default'; }
  function composeDraft(data, id) { return data.drafts[id] || (data.drafts[id] = {text: '', files: [], version: 0, error: ''}); }

  // Transfer bytes and server persistence are separate stages. A completed request
  // body is still "saving" until a valid server response supplies the file path.
  function uploadAttachment(a, context, progress, recipient) {
    return new Promise(function (resolve, reject) {
      var request;
      function state(phase, fraction) { a.phase = phase; a.progress = fraction == null ? null : fraction; if (!context.revoked) progress(); }
      function fail(message) { if (request) context.requests.delete(request); state('failed'); reject(new Error(message)); }
      try {
        state('preparing');
        request = new XMLHttpRequest(); var form = new FormData(); form.append('file', a.file, a.name);
        request.open('POST', BASE + remoteApiPrefix('/api/upload') + '/api/upload?id=' + encodeURIComponent(recipient)); request.timeout = 60000;
        if (context.credential) request.setRequestHeader('Authorization', 'Bearer ' + context.credential);
        request.responseType = 'json'; context.requests.add(request);
        request.upload.onprogress = function (e) {
          if (context.revoked) return;
          var fraction = e.lengthComputable && e.total > 0 && Number.isFinite(e.loaded / e.total) ? Math.max(0, Math.min(1, e.loaded / e.total)) : null;
          state(fraction === 1 ? 'saving' : 'uploading', fraction);
        };
        request.upload.onload = function () { if (!context.revoked) state('saving', a.progress); };
        request.onload = function () {
          context.requests.delete(request);
          if (context.revoked) { reject(new Error('retired')); return; }
          if (request.status === 401) { token = null; gate('expired'); reject(new Error('retired')); return; }
          if (request.status === 413) { fail(T('File exceeds the server size limit. Choose a smaller file.', '文件超过服务端大小限制，请选择更小的文件。')); return; }
          if (request.status === 403) { fail(T('Upload is not allowed in this session.', '当前会话未开放上传权限。')); return; }
          if (request.status < 200 || request.status >= 300 || !request.response || typeof request.response.path !== 'string' || !request.response.path.trim()) { fail(T('Upload failed. Send again to retry.', '上传失败，可再次发送重试。')); return; }
          state('complete', 1); resolve(request.response.path);
        };
        request.onerror = request.ontimeout = function () { fail(T('Upload failed. Check the connection and send again.', '上传失败，请检查连接后重试。')); };
        request.onabort = function () { fail(T('Upload cancelled.', '上传已取消。')); };
        state('uploading'); request.send(form);
      } catch (e) { fail(T('Upload failed. Send again to retry.', '上传失败，可再次发送重试。')); }
    });
  }
  function attachmentFeedback(a) {
    var phase = a.path ? 'complete' : a.phase;
    if (phase === 'uploading' && a.progress != null) return {phase: phase, text: Math.floor(Math.min(.99, a.progress) * 100) + '%', fraction: a.progress};
    var labels = {queued: T('Queued', '等待上传'), preparing: T('Preparing', '准备中'), uploading: T('Uploading', '上传中'), saving: T('Saving', '保存中'), complete: T('Uploaded', '已上传'), failed: T('Upload failed', '上传失败')};
    return phase && labels[phase] ? {phase: phase, text: labels[phase]} : null;
  }
  function attachmentStatusEl(a) {
    var feedback = attachmentFeedback(a); if (!feedback) return null;
    var overlay = document.createElement('div'); overlay.className = 'cx-upload-status'; overlay.dataset.phase = feedback.phase;
    overlay.setAttribute('role', feedback.fraction != null ? 'progressbar' : 'status');
    overlay.setAttribute('aria-label', a.name + ': ' + feedback.text);
    if (feedback.fraction != null) {
      overlay.setAttribute('aria-valuemin', '0'); overlay.setAttribute('aria-valuemax', '100'); overlay.setAttribute('aria-valuenow', String(Math.floor(feedback.fraction * 100)));
      var ring = document.createElement('span'); ring.className = 'cx-upload-ring'; ring.style.setProperty('--upload-progress', String(feedback.fraction * 360) + 'deg');
      var number = document.createElement('span'); number.textContent = feedback.text; ring.appendChild(number); overlay.appendChild(ring);
    } else {
      if (['preparing', 'uploading', 'saving'].includes(feedback.phase)) { var loader = brandLoaderEl(null); loader.classList.add('brandload-compact'); overlay.appendChild(loader); }
      var label = document.createElement('span'); label.textContent = feedback.text; overlay.appendChild(label);
    }
    return overlay;
  }
  function sendFailureMessage(status, refusal) {
    if (status === 403) return T('Not sent: input is not allowed in this pane.', '未发送：当前窗格未开放输入。');
    if (status === 413) return T('Not sent: message exceeds the server size limit.', '未发送：消息超过服务端大小限制。');
    if (status === 429) return T('Not sent: too many requests. Wait a moment and try again.', '未发送：请求过于频繁，请稍后再试。');
    var code = refusal && refusal.code;
    switch (code) {
      case 'draft-present': return T('Unsent draft on Mac. Resolve it and try again.', 'Mac 上有未提交草稿，处理后重试。');
      case 'input-awaiting-confirmation': return T('The last send needed a reply. Answer, then retry.', '上次发送时有问题待回答，请处理后重试。');
      case 'input-spool-full': return T('Not sent. The Mac has reached its input record limit. Retry after records have been processed.', '未发送。Mac 上的输入记录已达上限，待记录处理后可重试。');
      case 'input-state-unavailable': return T('Not sent. Check the session, then retry.', '未发送，请查看会话后重试。');
      case 'conversation-unavailable': return T('Not sent. Conversation unavailable. Check the session, then retry.', '未发送，当前会话暂不可用，请查看会话后重试。');
      case 'target-changed': return T('Not sent. Target session changed. Check the session, then retry.', '未发送，目标会话已变化，请查看会话后重试。');
      case 'session-not-loaded': return T('Not sent. Session is not loaded yet. Check the session, then retry.', '未发送，会话尚未加载，请查看会话后重试。');
      case 'outcome-unconfirmed':
      case 'input-unconfirmed': return T('Send not confirmed. Check the session before retrying.', '发送结果未确认，请先查看会话。');
    }
    var raw = String((refusal && refusal.error) || ''), lower = raw.toLowerCase();
    if (lower.indexOf('unsent text') >= 0) return T('Unsent draft on Mac. Resolve it and try again.', 'Mac 上有未提交草稿，处理后重试。');
    if (lower.indexOf('is asking something') >= 0) return T('Not sent. Check the session, then retry.', '未发送，请查看会话后重试。');
    if (lower.indexOf('pane not found') >= 0 || lower.indexOf('no such pane') >= 0) return T('Not sent: the target pane no longer exists.', '未发送：目标窗格不存在。');
    if (raw) return raw;
    return T('Send failed.', '发送失败。');
  }
  function isUnconfirmedRefusal(refusal) {
    var code = refusal && refusal.code;
    return code === 'outcome-unconfirmed' || code === 'input-unconfirmed';
  }
  async function checkSendStatus(paneId, sendId) {
    if (!paneId || !sendId) return {confirmed: false};
    function fetchWithTimeout(path) {
      var ctrl = typeof AbortController === 'function' ? new AbortController() : null;
      var timer = ctrl ? setTimeout(function () { try { ctrl.abort(); } catch (e) {} }, 2500) : null;
      return api(path, ctrl ? {signal: ctrl.signal} : undefined).finally(function () { if (timer) clearTimeout(timer); });
    }
    try {
      var path = '/api/send/status?id=' + encodeURIComponent(paneId) + '&send_id=' + encodeURIComponent(sendId);
      var r = await fetchWithTimeout(path);
      if (!r || !r.ok) return {confirmed: false};
      var j = await r.json();
      if (j && j.status === 'confirmed') return {confirmed: true, delivery: j.delivery};
      if (j && j.status === 'in_flight') {
        await new Promise(function (resolve) { setTimeout(resolve, 1200); });
        var r2 = await fetchWithTimeout(path);
        if (r2 && r2.ok) {
          var j2 = await r2.json();
          if (j2 && j2.status === 'confirmed') return {confirmed: true, delivery: j2.delivery};
        }
      }
    } catch (e) {}
    return {confirmed: false};
  }
  var WEB_ANSI_CSI = /\x1b\[[0-9;?]*[ -/]*[@-~]/g;
  var WEB_ANSI_OSC = /\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)/g;
  var WEB_CHROME_LINE = /^[\s─━═┄┅┈┉╭╮╰╯│┃┌┐└┘├┤┬┴┼❯›>$#%•·\-_=~`]+$/;
  var WEB_FOOTER_HINT = /(\?\s*for\s+shortcuts|shift\+tab|ctrl\+[a-z]|esc\s+to\s+|%\s*(context\s*)?left|tab\s+to\s+queue|bypass\s+permissions|auto-accept)/i;
  var WEB_WIDE_CHAR = /[\u2e80-\u9fff\uf900-\ufaff\uff00-\uffef\u3040-\u30ff\uac00-\ud7af]/;
  function webPaneEchoConfirmed(sentText, beforeScreen, currentScreen, agentWorking) {
    if (!sentText || !currentScreen) return false;
    var norm = function (s) { return String(s || '').replace(/\s+/g, ' ').trim(); };
    var rawLines = String(sentText).replace(/\r\n?/g, '\n').split('\n').map(norm).filter(Boolean);
    var first = rawLines[0] || '';
    if (first.length < 4) return false;
    var needle = first.slice(0, Math.min(first.length, WEB_WIDE_CHAR.test(first) ? 12 : 16));
    var sentLines = rawLines.map(function (l) { return l.slice(0, Math.min(l.length, 24)); });
    var strip = function (s) { return String(s || '').replace(WEB_ANSI_OSC, '').replace(WEB_ANSI_CSI, '').replace(/\r\n?/g, '\n').split('\n').map(norm); };
    var beforeLines = strip(beforeScreen || ''), currentLines = strip(currentScreen);
    var beforeCount = 0;
    beforeLines.forEach(function (l) { if (l.indexOf(needle) >= 0) beforeCount++; });
    var matches = [];
    currentLines.forEach(function (l, idx) { if (l.indexOf(needle) >= 0) matches.push(idx); });
    if (matches.length <= beforeCount) return false;
    var lastIdx = matches[matches.length - 1], outputAfter = 0;
    for (var i = lastIdx + 1; i < currentLines.length; i++) {
      var line = currentLines[i];
      if (!line || line.length < 2 || WEB_CHROME_LINE.test(line) || WEB_FOOTER_HINT.test(line)) continue;
      var stripped = line.replace(/^[❯›>$]\s*/, '');
      var isPromptLine = sentLines.some(function (s) { return s && (stripped.indexOf(s) === 0 || s.indexOf(stripped) === 0); });
      if (isPromptLine) continue;
      outputAfter++;
      if ((agentWorking && outputAfter >= 1) || outputAfter >= 2) return true;
    }
    return false;
  }
  var composerSyncHooks = [];
  function notifyComposerSync() {
    composerSyncHooks = composerSyncHooks.filter(function (fn) { return fn(); });
  }
  function reconcileUnconfirmedDraft(id, turns, screenText) {
    if (!id) return false;
    var ctx = composeData();
    if (!ctx || ctx.revoked || !ctx.drafts || !ctx.drafts[id]) return false;
    var d = ctx.drafts[id];
    if (!d.unconfirmed) return false;
    var u = d.unconfirmed;
    var confirmed = false;
    if (turns && Array.isArray(turns)) {
      confirmed = pendingPromptRecorded({text: u.payload, observed: u.observed, priorPending: u.priorPending}, turns);
    }
    if (!confirmed && screenText) {
      var live = byId(lastAgents, id);
      confirmed = webPaneEchoConfirmed(u.payload, u.beforeScreen, screenText, !!(live && live.status === 'working'));
    }
    if (!confirmed) return false;
    if (d.text === u.body) d.text = '';
    d.error = ''; d.recovery = null; d.lastAttempt = null; d.unconfirmed = null;
    d.info = T('Delivered', '已送达');
    d.version++; saveCompose(ctx);
    clearTimeout(d.infoTimer);
    d.infoTimer = setTimeout(function () { if (ctx.revoked) return; d.info = ''; d.version++; saveCompose(ctx); notifyComposerSync(); }, 4000);
    notifyComposerSync();
    return true;
  }
  function makeComposer(getId, echo, small, onAction, getMode) {
    echo = echo || function () {};
    getMode = typeof getMode === 'function' ? getMode : function () { return 'chat'; };
    var generation = 0, target = null, data = null, draft = null, localVersion = -1, appliedText = '', noteSignature = '', editor = null;
    var selectedSkills = [], selectedCommand = null, skillPrefix = '/', cachedCatalog = null, cachedCatalogPane = '', activeCommandsSheet = null;
    var inlineCatalogSeq = 0, inlineCatalogLoading = false, inlineCatalogPane = '', inlineCatalogError = '', inlineActiveIdx = 0, inlineDismissedValue = null, inlineItems = [];
    var inputMedia = window.matchMedia && window.matchMedia('(pointer: coarse)');
    var compact = !!(inputMedia && inputMedia.matches), expanded = !compact;
    var root = document.createElement('div'); root.className = 'composer' + (small ? ' composer-sm' : '');
    var keys = document.createElement('div'); keys.className = 'cx-keys'; keys.setAttribute('aria-label', T('Terminal keys and input tools', '终端按键与输入工具'));
    var terminalKeyboard = window.GtmuxTerminalKeys ? window.GtmuxTerminalKeys.create({zh: ZH, getId: getId, canInput: function () { return paneCanInput(getId()); }, request: api, send: postSend, echo: echo, onAction: onAction}) : null;
    var primaryKeys = el('div', 'cx-primary-keys');
    keys.appendChild(primaryKeys);
    if (terminalKeyboard) { primaryKeys.appendChild(terminalKeyboard.button); root.appendChild(terminalKeyboard.notice); }
    var attachments = document.createElement('div'); attachments.className = 'cx-attachments'; attachments.hidden = true;
    var skillChips = document.createElement('div'); skillChips.className = 'cx-skill-chips'; skillChips.hidden = true;
    var slashHintBar = document.createElement('div'); slashHintBar.className = 'cx-slash-hint'; slashHintBar.hidden = true;
    var row = document.createElement('div'); row.className = 'cx-row';
    var file = document.createElement('input'), pickerContext = null; file.type = 'file'; file.multiple = true; file.hidden = true;
    var attach = iconButton('plus', T('Add attachment', '添加附件'), 'cx-attach');
    var defaultPlaceholder = T('Message or /…', '输入消息或 /…');
    var ta = document.createElement('textarea'); ta.className = 'cx-input'; ta.rows = 1; ta.placeholder = defaultPlaceholder; ta.setAttribute('aria-label', T('Message or command', '消息或命令')); ta.autocomplete = 'off'; ta.spellcheck = false;
    var expand = iconButton('expand', T('Expand editor', '展开编辑'), 'cx-expand');
    var send = iconButton('send', T('Send', '发送'), 'cx-send'); send.title = T('Send · ⌘/Ctrl+Enter', '发送 · ⌘/Ctrl+Enter');
    var keyboard = iconButton('keyboard', T('Show input', '展开输入框'), 'cx-keyboard'); primaryKeys.appendChild(keyboard);
    var commandsBtn = iconButton('slash', T('Commands & Skills', '命令与技能'), 'cx-commands'); commandsBtn.setAttribute('data-testid', 'cx-commands');
    var remoteKeys = [];
    [['Tab', 'Tab', 'Tab'], ['Up', null, T('Up arrow', '方向键上'), 'up'], ['Down', null, T('Down arrow', '方向键下'), 'down'], ['Enter', null, T('Return key', '回车键'), 'return'], ['BSpace', null, T('Backspace', '退格键'), 'backspace'], ['C-c', 'Ctrl C', 'Ctrl-C'], ['Escape', 'Esc', 'Esc']].forEach(function (k) {
      var b = document.createElement('button'); b.type = 'button'; b.className = 'cx-control' + (k[3] ? ' cx-symbol' : ''); b.dataset.key = k[0];
      if (k[3]) b.innerHTML = uiIcon(k[3]); else b.textContent = k[1]; b.title = k[2]; b.setAttribute('aria-label', k[2]);
      b.onclick = function (e) {
        e.stopPropagation(); sync(); if (!draft || draft.busy || terminalKeyboard && terminalKeyboard.blocked()) return; if (terminalKeyboard && ['Tab', 'Escape', 'C-c', 'Up', 'Down'].includes(k[0]) && terminalKeyboard.legacy(k[0])) return;
        var recipient = target, currentData = data, currentGeneration = generation;
        postSend(recipient, {key: k[0]}).then(function (r) {
          if (!valid(currentData, currentGeneration)) return;
          if (r.status === 401) { token = null; gate('expired'); return; }
          if (!r.ok) { failure(recipient, currentData, T('Key could not be sent.', '按键未能发送。')); return; }
          b.dataset.state = 'done'; clearTimeout(b.ackTimer); b.ackTimer = setTimeout(function () { delete b.dataset.state; }, 750);
        }, function () { if (valid(currentData, currentGeneration)) failure(recipient, currentData, T('Key could not be sent.', '按键未能发送。')); });
      };
      (k[0] === 'C-c' || k[0] === 'Escape' ? keys : primaryKeys).appendChild(b);
      remoteKeys.push(b);
    });
    var snippets = iconButton('snippets', T('Quick replies', '常用语'), 'cx-snippets'); var snippetsLabel = document.createElement('span'); snippetsLabel.textContent = T('Quick replies', '常用语'); snippets.appendChild(snippetsLabel); keys.appendChild(snippets);
    var history = iconButton('history', T('Input history', '输入历史'), 'cx-history'); keys.appendChild(history);
    var desktopTools = document.createElement('div'); desktopTools.className = 'cx-desktop-tools'; desktopTools.setAttribute('aria-label', T('Input tools', '输入工具'));
    var desktopSnippets = iconButton('snippets', T('Quick replies', '常用语'), 'cx-desktop-snippets'); desktopSnippets.onclick = function (e) { e.stopPropagation(); snippets.click(); }; desktopTools.appendChild(desktopSnippets);
    var desktopHistory = iconButton('history', T('Input history', '输入历史'), 'cx-desktop-history'); desktopHistory.onclick = function (e) { e.stopPropagation(); history.click(); }; desktopTools.appendChild(desktopHistory);
    var desktopKeys = null;
    if (terminalKeyboard) {
      desktopKeys = iconButton('terminal', T('Terminal keys', '终端按键'), 'cx-desktop-keys');
      desktopKeys.onclick = function (e) { e.stopPropagation(); terminalKeyboard.open(); };
      desktopTools.appendChild(desktopKeys);
    }
    var note = document.createElement('div'); note.className = 'cx-note'; note.hidden = true; note.setAttribute('role', 'status'); note.setAttribute('aria-live', 'polite');
    row.appendChild(attach); row.appendChild(commandsBtn); row.appendChild(file); row.appendChild(ta); row.appendChild(desktopTools); row.appendChild(expand); row.appendChild(send);
    root.appendChild(keys); root.appendChild(attachments); root.appendChild(skillChips); root.appendChild(slashHintBar); root.appendChild(row); root.appendChild(note);
    function iconButton(icon, label, cls) { var b = document.createElement('button'); b.type = 'button'; b.className = cls; b.innerHTML = uiIcon(icon); b.title = label; b.setAttribute('aria-label', label); return b; }
    function valid(context, version) { return !context.revoked && context.credential === token && generation === version; }
    function changed(d, context) { d.version++; saveCompose(context || data); }
    function remember() { if (!draft || data.revoked) return; if (draft.text !== ta.value) draft.lastAttempt = null; draft.text = ta.value; appliedText = ta.value; changed(draft); localVersion = draft.version; }
    function sync(visible) {
      if (terminalKeyboard) terminalKeyboard.sync(!!(visible !== false && root.isConnected && paneCanInput(getId())));
      var next = getId(), context = composeData();
      if (data && draft && !data.revoked && ta.value !== appliedText) remember();
      if (next !== target || context !== data) {
        data = context; target = next; draft = composeDraft(data, next || 'default'); localVersion = -1; noteSignature = '';
        selectedSkills = []; selectedCommand = null; skillPrefix = '/'; cachedCatalog = null; cachedCatalogPane = '';
        inlineCatalogSeq++; inlineCatalogLoading = false; inlineCatalogPane = ''; inlineCatalogError = ''; inlineActiveIdx = 0; inlineDismissedValue = null; inlineItems = [];
        if (activeCommandsSheet) { var prevSheet = activeCommandsSheet; activeCommandsSheet = null; prevSheet.restoreFocus = false; prevSheet.close(); }
        renderSkillChips();
      }
      if (draft.version !== localVersion) { ta.value = draft.text; appliedText = ta.value; localVersion = draft.version; renderAttachments(); }
      updateSlashHint();
      update(); grow();
    }
    function shouldStageCommand(cmd) {
      var explicitArgs = typeof cmd.arguments === 'string' && cmd.arguments.trim();
      if (cmd.requires_confirm || explicitArgs) return false;
      return !!(cmd.input_hint || cmd.input_hint_zh || cmd.kind === 'custom');
    }
    function renderSkillChips() {
      skillChips.innerHTML = '';
      skillChips.hidden = !selectedCommand && !selectedSkills.length;
      if (!selectedCommand && !selectedSkills.length) {
        ta.placeholder = defaultPlaceholder;
        return;
      }
      if (selectedCommand) {
        var cmdKey = selectedCommand.action || selectedCommand.slash.replace(/^\//, '');
        var cmdChip = document.createElement('span'); cmdChip.className = 'cx-skill-chip cx-command-chip'; cmdChip.setAttribute('data-testid', 'command-chip-' + cmdKey);
        var cmdLabel = document.createElement('span'); cmdLabel.className = 'cx-skill-chip-label'; cmdLabel.textContent = selectedCommand.slash;
        var cmdRm = document.createElement('button'); cmdRm.type = 'button'; cmdRm.className = 'cx-skill-chip-remove'; cmdRm.innerHTML = uiIcon('close'); cmdRm.setAttribute('data-testid', 'command-chip-remove-' + cmdKey); cmdRm.setAttribute('aria-label', T('Remove command: ', '移除命令：') + selectedCommand.slash);
        cmdRm.onclick = function (e) {
          e.stopPropagation();
          selectedCommand = null;
          renderSkillChips(); update();
        };
        cmdChip.appendChild(cmdLabel); cmdChip.appendChild(cmdRm); skillChips.appendChild(cmdChip);
        ta.placeholder = (ZH ? (selectedCommand.input_hint_zh || selectedCommand.input_hint) : selectedCommand.input_hint) || T('Optional arguments or prompt…', '可选：输入参数或说明…');
        return;
      }
      var lastHint = '';
      selectedSkills.forEach(function (sk) {
        if (sk.hint) lastHint = sk.hint;
        var chip = document.createElement('span'); chip.className = 'cx-skill-chip'; chip.setAttribute('data-slug', sk.slug);
        var label = document.createElement('span'); label.className = 'cx-skill-chip-label'; label.textContent = (skillPrefix || '/') + sk.slug;
        var rm = document.createElement('button'); rm.type = 'button'; rm.className = 'cx-skill-chip-remove'; rm.innerHTML = uiIcon('close'); rm.setAttribute('aria-label', T('Remove skill: ', '移除技能：') + sk.slug);
        rm.onclick = function (e) {
          e.stopPropagation();
          selectedSkills = selectedSkills.filter(function (x) { return x.slug !== sk.slug; });
          renderSkillChips(); update();
        };
        chip.appendChild(label); chip.appendChild(rm); skillChips.appendChild(chip);
      });
      ta.placeholder = lastHint || T('Describe the task for the selected skill(s)…', '输入要交给技能执行的任务说明…');
    }
    function parseInlineSlashTrigger(raw, ignoreStaged) {
      if (!ignoreStaged && selectedCommand) return null;
      if (typeof raw !== 'string' || !raw || /[\r\n]/.test(raw)) return null;
      var trimmed = raw.trim();
      var slashMatch = /^\/([A-Za-z0-9._:-]*)$/.exec(trimmed);
      if (slashMatch) return {mode: 'slash', query: slashMatch[1].toLowerCase(), raw: trimmed};
      var skillMatch = /^\$([A-Za-z0-9._:-]*)$/.exec(trimmed);
      if (skillMatch) return {mode: 'skills', query: skillMatch[1].toLowerCase(), raw: trimmed};
      return null;
    }
    function clearTriggerTextIfActive() {
      if (parseInlineSlashTrigger(ta.value, true)) {
        ta.value = ''; appliedText = '';
        if (draft) { draft.text = ''; changed(draft); localVersion = draft.version; }
      }
    }
    function filterInlineSlashItems(catalog, trigger, limit) {
      var maxItems = limit || 8;
      var effective = catalog || {commands: [], skills: [], skill_prefix: '/'};
      var pref = effective.skill_prefix || '/';
      var q = trigger.query || '';
      var matched = [];
      if (trigger.mode === 'slash') {
        var cmdPrefix = [], cmdSub = [];
        (effective.commands || []).forEach(function (cmd) {
          var slug = (cmd.slash || '').replace(/^\//, '').toLowerCase();
          var hay = ((cmd.slash || '') + ' ' + (cmd.title || '') + ' ' + (cmd.title_zh || '') + ' ' + (cmd.description || '') + ' ' + (cmd.description_zh || '')).toLowerCase();
          if (!q || slug.indexOf(q) === 0) cmdPrefix.push({type: 'command', cmd: cmd});
          else if (hay.indexOf(q) !== -1) cmdSub.push({type: 'command', cmd: cmd});
        });
        matched = matched.concat(cmdPrefix, cmdSub);
      }
      var skPrefix = [], skSub = [];
      (effective.skills || []).forEach(function (sk) {
        var slug = (sk.slug || '').toLowerCase();
        var hay = (slug + ' ' + (sk.name || '') + ' ' + (sk.description || '')).toLowerCase();
        if (!q || slug.indexOf(q) === 0) skPrefix.push({type: 'skill', skill: sk, prefix: pref});
        else if (hay.indexOf(q) !== -1) skSub.push({type: 'skill', skill: sk, prefix: pref});
      });
      matched = matched.concat(skPrefix, skSub);
      return {items: matched.slice(0, maxItems), totalMatches: matched.length};
    }
    function applyInlineItem(entry) {
      if (!entry) return;
      if (entry.type === 'command') {
        var cmd = entry.cmd;
        if (shouldStageCommand(cmd)) {
          selectedSkills = [];
          selectedCommand = cmd;
          clearTriggerTextIfActive();
          inlineDismissedValue = null;
          renderSkillChips(); updateSlashHint(); update(); focusInput();
          return;
        }
        if (cmd.requires_confirm) {
          confirmCommandDialog(cmd, function () {
            clearTriggerTextIfActive();
            inlineDismissedValue = null;
            updateSlashHint();
            executeStructuredCommand(cmd);
          });
          return;
        }
        clearTriggerTextIfActive();
        inlineDismissedValue = null;
        updateSlashHint();
        executeStructuredCommand(cmd);
        return;
      }
      var sk = entry.skill;
      skillPrefix = entry.prefix || '/';
      selectedCommand = null;
      if (!selectedSkills.some(function (x) { return x.slug === sk.slug; })) {
        selectedSkills.push({slug: sk.slug, name: sk.name || sk.slug, hint: sk.argument_hint || ''});
      }
      clearTriggerTextIfActive();
      inlineDismissedValue = null;
      renderSkillChips(); updateSlashHint(); update(); focusInput();
    }
    function ensureInlineCatalog(force) {
      var recipient = target, context = data, currentGeneration = generation;
      if (!recipient) return;
      if (!force && cachedCatalogPane === recipient && cachedCatalog) return;
      if (!force && inlineCatalogLoading && inlineCatalogPane === recipient) return;
      var seq = ++inlineCatalogSeq;
      inlineCatalogLoading = true;
      inlineCatalogPane = recipient;
      inlineCatalogError = '';
      api('/api/pane/commands?id=' + encodeURIComponent(recipient)).then(function (r) {
        if (!valid(context, currentGeneration) || recipient !== target || seq !== inlineCatalogSeq) return;
        if (r && r.status === 401) { token = null; gate('expired'); return; }
        if (!r || !r.ok) {
          inlineCatalogLoading = false;
          inlineCatalogError = T('Could not load commands.', '命令目录加载失败。');
          updateSlashHint();
          return;
        }
        return r.json().then(function (j) {
          if (!valid(context, currentGeneration) || recipient !== target || seq !== inlineCatalogSeq) return;
          inlineCatalogLoading = false;
          inlineCatalogError = '';
          cachedCatalog = j || {commands: [], skills: [], skill_prefix: '/'};
          cachedCatalogPane = recipient;
          skillPrefix = cachedCatalog.skill_prefix || '/';
          updateSlashHint();
        }, function () {
          if (!valid(context, currentGeneration) || recipient !== target || seq !== inlineCatalogSeq) return;
          inlineCatalogLoading = false;
          inlineCatalogError = T('Could not load commands.', '命令目录加载失败。');
          updateSlashHint();
        });
      }, function () {
        if (!valid(context, currentGeneration) || recipient !== target || seq !== inlineCatalogSeq) return;
        inlineCatalogLoading = false;
        inlineCatalogError = T('Could not load commands.', '命令目录加载失败。');
        updateSlashHint();
      });
    }
    function syncInlineActiveClass() {
      var nodes = slashHintBar.querySelectorAll ? slashHintBar.querySelectorAll('.cx-slash-item') : [];
      for (var i = 0; i < nodes.length; i++) {
        var active = i === inlineActiveIdx;
        nodes[i].classList.toggle('is-active', active);
        nodes[i].setAttribute('aria-selected', String(active));
        if (active && nodes[i].scrollIntoView) nodes[i].scrollIntoView({block: 'nearest'});
      }
    }
    function updateSlashHint() {
      var trigger = parseInlineSlashTrigger(ta.value, false);
      slashHintBar.innerHTML = '';
      if (!trigger || editor || activeCommandsSheet || (draft && draft.busy) || inlineDismissedValue === ta.value) {
        slashHintBar.hidden = true;
        inlineItems = [];
        inlineActiveIdx = 0;
        return;
      }
      var catalog = cachedCatalogPane === target ? cachedCatalog : null;
      if (!catalog && !inlineCatalogLoading && !inlineCatalogError) {
        ensureInlineCatalog(false);
      }
      var popover = document.createElement('div'); popover.className = 'cx-slash-popover'; popover.setAttribute('data-testid', 'composer-slash-popover');
      var listEl = document.createElement('div'); listEl.className = 'cx-slash-list'; listEl.setAttribute('role', 'listbox');
      var totalMatches = 0;
      if (!catalog && inlineCatalogLoading) {
        inlineItems = [];
        inlineActiveIdx = 0;
        listEl.appendChild(el('div', 'cx-slash-status', T('Loading commands & skills…', '正在加载命令与技能…')));
      } else if (!catalog && inlineCatalogError) {
        inlineItems = [];
        inlineActiveIdx = 0;
        var errRow = document.createElement('div'); errRow.className = 'cx-slash-status';
        errRow.appendChild(el('span', '', inlineCatalogError));
        var retry = el('button', 'cx-slash-hint-btn', T('Retry', '重试'));
        retry.type = 'button'; retry.setAttribute('data-testid', 'inline-slash-retry');
        retry.onmousedown = function (e) { e.preventDefault(); };
        retry.onclick = function (e) { e.stopPropagation(); ensureInlineCatalog(true); updateSlashHint(); };
        errRow.appendChild(retry);
        listEl.appendChild(errRow);
      } else {
        var filtered = filterInlineSlashItems(catalog, trigger, 8);
        inlineItems = filtered.items;
        totalMatches = filtered.totalMatches;
        if (inlineActiveIdx >= inlineItems.length) inlineActiveIdx = 0;
        if (inlineActiveIdx < 0) inlineActiveIdx = 0;
        if (!inlineItems.length) {
          listEl.appendChild(el('div', 'cx-slash-status', T('No matching commands — press Enter to send directly', '没有匹配项，可直接按回车发送')));
        } else {
          inlineItems.forEach(function (entry, idx) {
            var item = document.createElement('button'); item.type = 'button';
            var isCmd = entry.type === 'command';
            var danger = isCmd && entry.cmd.requires_confirm;
            item.className = 'cx-slash-item' + (idx === inlineActiveIdx ? ' is-active' : '') + (danger ? ' is-danger' : '');
            item.setAttribute('role', 'option');
            item.setAttribute('aria-selected', String(idx === inlineActiveIdx));
            if (isCmd) {
              var cmdKey = entry.cmd.action || entry.cmd.slash.replace(/^\//, '');
              item.setAttribute('data-testid', 'inline-cmd-' + cmdKey);
              item.appendChild(el('span', 'cx-slash-slug', entry.cmd.slash));
              if (entry.cmd.interactive_tui) item.appendChild(el('span', 'cx-slash-badge', 'TUI'));
              else if (entry.cmd.source === 'project') item.appendChild(el('span', 'cx-slash-badge', T('Project', '项目')));
              var cmdLabel = ZH ? (entry.cmd.title_zh || entry.cmd.title || entry.cmd.description_zh || entry.cmd.description) : (entry.cmd.title || entry.cmd.description);
              if (cmdLabel) item.appendChild(el('span', 'cx-slash-desc', cmdLabel));
            } else {
              item.setAttribute('data-testid', 'inline-skill-' + entry.skill.slug);
              item.appendChild(el('span', 'cx-slash-slug', (entry.prefix || '/') + entry.skill.slug));
              item.appendChild(el('span', 'cx-slash-badge', T('Skill', '技能')));
              var skLabel = entry.skill.description || entry.skill.name || '';
              if (skLabel) item.appendChild(el('span', 'cx-slash-desc', skLabel));
            }
            item.onmouseenter = function () { inlineActiveIdx = idx; syncInlineActiveClass(); };
            item.onmousedown = function (e) { e.preventDefault(); };
            item.onclick = function (e) { e.stopPropagation(); applyInlineItem(entry); };
            listEl.appendChild(item);
          });
        }
      }
      popover.appendChild(listEl);
      var foot = document.createElement('div'); foot.className = 'cx-slash-foot';
      foot.appendChild(el('span', 'cx-slash-kbd', T('↑↓ Navigate · Enter/Tab Apply · Esc Close', '↑↓ 选择 · Enter/Tab 应用 · Esc 关闭')));
      var btn = document.createElement('button'); btn.type = 'button'; btn.className = 'cx-slash-hint-btn';
      btn.setAttribute('data-testid', 'composer-slash-hint');
      var browseLabel = trigger.mode === 'skills'
        ? T('Browse all skills →', '查看全部技能 →')
        : T('Browse all commands & skills →', '查看全部命令与技能 →');
      if (totalMatches > inlineItems.length) {
        browseLabel = trigger.mode === 'skills'
          ? T('Browse all skills (' + totalMatches + ') →', '查看全部技能（' + totalMatches + '）→')
          : T('Browse all (' + totalMatches + ') →', '查看全部（' + totalMatches + '）→');
      }
      btn.textContent = browseLabel;
      btn.onmousedown = function (e) { e.preventDefault(); };
      btn.onclick = function (e) {
        e.stopPropagation();
        openCommandsPalette(trigger.mode === 'skills' ? 'skills' : 'commands', trigger.query ? (trigger.mode === 'skills' ? trigger.query : '/' + trigger.query) : '');
      };
      foot.appendChild(btn);
      popover.appendChild(foot);
      slashHintBar.appendChild(popover);
      slashHintBar.hidden = false;
    }
    function grow() { if (editor) return; ta.style.height = 'auto'; ta.style.height = Math.min(132, Math.max(40, ta.scrollHeight)) + 'px'; }
    function update() {
      var busy = !!(draft && draft.busy), canSend = !!(draft && (ta.value.trim() || draft.files.length || selectedSkills.length || selectedCommand));
      row.hidden = !expanded && !editor; keyboard.setAttribute('aria-expanded', String(expanded)); keyboard.title = expanded ? T('Hide input', '收起输入框') : T('Show input', '展开输入框'); keyboard.setAttribute('aria-label', keyboard.title);
      attach.disabled = expand.disabled = busy; ta.readOnly = busy; send.disabled = busy || !canSend; commandsBtn.disabled = snippets.disabled = history.disabled = desktopSnippets.disabled = desktopHistory.disabled = busy; if (desktopKeys) desktopKeys.disabled = busy; remoteKeys.forEach(function (b) { b.disabled = busy; });
      if (send.dataset.busy !== String(busy)) {
        send.dataset.busy = String(busy); send.innerHTML = '';
        if (busy) { var loading = brandLoaderEl(null); loading.classList.add('brandload-compact'); send.appendChild(loading); }
        else send.innerHTML = uiIcon('send');
      }
      send.setAttribute('aria-busy', String(busy)); send.setAttribute('aria-label', busy ? T('Sending', '发送中') : T('Send', '发送'));
      send.classList.toggle('sending', busy); send.classList.toggle('ready', canSend && !busy);
      ta.setAttribute('enterkeyhint', lsGet('gtmux.returnSends', '0') === '1' ? 'send' : 'enter');
      var message = draft && (draft.error || draft.info) || '', signature = message + (draft && draft.recovery ? ':recover' : '') + (draft && draft.unconfirmed ? ':unconfirmed' : '');
      if (signature !== noteSignature) {
        noteSignature = signature; note.textContent = message; note.hidden = !message; note.className = 'cx-note' + (draft && !draft.error ? ' info' : '');
        if (draft && draft.recovery) { var restore = document.createElement('button'); restore.type = 'button'; restore.className = 'cx-recover'; restore.textContent = T('Recover previous input', '恢复上次输入'); restore.onclick = function () { var recovery = draft.recovery; draft.text = [ta.value, recovery.text].filter(Boolean).join('\n'); draft.files = draft.files.concat(recovery.files); draft.recovery = null; changed(draft); sync(); }; note.appendChild(restore); }
        if (draft && draft.unconfirmed) {
          var dismiss = document.createElement('button'); dismiss.type = 'button'; dismiss.className = 'cx-dismiss';
          dismiss.textContent = T('Dismiss', '关闭');
          dismiss.setAttribute('aria-label', T('Mark sent and dismiss', '已送达，关闭提示'));
          dismiss.onclick = function (e) {
            e.stopPropagation();
            if (!draft) return;
            var u = draft.unconfirmed;
            if (u && draft.text === u.body && ta.value === u.body) { draft.text = ''; ta.value = ''; appliedText = ''; }
            draft.error = ''; draft.recovery = null; draft.lastAttempt = null; draft.unconfirmed = null;
            changed(draft); sync();
          };
          note.appendChild(dismiss);
        }
      }
      if (editor && editor.sendButton) editor.sendButton.disabled = send.disabled;
    }
    function focusInput() { expanded = true; update(); ta.focus(); }
    keyboard.onclick = function () { expanded = !expanded; update(); if (expanded) ta.focus(); else ta.blur(); };
    ta.addEventListener('input', function () { inlineDismissedValue = null; inlineActiveIdx = 0; remember(); if (draft) { draft.error = ''; draft.info = ''; draft.unconfirmed = null; } updateSlashHint(); grow(); update(); });
    ta.addEventListener('keydown', function (e) {
      if (!editor && !slashHintBar.hidden && !e.isComposing && e.keyCode !== 229) {
        if (e.key === 'Escape') {
          inlineDismissedValue = ta.value;
          updateSlashHint();
          e.preventDefault();
          e.stopPropagation();
          return;
        }
        if (inlineItems.length > 0) {
          if (e.key === 'ArrowDown') {
            inlineActiveIdx = (inlineActiveIdx + 1) % inlineItems.length;
            syncInlineActiveClass();
            e.preventDefault();
            e.stopPropagation();
            return;
          }
          if (e.key === 'ArrowUp') {
            inlineActiveIdx = (inlineActiveIdx - 1 + inlineItems.length) % inlineItems.length;
            syncInlineActiveClass();
            e.preventDefault();
            e.stopPropagation();
            return;
          }
          if (e.key === 'Tab' || (e.key === 'Enter' && !e.repeat && !e.shiftKey && !e.metaKey && !e.ctrlKey && !e.altKey)) {
            e.preventDefault();
            e.stopPropagation();
            applyInlineItem(inlineItems[inlineActiveIdx]);
            return;
          }
        }
      }
      if (e.key === 'Enter' && !e.isComposing && e.keyCode !== 229 && !e.repeat && ((e.metaKey || e.ctrlKey) || (!editor && lsGet('gtmux.returnSends', '0') === '1' && !e.shiftKey && !e.altKey))) { e.preventDefault(); submit(); }
      e.stopPropagation();
    });
    ta.addEventListener('paste', function (e) { var files = e.clipboardData && Array.from(e.clipboardData.files || []); if (files && files.length) { e.preventDefault(); stage(files, true); } });
    root.addEventListener('dragover', function (e) { if (e.dataTransfer && Array.from(e.dataTransfer.types).indexOf('Files') !== -1) { e.preventDefault(); root.classList.add('dragging-file'); } });
    root.addEventListener('dragleave', function () { root.classList.remove('dragging-file'); });
    root.addEventListener('drop', function (e) { root.classList.remove('dragging-file'); if (e.dataTransfer && e.dataTransfer.files.length) { e.preventDefault(); stage(Array.from(e.dataTransfer.files), true); } });
    send.onclick = function (e) { e.stopPropagation(); submit(); };
    function failure(id, context, message, snapshot) {
      if (context.revoked) return; var d = composeDraft(context, id); d.busy = false; d.error = message; d.info = '';
      clearTimeout(d.infoTimer);
      if (id === target && ta.value !== appliedText) { d.text = ta.value; appliedText = ta.value; }
      if (snapshot) {
        if (!d.text && !d.files.length) { d.text = snapshot.text; d.files = snapshot.files; }
        else d.recovery = snapshot;
      }
      changed(d, context); if (context === data && id === target) sync();
    }
    function matchDirectCatalogCommand(recipientId, rawText) {
      var trimmed = String(rawText || '').trim();
      if (!trimmed || trimmed.charAt(0) !== '/' || /[\r\n]/.test(trimmed)) return null;
      var catalog = cachedCatalogPane === recipientId ? cachedCatalog : null;
      var cmds = catalog && Array.isArray(catalog.commands) ? catalog.commands : null;
      if (!cmds || !cmds.length) return null;
      var m = /^(\/[A-Za-z0-9][A-Za-z0-9._:-]*)(?:\s+(.*))?$/.exec(trimmed);
      if (!m) return null;
      var head = m[1].toLowerCase();
      var args = String(m[2] || '').trim();
      var found = cmds.find(function (c) { return c && typeof c.slash === 'string' && c.slash.toLowerCase() === head; });
      return found ? {cmd: found, args: args} : null;
    }
    async function submit() {
      if (terminalKeyboard && terminalKeyboard.blocked()) return;
      sync(); if (!draft || draft.busy || (!ta.value.trim() && !draft.files.length && !selectedSkills.length && !selectedCommand)) return;
      var recipient = target, context = data, currentGeneration = generation, d = draft, body = ta.value, staged = draft.files.slice(), scope = composeScope(recipient);
      var skillsSnapshot = selectedSkills.slice();
      var commandSnapshot = selectedCommand;
      var activeMode = getMode();
      var inChatMode = !activeMode || activeMode === 'chat';
      var directCatalogMatch = (!commandSnapshot && !skillsSnapshot.length && !staged.length && inChatMode)
        ? matchDirectCatalogCommand(recipient, body)
        : null;
      if (directCatalogMatch && directCatalogMatch.cmd.requires_confirm && !directCatalogMatch.args) {
        confirmCommandDialog(directCatalogMatch.cmd, function () {
          clearTriggerTextIfActive();
          d.text = ''; ta.value = ''; appliedText = ''; localVersion = -1;
          changed(d, context); updateSlashHint(); sync();
          executeStructuredCommand(directCatalogMatch.cmd);
        });
        return;
      }
      if (directCatalogMatch) {
        commandSnapshot = directCatalogMatch.cmd;
      }
      var beforeScreen = isFocusPaneActive(recipient) ? lastRaw : '';
      clearTimeout(d.infoTimer); d.text = body; d.busy = true; d.error = ''; d.info = ''; d.unconfirmed = null;
      staged.forEach(function (a) { if (!a.path) { a.phase = 'queued'; a.progress = null; } }); renderAttachments(); update();
      try {
        for (var i = 0; i < staged.length; i++) {
          if (!valid(context, currentGeneration)) return;
          if (!staged[i].path) { staged[i].path = await uploadAttachment(staged[i], context, function () { if (recipient === target && context === data) renderAttachments(); }, recipient); }
        }
      } catch (error) { if (valid(context, currentGeneration)) failure(recipient, context, error.message || T('Upload failed. Send again to retry.', '上传失败，可再次发送重试。')); return; }
      if (!valid(context, currentGeneration)) return;
      var payload = [body.trim() ? body : '', staged.map(function (a) { return a.path; }).join('\n')].filter(Boolean).join('\n');
      var commandArgs = directCatalogMatch ? directCatalogMatch.args : payload;
      var attemptKey = (commandSnapshot ? (commandSnapshot.slash || commandSnapshot.action || '') : skillsSnapshot.map(function (s) { return s.slug; }).join(',')) + '\x00' + (commandSnapshot ? commandArgs : payload);
      var attempt = d.lastAttempt && d.lastAttempt.payload === attemptKey ? d.lastAttempt : {payload: attemptKey, id: newSendId()}; d.lastAttempt = attempt;
      var isStructuredCmd = !!commandSnapshot;
      var cmdDisplay = isStructuredCmd ? formatWebCommandDisplay(commandSnapshot, commandArgs) : '';
      var cmdInteractive = isStructuredCmd && isInteractiveSlashCommand(commandSnapshot, commandArgs);
      var pending = isStructuredCmd ? null : beginPendingPrompt(recipient, payload, attempt.id);
      if (isStructuredCmd && cmdDisplay) {
        recordCommandReceipt(recipient, {id: attempt.id, command: cmdDisplay, status: 'running', at: Date.now(), interactive: cmdInteractive, priorPersisted: countWebPersistedCommandTurns(recipient, cmdDisplay)});
      }
      d.text = ''; d.files = []; selectedSkills = []; selectedCommand = null; changed(d, context); if (recipient === target && context === data) { ta.value = ''; appliedText = ''; localVersion = -1; renderSkillChips(); updateSlashHint(); sync(); }
      function settleAccepted(responseText, responseDelivery) {
        d.busy = false; d.lastAttempt = null; d.unconfirmed = null;
        var promotedServerCmd = (!isStructuredCmd && inChatMode && responseDelivery && typeof responseDelivery.command === 'string' && responseDelivery.command.trim())
          ? responseDelivery.command.trim()
          : '';
        if (promotedServerCmd) {
          if (pending) finishPendingPrompt(recipient, pending, false);
          var promotedInteractive = isInteractiveSlashCommand({slash: promotedServerCmd});
          var promotedOut = (responseDelivery && typeof responseDelivery.output === 'string' && responseDelivery.output.trim())
            ? responseDelivery.output.trim()
            : '';
          recordCommandReceipt(recipient, {
            id: attempt.id,
            command: promotedServerCmd,
            output: promotedOut,
            status: 'done',
            at: Date.now(),
            completedAt: Date.now(),
            interactive: promotedInteractive,
            priorPersisted: countWebPersistedCommandTurns(recipient, promotedServerCmd),
          });
          if (promotedInteractive) openChatLiveForPane(recipient);
        } else {
          if (pending) finishPendingPrompt(recipient, pending, true);
        }
        if (isStructuredCmd && cmdDisplay) {
          var serverCmd = responseDelivery && typeof responseDelivery.command === 'string' && responseDelivery.command.trim() ? responseDelivery.command.trim() : '';
          var resolvedCmd = serverCmd || cmdDisplay;
          var cmdOut = (responseDelivery && typeof responseDelivery.output === 'string' && responseDelivery.output.trim())
            ? responseDelivery.output.trim()
            : (!serverCmd && beforeScreen ? extractWebCommandOutput(beforeScreen, typeof responseText === 'string' ? responseText : '', resolvedCmd) : '');
          updateCommandReceipt(recipient, attempt.id, {command: resolvedCmd, output: cmdOut, status: 'done', error: ''});
          if (cmdInteractive) openChatLiveForPane(recipient);
        }
        if (body.trim()) { context.history[scope] = [body].concat((context.history[scope] || []).filter(function (s) { return s !== body; })).slice(0, 50); context.recent = [body].concat(context.recent.filter(function (s) { return s !== body; })).slice(0, 30); }
        staged.forEach(function (a) { release(a, context); });
        var live = byId(lastAgents, recipient);
        d.info = live && live.status === 'working' ? T('Sent to terminal. The agent is working.', '已发送到终端，当前会话正在工作。') : T('Sent', '已发送'); changed(d, context);
        d.infoTimer = setTimeout(function () { if (context.revoked) return; d.info = ''; changed(d, context); if (recipient === target && context === data) sync(); }, 6000);
        if (recipient === target && context === data) { if (editor) editor.close(); if (compact) { expanded = false; ta.blur(); } sync(); }
        if (typeof responseText === 'string' && recipient === getId()) echo(responseText);
      }
      async function handleUnconfirmedOutcome(message, awaitProbe) {
        if (awaitProbe) {
          var check = await checkSendStatus(recipient, attempt.id);
          if (!valid(context, currentGeneration)) return;
          if (check && check.confirmed) { settleAccepted(); return; }
        }
        if (pending) finishPendingPrompt(recipient, pending, false);
        if (isStructuredCmd && cmdDisplay) updateCommandReceipt(recipient, attempt.id, {status: 'failed', error: message});
        if (recipient === target && context === data) {
          if (commandSnapshot) { selectedCommand = commandSnapshot; renderSkillChips(); }
          else if (skillsSnapshot.length) { selectedSkills = skillsSnapshot; renderSkillChips(); }
        }
        var marker = {id: attempt.id, body: body, payload: payload, observed: pending ? pending.observed : new Map(), priorPending: pending ? pending.priorPending : 0, beforeScreen: beforeScreen};
        d.unconfirmed = marker;
        failure(recipient, context, message, {text: body, files: staged});
        if (!awaitProbe) {
          checkSendStatus(recipient, attempt.id).then(function (check) {
            if (!valid(context, currentGeneration) || !check || !check.confirmed) return;
            if (d.unconfirmed !== marker) return;
            if (d.text === marker.body) d.text = '';
            d.error = ''; d.recovery = null; d.lastAttempt = null; d.unconfirmed = null;
            if (isStructuredCmd && cmdDisplay) updateCommandReceipt(recipient, attempt.id, {status: 'done', error: ''});
            d.info = T('Delivered', '已送达');
            changed(d, context);
            clearTimeout(d.infoTimer);
            d.infoTimer = setTimeout(function () { if (context.revoked) return; d.info = ''; changed(d, context); notifyComposerSync(); }, 4000);
            notifyComposerSync();
          });
        }
      }
      try {
        var r;
        if (commandSnapshot) {
          r = await postCommand(recipient, {
            kind: commandSnapshot.kind || 'command',
            action: commandSnapshot.action || '',
            slash: commandSnapshot.slash || '',
            arguments: commandArgs,
            send_id: attempt.id,
          });
        } else if (skillsSnapshot.length > 0) {
          r = await postCommand(recipient, {
            kind: 'skill',
            skills: skillsSnapshot.map(function (s) { return s.slug; }),
            prompt: payload,
            send_id: attempt.id,
          });
        } else {
          var sendBody = {text: payload, enter: true, send_id: attempt.id};
          if (activeMode && activeMode !== 'chat') sendBody.mode = activeMode;
          r = await postSend(recipient, sendBody);
        }
        if (!valid(context, currentGeneration)) return;
        if (r.status === 401) { token = null; gate('expired'); return; }
        if (!r.ok) {
          var refusal = null;
          try { refusal = await r.json(); } catch (e) {}
          var message = sendFailureMessage(r.status, refusal);
          if (isUnconfirmedRefusal(refusal)) {
            await handleUnconfirmedOutcome(message, true);
            return;
          }
          if (pending) finishPendingPrompt(recipient, pending, false);
          if (isStructuredCmd && cmdDisplay) updateCommandReceipt(recipient, attempt.id, {status: 'failed', error: message});
          if (recipient === target && context === data) {
            if (commandSnapshot) { selectedCommand = commandSnapshot; renderSkillChips(); }
            else if (skillsSnapshot.length) { selectedSkills = skillsSnapshot; renderSkillChips(); }
          }
          failure(recipient, context, message, {text: body, files: staged}); if (r.status === 403) fetchShare(); return;
        }
        var responseText, responseDelivery;
        try {
          var response = await r.json();
          if (response && typeof response.text === 'string') responseText = response.text;
          if (response && response.delivery && typeof response.delivery === 'object') responseDelivery = response.delivery;
        } catch (e) {}
        if (!valid(context, currentGeneration)) return;
        settleAccepted(responseText, responseDelivery);
      } catch (e) { if (valid(context, currentGeneration)) { handleUnconfirmedOutcome(T('Delivery unconfirmed. Check the conversation before sending again.', '服务器未确认送达。请先检查会话，再决定是否重发。'), false); } }
    }
    async function executeStructuredCommand(cmd) {
      sync();
      if (!draft || draft.busy) return;
      var recipient = target, context = data, currentGeneration = generation, d = draft;
      var rawText = (ta.value || '').trim();
      var explicitArgs = typeof cmd.arguments === 'string' && cmd.arguments.trim() ? cmd.arguments.trim() : '';
      var isTriggerToken = !!parseInlineSlashTrigger(rawText, true);
      var composerArgs = rawText && !isTriggerToken ? rawText : '';
      var args = explicitArgs || (cmd.input_hint ? composerArgs : '');
      var cmdSendId = newSendId();
      var cmdDisplay = formatWebCommandDisplay(cmd, args);
      var cmdInteractive = isInteractiveSlashCommand(cmd, args);
      var beforeScreen = isFocusPaneActive(recipient) ? lastRaw : '';
      d.busy = true; d.error = ''; d.info = ''; update();
      if (cmdDisplay) {
        recordCommandReceipt(recipient, {id: cmdSendId, command: cmdDisplay, status: 'running', at: Date.now(), interactive: cmdInteractive, priorPersisted: countWebPersistedCommandTurns(recipient, cmdDisplay)});
      }
      try {
        var r = await postCommand(recipient, {
          kind: cmd.kind || 'command',
          action: cmd.action || '',
          slash: cmd.slash || '',
          arguments: args,
          send_id: cmdSendId,
        });
        if (!valid(context, currentGeneration)) return;
        if (r.status === 401) { token = null; gate('expired'); return; }
        if (!r.ok) {
          var refusal = null;
          try { refusal = await r.json(); } catch (e) {}
          var errMsg = sendFailureMessage(r.status, refusal);
          if (cmdDisplay) updateCommandReceipt(recipient, cmdSendId, {status: 'failed', error: errMsg});
          failure(recipient, context, errMsg);
          if (r.status === 403) fetchShare();
          return;
        }
        d.busy = false;
        if (isTriggerToken || (!explicitArgs && cmd.input_hint && composerArgs)) {
          d.text = ''; ta.value = ''; appliedText = ''; localVersion = -1;
        }
        d.info = T('Command sent: ', '已执行命令：') + (cmd.slash || cmd.action || '');
        changed(d, context);
        d.infoTimer = setTimeout(function () { if (context.revoked) return; d.info = ''; changed(d, context); if (recipient === target && context === data) sync(); }, 5000);
        updateSlashHint();
        if (recipient === target && context === data) sync();
        var cmdResponse = null;
        try { cmdResponse = await r.json(); } catch (e) {}
        if (valid(context, currentGeneration)) {
          var respText = cmdResponse && typeof cmdResponse.text === 'string' ? cmdResponse.text : '';
          var respDel = cmdResponse && cmdResponse.delivery && typeof cmdResponse.delivery === 'object' ? cmdResponse.delivery : null;
          if (cmdDisplay) {
            var serverCmd = respDel && typeof respDel.command === 'string' && respDel.command.trim() ? respDel.command.trim() : '';
            var resolvedCmd = serverCmd || cmdDisplay;
            var cmdOut = respDel && typeof respDel.output === 'string' && respDel.output.trim()
              ? respDel.output.trim()
              : (!serverCmd && beforeScreen ? extractWebCommandOutput(beforeScreen, respText, resolvedCmd) : '');
            updateCommandReceipt(recipient, cmdSendId, {command: resolvedCmd, output: cmdOut, status: 'done', error: ''});
            if (cmdInteractive) openChatLiveForPane(recipient);
          }
          if (recipient === getId() && respText) echo(respText);
        }
      } catch (e) {
        if (valid(context, currentGeneration)) {
          var failMsg = T('Command could not be delivered.', '命令未能送达。');
          if (cmdDisplay) updateCommandReceipt(recipient, cmdSendId, {status: 'failed', error: failMsg});
          failure(recipient, context, failMsg);
        }
      }
    }
    function confirmCommandDialog(cmd, onConfirm) {
      var dlg = browserDialog(T('Confirm command', '确认执行命令'));
      dlg.el.classList.add('cmd-confirm-dialog');
      var p = el('p', 'cmd-confirm-desc', T('Run ', '确定要执行 ') + cmd.slash + ' — ' + (ZH ? (cmd.description_zh || cmd.description) : cmd.description) + T('?', ' 吗？'));
      dlg.body.appendChild(p);
      dlg.foot.hidden = false;
      var cancel = el('button', 'dialog-secondary', T('Cancel', '取消')); cancel.type = 'button'; cancel.onclick = function () { dlg.close(); };
      var run = el('button', 'dialog-primary cmd-palette-danger', T('Run ', '执行 ') + cmd.slash); run.type = 'button'; run.setAttribute('data-testid', 'cmd-confirm-run');
      run.onclick = function () { dlg.close(); onConfirm(); };
      dlg.foot.appendChild(cancel); dlg.foot.appendChild(run);
    }
    function openCommandsPalette(initialTab, initialQuery) {
      sync();
      if (!draft || draft.busy) return;
      var recipient = target, context = data, currentGeneration = generation;
      var activeTab = initialTab === 'skills' ? 'skills' : 'commands';
      var query = initialQuery || '';
      if (activeCommandsSheet) { var existingSheet = activeCommandsSheet; activeCommandsSheet = null; existingSheet.restoreFocus = false; existingSheet.close(); }
      var sheet = browserDialog(T('Commands & Skills', '命令与技能'));
      activeCommandsSheet = sheet;
      var sheetClosed = false;
      sheet.onClose = function () { sheetClosed = true; if (activeCommandsSheet === sheet) activeCommandsSheet = null; updateSlashHint(); };
      sheet.el.classList.add('cmd-palette-dialog');
      var search = document.createElement('input'); search.type = 'search'; search.className = 'cmd-palette-search'; search.placeholder = T('Filter commands or skills…', '搜索命令或技能…'); search.value = query; search.setAttribute('data-testid', 'cmd-palette-search');
      var tabs = document.createElement('div'); tabs.className = 'cmd-palette-tabs'; tabs.setAttribute('role', 'tablist');
      var tabCmd = el('button', 'cmd-palette-tab', T('Commands', '命令')); tabCmd.type = 'button'; tabCmd.setAttribute('role', 'tab'); tabCmd.setAttribute('data-testid', 'cmd-tab-commands');
      var tabSkill = el('button', 'cmd-palette-tab', T('Skills', '技能')); tabSkill.type = 'button'; tabSkill.setAttribute('role', 'tab'); tabSkill.setAttribute('data-testid', 'cmd-tab-skills');
      tabs.appendChild(tabCmd); tabs.appendChild(tabSkill);
      var list = document.createElement('div'); list.className = 'cmd-palette-list';
      sheet.body.appendChild(search); sheet.body.appendChild(tabs); sheet.body.appendChild(list);

      var catalog = cachedCatalogPane === recipient ? cachedCatalog : null;
      var loading = !catalog;
      var loadError = '';
      var loadSeq = 0;
      var expanded = {};
      function needsDescToggle(text) {
        if (!text) return false;
        if (text.indexOf('\n') !== -1) return true;
        var weight = 0;
        for (var i = 0; i < text.length; i++) {
          weight += text.charCodeAt(i) > 0x2e7f ? 2 : 1;
          if (weight > 140) return true;
        }
        return false;
      }
      function appendDescAndToggle(card, item, descText, key, expandTestId) {
        if (!descText) return;
        var expandable = needsDescToggle(descText);
        var isExpanded = !!expanded[key];
        var descEl = el('div', 'cmd-palette-desc' + (expandable && !isExpanded ? ' is-clamped' : ''), descText);
        descEl.title = descText;
        item.appendChild(descEl);
        if (expandable) {
          var more = el('button', 'cmd-palette-more', '');
          more.appendChild(el('span', '', isExpanded ? T('Show less', '收起') : T('Show more', '展开全部')));
          var moreChev = el('span', 'cmd-palette-more-chev', '');
          moreChev.setAttribute('aria-hidden', 'true');
          moreChev.innerHTML = uiIcon('chevron');
          more.appendChild(moreChev);
          more.type = 'button';
          more.setAttribute('data-testid', expandTestId);
          more.setAttribute('aria-expanded', String(isExpanded));
          more.onclick = function (e) {
            if (e && e.stopPropagation) e.stopPropagation();
            expanded[key] = !expanded[key];
            draw();
          };
          card.appendChild(more);
        }
      }
      function draw() {
        var isCmds = activeTab === 'commands';
        tabCmd.setAttribute('aria-pressed', String(isCmds));
        tabCmd.setAttribute('aria-selected', String(isCmds));
        tabSkill.setAttribute('aria-pressed', String(!isCmds));
        tabSkill.setAttribute('aria-selected', String(!isCmds));
        list.innerHTML = '';
        if (loadError && !loading) {
          var errBox = document.createElement('div'); errBox.className = 'cmd-palette-error'; errBox.setAttribute('data-testid', 'cmd-palette-error');
          errBox.appendChild(el('span', 'cmd-palette-error-text', loadError));
          var retryBtn = el('button', 'cmd-palette-retry', T('Retry', '重试'));
          retryBtn.type = 'button'; retryBtn.setAttribute('data-testid', 'cmd-palette-retry');
          retryBtn.onclick = function () { fetchCommandsCatalog(); };
          errBox.appendChild(retryBtn);
          list.appendChild(errBox);
        }
        if (loading && !catalog) {
          list.appendChild(el('p', 'dialog-empty', T('Loading…', '加载中…')));
          return;
        }
        var effectiveCatalog = catalog || {commands: [], skills: [], skill_prefix: '/'};
        var rawQuery = (search.value || '').trim();
        var q = rawQuery.toLowerCase();
        if (activeTab === 'commands') {
          var token = q.split(/\s+/)[0];
          var cmds = (effectiveCatalog.commands || []).filter(function (c) {
            if (!q) return true;
            var hay = (c.slash + ' ' + c.title + ' ' + (c.title_zh || '') + ' ' + c.description + ' ' + (c.description_zh || '')).toLowerCase();
            return hay.indexOf(q) !== -1 || (token.charAt(0) === '/' && c.slash.toLowerCase().indexOf(token) !== -1);
          });
          var customMatch = /^(\/[A-Za-z0-9][A-Za-z0-9._:-]*)(?:\s+(.+))?$/.exec(rawQuery);
          var customSlash = null;
          if (customMatch && !/[\r\n]/.test(rawQuery)) {
            var cSlash = customMatch[1], cArgs = (customMatch[2] || '').trim(), cFull = cArgs ? (cSlash + ' ' + cArgs) : cSlash;
            var exact = (effectiveCatalog.commands || []).some(function (c) { return c.slash.toLowerCase() === cFull.toLowerCase(); });
            if (!exact) customSlash = {slash: cSlash, arguments: cArgs, full: cFull};
          }
          if (!cmds.length && !customSlash) {
            if (!loadError) list.appendChild(el('p', 'dialog-empty', T('No matching commands (type /command to run directly)', '没有匹配的命令（可输入 /命令 直接发送）')));
            return;
          }
          if (customSlash) {
            var customCard = document.createElement('div'); customCard.className = 'cmd-palette-card';
            var customItem = document.createElement('button'); customItem.type = 'button'; customItem.className = 'cmd-palette-item';
            customItem.setAttribute('data-testid', 'cmd-item-custom-run');
            var customHead = document.createElement('div'); customHead.className = 'cmd-palette-head';
            customHead.appendChild(el('span', 'cmd-palette-slug', customSlash.full));
            customHead.appendChild(el('span', 'cmd-palette-badge', T('Run', '直接执行')));
            customItem.appendChild(customHead);
            customItem.appendChild(el('div', 'cmd-palette-desc', T('Run "' + customSlash.full + '" in this session', '直接发送「' + customSlash.full + '」到当前会话')));
            customItem.onclick = function () {
              sheet.close();
              executeStructuredCommand({kind: 'command', slash: customSlash.slash, arguments: customSlash.arguments});
            };
            customCard.appendChild(customItem);
            list.appendChild(customCard);
          }
          cmds.forEach(function (cmd) {
            var cmdKey = cmd.action || cmd.slash.replace(/^\//, '');
            var card = document.createElement('div'); card.className = 'cmd-palette-card';
            var item = document.createElement('button'); item.type = 'button'; item.className = 'cmd-palette-item' + (cmd.requires_confirm ? ' is-danger' : '');
            item.setAttribute('data-testid', 'cmd-item-' + cmdKey);
            var head = document.createElement('div'); head.className = 'cmd-palette-head';
            head.appendChild(el('span', 'cmd-palette-slug', cmd.slash));
            head.appendChild(el('span', 'cmd-palette-title', ZH ? (cmd.title_zh || cmd.title) : cmd.title));
            if (cmd.interactive_tui) head.appendChild(el('span', 'cmd-palette-badge', 'TUI'));
            else if (cmd.source === 'project') head.appendChild(el('span', 'cmd-palette-badge', T('Project', '项目')));
            item.appendChild(head);
            item.onclick = function () {
              if (shouldStageCommand(cmd)) {
                selectedSkills = [];
                selectedCommand = cmd;
                clearTriggerTextIfActive();
                renderSkillChips(); updateSlashHint(); update();
                sheet.restoreFocus = false; sheet.close(); focusInput();
                return;
              }
              sheet.close();
              if (cmd.requires_confirm) confirmCommandDialog(cmd, function () { clearTriggerTextIfActive(); executeStructuredCommand(cmd); });
              else { clearTriggerTextIfActive(); executeStructuredCommand(cmd); }
            };
            card.appendChild(item);
            var descText = ZH ? (cmd.description_zh || cmd.description) : cmd.description;
            appendDescAndToggle(card, item, descText, 'cmd:' + cmd.id, 'cmd-expand-' + cmdKey);
            list.appendChild(card);
          });
        } else {
          var pref = effectiveCatalog.skill_prefix || '/';
          var skills = (effectiveCatalog.skills || []).filter(function (s) {
            if (!q) return true;
            return (s.slug + ' ' + s.name + ' ' + s.description).toLowerCase().indexOf(q) !== -1;
          });
          if (!skills.length) {
            if (!loadError) list.appendChild(el('p', 'dialog-empty', T('No matching skills found', '未发现匹配的技能')));
            return;
          }
          skills.forEach(function (sk) {
            var card = document.createElement('div'); card.className = 'cmd-palette-card';
            var item = document.createElement('button'); item.type = 'button'; item.className = 'cmd-palette-item';
            item.setAttribute('data-testid', 'skill-item-' + sk.slug);
            var head = document.createElement('div'); head.className = 'cmd-palette-head';
            head.appendChild(el('span', 'cmd-palette-slug', pref + sk.slug));
            head.appendChild(el('span', 'cmd-palette-badge', sk.source === 'project' ? T('Project', '项目') : T('User', '用户')));
            item.appendChild(head);
            item.onclick = function () {
              skillPrefix = pref;
              selectedCommand = null;
              if (!selectedSkills.some(function (x) { return x.slug === sk.slug; })) {
                selectedSkills.push({slug: sk.slug, name: sk.name || sk.slug, hint: sk.argument_hint || ''});
              }
              clearTriggerTextIfActive();
              renderSkillChips(); updateSlashHint(); update();
              sheet.restoreFocus = false; sheet.close(); focusInput();
            };
            card.appendChild(item);
            appendDescAndToggle(card, item, sk.description, 'skill:' + sk.slug, 'skill-expand-' + sk.slug);
            list.appendChild(card);
          });
        }
      }
      function fetchCommandsCatalog() {
        var seq = ++loadSeq;
        loading = true;
        loadError = '';
        draw();
        api('/api/pane/commands?id=' + encodeURIComponent(recipient)).then(function (r) {
          if (!valid(context, currentGeneration) || recipient !== target || sheetClosed || seq !== loadSeq) return;
          if (r && r.status === 401) { token = null; sheet.close(); gate('expired'); return; }
          if (!r || !r.ok) {
            loading = false;
            loadError = T('Could not load commands. Try again.', '命令目录加载失败，请重试。');
            draw();
            return;
          }
          return r.json().then(function (j) {
            if (!valid(context, currentGeneration) || recipient !== target || sheetClosed || seq !== loadSeq) return;
            loading = false;
            loadError = '';
            catalog = j || {commands: [], skills: [], skill_prefix: '/'};
            cachedCatalog = catalog; cachedCatalogPane = recipient;
            skillPrefix = catalog.skill_prefix || '/';
            draw();
          }, function () {
            if (!valid(context, currentGeneration) || recipient !== target || sheetClosed || seq !== loadSeq) return;
            loading = false;
            loadError = T('Could not load commands. Try again.', '命令目录加载失败，请重试。');
            draw();
          });
        }, function () {
          if (!valid(context, currentGeneration) || recipient !== target || sheetClosed || seq !== loadSeq) return;
          loading = false;
          loadError = T('Could not load commands. Try again.', '命令目录加载失败，请重试。');
          draw();
        });
      }
      tabCmd.onclick = function () { activeTab = 'commands'; draw(); };
      tabSkill.onclick = function () { activeTab = 'skills'; draw(); };
      search.oninput = draw;
      updateSlashHint();
      draw();
      search.focus();
      fetchCommandsCatalog();
    }
    commandsBtn.onclick = function (e) { e.stopPropagation(); openCommandsPalette('commands', ''); };
    function release(a, context) { if (a.url) { URL.revokeObjectURL(a.url); context.urls.delete(a.url); } }
    function renderAttachments() {
      attachments.textContent = ''; attachments.hidden = !draft || !draft.files.length;
      if (!draft) return;
      draft.files.forEach(function (a) {
        var item = document.createElement('div'); item.className = 'cx-attachment';
        var frame = document.createElement('div'); frame.className = 'cx-preview-wrap'; item.appendChild(frame);
        var preview = document.createElement('button'); preview.type = 'button'; preview.className = 'cx-preview'; preview.disabled = !!draft.busy;
        if (a.image) { var img = document.createElement('img'); img.src = a.url; img.alt = a.name; img.loading = 'lazy'; preview.appendChild(img); preview.title = T('Annotate image', '标注图片'); preview.onclick = function () { annotateImage(a, data, function () { changed(draft); renderAttachments(); }); }; }
        else { preview.innerHTML = uiIcon('file'); preview.disabled = true; }
        frame.appendChild(preview); var feedback = attachmentStatusEl(a); if (feedback) frame.appendChild(feedback);
        var name = document.createElement('span'); name.className = 'cx-file-name'; name.textContent = a.name; name.title = a.name;
        var remove = iconButton('close', T('Remove attachment: ', '移除附件：') + a.name, 'cx-remove-file'); remove.disabled = !!draft.busy;
        remove.onclick = function () { draft.files = draft.files.filter(function (x) { return x !== a; }); release(a, data); changed(draft); renderAttachments(); update(); }; item.appendChild(remove); item.appendChild(name); attachments.appendChild(item);
      });
    }
    function stage(files, edit) {
      sync(); if (draft.busy) return; draft.error = ''; draft.info = ''; var firstImage = null;
      files.forEach(function (f) {
        if (draft.files.length >= 20) { draft.error = T('Attach up to 20 files per message.', '每条消息最多可添加 20 个附件。'); return; }
        if (f.size > 30 * 1024 * 1024) { draft.error = T('File exceeds the 30 MB limit: ', '文件超过 30 MB：') + f.name; return; }
        var a = {id: ++composeAttachmentSeq, file: f, name: f.name || 'attachment', image: /^image\//.test(f.type), url: null, progress: null};
        if (a.image) { a.url = URL.createObjectURL(f); data.urls.add(a.url); if (!firstImage) firstImage = a; }
        draft.files.push(a);
      });
      expanded = true; changed(draft); renderAttachments(); update(); if (edit && files.length === 1 && firstImage) annotateImage(firstImage, data, function () { changed(draft); renderAttachments(); });
    }
    file.onchange = function () { if (!pickerContext || (valid(pickerContext.data, pickerContext.generation) && getId() === pickerContext.id)) stage(Array.from(file.files || []), file.accept === 'image/*'); file.value = ''; };
    attach.onclick = function () {
      sync(); if (draft.busy) return;
      var sheet = browserDialog(T('Add attachment', '添加附件')); sheet.body.classList.add('attachment-actions');
      [[T('Photos', '图片'), 'image', 'image/*'], [T('Files', '文件'), 'file', ''], [T('Camera', '拍照'), 'camera', 'image/*', true]].forEach(function (entry) {
        if (entry[3] && !compact) return;
        var b = iconButton(entry[1], entry[0], 'attachment-action'); var label = document.createElement('span'); label.textContent = entry[0]; b.appendChild(label);
        b.onclick = function () { pickerContext = {data: data, id: target, generation: generation}; sheet.close(); file.accept = entry[2]; if (entry[3]) file.setAttribute('capture', 'environment'); else file.removeAttribute('capture'); file.click(); }; sheet.body.appendChild(b);
      });
      var paste = iconButton('paste', T('Paste from clipboard', '从剪贴板粘贴'), 'attachment-action'); var label = document.createElement('span'); label.textContent = T('Paste', '粘贴'); paste.appendChild(label);
      paste.onclick = async function () {
        var pasteContext = data, pasteRecipient = target, pasteGeneration = generation;
        sheet.close();
        try {
          if (navigator.clipboard && navigator.clipboard.read) {
            var items = await navigator.clipboard.read(), picked = [];
            for (var item of items) { var type = item.types.find(function (t) { return /^image\//.test(t); }); if (type) picked.push(new File([await item.getType(type)], 'clipboard-' + Date.now() + '.png', {type: type})); }
            if (!valid(pasteContext, pasteGeneration) || getId() !== pasteRecipient) return;
            if (picked.length) { stage(picked, true); return; }
          }
          var text = navigator.clipboard && navigator.clipboard.readText ? await navigator.clipboard.readText() : '';
          if (!valid(pasteContext, pasteGeneration) || getId() !== pasteRecipient) return;
          if (!text) throw new Error('empty clipboard'); ta.value += text; remember(); grow(); focusInput();
        } catch (e) { if (valid(pasteContext, pasteGeneration) && getId() === pasteRecipient) { draft.error = T('Clipboard unavailable. Paste into the input or choose a file.', '无法读取剪贴板。请直接粘贴到输入框，或选择文件。'); update(); } }
      }; sheet.body.appendChild(paste);
    };
    expand.onclick = function () {
      if (editor || draft.busy) return; expanded = true; editor = browserDialog(T('Compose', '撰写')); editor.el.classList.add('compose-editor'); editor.body.appendChild(ta); editor.foot.hidden = false;
      updateSlashHint();
      var done = document.createElement('button'); done.type = 'button'; done.className = 'dialog-secondary'; done.textContent = T('Done', '收起'); done.onclick = function () { editor.close(); }; editor.foot.appendChild(done);
      var submitButton = document.createElement('button'); submitButton.type = 'button'; submitButton.className = 'dialog-primary'; submitButton.innerHTML = uiIcon('send') + T('Send', '发送'); submitButton.onclick = submit; editor.sendButton = submitButton; editor.foot.appendChild(submitButton);
      editor.onClose = function () { row.insertBefore(ta, desktopTools); editor = null; updateSlashHint(); update(); grow(); }; update(); ta.focus();
    };
    history.onclick = function () { recall(false); }; snippets.onclick = function () { recall(true); };
    function recall(savedPhrases) {
      sync(); var context = data, id = target, sheet = browserDialog(savedPhrases ? T('Quick replies', '常用语') : T('Input history', '输入历史'));
      function insert(value) { if (context.revoked || getId() !== id) { sheet.close(); return; } ta.value = ta.value ? ta.value + '\n' + value : value; remember(); grow(); sheet.restoreFocus = false; sheet.close(); focusInput(); }
      function draw() {
        sheet.body.textContent = '';
        var scope = composeScope(id), values = savedPhrases ? context.snippets : Array.from(new Set((context.history[scope] || []).concat(context.recent))).slice(0, 50);
        if (!values.length) { var empty = document.createElement('p'); empty.className = 'dialog-empty'; empty.textContent = savedPhrases ? T('No saved replies', '暂无常用语') : T('No input history', '暂无输入历史'); sheet.body.appendChild(empty); }
        values.forEach(function (value, index) {
          var row = document.createElement('div'); row.className = 'recall-row'; var pick = document.createElement('button'); pick.type = 'button'; pick.className = 'recall-text'; pick.textContent = value; pick.title = T('Insert into input', '插入输入框'); pick.onclick = function () { insert(value); }; row.appendChild(pick);
          if (savedPhrases) { var edit = iconButton('pen', T('Edit reply', '编辑常用语'), 'recall-action'); edit.onclick = function () { editPhrase(index); }; row.appendChild(edit); }
          var remove = iconButton('close', savedPhrases ? T('Delete reply', '删除常用语') : T('Delete history entry', '删除历史记录'), 'recall-action');
          remove.onclick = function () { if (savedPhrases) context.snippets.splice(index, 1); else { Object.keys(context.history).forEach(function (key) { context.history[key] = context.history[key].filter(function (s) { return s !== value; }); }); context.recent = context.recent.filter(function (s) { return s !== value; }); } saveCompose(context, true); draw(); }; row.appendChild(remove); sheet.body.appendChild(row);
        });
      }
      function editPhrase(index) {
        sheet.body.textContent = ''; var input = document.createElement('textarea'); input.className = 'phrase-input'; input.setAttribute('aria-label', T('Reply text', '常用语内容')); input.value = index == null ? '' : context.snippets[index]; sheet.body.appendChild(input);
        var save = document.createElement('button'); save.type = 'button'; save.className = 'dialog-primary'; save.textContent = T('Save reply', '保存常用语'); save.onclick = function () { if (!input.value.trim()) return; if (index == null) context.snippets.push(input.value.trim()); else context.snippets[index] = input.value.trim(); context.snippets = context.snippets.slice(-30); saveCompose(context, true); draw(); }; sheet.body.appendChild(save); input.focus();
      }
      sheet.foot.hidden = false; var action = document.createElement('button'); action.type = 'button'; action.className = 'dialog-secondary'; action.textContent = savedPhrases ? T('New reply', '新增常用语') : T('Clear history', '清空历史');
      action.onclick = function () { if (savedPhrases) editPhrase(null); else { var oldHistory = context.history, oldRecent = context.recent; context.history = Object.create(null); context.recent = []; saveCompose(context, true); draw(); action.textContent = T('Undo clear', '撤销清空'); action.onclick = function () { context.history = oldHistory; context.recent = oldRecent; saveCompose(context, true); sheet.close(); }; } }; sheet.foot.appendChild(action); draw();
    }

    function showNotice(message, durationMs) {
      sync();
      if (!draft || !message) return;
      var context = data, recipient = target, d = draft;
      var text = String(message);
      d.info = text;
      clearTimeout(d.infoTimer);
      changed(d, context);
      update();
      var ms = typeof durationMs === 'number' && durationMs > 0 ? durationMs : 5000;
      d.infoTimer = setTimeout(function () {
        if (context.revoked) return;
        if (d.info === text) {
          d.info = '';
          changed(d, context);
          if (recipient === target && context === data) sync();
        }
      }, ms);
    }

    sync();
    var disposed = false;
    var syncHook = function () { if (disposed) return false; sync(); return true; };
    composerSyncHooks.push(syncHook);
    function inputDeviceChanged() { compact = !!inputMedia.matches; if (!compact) expanded = true; update(); grow(); }
    if (inputMedia) { if (inputMedia.addEventListener) inputMedia.addEventListener('change', inputDeviceChanged); else inputMedia.addListener(inputDeviceChanged); }
    function refreshLanguage() {
      if (terminalKeyboard && typeof terminalKeyboard.setLanguage === 'function') terminalKeyboard.setLanguage(ZH);
      if (desktopKeys) {
        var keysLabel = T('Terminal keys', '终端按键');
        desktopKeys.title = keysLabel;
        desktopKeys.setAttribute('aria-label', keysLabel);
      }
    }
    return {keys: terminalKeyboard, refreshLanguage: refreshLanguage, dispose: function () { disposed = true; var hookIdx = composerSyncHooks.indexOf(syncHook); if (hookIdx !== -1) composerSyncHooks.splice(hookIdx, 1); if (editor) { var activeEd = editor; editor = null; activeEd.restoreFocus = false; if (activeEd.el && activeEd.el.retire) activeEd.el.retire(); else activeEd.close(); } if (activeCommandsSheet) { var activeSheet = activeCommandsSheet; activeCommandsSheet = null; activeSheet.restoreFocus = false; if (activeSheet.el && activeSheet.el.retire) activeSheet.el.retire(); else activeSheet.close(); } if (inputMedia) { if (inputMedia.removeEventListener) inputMedia.removeEventListener('change', inputDeviceChanged); else inputMedia.removeListener(inputDeviceChanged); } if (terminalKeyboard) terminalKeyboard.dispose(); }, el: root, sync: sync, input: ta, focus: focusInput, showNotice: showNotice, reset: function () { generation++; if (data && !data.revoked) { Object.keys(data.drafts).forEach(function (id) { var d = data.drafts[id]; d.files.forEach(function (a) { release(a, data); }); d.text = ''; d.files = []; d.version++; d.busy = false; d.recovery = null; d.unconfirmed = null; d.error = ''; d.info = ''; }); saveCompose(data, true); } target = null; draft = null; data = null; localVersion = -1; ta.value = ''; appliedText = ''; note.textContent = ''; note.hidden = true; attachments.textContent = ''; attachments.hidden = true; }};
  }

  // openAgent enters the pane view for an agent; the selected tab (terminal mirror
  // vs chat history) is remembered across agents (gtmux.paneMode).
  var focusFromWB = false;
  var externalEtag = '',
    externalDropped = 0,
    externalSettings = null,
    externalBusy = false,
    externalError = '';
  function conversationQuery(a) {
    return (
      '?session_id=' + encodeURIComponent(a.session_id) + '&home_id=' + encodeURIComponent(a.home_id || '')
    );
  }
  function openConversation(a) {
    if (!readableConversation(a)) return;
    focusFromWB = !$('workbench').hidden;
    curPane = null;
    curAgent = a;
    paneMode = 'chat';
    clearInterval(radarTimer);
    radarTimer = null;
    clearInterval(paneTimer);
    paneTimer = null;
    clearInterval(chatTimer);
    show('chat');
    hideFocusChrome();
    $('bar').hidden = false;
    $('back').hidden = false;
    $('mode').hidden = false;
    syncModeButtons();
    $('panes-btn').hidden = true;
    if ($('kb-btn')) $('kb-btn').hidden = true;
    $('title').textContent = primary(a) || a.agent;
    $('sub').textContent = nativeSourceLabel(a);
    chatHistory = null;
    externalEtag = '';
    externalDropped = 0;
    externalSettings = null;
    externalBusy = false;
    externalError = '';
    chatSig = ''; chatReadFailure = '';
    lastTurns = []; chatLoaded = false;
    chatExpanded = {};
    showChatLoader();
    updateInputBar();
    pollConversation();
    chatTimer = setInterval(pollConversation, 2500);
  }
  function pollConversation() {
    if (isDocHidden()) return;
    var reload = chatReload;
    if (!readableConversation(curAgent) || $('chat').hidden) return;
    pollConversationStatus();
    runRead(
      'conversation',
      function (signal) {
        var a = curAgent,
          current = currentRead('conversation', signal);
        var headers = externalEtag ? { 'If-None-Match': externalEtag } : {};
        return api('/api/session/transcript' + conversationQuery(a), { signal: signal, headers: headers })
          .then(function (r) {
            if (!current()) return null;
            if (r.status === 401) {
              token = null;
              safeStorageRemove(TOKEN_KEY);
              gate('expired');
              return null;
            }
            if (r.status === 403 || r.status === 422) {
              chatHistory = null; lastTurns = [];
              externalEtag = '';
              drawChat([]);
              throw new Error('unavailable');
            }
            if (r.status === 304) return null;
            if (!r.ok) throw new Error('conversation');
            var etag = r.headers.get('ETag') || '',
              dropped = Number(r.headers.get('X-Gtmux-Turns-Dropped') || 0);
            return r.json().then(function (turns) {
              if (!current()) return null;
              externalEtag = etag;
              externalDropped = dropped;
              return turns;
            });
          })
          .then(function (turns) {
            if (!current(true)) return;
            setConn(true);
            externalError = ''; chatReadFailure = '';
            hideChatLoader();
            if (turns !== null) renderChat(turns || []);
          })
          .catch(function () {
            if (current()) {
              setConn(false);
              hideChatLoader();
              chatReadFailure = 'failed';
              drawChat(lastTurns);
            }
          });
      },
      15000,
      function () {
        setConn(false); hideChatLoader(); chatReadFailure = 'failed'; drawChat(lastTurns);
      }, function () {settleConversationReload(reload);}
    );
    if (!externalBusy)
      runRead('follow', function (signal) {
        var current = currentRead('follow', signal);
        return api('/api/session-follow' + conversationQuery(curAgent), { signal: signal })
          .then(function (r) {
            if (!r.ok) throw new Error('follow');
            return r.json();
          })
          .then(function (v) {
            if (current(true) && !externalBusy && JSON.stringify(externalSettings) !== JSON.stringify(v)) {
              externalSettings = v;
              drawChat(lastTurns);
            }
          })
          .catch(function () {
            if (current() && !externalBusy && externalSettings !== null) {
              externalSettings = null;
              drawChat(lastTurns);
            }
          });
      });
  }
  function pollConversationStatus() {
    if (!curAgent) return;
    runRead('conversation-status', function (signal) {
      var current = currentRead('conversation-status', signal), a = curAgent;
      return api('/api/agents', {signal: signal}).then(function (r) {
        if (!r.ok) throw new Error('status');
        rememberServerClock(r);
        return r.json();
      }).then(function (rows) {
        if (!current(true) || !Array.isArray(rows)) return;
        lastAgents = rows;
        var next = rows.find(function (row) {return isNative(a) ? row.source === 'native' && row.session_id === a.session_id && row.home_id === a.home_id : row.pane_id === a.pane_id;});
        if (!next) {
          curAgent = withoutRosterState(a);
          syncFocusSessionHeader(true);
          return;
        }
        var scopeChanged = chatScope(next) !== chatScope(a);
        var changed = scopeChanged || next.agent !== a.agent || next.status !== a.status || next.task !== a.task || next.since !== a.since || !!next.error !== !!a.error || (next.error_text || '') !== (a.error_text || '') || !!next.bg !== !!a.bg || (next.bg_count || 0) !== (a.bg_count || 0) || (next.bg_text || '') !== (a.bg_text || '') || JSON.stringify(next.bg_items || []) !== JSON.stringify(a.bg_items || []) || JSON.stringify(next.queued_prompts || []) !== JSON.stringify(a.queued_prompts || []) || next.can_read_conversation !== a.can_read_conversation || next.current_client !== a.current_client || JSON.stringify(next.observed_conversation) !== JSON.stringify(a.observed_conversation) || JSON.stringify(next.launch_host) !== JSON.stringify(a.launch_host);
        if (!scopeChanged) {
          next.history_read_only = a.history_read_only;
        } else {
          lastTurns = []; chatHistory = null; chatEtag = ''; chatEtagScope = ''; chatSig = ''; chatReadFailure = '';
        }
        curAgent = next; syncFocusSessionHeader(true);
        if (isNative(next) && !readableConversation(next)) {lastTurns = []; externalSettings = null;}
        if (changed) {
          $('title').textContent = primary(next) || next.agent;
          $('sub').textContent = isNative(next) ? nativeSourceLabel(next) : (next.agent ? next.agent + ' · ' : '') + secondary(next);
          if (paneMode === 'chat') { drawChat(lastTurns); updateInputBar(); }
        }
        var main = curPane && paneMode === 'chat' && $('chat').querySelector('.conversation-main');
        if (main) syncChatLive(main, next, function () { return !$('chat').hidden && paneMode === 'chat' && curPane === next.pane_id && curAgent && !!curAgent.status; });
      }).catch(function () {});
    });
  }
  function conversationControls() {
    var box = el('div', 'external-controls'),
      msg = el('p', '', T('Read only · Continue in the original client', '只读 · 请在原客户端继续对话'));
    box.appendChild(msg);
    if (curAgent) box.appendChild(el('p', '', nativeSourceLabel(curAgent)));
    var evidence = nativeEvidenceLabel(curAgent);
    if (evidence) box.appendChild(el('p', '', evidence));
    if (externalDropped > 0) box.appendChild(el('p', '', T('Earlier messages omitted', '已省略部分较早对话')));
    if (externalError) box.appendChild(el('p', '', externalError));
    var titles = {
      hq: T('HQ follow', 'HQ 跟进'),
      notify: T('Conversation notifications', '会话通知'),
      knowledge: T('Save future lessons to knowledge', '留存开启后的知识'),
    };
    Object.keys(titles).forEach(function (key) {
      var label = el('label', 'external-toggle'),
        input = document.createElement('input');
      input.type = 'checkbox';
      input.checked = !!(externalSettings && externalSettings[key]);
      input.disabled = externalBusy || !externalSettings || (key !== 'hq' && !externalSettings.hq);
      input.onchange = function () {
        var epoch = viewEpoch,
          credential = token,
          a = curAgent,
          next = Object.assign({}, externalSettings);
        next[key] = input.checked;
        if (key === 'hq' && !next.hq) {
          next.notify = false;
          next.knowledge = false;
        }
        externalBusy = true;
        externalError = '';
        cancelRead('follow');
        drawChat(lastTurns);
        api('/api/session-follow', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ session_id: a.session_id, home_id: a.home_id, settings: next }),
        })
          .then(function (r) {
            if (!r.ok) throw new Error('save');
            return r.json();
          })
          .then(function (v) {
            if (epoch === viewEpoch && credential === token) {
              externalSettings = v;
            }
          })
          .catch(function () {
            if (epoch === viewEpoch && credential === token) {
              externalSettings = null;
              externalError = T('Update not confirmed. Reloading current settings.', '更新未确认，正在重新读取设置。');
            }
          })
          .finally(function () {
            if (epoch === viewEpoch && credential === token) {
              externalBusy = false;
              drawChat(lastTurns);
              pollConversation();
            }
          });
      };
      label.appendChild(input);
      label.appendChild(document.createTextNode(titles[key]));
      box.appendChild(label);
    });
    if (!externalSettings)
      box.appendChild(el('p', '', T('Follow settings are unavailable until verified.', '跟进设置尚未确认。')));
    return box;
  }

  function openAgent(a, initialMode) {
    if (readableConversation(a)) {openConversation(a);return;}
    if (!hasPane(a)) return;
    // Previous/next changes the pane, not the top-level view it was opened from.
    if ($('pane').hidden && $('chat').hidden) focusFromWB = !$('workbench').hidden;
    curPane = a.pane_id; curAgent = a; paneMode = a.agent ? (initialMode || preferredPaneMode) : 'term'; $('bar').hidden = false; $('back').hidden = false; $('mode').hidden = !a.agent; $('gear').hidden = false; $('panes-btn').hidden = true; if ($('kb-btn')) $('kb-btn').hidden = true;
    $('title').textContent = primary(a); $('sub').textContent = (a.agent ? a.agent + ' · ' : '') + secondary(a);
    clearInterval(radarTimer); radarTimer = null;
    if (canUseReviewFlags() && a.needs_review && a.review_source === 'auto') {
      postReviewFlag(a.pane_id, 'auto_clear');
    }
    applyMode();
  }
  // applyMode shows the active pane tab and (re)starts ONLY that tab's poll loop.
  function applyMode() {
    syncModeButtons();
    if (paneMode !== 'term') {
      clearInterval(paneTimer); paneTimer = null;
      show('chat'); chatSig = ''; chatEtag = ''; chatEtagScope = ''; chatReadFailure = ''; lastTurns = []; chatLoaded = false; chatHistory = null; chatExpanded = {}; curTurnIdx = 1e9;
      showChatLoader();
      showFocusChrome(false);
      pollChat(); clearInterval(chatTimer); chatTimer = setInterval(pollChat, 2500);
      updateInputBar(); // keep the top-bar ⌨/👁 capability chip in sync in chat mode
    } else {
      clearInterval(chatTimer); chatTimer = null;
      show('pane'); ensureTerm(); lastText = ''; pendingText = null; userScrolling = false; resetPin();
      showPaneLoader();
      try { fit.fit(); } catch (e) {}
      showFocusChrome(true);
      pollPane(); clearInterval(paneTimer); paneTimer = setInterval(pollPane, 1200);
      updateInputBar(); // show the input row iff this caller may type into this pane
    }
  }
  function setMode(m) {
    if (!curPane && readableConversation(curAgent)) {
      if (m !== 'chat' || m === paneMode) return;
      paneMode = m; syncModeButtons(); updatePageTitle('chat'); drawChat(lastTurns); updateInputBar(); return;
    }
    if (!['chat', 'term'].includes(m) || m === paneMode || !curPane || (m !== 'term' && !(curAgent && curAgent.agent))) return;
    paneMode = m; preferredPaneMode = m;
    try { localStorage.setItem('gtmux.paneMode', m); } catch (e) {}
    applyMode();
  }
  function syncModeButtons() {
    var bs = $('mode').querySelectorAll('button');
    Array.prototype.forEach.call(bs, function (b) { var mode = b.getAttribute('data-mode'), selected = mode === paneMode; b.hidden = !curPane && readableConversation(curAgent) && mode === 'term'; b.classList.toggle('on', selected); b.setAttribute('aria-pressed', String(selected)); });
  }

  // ---- chat (对话 mode) -------------------------------------------------
  // Renders the parsed transcript (GET /api/transcript) as prompt → collapsed
  // steps → final response, mirroring the phone's ChatView. Input uses the shared composer.
  var chatReadFailure = '', chatReload = null, chatEtag = '', chatEtagScope = '';
  function chatReadResponse(r) {
    if (r.ok) return r.json();
    return r.json().catch(function () { return null; }).then(function (body) {
      throw Object.assign(new Error('transcript'), {association: r.status === 409 && body && body.code === 'conversation-unassociated'});
    });
  }
  function lastKnownBanner() { return el('p', 'chat-history', T('Last-known conversation · Read only', '上次关联的对话 · 只读')); }
  function recoveryPanel(title, icon) {
    var box = el('div', 'chat-read-error');
    box.setAttribute('role', 'status');
    var head = el('strong', 'read-heading');
    var mark = el('span', 'read-symbol');
    mark.innerHTML = uiIcon(icon);
    head.appendChild(mark);
    head.appendChild(el('span', '', title));
    box.appendChild(head);
    return box;
  }
  function chatReadBanner(reason, retry, state, opts) {
    opts = opts || {};
    var busy = state && state.busy;
    var unlinkedFresh = reason === 'association' && !opts.hasTurns;
    var box = recoveryPanel(unlinkedFresh ? T('New conversation', '新对话')
      : opts.hasTurns ? T('Refresh interrupted', '刷新中断') : T('Conversation unavailable', '暂时无法查看对话'), 'monitor');
    if (unlinkedFresh && opts.hasPending) {
      box.appendChild(el('span', '', T('Waiting for the first conversation record…', '正在等待生成首条对话记录…')));
      return box;
    }
    var msg;
    if (unlinkedFresh) {
      if (state && state.attempted && !busy) {
        msg = T('Still no conversation record yet — it appears once the first message is sent.', '暂未检测到对话记录，发送首条消息后会自动显示。');
      } else if (opts.readOnly) {
        msg = T('No conversation record linked yet. If this session just started, refresh once its first message appears.', '尚未读取到对话记录。如果会话刚启动，待产生首条消息后刷新即可查看。');
      } else {
        msg = T('No conversation record linked yet. If this session just started, send a message to begin, or view the terminal.', '尚未读取到对话记录。如果会话刚启动，发送消息即可开始，或先查看终端。');
      }
    } else if (reason === 'association') {
      msg = T('Conversation association unavailable.', '会话关联暂不可用。');
    } else if (state && state.attempted && !busy) {
      msg = T('Still unable to load. Check the connection and try again.', '仍无法加载，请检查连接后重试。');
    } else {
      msg = opts.hasTurns ? T('Could not load the conversation. Existing messages are kept.', '对话暂时无法载入，当前内容已保留。')
        : T('Check the server connection, then reload the conversation.', '请检查服务器连接，然后重新加载对话。');
    }
    box.appendChild(el('span', '', msg));
    var buttonLabel = busy ? T('Reloading…', '正在重新加载…') : (unlinkedFresh ? T('Refresh', '刷新') : T('Reload conversation', '重新加载对话'));
    var button = el('button', 'conversation-reload', buttonLabel);
    button.type = 'button'; button.disabled = !!busy; button.setAttribute('aria-busy', String(!!busy));
    button.onclick = function () { if (!busy) retry(); }; box.appendChild(button);
    if (unlinkedFresh && typeof opts.onTerminal === 'function') {
      var termBtn = el('button', 'conversation-reload', T('View Terminal', '查看终端'));
      termBtn.type = 'button';
      termBtn.onclick = opts.onTerminal;
      box.appendChild(termBtn);
    }
    return box;
  }
  function reloadConversation() {
    chatReload = {scope: chatScope(curAgent), credential: token, busy: true, attempted: true};
    cancelRead(readableConversation(curAgent) ? 'conversation' : 'chat');
    externalEtag = ''; chatEtag = ''; chatEtagScope = ''; chatSig = ''; drawChat(lastTurns);
    if (readableConversation(curAgent)) pollConversation(); else pollChat();
  }
  function settleConversationReload(reload) {
    if (reload && reload === chatReload && reload.scope === chatScope(curAgent) && reload.credential === token && reload.busy) {
      reload.busy = false; if (chatReadFailure) {chatSig = ''; drawChat(lastTurns);}
    }
  }
  function pollChat() {
    if (isDocHidden()) return;
    var reload = chatReload, requestedScope = chatScope(curAgent);
    pollConversationStatus();
    runRead('chat', function (signal) {
      if (!curPane) return;
      var scope = chatScope(curAgent), read = currentRead('chat', signal), reset;
      var current = function (visible) { return read(visible) && scope === chatScope(curAgent); };
      var sendEtag = chatEtagScope === scope && chatEtag ? chatEtag : '';
      var headers = sendEtag ? {'If-None-Match': sendEtag} : {};
      return api(transcriptPath(curAgent), {signal: signal, headers: headers}).then(function (r) {
        if (!current()) return null;
        if (r.status === 401) { chatEtag = ''; chatEtagScope = ''; token = null; safeStorageRemove(TOKEN_KEY); gate('expired'); return null; }
        if (r.status === 403) { chatEtag = ''; chatEtagScope = ''; chatHistory = null; lastTurns = []; throw new Error('forbidden'); }
        if (r.status === 304) {
          if (r.headers && r.headers.get) {
            var tag304 = r.headers.get('ETag');
            if (tag304) { chatEtag = tag304; chatEtagScope = scope; }
            if (r.headers.get('X-Gtmux-Conversation-State')) {
              curAgent.history_read_only = r.headers.get('X-Gtmux-Conversation-State') === 'last-known';
              updateInputBar();
            }
          }
          return UNCHANGED_CHAT;
        }
        if (r.status === 404) { chatEtag = ''; chatEtagScope = ''; setConn(true); return []; } // no resume record / not available
        curAgent.history_read_only = r.headers.get('X-Gtmux-Conversation-State') === 'last-known'; updateInputBar();
        reset = liveResetMarker(r);
        return chatReadResponse(r).then(function (turns) {
          var tag = (r.headers && r.headers.get && r.headers.get('ETag')) || '';
          if (current()) { chatEtag = tag; chatEtagScope = tag ? scope : ''; }
          return turns;
        });
      }).then(function (turns) {
        if (turns === null || !current(true)) return;
        setConn(true); hideChatLoader();
        if (turns === UNCHANGED_CHAT) {
          if (chatReadFailure) { chatReadFailure = ''; chatSig = ''; renderChat(lastTurns); }
          return;
        }
        if (!Array.isArray(turns)) throw new Error('transcript');
        chatReadFailure = '';
        if (confirmLiveTranscript(curAgent, turns, reset)) chatSig = '';
        renderChat(turns);
      }).catch(function (error) {
        if (!current()) return;
        chatEtag = ''; chatEtagScope = '';
        hideChatLoader(); chatReadFailure = error.association ? 'association' : 'failed';
        if (releaseUnconfirmedLive(curAgent, error.association)) chatSig = '';
        renderChat(lastTurns);
      });
    }, 15000, function () { if (requestedScope !== chatScope(curAgent)) return; chatEtag = ''; chatEtagScope = ''; setConn(false); hideChatLoader(); releaseUnconfirmedLive(curAgent, false); chatReadFailure = 'failed'; chatSig = ''; renderChat(lastTurns); }, function () {settleConversationReload(reload);});
  }

  // The same bounded history contract and stable merge as App/Trace. Each reader
  // owns its window; background tail polls never discard explicitly loaded pages.
  function chatScope(a) { return JSON.stringify([a && a.pane_id || '', a && a.agent || '', a && a.home_id || '', a && a.session_id || '', a && a.observed_conversation || null]); }
  function transcriptPath(a) { return hasPane(a) ? '/api/transcript?id=' + encodeURIComponent(a.pane_id) + '&observation=1' : '/api/session/transcript' + conversationQuery(a); }
  function historyState(state, a) {
    return state && state.scope === chatScope(a) && state.credential === token ? state : {scope: chatScope(a), credential: token, held: [], latest: [], turns: [], busy: false, error: '', gap: false};
  }
  function chatTail(state, turns) {
    state.latest = turns;
    var merged = window.GtmuxTrace.mergeHistory(state.held, turns);
    state.gap = merged.gap; state.turns = merged.turns;
    if (state.held.length && !merged.gap) state.held = merged.turns;
    return state.turns;
  }
  function chatHistoryControl(state, agent, repaint, valid) {
    if (!state) return null;
    var first = state.turns[0], before = first && first.history_before;
    if (!before && !state.gap && !state.error) return null;
    var bar = el('div', 'chat-history');
    bar.setAttribute('role', 'region'); bar.setAttribute('aria-label', T('Conversation history', '对话历史'));
    if (state.gap || state.error === 'changed') {
      bar.appendChild(el('span', '', T('The source history changed. Your reading window is kept.', '历史记录已变化，当前阅读内容已保留。')));
      var latest = el('button', '', T('Load latest messages', '读取最新对话')); latest.type = 'button';
      latest.onclick = function () { state.held = []; state.gap = false; state.error = ''; state.turns = state.latest; repaint(); };
      bar.appendChild(latest);
    } else {
      if (state.error) bar.appendChild(el('span', '', T('Could not load earlier messages.', '未能读取更早的对话。')));
      var button = el('button', 'chat-history-earlier', state.busy ? T('Loading earlier messages…', '正在读取更早的对话…') : state.error ? T('Retry', '重试') : T('Load earlier messages', '加载更早的对话'));
      button.type = 'button'; button.disabled = state.busy; button.setAttribute('aria-busy', String(state.busy));
      button.onclick = function () {
        if (state.busy || !before || !valid()) return;
        state.busy = true; state.error = ''; repaint();
        var lane = 'chat-history:' + state.scope;
        runRead(lane, function (signal) {
          var current = currentRead(lane, signal);
          function active() { return current() && valid() && state.scope === chatScope(agent) && state.credential === token; }
          return api(transcriptPath(agent) + '&before=' + encodeURIComponent(before), {signal: signal}).then(function (response) {
            if (!active()) return null;
            if (response.status === 401) { token = null; safeStorageRemove(TOKEN_KEY); gate('expired'); return null; }
            if (response.status === 403) { state.held=[];state.latest=[];state.turns=[];state.error='';repaint(); return null; }
            if (!response.ok || response.headers.get('X-Gtmux-History-Page') !== '1') throw Object.assign(new Error('history unavailable'), {status: response.status});
            return response.json();
          }).then(function (page) {
            if (!page || !active()) return;
            state.held = window.GtmuxTrace.prependHistory(page, state.turns);
            state.turns = state.held; state.gap = false;
          }).catch(function (error) { if(active()) state.error = error.status === 409 ? 'changed' : 'failed'; })
            .finally(function () { if(active()) {state.busy = false; repaint();} });
        }, 15000, function () { if(valid()) {state.busy=false;state.error='failed';repaint();} });
      };
      bar.appendChild(button);
    }
    return bar;
  }
  function renderChat(turns) {
    chatHistory = historyState(chatHistory, curAgent);
    turns = chatTail(chatHistory, turns);
    reconcilePendingPrompts(curPane, turns);
    lastTurns = turns;
    if (!chatReadFailure) {
      chatLoaded = true;
      backfillPaneReceiptTailKeys(curPane, turns);
    }
    // only repaint when content changed (keeps scroll position + expanded steps)
    var sig = JSON.stringify([turns, chatReadFailure, observedReadOnly(curAgent)]);
    if (sig === chatSig) return;
    chatSig = sig;
    drawChat(turns);
  }
  // Keep Live mounted when the transcript repaints, including during a drag.
  function mountConversationScroll(root, scroll) {
    var main = root.querySelector(':scope > .conversation-main');
    if (!main) {
      main = el('div', 'conversation-main');
      root.replaceChildren(main);
    }
    var old = main.querySelector(':scope > .conv-scroll, :scope > .tile-chat');
    if (old) old.replaceWith(scroll); else main.prepend(scroll);
    return main;
  }

  // §03 wide chat: a turn-outline rail (left) + a centered conversation column with
  // copy actions beside agent messages + a waiting approval card. Narrow: no rail.
  function drawChat(turns) {
    var root = $('chat');
    var preserved = snapshotToolState(root), focused = preserved.focused, inputScroll = preserved.scroll;
    var oldScroll = root.querySelector('.conv-scroll');
    var atBottom = !oldScroll || (oldScroll.scrollHeight - oldScroll.scrollTop - oldScroll.clientHeight < 48);
    var prevTop = oldScroll ? oldScroll.scrollTop : 0;
    var anchor = readingAnchor(oldScroll), prepended = hasPrependedTurns(oldScroll, turns, curAgent);
    var mapState=root.conversationMapDispose && root.conversationMapDispose.snapshot && root.conversationMapDispose.snapshot();
    if(root.conversationMapDispose) root.conversationMapDispose();
    root.classList.remove('wide');
    var a = curAgent || {};

    var scroll = document.createElement('div'); scroll.className = 'conv-scroll';
    var col = document.createElement('div'); col.className = 'chat-col';
    if(readableConversation(a)) col.appendChild(conversationControls());

    var sr = document.createElement('div'); sr.className = 'chat-state';
    sr.appendChild(speakerAvatar('agent', a, avatarEl(a, 30, false)));
    var stx = document.createElement('div'); stx.className = 'cs-text';
    var nm = document.createElement('div'); nm.className = 'cs-name'; nm.textContent = a.agent || ''; stx.appendChild(nm);
    var stl = document.createElement('div'); stl.className = 'cs-status';
    var isErr = !!a.error, isIdleBg = !isErr && a.status === 'idle' && !!a.bg;
    var dot = document.createElement('span'); dot.className = 'cs-dot'; dot.style.background = (isErr || isIdleBg) ? '#F59E0B' : (COLORS[a.status] || COLORS.running); stl.appendChild(dot);
    var lb = document.createElement('span');
    lb.textContent = isErr ? LABEL.errored : isIdleBg ? chatBackgroundLabel(a) : (LABEL[a.status] || a.status || '');
    if (isErr && a.error_text) lb.title = a.error_text;
    else if (a.bg && a.bg_text) lb.title = a.bg_text;
    stl.appendChild(lb);
    stx.appendChild(stl); sr.appendChild(stx); col.appendChild(sr);
    if (turns.some(function (t) { return turnSegments(t).some(function (s) { return s.steps && s.steps.length; }); })) {
      var anyStepsOpen = Object.keys(chatExpanded).some(function (k) { return !!chatExpanded[k]; });
      var collapse = el('button', 'chat-collapse', anyStepsOpen ? T('Collapse all', '折叠全部') : T('Expand all', '展开全部'));
      collapse.type = 'button'; collapse.dataset.chatFocus = 'collapse';
      collapse.onclick = function () { if (anyStepsOpen) collapseAllSteps(); else expandAllSteps(); };
      sr.appendChild(collapse);
    }

    if (observedReadOnly(a)) col.appendChild(lastKnownBanner());
    if (chatReadFailure) col.appendChild(chatReadBanner(chatReadFailure, reloadConversation, chatReload && chatReload.scope === chatScope(curAgent) && chatReload.credential === token ? chatReload : null, {
      hasTurns: turns.length > 0,
      hasPending: !!(pendingPrompts[curPane] || []).length || !!((a && a.queued_prompts) || []).length,
      readOnly: readableConversation(a) || !paneCanInput(curPane),
      onTerminal: hasPane(a) ? function () { setMode('term'); } : null,
    }));
    if (!chatReadFailure && !turns.length && !(pendingPrompts[curPane] || []).length && !visibleWebCommandReceipts(curPane, turns).length && !((a && a.queued_prompts) || []).length) {
      var e = document.createElement('div'); e.className = 'chat-empty';
      e.textContent = readableConversation(a) ? T('No messages yet.','暂无消息。') : T('No messages yet. Start a conversation.', '暂无对话，开始聊聊吧。');
      col.appendChild(e);
      if (hasPane(a)) {var terminal = el('button', 'conversation-reload', T('View Terminal', '查看终端')); terminal.type = 'button'; terminal.onclick = function () {setMode('term');}; col.appendChild(terminal);}
    }
    var history = chatHistoryControl(chatHistory, a, function () { lastTurns = chatHistory.turns; chatSig = JSON.stringify([lastTurns, chatReadFailure]); drawChat(lastTurns); }, function () { return chatHistory && chatHistory.scope === chatScope(a) && chatScope(curAgent) === chatScope(a) && !$('chat').hidden; });
    if(history) col.appendChild(history);
    var seps = sepLabels(turns);
    turns.forEach(function (t, idx) { col.appendChild(conversationTurn(t, a, idx, chatExpanded, seps[idx], true)); });
    appendPendingPrompts(col, curPane, a, turns);
    var focusErrCard = buildChatErrorCard(a, {
      onRetry: function () {
        var resumePrompt = T('continue', '继续');
        postSend(curPane, {text: resumePrompt, enter: true}).then(function (r) {
          if (r && r.ok) { pollChat(); }
        }).catch(function () {});
      },
      onTerminal: function () { setMode('term'); },
    });
    if (focusErrCard) col.appendChild(focusErrCard);
    // waiting → an inline approval card (read-only 1/2/3 from /api/options).
    scroll.appendChild(col);
    var main = mountConversationScroll(root, scroll);
    var oldJump = main.querySelector(':scope > .chat-jump');
    if (oldJump) oldJump.remove();
    var chatJump = el('button', 'chat-jump', T('↓ Latest', '↓ 最新消息'));
    chatJump.type = 'button'; chatJump.hidden = true;
    chatJump.setAttribute('aria-label', T('Jump to latest messages', '跳到最新消息'));
    chatJump.onclick = function () { scroll.scrollTop = scroll.scrollHeight; chatJump.hidden = true; };
    function syncChatJump() {
      if (!turns.length) { chatJump.hidden = true; return; }
      var liveOpen = !!main.querySelector('.chat-live[open]');
      chatJump.hidden = liveOpen || (scroll.scrollHeight - scroll.scrollTop - scroll.clientHeight < 64);
    }
    scroll.addEventListener('scroll', syncChatJump, {passive: true});
    main.appendChild(chatJump);
    renderChatInteraction();
    syncChatLive(main, a, function () { return !$('chat').hidden && paneMode === 'chat' && curPane === a.pane_id && curAgent && !!curAgent.status; });
    restoreCodeState(root,preserved);
    root.conversationMapDispose = window.GtmuxConversationMap ? window.GtmuxConversationMap.mount(main,scroll,turns,T,mdPreview,mapOptions(a,mapState)) : null;
    scroll.scrollTop = atBottom && !prepended ? scroll.scrollHeight : prevTop;
    if (prepended || !atBottom) restoreReadingAnchor(scroll, anchor);
    syncChatJump();
    if (curTurnIdx >= turns.length) curTurnIdx = Math.max(0, turns.length - 1);
    if (pendingChatJump && applyChatJump(root, pendingChatJump)) pendingChatJump = null;
    root.querySelectorAll('[data-chat-focus]').forEach(function (node) {
      var key = node.dataset.chatFocus, pos = inputScroll[key];
      if (pos) { node.scrollLeft = pos[0]; node.scrollTop = pos[1]; }
      if (key === focused) node.focus({preventScroll: true});
    });
  }

  function snapshotToolState(root) {
    var active = document.activeElement, scroll = {}, code = {};
    root.querySelectorAll('.code-panel').forEach(function(node){if(node.readingKey && node.readingState)code[node.readingKey]=node.readingState();});
    root.querySelectorAll('.step-inspect').forEach(function (node) { if (node.saveOpenState) node.saveOpenState(); });
    root.querySelectorAll('.step-input').forEach(function (node) { scroll[node.dataset.chatFocus] = [node.scrollLeft, node.scrollTop]; });
    return {turnFocus:active&&root.contains(active)&&active.classList.contains('cturn')?active.dataset.turnIdentity:null,focused: active && root.contains && root.contains(active) ? active.getAttribute('data-chat-focus') : null, scroll: scroll, code:code};
  }
  function restoreCodeState(root,preserved) {
    if(preserved.turnFocus){var turn=Array.from(root.querySelectorAll('.cturn')).find(function(node){return node.dataset.turnIdentity===preserved.turnFocus;});if(turn){turn.tabIndex=-1;turn.focus({preventScroll:true});}}
    root.querySelectorAll('.code-panel').forEach(function(node){var state=preserved.code && preserved.code[node.readingKey];if(state && node.restoreReadingState)node.restoreReadingState(state);});
  }
  function restoreToolState(root, preserved) {
    restoreCodeState(root,preserved);
    root.querySelectorAll('[data-chat-focus]').forEach(function (node) {
      var key = node.dataset.chatFocus, scroll = preserved.scroll[key];
      if (scroll) { node.scrollLeft = scroll[0]; node.scrollTop = scroll[1]; }
      if (key === preserved.focused) node.focus({preventScroll: true});
    });
  }
  // Plain text only: tool arguments are untrusted transcript content, never markup.
  function toolStepsEl(steps, open, onToggle, stateKey, expansion, inputScope) {
    var detailState = expansion || chatExpanded;
    var activity = window.GtmuxActivity, lang = ZH ? 'zh' : 'en';
    var card = el('div', 'tool-steps');
    var toggle = el('button', 'steps-toggle');
    var count = T(steps.length + ' call' + (steps.length === 1 ? '' : 's'), steps.length + ' 次调用');
    var title = activity.summary(steps, lang);
    toggle.type = 'button';
    toggle.setAttribute('aria-expanded', String(open));
    toggle.setAttribute('aria-label', title + ', ' + count);
    toggle.dataset.chatFocus = 'group-' + stateKey;
    toggle.onclick = onToggle;
    var head = el('span', 'steps-heading');
    head.appendChild(activityIcon('tool'));
    head.appendChild(el('span', 'steps-title', title));
    head.appendChild(el('span', 'steps-count', count));
    var chevron = el('span', 'steps-chevron'); chevron.innerHTML = uiIcon(open ? 'up' : 'down'); head.appendChild(chevron);
    toggle.appendChild(head);
    card.appendChild(toggle);
    if (open) {
      var list = el('ol', 'steps-list');
      steps.forEach(function (s, i) {
        var row = el('li', 'step-row');
        var op = activity.operation(s), key = 'step-' + stateKey + '-' + i;
        var inspectable = !!(s.input || s.workdir || s.details_truncated || s.call);
        var details = el(inspectable ? 'details' : 'div', 'step-inspect'); if (inspectable) details.open = !!detailState[key];
        details.saveOpenState = function () { detailState[key] = details.open; };
        details.ontoggle = function () { if (details.isConnected) detailState[key] = details.open; };
        var summary = el(inspectable ? 'summary' : 'div', 'step-toggle' + (inspectable ? '' : ' step-static')); summary.dataset.chatFocus = key;
        summary.appendChild(activityIcon(op));
        var body = el('span', 'step-body');
        body.appendChild(el('span', 'step-label', window.GtmuxTrace.callTitle(s, lang) || activity.label(op, lang)));
        body.appendChild(el('span', 'step-detail' + (op === 'agent' || op === 'wait' ? ' step-prose' : ''), activity.preview(s, lang)));
        summary.appendChild(body);
        if (inspectable) {
          var stepChev = el('span', 'step-chevron');
          stepChev.setAttribute('aria-hidden', 'true');
          stepChev.innerHTML = uiIcon('right');
          summary.appendChild(stepChev);
        }
        details.appendChild(summary);
        if (!inspectable) { row.appendChild(details); list.appendChild(row); return; }
        var inspector = el('div', 'step-inspector'), pending = false, loaded = !window.GtmuxTrace.toolDetailRefs(s).length, formatted = true, rendered = false;
        function renderInput(message) {
          rendered = true; inspector.replaceChildren();
          var meta = el('dl', 'step-meta'); if (!s.call) {meta.appendChild(el('dt', '', T('Tool', '工具'))); meta.appendChild(el('dd', 'step-name', s.title || 'tool'));}
          if (s.workdir) { meta.appendChild(el('dt', '', T('Working directory', '工作目录'))); meta.appendChild(el('dd', '', window.GtmuxTrace.displayWorkdir(s.workdir))); } inspector.appendChild(meta);
          var input = s.input || s.detail || '';
          var inputLabel = !s.input ? T('Recorded detail','已记录详情') : s.input_kind === 'changes' ? T('Recorded changes','已记录修改') : s.input_kind === 'code' ? T('Recorded code','已记录代码') : s.input_kind === 'command' ? T('Recorded command','已记录命令') : ['parameters','arguments'].includes(s.input_kind) ? T('Recorded parameters','已记录参数') : T('Recorded input','已记录输入');
          var codePanel = s.call ? toolDetailsEl(s,false,!loaded) : codePanelEl(input, {hint: s.input_kind === 'code' || s.operation === 'code' ? 'javascript' : s.input_kind === 'command' ? 'shell' : s.input_kind,
            formatted: formatted, disabled: !loaded, label: inputLabel, focusKey: key + '-input'});
          inspector.appendChild(codePanel);
          if (message) { var notice = el('p', 'step-truncated', message); notice.setAttribute('role', 'status'); inspector.appendChild(notice); }
          if (!loaded && window.GtmuxTrace.toolDetailRefs(s).length && inputScope && !pending) { var retry = el('button', 'step-load-full', T('Load full input', '读取完整输入')); retry.type = 'button'; retry.onclick = loadInput; inspector.appendChild(retry); }
        }
        function loadInput() {
          if (pending || loaded || !window.GtmuxTrace.toolDetailRefs(s).length || !inputScope || !inputScope.session_id) return;
          pending = true; renderInput(T('Loading full input…', '读取完整输入…'));
          window.GtmuxTrace.loadToolDetails(s,function(ref){return readToolInput(inputScope.session_id,inputScope.home_id || '',ref);}).then(function (full) { pending = false; if (!details.isConnected) return; s = full; loaded = true; renderInput(); }).catch(function () { pending = false; if (details.isConnected) renderInput(T('Could not load full input. Retry or refresh the conversation.', '未能读取完整输入，请重试或刷新会话。')); });
        }
        function firstInput() { if(!rendered)renderInput(s.details_truncated && !s.input_ref ? T('Refresh this conversation after updating the server to read full input.', '更新服务端并刷新会话后可读取完整输入。') : ''); }
        summary.onclick = function () { if(!details.open)firstInput(); };
        details.ontoggle = function () { if (details.isConnected) { detailState[key] = details.open; if (details.open) { firstInput(); loadInput(); } } };
        if(details.open)firstInput();
        details.appendChild(inspector); row.appendChild(details); list.appendChild(row);
        if (details.open) setTimeout(loadInput, 0);
      });
      card.appendChild(list);
    }
    return card;
  }

  // Shared interpretation with RN; browser-only code creates safe text nodes.
  function toolDetailsEl(step, raw, disabled) {
    var model=window.GtmuxTrace, lang=ZH?'zh':'en', root=el('div','tool-call-details');
    var sections=raw?[{id:'raw',label:T('Recorded content','原始记录'),source:model.callRaw(step),hint:'json'}]:model.callSections(step,lang);
    sections.forEach(function(section) {
      var part=el('section','call-section'), head=el('div','call-section-head'), body=el('div','call-section-body'), page=0;
      part.dataset.callSection=section.id; head.appendChild(el('h4','',section.label));
      if(section.hint!=='notice' && !disabled) head.appendChild(clipboardAction(T('Copy full ','复制完整')+section.label,'copy',section.source));
      head.hidden = !section.rows && section.hint !== 'notice'; part.appendChild(head); part.appendChild(body); root.appendChild(part);
      function draw() {
        body.replaceChildren();
        if(section.rows) { var rows=el('dl','call-parameters'); section.rows.forEach(function(row){rows.appendChild(el('dt','',row.label));rows.appendChild(el('dd','',row.value));}); body.appendChild(rows); return; }
        if(section.hint==='notice') {body.appendChild(el('p','call-notice',section.source));return;}
        var terminal=['command','read','list','search'].includes(step.operation || '');
        var display=section.id.indexOf('result')===0 && section.hint==='text' ? model.readableToolOutput(section.source,terminal) : section.source;
        var view=model.callPage(display,page);
        body.appendChild(codePanelEl(view.source,{hint:section.hint,copy:true,copySource:section.source,copyLabel:T('Copy full ','复制完整')+section.label,headerLabel:section.id==='input'&&terminal?T('Command','命令'):section.label,compact:!raw,preferEmbedded:section.id==='input'&&terminal,allowFormat:!raw&&view.pages===1&&!section.verbatim,formatted:!raw&&view.pages===1&&!section.verbatim,embedded:section.id==='input',disabled:disabled}));
        if(view.pages>1) {var nav=el('div','call-pages'), prev=el('button','',''), next=el('button','','');prev.type=next.type='button';prev.innerHTML=uiIcon('left');next.innerHTML=uiIcon('right');prev.setAttribute('aria-label',T('Previous page','上一页'));next.setAttribute('aria-label',T('Next page','下一页'));prev.disabled=view.page===0;next.disabled=view.page===view.pages-1;prev.onclick=function(){page--;draw();};next.onclick=function(){page++;draw();};nav.append(prev,el('span','',(view.page+1)+' / '+view.pages),next);body.appendChild(nav);}
      } draw();
    }); return root;
  }

  function formatToolInput(input, step) {
    var hint = step.input_kind === 'code' || step.operation === 'code' ? 'javascript' : ['parameters', 'arguments'].includes(step.input_kind) ? 'json' : step.input_kind;
    return window.GtmuxCodeFormat.formatCode(input, hint);
  }
  var fullInputCache = new Map();
  function readToolInput(session, home, ref) {
    var key = JSON.stringify([token,session,home,ref]), credential = token;
    if (fullInputCache.has(key)) return fullInputCache.get(key);
    var request = api('/api/tool-input?session_id=' + encodeURIComponent(session) + '&home_id=' + encodeURIComponent(home) + '&ref=' + encodeURIComponent(ref)).then(function (r) {
      if (!r.ok || token !== credential) throw new Error('full input unavailable'); return r.json();
    }).then(function (step) { if (step.input === undefined) step.input = ''; if (step.input_ref !== ref || step.details_truncated || typeof step.input !== 'string') throw new Error('incomplete input'); if(step.input.length + (step.call && ((step.call.arguments || '').length + (step.call.result || '').length) || 0) > 256000) fullInputCache.delete(key); return step; }).catch(function (e) { fullInputCache.delete(key); throw e; });
    fullInputCache.set(key, request); while (fullInputCache.size > 8) fullInputCache.delete(fullInputCache.keys().next().value); return request;
  }
  function activityIcon(operation) {
    var svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.setAttribute('viewBox', '0 0 24 24'); svg.setAttribute('class', 'activity-icon'); svg.setAttribute('aria-hidden', 'true');
    var path = document.createElementNS('http://www.w3.org/2000/svg', 'path');
    path.setAttribute('d', window.GtmuxActivity.paths[operation]); svg.appendChild(path); return svg;
  }

  // Keep glyph-only actions discoverable on touch and keyboard, with honest feedback.
  function clipboardAction(label, glyph, text, focusKey) {
    var wrap = el('span', 'clipboard-action'), b = el('button', '', ''), status = el('span', 'copy-status');
    b.type = 'button'; b.innerHTML = uiIcon('copy'); b.title = label; b.setAttribute('aria-label', label);
    if (focusKey) b.dataset.chatFocus = focusKey;
    status.setAttribute('role', 'status');
    var pending = false;
    b.onclick = function (e) {
      e.stopPropagation(); if (pending) return; pending = true; b.setAttribute('aria-busy', 'true'); status.textContent = '';
      copyWithFeedback(b, text, label, 'copy', status).then(function () { pending = false; b.setAttribute('aria-busy', 'false'); });
    };
    wrap.appendChild(b); wrap.appendChild(status); return wrap;
  }

  function promptText(value) { return window.GtmuxPromptIdentity.promptIdentity(value); }
  function promptObservations(text, turns) {
    var counts = new Map(); turns.forEach(function (turn) { if (promptText(turn.prompt) === promptText(text)) { var key = turn.time || ''; counts.set(key, (counts.get(key) || 0) + 1); } }); return counts;
  }
  function pendingPromptRecorded(echo, turns) {
    var additions = 0; promptObservations(echo.text, turns).forEach(function (count, time) { additions += Math.max(0, count - (echo.observed.get(time) || 0)); }); return additions > echo.priorPending;
  }
  function reconcilePendingPrompts(id, turns) {
    if (id && pendingPrompts[id]) pendingPrompts[id] = pendingPrompts[id].filter(function (echo) { return !pendingPromptRecorded(echo, turns); });
    reconcileUnconfirmedDraft(id, turns, null);
  }
  function refreshPendingConversation(id, follow) {
    if (isFocusPaneActive(id) && !$('chat').hidden && paneMode === 'chat') { drawChat(lastTurns); var scroll = $('chat').querySelector('.conv-scroll'); if (follow && scroll) scroll.scrollTop = scroll.scrollHeight; }
    else if (WB.on) WB.tiles.forEach(function (tile) { if (tile.id === id && tile.mode === 'chat') { renderTileChat(tile, tile.lastTurns || []); var scroll = tile.body.querySelector('.tile-chat'); if (follow && scroll) scroll.scrollTop = scroll.scrollHeight; } });
  }
  function beginPendingPrompt(id, text, sendId) {
    if (id && commandReceipts[id] && commandReceipts[id].some(function (r) { return r && r.status === 'done'; })) {
      commandReceipts[id] = commandReceipts[id].filter(function (r) { return r && r.status !== 'done'; });
      scheduleCommandReceiptCleanup(id);
    }
    var tile = WB.tiles.find(function (t) { return t.id === id; }), turns = isFocusPaneActive(id) ? lastTurns : tile && tile.lastTurns || [];
    reconcilePendingPrompts(id, turns); var list = pendingPrompts[id] || (pendingPrompts[id] = []);
    var echo = {id: sendId, text: text, delivered: false, observed: promptObservations(text, turns), priorPending: list.filter(function (e) { return promptText(e.text) === promptText(text); }).length};
    list.push(echo); if (list.length > 20) list.shift(); refreshPendingConversation(id, true); return echo;
  }
  function finishPendingPrompt(id, echo, delivered) {
    if (!delivered) pendingPrompts[id] = (pendingPrompts[id] || []).filter(function (e) { return e !== echo; });
    else echo.delivered = true;
    refreshPendingConversation(id);
  }
  function formatWebCommandDisplay(cmd, args) {
    var base = String((cmd && (cmd.slash || (cmd.action ? '/' + cmd.action : ''))) || '').trim();
    var extra = String(args || '').trim();
    return base && extra ? base + ' ' + extra : base;
  }
  var WEB_INTERACTIVE_SLASHES = {'/model': 1, '/models': 1, '/resume': 1, '/rewind': 1, '/permissions': 1, '/approvals': 1, '/sessions': 1};
  var WEB_NON_INTERACTIVE_BUILTINS = {
    '/clear': 1, '/new': 1, '/compact': 1, '/exit': 1, '/rename': 1, '/status': 1, '/cost': 1,
    '/context': 1, '/diff': 1, '/plan': 1, '/review': 1, '/goal': 1, '/boost': 1, '/grill-me': 1,
    '/schedule': 1, '/teamwork': 1, '/learn': 1, '/browser': 1
  };
  function isInteractiveSlashCommand(cmd, args) {
    if (!cmd) return false;
    var rawSlash = String(cmd.slash || '').trim();
    var parts = rawSlash ? rawSlash.split(/\s+/) : [];
    var head = (parts[0] || '').toLowerCase();
    var extra = String(args !== undefined ? args : (cmd.arguments || '')).trim();
    if (extra || parts.length > 1) return false;
    if (WEB_INTERACTIVE_SLASHES[head]) return true;
    if (WEB_NON_INTERACTIVE_BUILTINS[head]) return false;
    return cmd.interactive_tui === true;
  }
  function extractWebCommandOutput(before, after, slashLine) {
    function stripOuterBoxLine(line) {
      var m = /^(?:│|┃)\s?(.*?)\s?(?:│|┃)$/.exec(line);
      return m ? m[1].trim() : line;
    }
    function clean(raw) {
      return String(raw || '')
        .replace(/\x1b\[(?:0;)?2(?:;[0-9]+)*m[^\x1b]*(?:\x1b\[(?:0|22|)m|$)/g, '')
        .replace(/\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)/g, '')
        .replace(/\x1b\[[0-9;?]*[ -/]*[@-~]/g, '')
        .replace(/\r\n?/g, '\n')
        .split('\n')
        .map(function (l) { return stripOuterBoxLine(l.trim()); })
        .filter(function (l) {
          if (!l) return false;
          if (l === '>' || l === '❯' || l === '›' || l === '$' || l === '%') return false;
          if (/^[\s─━═┄┈╌—\-_=╭╮╰╯│┃┌┐└┘┼┬┴├┤]+$/.test(l)) return false;
          var low = l.toLowerCase();
          if (low.indexOf('? for shortcuts') !== -1 || low.indexOf('shift+tab to cycle') !== -1) return false;
          if (/^(?:>|❯|›)\s*(?:auto|plan|safe)\s+mode:/i.test(l)) return false;
          return true;
        });
    }
    var b = clean(before), a = clean(after);
    if (!a.length) return '';
    var normSlash = String(slashLine || '').trim().replace(/\s+/g, ' ');
    var cmdHead = normSlash.split(' ')[0] || '';
    var start = 0;
    while (start < b.length && start < a.length && b[start] === a[start]) start++;
    var bEnd = b.length, aEnd = a.length;
    while (bEnd > start && aEnd > start && b[bEnd - 1] === a[aEnd - 1]) { bEnd--; aEnd--; }
    var anchored = start > 0;
    if (start === 0 && bEnd) {
      var anchor = b[bEnd - 1];
      for (var i = aEnd - 1; i >= 0; i--) { if (a[i] === anchor) { start = i + 1; anchored = true; break; } }
    }
    var delta = a.slice(start, aEnd);
    if (!delta.length) return '';
    var cmdIdx = -1;
    for (var j = delta.length - 1; j >= 0; j--) {
      var norm = delta[j].replace(/^(?:>|❯|›|\$|%)\s+/, '').replace(/\s+/g, ' ').trim();
      if (norm === normSlash || (cmdHead && (norm === cmdHead || norm.indexOf(cmdHead + ' ') === 0))) { cmdIdx = j; break; }
    }
    if (cmdIdx >= 0) delta = delta.slice(cmdIdx + 1);
    else if (!b.length || !anchored) return '';
    var out = [], total = 0;
    for (var k = 0; k < delta.length && out.length < 6; k++) {
      var stripped = delta[k].replace(/^(?:└|╰|⎿|├|│)\s*/, '').trim();
      if (!stripped) continue;
      if (total + stripped.length > 600) {
        var rem = 600 - total;
        if (rem > 1) out.push(stripped.slice(0, rem - 1) + '…');
        break;
      }
      out.push(stripped); total += stripped.length;
    }
    return out.join('\n');
  }
  function countWebConversationalTurns(id, explicitTurns) {
    var tile = WB.tiles.find(function (t) { return t.id === id; });
    var turnsForPane = Array.isArray(explicitTurns) ? explicitTurns : (isFocusPaneActive(id) ? lastTurns : (tile && tile.lastTurns) || []);
    var count = 0;
    for (var i = 0; i < turnsForPane.length; i++) {
      if (turnsForPane[i] && turnsForPane[i].kind !== 'command') count++;
    }
    return count;
  }
  function webTailConversationalTurnKey(turns) {
    if (!Array.isArray(turns)) return '';
    for (var i = turns.length - 1; i >= 0; i--) {
      var t = turns[i];
      if (t && t.kind !== 'command') {
        return String(t.session_id || '') + '\x00' + String(t.time || '') + '\x00' + String(t.prompt || '').trim();
      }
    }
    return '';
  }
  function isPaneChatLoaded(id) {
    if (isFocusPaneActive(id)) return !!chatLoaded;
    var tile = WB.tiles.find(function (t) { return t.id === id; });
    return !!(tile && tile.chatLoaded);
  }
  function paneTurnsSnapshot(id) {
    if (isFocusPaneActive(id)) return lastTurns;
    var tile = WB.tiles.find(function (t) { return t.id === id; });
    return (tile && tile.lastTurns) || [];
  }
  function backfillPaneReceiptTailKeys(id, turns) {
    if (!id || !commandReceipts[id]) return;
    var tailKey = webTailConversationalTurnKey(turns);
    commandReceipts[id].forEach(function (r) {
      if (r && r.priorTailTurnKey === undefined && typeof r.priorConversationalTurns !== 'number') {
        r.priorTailTurnKey = tailKey;
      }
    });
  }
  function isWebDoneReceiptRetired(r, convTurns, nowMs) {
    if (!r || r.status !== 'done') return false;
    if (!r.pinned && typeof r.completedAt === 'number' && nowMs - r.completedAt >= COMMAND_RECEIPT_DONE_TTL_MS) return true;
    if (typeof r.priorTailTurnKey === 'string') {
      return webTailConversationalTurnKey(convTurns) !== r.priorTailTurnKey;
    }
    if (typeof r.priorConversationalTurns === 'number' && convTurns.length > r.priorConversationalTurns) return true;
    return false;
  }
  function scheduleCommandReceiptCleanup(id) {
    if (!id) return;
    if (commandReceiptTimers[id]) { clearTimeout(commandReceiptTimers[id]); delete commandReceiptTimers[id]; }
    var list = commandReceipts[id];
    if (!list || !list.length) return;
    var nextExp = Infinity;
    for (var i = 0; i < list.length; i++) {
      var r = list[i];
      if (r && r.status === 'done' && !r.pinned && typeof r.completedAt === 'number') {
        var exp = r.completedAt + COMMAND_RECEIPT_DONE_TTL_MS;
        if (exp < nextExp) nextExp = exp;
      }
    }
    if (!isFinite(nextExp)) return;
    var delay = Math.max(0, nextExp - Date.now());
    commandReceiptTimers[id] = setTimeout(function () {
      delete commandReceiptTimers[id];
      var cur = commandReceipts[id];
      if (!cur || !cur.length) return;
      var cutoff = Date.now();
      var filtered = cur.filter(function (item) {
        return !(item && item.status === 'done' && !item.pinned && typeof item.completedAt === 'number' && cutoff - item.completedAt >= COMMAND_RECEIPT_DONE_TTL_MS);
      });
      var changed = filtered.length !== cur.length;
      if (filtered.length) commandReceipts[id] = filtered;
      else delete commandReceipts[id];
      scheduleCommandReceiptCleanup(id);
      if (changed) refreshPendingConversation(id, false);
    }, delay);
  }
  function dismissCommandReceipt(id, receiptId) {
    var list = commandReceipts[id];
    if (!list || !list.length) return;
    var next = list.filter(function (item) { return item && item.id !== receiptId; });
    if (next.length === list.length) return;
    if (next.length) commandReceipts[id] = next;
    else delete commandReceipts[id];
    scheduleCommandReceiptCleanup(id);
    refreshPendingConversation(id, false);
  }
  function pinCommandReceipt(id, receiptId, pinned) {
    var list = commandReceipts[id];
    if (!list) return;
    for (var i = 0; i < list.length; i++) {
      if (list[i] && list[i].id === receiptId) {
        list[i].pinned = !!pinned;
        break;
      }
    }
    scheduleCommandReceiptCleanup(id);
  }
  function recordCommandReceipt(id, entry) {
    if (!id || !entry) return;
    var list = (commandReceipts[id] || []).filter(function (r) { return r && r.status !== 'done'; });
    if (entry.priorTailTurnKey === undefined && isPaneChatLoaded(id)) {
      entry.priorTailTurnKey = webTailConversationalTurnKey(paneTurnsSnapshot(id));
    }
    list.push(entry);
    if (list.length > 20) list.shift();
    commandReceipts[id] = list;
    scheduleCommandReceiptCleanup(id);
    refreshPendingConversation(id, true);
  }
  function updateCommandReceipt(id, sendId, patch) {
    var list = commandReceipts[id];
    if (!list) return;
    for (var i = list.length - 1; i >= 0; i--) {
      if (list[i].id === sendId) {
        Object.assign(list[i], patch);
        if (patch && patch.status === 'done' && typeof list[i].completedAt !== 'number') {
          list[i].completedAt = Date.now();
        }
        break;
      }
    }
    scheduleCommandReceiptCleanup(id);
    refreshPendingConversation(id, true);
  }
  function countWebPersistedCommandTurns(id, command) {
    var tile = WB.tiles.find(function (t) { return t.id === id; });
    var turnsForPane = isFocusPaneActive(id) ? lastTurns : (tile && tile.lastTurns) || [];
    var norm = String(command || '').trim().replace(/\s+/g, ' ');
    if (!norm) return 0;
    var count = 0;
    for (var i = 0; i < turnsForPane.length; i++) {
      var t = turnsForPane[i];
      if (t && t.kind === 'command' && String(t.prompt || '').trim().replace(/\s+/g, ' ') === norm) count++;
    }
    return count;
  }
  function visibleWebCommandReceipts(id, turns, nowMs) {
    var list = commandReceipts[id] || [];
    if (!list.length) return [];
    var now = typeof nowMs === 'number' ? nowMs : Date.now();
    var persisted = [];
    var convTurns = [];
    (turns || []).forEach(function (t) {
      if (!t) return;
      if (t.kind === 'command') persisted.push(t);
      else convTurns.push(t);
    });
    var active = list.filter(function (r) { return !isWebDoneReceiptRetired(r, convTurns, now); });
    if (active.length !== list.length && nowMs === undefined) {
      if (active.length) commandReceipts[id] = active;
      else delete commandReceipts[id];
      scheduleCommandReceiptCleanup(id);
    }
    if (!active.length || !persisted.length) return active;
    var persistedCounts = {};
    persisted.forEach(function (t) {
      var k = String(t.prompt || '').trim().replace(/\s+/g, ' ');
      persistedCounts[k] = (persistedCounts[k] || 0) + 1;
    });
    var seenByNorm = {};
    return active.filter(function (r) {
      if (r.status === 'failed') return true;
      var norm = String(r.command || '').trim().replace(/\s+/g, ' ');
      if (typeof r.priorPersisted === 'number') {
        var ordinal = seenByNorm[norm] || 0;
        seenByNorm[norm] = ordinal + 1;
        return (persistedCounts[norm] || 0) <= r.priorPersisted + ordinal;
      }
      return !persisted.some(function (t) {
        if (String(t.prompt || '').trim().replace(/\s+/g, ' ') !== norm) return false;
        if (!t.time) return true;
        var ms = Date.parse(t.time);
        return isNaN(ms) || ms >= r.at - 5000;
      });
    });
  }
  function commandEventRowEl(opts) {
    var row = el('div', 'chat-cmd-row' + (opts.status === 'failed' ? ' is-error' : ''));
    row.setAttribute('data-testid', opts.testId || 'chat-command-row');
    var head = el('div', 'chat-cmd-head');
    head.appendChild(el('span', 'chat-cmd-prefix', '>'));
    head.appendChild(el('code', 'chat-cmd-text', opts.command || ''));
    var statusText = opts.status === 'running' ? T('Running…', '执行中…') : opts.status === 'failed' ? T('Failed', '未执行') : '✓';
    head.appendChild(el('span', 'chat-cmd-status', statusText));
    if (opts.onDismiss && opts.status !== 'running') {
      var dismissBtn = el('button', 'chat-cmd-dismiss', '');
      dismissBtn.type = 'button';
      dismissBtn.setAttribute('data-testid', 'chat-command-dismiss');
      dismissBtn.setAttribute('aria-label', T('Dismiss command receipt', '关闭命令回执'));
      dismissBtn.innerHTML = uiIcon('close');
      dismissBtn.onclick = opts.onDismiss;
      head.appendChild(dismissBtn);
    }
    row.appendChild(head);
    var body = String(opts.status === 'failed' ? (opts.error || '') : (opts.output || '')).trim();
    var lines = body ? body.split('\n') : [];
    var canCollapse = lines.length > 3 || body.length > 220;
    var outWrap = el('div', 'chat-cmd-out');
    outWrap.appendChild(el('span', 'chat-cmd-branch', '└'));
    var foot = null;
    function ensureFoot() {
      if (!foot) { foot = el('div', 'chat-cmd-foot'); row.appendChild(foot); }
      return foot;
    }
    if (body) {
      var expanded = !!opts.pinned;
      var pre = el('pre', 'chat-cmd-body', canCollapse && !expanded ? lines.slice(0, 3).join('\n') : body);
      outWrap.appendChild(pre);
      row.appendChild(outWrap);
      if (canCollapse) {
        var toggle = el('button', 'chat-cmd-link', expanded ? T('Collapse', '收起') : T('Show all (' + lines.length + ' lines)', '展开全部（' + lines.length + ' 行）'));
        toggle.type = 'button';
        toggle.setAttribute('data-testid', 'chat-command-expand');
        toggle.onclick = function () {
          expanded = !expanded;
          pre.textContent = expanded ? body : lines.slice(0, 3).join('\n');
          toggle.textContent = expanded ? T('Collapse', '收起') : T('Show all (' + lines.length + ' lines)', '展开全部（' + lines.length + ' 行）');
          if (opts.onExpandedChange) opts.onExpandedChange(expanded);
        };
        ensureFoot().appendChild(toggle);
      }
    } else if (opts.status === 'done') {
      outWrap.appendChild(el('span', 'chat-cmd-body', opts.interactive ? T('Opened live view', '已打开实时画面') : T('Command executed', '命令已执行')));
      row.appendChild(outWrap);
    }
    if (opts.interactive && opts.onLive) {
      var liveBtn = el('button', 'chat-cmd-link', '');
      liveBtn.appendChild(el('span', '', T('Live view', '实时画面')));
      var liveIc = el('span', 'chat-cmd-link-icon', ''); liveIc.setAttribute('aria-hidden', 'true'); liveIc.innerHTML = uiIcon('right'); liveBtn.appendChild(liveIc);
      liveBtn.type = 'button';
      liveBtn.setAttribute('data-testid', 'chat-command-live');
      liveBtn.onclick = opts.onLive;
      ensureFoot().appendChild(liveBtn);
    }
    if ((opts.interactive || !body) && opts.onTerminal) {
      var termBtn = el('button', 'chat-cmd-link', '');
      termBtn.appendChild(el('span', '', T('View Terminal', '查看终端')));
      var termIc = el('span', 'chat-cmd-link-icon', ''); termIc.setAttribute('aria-hidden', 'true'); termIc.innerHTML = uiIcon('right'); termBtn.appendChild(termIc);
      termBtn.type = 'button';
      termBtn.setAttribute('data-testid', 'chat-command-terminal');
      termBtn.onclick = opts.onTerminal;
      ensureFoot().appendChild(termBtn);
    }
    return row;
  }
  function openChatLiveForPane(id) {
    if (!id) return;
    var a = isFocusPaneActive(id) && curAgent ? curAgent : byId(lastAgents, id);
    if (!a || !hasPane(a)) return;
    var scope = livePaneScope(a);
    var observed = a.observed_conversation && JSON.stringify([a.observed_conversation.home_id, a.observed_conversation.session_id]);
    var state = chatLive[id];
    if (!state || state.scope !== scope) state = freshLiveReader(id, scope, observed);
    state.open = true;
    if (isFocusPaneActive(id) && !$('chat').hidden && paneMode === 'chat') {
      var main = $('chat').querySelector(':scope > .conversation-main');
      if (main) syncChatLive(main, a, function () { return !$('chat').hidden && paneMode === 'chat' && isFocusPaneActive(a.pane_id) && curAgent && !!curAgent.status; });
    } else if (WB.on) {
      WB.tiles.forEach(function (tile) {
        if (tile.id === id && tile.mode === 'chat') {
          var host = tile.body && tile.body.querySelector(':scope > .conversation-main');
          if (host) syncChatLive(host, tile.agent || a, function () { return tile.mode === 'chat'; });
        }
      });
    }
  }
  function appendPendingPrompts(host, id, agent, turns) {
    var local = pendingPrompts[id] || [];
    local.forEach(function (echo) {
      var turn = conversationTurn({prompt: echo.text}, agent, -1, {}, '', false); turn.classList.add('pending-prompt');
      var status = document.createElement('span'); status.className = 'pending-prompt-note'; status.textContent = echo.delivered ? T('Sent', '已发送') : T('Sending…', '正在发送…');
      var footer = turn.querySelector('.message-meta'); footer.insertBefore(status, footer.firstChild); host.appendChild(turn);
    });
    var tile = WB.tiles.find(function (t) { return t.id === id; });
    var turnsForPane = Array.isArray(turns) ? turns : (isFocusPaneActive(id) ? lastTurns : (tile && tile.lastTurns) || []);
    visibleWebCommandReceipts(id, turnsForPane).forEach(function (rec) {
      host.appendChild(commandEventRowEl({
        testId: 'chat-command-receipt',
        command: rec.command,
        output: rec.output,
        status: rec.status,
        error: rec.error,
        interactive: rec.interactive,
        pinned: !!rec.pinned,
        onDismiss: function () { dismissCommandReceipt(id, rec.id); },
        onExpandedChange: function (exp) { pinCommandReceipt(id, rec.id, exp); },
        onLive: hasPane(agent) ? function () { openChatLiveForPane(id); } : null,
        onTerminal: hasPane(agent)
          ? (isFocusPaneActive(id) ? function () { setMode('term'); } : (tile ? function () { setTileMode(tile, 'term'); } : null))
          : null,
      }));
    });
    var normPrompt = function (s) { return String(s || '').replace(/\s+/g, ' ').replace(/(?:\.\.\.|…)+$/, '').trim(); };
    var localNorms = local.map(function (e) { return normPrompt(e.text); }).filter(Boolean);
    var lastTurn = turnsForPane.length > 0 ? turnsForPane[turnsForPane.length - 1] : null;
    var lastTurnHasReply = !!(lastTurn && (String(lastTurn.response || '').trim() || (Array.isArray(lastTurn.segments) && lastTurn.segments.some(function (s) { return String((s && s.text) || '').trim(); }))));
    var activePersistedNorm = lastTurn && (!lastTurnHasReply || (agent && agent.status === 'working')) ? normPrompt(lastTurn.prompt) : '';
    if (activePersistedNorm) localNorms.push(activePersistedNorm);
    ((agent && agent.queued_prompts) || []).forEach(function (text) {
      var qn = normPrompt(text);
      if (!qn) return;
      if (localNorms.some(function (ln) { return ln.indexOf(qn) === 0 || qn.indexOf(ln) === 0; })) return;
      var turn = conversationTurn({prompt: text}, agent, -1, {}, '', false);
      turn.classList.add('pending-prompt');
      turn.classList.add('chat-queued');
      var status = document.createElement('span'); status.className = 'pending-prompt-note chat-queued-note'; status.textContent = T('Queued', '排队中');
      var footer = turn.querySelector('.message-meta'); if (footer) footer.insertBefore(status, footer.firstChild);
      host.appendChild(turn);
    });
  }

  // Like the app, Live reads the current screen, never a previous transcript reply.
  function rememberServerClock(response) {
    var value = response.headers && response.headers.get && Date.parse(response.headers.get('Date'));
    if (value) { serverClock = value; serverClockAt = Date.now(); }
  }
  function liveDuration(agent) {
    if (!serverClock || agent.since_uncertain === true || !(agent.since > 0)) return '';
    var seconds = Math.floor((serverClock + Date.now() - serverClockAt) / 1000 - agent.since);
    if (seconds < 0) return '';
    if (seconds < 60) return seconds + T('s', '秒');
    var minutes = Math.floor(seconds / 60);
    return minutes < 60 ? minutes + T('m ', '分') + seconds % 60 + T('s', '秒') : Math.floor(minutes / 60) + T('h ', '小时') + minutes % 60 + T('m', '分');
  }
  var LIVE_DEFAULT_HEIGHT = 272, LIVE_MIN_HEIGHT = 144, LIVE_HEIGHT_STEP = 56, livePanelSequence = 0;
  // xterm's default ANSI entries. Appearance supplies the host palette where present.
  var LIVE_ANSI_PALETTE = ['#2e3436', '#cc0000', '#4e9a06', '#c4a000', '#3465a4', '#75507b', '#06989a', '#d3d7cf',
    '#555753', '#ef2929', '#8ae234', '#fce94f', '#729fcf', '#ad7fa8', '#34e2e2', '#eeeeec'];
  var liveColors = terminalLiveColors(null);
  function terminalLiveColors(theme) {
    var t = theme || {};
    return {
      foreground: t.foreground || '#d6d6da',
      background: t.background || GHOSTTY.bg,
      palette: LIVE_ANSI_PALETTE.map(function (fallback, index) {
        var color = t.palette && t.palette[index];
        return /^#[0-9a-f]{6}$/i.test(color) ? color : fallback;
      }),
    };
  }
  function applyLiveColors(node, colors) {
    function set(name, value) {
      if (colors) node.style.setProperty(name, value);
      else node.style.removeProperty(name);
    }
    set('--terminal-bg', colors && colors.background);
    set('--live-terminal-fg', colors && colors.foreground);
    LIVE_ANSI_PALETTE.forEach(function (_, index) {
      set('--terminal-ansi-' + index, colors && colors.palette[index]);
    });
  }
  // Only SGR carries style. Strip OSC, DCS and other terminal controls without
  // turning terminal bytes into markup, browser links or cursor commands.
  var LIVE_CONTROL = /\x1b\[([0-9;:]*)m|\x1b\[[0-?]*[ -\/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\|$)|\x1b[PX^_][^\x1b]*(?:\x1b\\|$)|\x1b\[[0-?]*[ -\/]*$|\x1b[ -\/]*[@-~]|[\x00-\x08\x0b-\x1f\x7f-\x9f]/g;
  function liveTail(value) {
    var raw = String(value || ''), rows = raw.split('\n');
    var plain = rows.map(function (row) { return row.replace(LIVE_CONTROL, ''); });
    var end = plain.length;
    while (end && !plain[end - 1].trim()) end--;
    var start = Math.max(0, end - 2000), text = plain.slice(start, end).join('\n');
    var spans = [], style = {}, offset = 0;
    if (text && raw.includes('\x1b')) {
      // Discarded rows and controls can advance the SGR state, but only
      // rendered spans decide whether a snapshot changed.
      for (var index = 0; index < end; index++) {
        var row = rows[index], visible = index >= start, m, last = 0;
        if (index > start) offset++;
        LIVE_CONTROL.lastIndex = 0;
        while ((m = LIVE_CONTROL.exec(row))) {
          if (visible) offset = recordLiveSpan(spans, offset, m.index - last, style);
          if (m[1] !== undefined) style = liveStyle(style, m[1]);
          last = LIVE_CONTROL.lastIndex;
        }
        if (visible) offset = recordLiveSpan(spans, offset, row.length - last, style);
      }
    }
    return {text: text, spans: spans, styles: spans.length ? JSON.stringify(spans) : ''};
  }
  function livePaletteColor(index) {
    var cube = [0, 95, 135, 175, 215, 255], n = index - 16;
    var gray = 8 + (index - 232) * 10;
    return index >= 232 ? liveRGB([gray, gray, gray]) : liveRGB([cube[Math.floor(n / 36)], cube[Math.floor(n / 6) % 6], cube[n % 6]]);
  }
  function liveRGB(rgb) { return 'rgb(' + rgb.join(', ') + ')'; }
  function liveExtendedColor(mode, values) {
    var size = mode === 5 ? 1 : mode === 2 ? 3 : 0;
    if (!size || values.length !== size || values.some(function (part) { return !/^\d{1,3}$/.test(part) || Number(part) > 255; })) return undefined;
    var colors = values.map(Number);
    return size === 1 ? colors[0] : liveRGB(colors);
  }
  function liveStyle(style, params) {
    var parts = params.split(';');
    for (var i = 0; i < parts.length; i++) {
      var sub = parts[i].split(':'), n = Number(sub[0]);
      if (n === 38 || n === 48) {
        var mode = Number(sub.length > 1 ? sub[1] : parts[i + 1]), values;
        if (sub.length > 1) {
          var hasSpace = mode === 2 && sub.length === 6 && (sub[2] === '' || sub[2] === '0');
          values = sub.slice(hasSpace ? 3 : 2);
        } else {
          var size = mode === 2 ? 3 : mode === 5 ? 1 : 0;
          values = parts.slice(i + 2, i + 2 + size);
          i += 1 + size;
        }
        var color = liveExtendedColor(mode, values);
        if (color !== undefined) style[n === 38 ? 'fg' : 'bg'] = color;
      } else if (sub.length !== 1) continue;
      else if (n === 0) style = {};
      else if (n >= 30 && n <= 37) style.fg = n - 30;
      else if (n >= 90 && n <= 97) style.fg = n - 90 + 8;
      else if (n >= 40 && n <= 47) style.bg = n - 40;
      else if (n >= 100 && n <= 107) style.bg = n - 100 + 8;
      else if (n === 39) style.fg = undefined;
      else if (n === 49) style.bg = undefined;
      else if (n === 1) style.bold = true;
      else if (n === 2) style.dim = true;
      else if (n === 22) style.bold = style.dim = false;
      else if (n === 4 || n === 24) style.underline = n === 4;
      else if (n === 7 || n === 27) style.inverse = n === 7;
    }
    return style;
  }
  function liveColor(value, bold) {
    // The existing xterm surface draws a bold 0–7 foreground with the bright palette.
    if (typeof value !== 'number') return value || '';
    if (value < 16) return bold && value < 8 ? value + 8 : value;
    return livePaletteColor(value);
  }
  function liveCSSColor(value) {
    return typeof value === 'number' ? 'var(--terminal-ansi-' + value + ', ' + LIVE_ANSI_PALETTE[value] + ')' : value;
  }
  function addLiveSpan(spans, start, end, appearance) {
    var last = spans[spans.length - 1];
    if (last && last.end === start && appearance.every(function (value, i) { return value === last.appearance[i]; })) last.end = end;
    else spans.push({start: start, end: end, appearance: appearance});
  }
  function recordLiveSpan(spans, offset, size, style) {
    if (!size) return offset;
    var fg = liveColor(style.fg, style.bold), bg = liveColor(style.bg, false);
    if (style.inverse) {
      var front = fg;
      fg = bg === '' ? 'var(--terminal-bg)' : bg;
      bg = front === '' ? 'var(--live-terminal-fg)' : front;
    }
    if (fg !== '' || bg !== '' || style.bold || style.dim || style.underline) {
      addLiveSpan(spans, offset, offset + size, [fg, bg, !!style.bold, !!style.dim, !!style.underline]);
    }
    return offset + size;
  }
  function renderLiveCapture(output, capture) {
    if (!capture.spans.length) { output.textContent = capture.text; return; }
    var fragment = document.createDocumentFragment(), offset = 0;
    capture.spans.forEach(function (run) {
      if (run.start > offset) fragment.append(capture.text.slice(offset, run.start));
      var [foreground, background, bold, dim, underline] = run.appearance;
      var span = el('span', '', capture.text.slice(run.start, run.end));
      span.style.color = liveCSSColor(foreground);
      span.style.backgroundColor = liveCSSColor(background);
      if (bold) span.style.fontWeight = 'bold';
      if (dim) span.style.opacity = '0.68';
      if (underline) span.style.textDecoration = 'underline';
      fragment.appendChild(span);
      offset = run.end;
    });
    if (capture.text.length > offset) fragment.append(capture.text.slice(offset));
    output.replaceChildren(fragment);
  }
  function liveResolvedColor(color, colors) {
    if (typeof color === 'number') color = colors.palette[color];
    if (color === 'var(--terminal-bg)') color = colors.background;
    if (color === 'var(--live-terminal-fg)') color = colors.foreground;
    if (!/^#[0-9a-f]{6}$/i.test(color)) return color;
    return liveRGB([1, 3, 5].map(function (index) { return parseInt(color.slice(index, index + 2), 16); }));
  }
  function visibleLiveStyles(capture, colors) {
    var spans = [], offset = 0;
    var defaults = [liveResolvedColor(colors.foreground, colors), liveResolvedColor(colors.background, colors), false, false, false];
    capture.spans.forEach(function (run) {
      var [fg, bg, bold, dim, underline] = run.appearance;
      if (run.start > offset) addLiveSpan(spans, offset, run.start, defaults);
      addLiveSpan(spans, run.start, run.end, [liveResolvedColor(fg, colors) || defaults[0], liveResolvedColor(bg, colors) || defaults[1], bold, dim, underline]);
      offset = run.end;
    });
    if (capture.text.length > offset) addLiveSpan(spans, offset, capture.text.length, defaults);
    return JSON.stringify(spans);
  }
  function sameLiveCapture(a, b, colorsA, colorsB) {
    if (!a || !b) return a === b;
    if (a.text !== b.text) return false;
    if (colorsA === colorsB && a.styles === b.styles) return true;
    return liveResolvedColor(colorsA.background, colorsA) === liveResolvedColor(colorsB.background, colorsB) &&
      visibleLiveStyles(a, colorsA) === visibleLiveStyles(b, colorsB);
  }
  function liveBounds(panel) {
    var host = panel.parentElement, body = host.parentElement, tile = body.closest('.tile');
    var bodyHeight = tile ? body.clientHeight : host.clientHeight;
    // Short tiles can use the header's space above the composer, inside the card.
    var compact = !!tile && bodyHeight < LIVE_MIN_HEIGHT;
    var max = compact ? Math.max(0, Math.floor(body.getBoundingClientRect().bottom - tile.getBoundingClientRect().top) - tile.clientTop) : bodyHeight;
    var min = compact ? (panel.source.hidden ? 58 : 76) : LIVE_MIN_HEIGHT;
    return {min: Math.min(max, min), max: max, compact: compact, bodyHeight: bodyHeight};
  }
  function paintLiveHeight(panel, state) {
    var bounds = liveBounds(panel), height = state.height || LIVE_DEFAULT_HEIGHT;
    panel.classList.toggle('live-compact', bounds.compact);
    if (bounds.compact) {
      height = Math.max(bounds.min, state.compactHeight || Math.round(bounds.min + (bounds.max - bounds.min) / 3));
      panel.style.setProperty('--live-available-height', bounds.max + 'px');
      panel.parentElement.style.setProperty('--live-body-height', bounds.bodyHeight + 'px');
    }
    panel.style.setProperty('--live-height', height + 'px');
    if (panel.parentElement && panel.parentElement.style) {
      var hasBgList = !bounds.compact && !panel.open && panel.bgList && !panel.bgList.hidden;
      if (hasBgList && panel.offsetHeight > 0) {
        panel.parentElement.style.setProperty('--live-strip-height', panel.offsetHeight + 'px');
      } else {
        panel.parentElement.style.removeProperty('--live-strip-height');
      }
    }
    panel.grip.setAttribute('aria-valuemin', bounds.min);
    panel.grip.setAttribute('aria-valuemax', bounds.max);
    panel.grip.setAttribute('aria-valuenow', Math.min(height, bounds.max));
    panel.grip.setAttribute('aria-disabled', bounds.min === bounds.max);
    panel.grip.tabIndex = bounds.min === bounds.max ? -1 : 0;
  }
  function installLiveResize(panel, state) {
    var grip = panel.grip, drag = null;
    function resize(target, bounds) {
      if (bounds.min === bounds.max) return;
      var height = Math.round(Math.min(bounds.max, Math.max(bounds.min, target)));
      if (bounds.compact) state.compactHeight = height; else state.height = height;
      paintLiveHeight(panel, state);
      if (!state.frozen) panel.output.scrollTop = panel.output.scrollHeight;
    }
    grip.onpointerdown = function (event) {
      var bounds = liveBounds(panel);
      if (event.button !== 0 || drag || bounds.min === bounds.max) return;
      drag = {id: event.pointerId, y: event.clientY, height: panel.getBoundingClientRect().height};
      grip.setPointerCapture(event.pointerId);
      grip.focus({preventScroll: true});
      event.preventDefault();
    };
    grip.onpointermove = function (event) {
      if (panel.open && drag && drag.id === event.pointerId) resize(drag.height + drag.y - event.clientY, liveBounds(panel));
    };
    grip.onlostpointercapture = function () { drag = null; };
    grip.onkeydown = function (event) {
      var bounds = liveBounds(panel), height = panel.getBoundingClientRect().height, next;
      if (event.key === 'ArrowUp') next = height + LIVE_HEIGHT_STEP;
      else if (event.key === 'ArrowDown') next = height - LIVE_HEIGHT_STEP;
      else if (event.key === 'Home') next = bounds.min;
      else if (event.key === 'End') next = bounds.max;
      else return;
      event.preventDefault();
      event.stopPropagation();
      resize(next, bounds);
    };
  }
  function liveSelection(panel, selection) {
    return selection && !selection.isCollapsed && panel.output.contains(selection.anchorNode) && panel.output.contains(selection.focusNode);
  }
  function freezeLive(panel, state) {
    if (!state.capture || !panel.displayedCapture || panel.captureRevision !== state.revision) return;
    // An equal capture can reuse already-painted nodes under the current
    // theme. Freeze the capture those nodes represent, even if a newer one was skipped.
    if (!state.frozen) {
      var capture = panel.displayedCapture;
      state.frozen = {
        capture: capture, latest: state.capture, colors: liveColors,
        updated: !sameLiveCapture(state.capture, capture, liveColors, liveColors),
      };
      applyLiveColors(panel.output, liveColors);
      panel.frozenColors = liveColors;
    }
    state.frozen.top = panel.output.scrollTop;
    state.frozen.left = panel.output.scrollLeft;
  }
  function freezeLiveSelection(panel, state) {
    if (!state.frozen && liveSelection(panel, window.getSelection())) freezeLive(panel, state);
  }
  function liveResetMarker(response) {
    var kind = response.headers.get('X-Gtmux-Session-Reset');
    if (!response.ok || (kind !== 'clear' && kind !== 'new')) return '';
    var generation = response.headers.get('X-Gtmux-Session-Reset-ID');
    return kind + ':' + (generation ? 'id:' + generation : response.headers.get('X-Gtmux-Session-Reset-At') || '');
  }
  function livePaneScope(agent) {
    return JSON.stringify([agent.pane_id, agent.agent, agent.home_id, agent.session_id]);
  }
  function freshLiveReader(id, scope, observed) {
    cancelRead('live:' + id);
    return chatLive[id] = {open: false, revision: 0, scope: scope, observed: observed};
  }
  // A failed history association cannot confirm the previous frame. Keep a
  // separate, fresh reader available for the pane's own authorized capture.
  function releaseUnconfirmedLive(agent, unassociated) {
    var id = agent && agent.pane_id, state = chatLive[id];
    if (!state || (!state.awaitingBinding && (!unassociated || state.unassociated))) return false;
    var fresh = freshLiveReader(id, state.scope, state.observed);
    fresh.unassociated = true;
    return true;
  }
  function confirmLiveTranscript(agent, turns, reset) {
    var id = agent.pane_id, state = chatLive[id];
    if (!id || agent.observed_conversation || agent.history_read_only) return false;
    var scope = livePaneScope(agent);
    if (!state || state.scope !== scope) state = freshLiveReader(id, scope);
    var latest = turns && turns[turns.length - 1], sid = latest && latest.session_id;
    // Older servers may send just the kind. A populated reset session that
    // becomes empty under that marker must release its old frame once.
    var clocklessClear = (reset === 'clear:' || reset === 'new:') &&
      state.reset === reset && state.hadTurns && turns && turns.length === 0;
    var changed = clocklessClear || (reset && reset !== state.reset) ||
      ((sid || state.awaitingBinding) && state.session && state.session !== sid);
    var redraw = changed || state.awaitingBinding;
    if (changed) state = freshLiveReader(id, state.scope, state.observed);
    if (turns && turns.length) state.hadTurns = true;
    if (reset) state.reset = reset;
    state.unassociated = false;
    state.awaitingBinding = false;
    if (sid) state.session = sid;
    return redraw;
  }
  function buildChatErrorCard(agent, opts) {
    if (!agent || !agent.error) return null;
    var box = el('div', 'chat-error');
    box.setAttribute('role', 'alert');
    box.appendChild(el('div', 'chat-error-head', T('⚠ Previous turn ended with an error', '⚠ 上一轮执行异常中断')));
    if (agent.error_text) box.appendChild(el('div', 'chat-error-text', agent.error_text));
    var canRetry = opts && opts.onRetry && hasPane(agent) && paneCanInput(agent.pane_id) && !observedReadOnly(agent);
    var canTerm = opts && opts.onTerminal && hasPane(agent);
    if (canRetry || canTerm) {
      var actions = el('div', 'chat-error-actions');
      if (canRetry) {
        var retry = el('button', 'chat-error-retry', T('Retry', '重试（继续）'));
        retry.type = 'button';
        retry.onclick = function () { opts.onRetry(); };
        actions.appendChild(retry);
      }
      if (canTerm) {
        var term = el('button', 'chat-error-term', T('View Terminal', '查看终端'));
        term.type = 'button';
        term.onclick = function () { opts.onTerminal(); };
        actions.appendChild(term);
      }
      box.appendChild(actions);
    }
    return box;
  }

  function chatBackgroundLabel(agent) {
    var items = agent && Array.isArray(agent.bg_items) ? agent.bg_items : null;
    var n = agent && agent.bg_count > 1 ? agent.bg_count : (items && items.length > 1 ? items.length : 1);
    var allSubagents = !!(items && items.length > 0 && items.every(function (it) { return it && it.kind === 'subagent'; }));
    if (allSubagents) {
      return n > 1
        ? T('⧗ ' + n + ' subagents running', '⧗ ' + n + ' 个子代理并行运行中')
        : T('⧗ Subagent running', '⧗ 子代理运行中');
    }
    return n > 1
      ? T('⧗ ' + n + ' background tasks running', '⧗ ' + n + ' 个后台任务运行中')
      : T('⧗ Background task running', '⧗ 后台任务运行中');
  }
  function syncChatLive(host, agent, valid) {
    var id = agent && agent.pane_id, panel = host.querySelector('.chat-live');
    if (panel && panel.dataset.pane !== id) { panel.remove(); panel = null; }
    if (!id) return;
    // Observation confidence and status can change on each roster read.
    // Only a change of pane/conversation identity retires the reader's choice.
    var observation = agent.observed_conversation;
    var scope = livePaneScope(agent);
    var observed = observation && JSON.stringify([observation.home_id, observation.session_id]);
    var state = chatLive[id], working = agent.status === 'working', bg = !!agent.bg;
    if (!state || state.scope !== scope || (observed && observed !== state.observed)) {
      state = freshLiveReader(id, scope, observed);
    }
    if (observed) state.session = observation.session_id;
    if (state.observed && !observed && !state.unassociated) {
      state.awaitingBinding = true;
      state.revision++;
      state.loading = false;
      cancelRead('live:' + id);
    }
    state.observed = observed;
    if (panel && panel.liveState !== state) { panel.remove(); panel = null; }
    if (panel) {
      panel.hidden = !!state.awaitingBinding;
      if (panel.hidden) panel.wasClosed = true;
    }
    if (state.awaitingBinding) return;
    if (state.status !== agent.status || state.since !== agent.since) {
      state.revision++; state.loading = false;
      cancelRead('live:' + id);
    }
    state.status = agent.status; state.since = agent.since; state.agent = agent; state.valid = valid;
    if (!hasPane(agent) || !agent.status) {
      state.capture = null; state.frozen = null; state.error = false;
      if (panel) {
        if (panel.parentElement && panel.parentElement.style) panel.parentElement.style.removeProperty('--live-strip-height');
        panel.remove();
      }
      return;
    }
    if (!working && !bg && !state.open) {
      if (panel) {
        if (panel.parentElement && panel.parentElement.style) panel.parentElement.style.removeProperty('--live-strip-height');
        panel.remove();
      }
      return;
    }
    if (!panel) {
      panel = el('details', 'chat-live'); panel.dataset.pane = id; panel.liveState = state;
      var summary = el('summary', 'live-summary'); summary.dataset.chatFocus = 'live-summary';
      var summaryRow = el('div', 'live-summary-row');
      var dot = el('span', 'live-dot'); dot.setAttribute('aria-hidden', 'true'); summaryRow.appendChild(dot);
      panel.statusLabel = el('strong'); summaryRow.appendChild(panel.statusLabel);
      panel.clock = el('span', 'live-clock'); summaryRow.appendChild(panel.clock);
      panel.bgBadge = el('span', 'live-bg-badge'); panel.bgBadge.hidden = true; summaryRow.appendChild(panel.bgBadge);
      panel.bgDetail = el('span', 'live-bg-detail'); panel.bgDetail.hidden = true; summaryRow.appendChild(panel.bgDetail);
      panel.action = el('span', 'live-action'); summaryRow.appendChild(panel.action);
      var chevron = el('span', 'live-chevron'); chevron.innerHTML = uiIcon('chevron'); summaryRow.appendChild(chevron);
      panel.bgList = el('ul', 'live-bg-list'); panel.bgList.hidden = true;
      summary.append(summaryRow, panel.bgList);
      panel.grip = el('div', 'live-resize'); panel.grip.dataset.chatFocus = 'live-resize';
      panel.grip.setAttribute('role', 'separator'); panel.grip.setAttribute('aria-orientation', 'horizontal');
      panel.grip.setAttribute('aria-label', T('Live terminal height', '实时终端高度'));
      panel.grip.title = T('Drag up or down to resize', '向上拉高或向下缩小');
      panel.tools = el('div', 'live-tools');
      panel.source = el('p', 'live-source');
      panel.update = el('span', 'live-update', T('New output', '有新输出')); panel.update.setAttribute('role', 'status');
      panel.resume = el('button', 'live-resume', T('Return to live', '回到实时')); panel.resume.type = 'button'; panel.resume.dataset.chatFocus = 'live-resume';
      panel.resume.title = panel.resume.textContent;
      panel.tools.append(panel.source, panel.update, panel.resume);
      panel.output = el('pre', 'live-output'); panel.output.id = 'live-output-' + (++livePanelSequence);
      panel.output.tabIndex = 0; panel.output.dataset.chatFocus = 'live-output';
      panel.output.setAttribute('aria-label', T('Live terminal output', '实时终端输出'));
      panel.grip.setAttribute('aria-controls', panel.output.id);
      panel.note = el('p', 'live-note'); panel.note.setAttribute('role', 'status');
      var content = el('div', 'live-contents'); content.append(panel.tools, panel.output, panel.note);
      panel.append(summary, panel.grip, content);
      installLiveResize(panel, state);
      panel.output.onscroll = function () {
        if (!panel.open || !panel.displayedCapture || !panel.output.clientHeight) return;
        if (state.frozen || panel.output.scrollHeight - panel.output.scrollTop - panel.output.clientHeight > 32) {
          freezeLive(panel, state);
          paintLiveTools(panel, state);
        }
      };
      panel.resume.onclick = function () {
        var selection = window.getSelection();
        if (liveSelection(panel, selection)) selection.removeAllRanges();
        state.frozen = null; paintLive(panel, state); panel.output.focus({preventScroll: true});
      };
      panel.output.onkeydown = function (event) {
        if (event.key === 'End' && state.frozen && !event.ctrlKey && !event.metaKey && !event.shiftKey) {
          event.preventDefault(); event.stopPropagation(); panel.resume.click();
        }
      };
      function disclose(open) {
        state.open = open; panel.open = open; paintLive(panel, state);
        if (open) pollChatLive(id);
        else {
          cancelRead('live:' + id);
          if (state.status !== 'working' && !(state.agent && state.agent.bg)) panel.remove();
        }
      }
      summary.onclick = function (event) {
        event.preventDefault(); disclose(!panel.open);
      };
      panel.onkeydown = function (event) {
        if (event.key !== 'Escape' || !panel.open) return;
        event.preventDefault(); event.stopPropagation(); disclose(false); summary.focus({preventScroll: true});
      };
      panel.open = !!state.open;
      host.appendChild(panel);
    }
    if (panel.open !== !!state.open) panel.open = !!state.open;
    paintLive(panel, state);
    if (state.open) pollChatLive(id);
  }
  function paintLiveTools(panel, state) {
    var pendingHistory = !!(state.agent.observed_conversation || state.agent.history_read_only);
    panel.source.hidden = !pendingHistory;
    panel.source.textContent = pendingHistory ? T('Current pane ', '当前窗格 ') + state.agent.pane_id + T(' · History association unconfirmed', ' · 历史对话关联待确认') : '';
    panel.source.title = panel.source.textContent;
    panel.resume.hidden = !state.frozen;
    panel.update.hidden = !state.frozen || !state.frozen.updated;
    panel.tools.hidden = !pendingHistory && !state.frozen;
  }
  function paintLive(panel, state) {
    var bg = !!(state.agent && state.agent.bg);
    panel.dataset.status = state.status;
    if (bg) panel.dataset.bg = '1'; else delete panel.dataset.bg;
    if (state.status !== 'working' && bg) {
      panel.statusLabel.textContent = chatBackgroundLabel(state.agent);
      panel.clock.textContent = '';
      if (panel.bgBadge) { panel.bgBadge.hidden = true; panel.bgBadge.textContent = ''; }
    } else {
      panel.statusLabel.textContent = LABEL[state.status] || state.status;
      panel.clock.textContent = liveDuration(state.agent);
      if (panel.bgBadge) {
        panel.bgBadge.hidden = !bg;
        panel.bgBadge.textContent = bg ? chatBackgroundLabel(state.agent) : '';
      }
    }
    var bgItems = bg && state.agent && Array.isArray(state.agent.bg_items) && state.agent.bg_items.length > 0
      ? state.agent.bg_items : null;
    if (panel.bgDetail) {
      var bgText = bg && !bgItems && state.agent.bg_text ? state.agent.bg_text : '';
      panel.bgDetail.hidden = !bgText;
      panel.bgDetail.textContent = bgText;
      panel.bgDetail.title = bgText;
    }
    if (panel.bgList) {
      if (bgItems) {
        panel.bgList.hidden = false;
        var sig = JSON.stringify(bgItems);
        if (panel.bgList.dataset.sig !== sig) {
          panel.bgList.dataset.sig = sig;
          panel.bgList.innerHTML = '';
          bgItems.forEach(function (it) {
            var li = el('li', 'live-bg-item');
            var dot = el('span', 'live-bg-dot'); dot.setAttribute('aria-hidden', 'true');
            var lbl = el('span', 'live-bg-label', it.label || '');
            li.append(dot, lbl);
            if (it.detail) {
              var det = el('span', 'live-bg-item-detail', it.detail);
              li.appendChild(det);
            }
            panel.bgList.appendChild(li);
          });
        }
      } else {
        panel.bgList.hidden = true;
        panel.bgList.dataset.sig = '';
        panel.bgList.innerHTML = '';
      }
    }
    panel.action.textContent = state.open ? T('Collapse', '收起') : T('Live output', '展开实时输出');
    freezeLiveSelection(panel, state);
    paintLiveTools(panel, state);
    paintLiveHeight(panel, state);
    if (!panel.open) { panel.wasClosed = true; return; }
    var frozenColors = state.frozen ? state.frozen.colors : null;
    if (panel.frozenColors !== frozenColors) {
      if (frozenColors || panel.frozenColors) applyLiveColors(panel.output, frozenColors);
      panel.frozenColors = frozenColors;
    }
    var colors = frozenColors || liveColors;
    var capture = state.frozen ? state.frozen.capture : state.capture;
    var captured = capture && capture.text ? capture : null;
    var text = captured ? captured.text : (state.error ? T('Live output is unavailable.', '暂时无法读取实时输出。') : state.loading ? T('Loading live output…', '正在加载实时输出…') : T('Waiting for output…', '等待实时输出…'));
    var changed = panel.displayedText !== text || !sameLiveCapture(panel.displayedCapture, captured, colors, colors);
    if (changed) {
      if (captured) renderLiveCapture(panel.output, captured); else panel.output.textContent = text;
      panel.displayedCapture = captured; panel.displayedText = text;
    }
    panel.captureRevision = state.revision;
    panel.note.hidden = !state.error; panel.note.textContent = state.error ? (captured ? T('Update failed. Showing the last capture; retrying…', '更新失败，显示上次内容，正在重试…') : T('Retrying automatically…', '正在自动重试…')) : '';
    if (!state.frozen) panel.output.scrollTop = panel.output.scrollHeight;
    else if (changed || panel.wasClosed) {
      panel.output.scrollTop = state.frozen.top; panel.output.scrollLeft = state.frozen.left;
    }
    panel.wasClosed = false;
  }
  function paintLivePanels(id, state) {
    document.querySelectorAll('.chat-live').forEach(function (panel) { if (panel.dataset.pane === id && panel.liveState === state) paintLive(panel, state); });
  }
  function receiveLiveCapture(state, capture) {
    var frozen = state.frozen;
    // Only accepted captures change the update badge. Preserve the last
    // comparison when the same output is polled under a different theme.
    if (frozen) {
      if (!sameLiveCapture(capture, frozen.latest, liveColors, liveColors)) {
        frozen.updated = !sameLiveCapture(capture, frozen.capture, liveColors, frozen.colors);
      }
      frozen.latest = capture;
    }
    state.capture = capture;
    state.error = false;
  }
  function pollChatLive(id) {
    var state = chatLive[id]; if (!state || state.awaitingBinding || !state.open || !state.status || !state.valid()) return;
    runRead('live:' + id, function (signal) {
      var revision = state.revision, current = currentRead('live:' + id, signal);
      function active() { return current() && state.revision === revision && state.open && state.status && state.valid(); }
      state.loading = true; paintLivePanels(id, state);
      return api('/api/pane?id=' + encodeURIComponent(id), {signal: signal}).then(function (r) {
        if (!active()) return null;
        if (r.status === 401) { token = null; safeStorageRemove(TOKEN_KEY); gate('expired'); return null; }
        if (r.status === 403 || r.status === 404) {
          state.capture = null; state.frozen = null; state.error = true; return null;
        }
        if (!r.ok) throw new Error('live capture'); return r.json();
      }).then(function (capture) {
        if (!capture || !active()) return;
        receiveLiveCapture(state, liveTail(capture.text));
      }).catch(function () { if (active()) state.error = true; }).finally(function () {
        if (state.revision === revision) state.loading = false;
        if (active()) paintLivePanels(id, state);
      });
    }, 15000, function () {
      if (state.open && state.status && state.valid()) { state.loading = false; state.error = true; paintLivePanels(id, state); }
    });
  }

  // Keyboard navigation stays in the conversation reading column.
  var curTurnIdx = 0;
  function selectTurn(idx, scrollIt) {
    var turns = lastTurns || []; if (!turns.length) return;
    curTurnIdx = Math.max(0, Math.min(turns.length - 1, idx));
    if (scrollIt) { var el = $('cturn-' + curTurnIdx); if (el) el.scrollIntoView({block: 'start', behavior: 'smooth'}); }
  }
  // Shared by focused chat and board tiles: one transcript, one set of affordances.
  function turnSegments(t) {
    return (t.segments && t.segments.length ? t.segments : [{text: t.response || '', steps: t.steps || []}]).filter(function (segment) { return segment.text || segment.steps && segment.steps.length; });
  }
  function turnKeyFor(t, currentAgent, idx) {
    var stable = window.GtmuxTrace && window.GtmuxTrace.turnBookmarkKey && window.GtmuxTrace.turnBookmarkKey(t, currentAgent || {});
    return stable || (t.session_id || (currentAgent && currentAgent.pane_id) || 'legacy') + '-' + (t.record_id || t.time || idx);
  }
  function conversationIdentity(t,agent) { var stable=window.GtmuxTrace && window.GtmuxTrace.turnBookmarkKey && window.GtmuxTrace.turnBookmarkKey(t,agent||{});return stable||JSON.stringify([t.session_id||'',t.record_id||t.time||t.turn_ordinal||t.prompt||'']); }
  function readingAnchor(scroll) {
    if(!scroll)return null;
    var top=scroll.getBoundingClientRect().top,node=Array.from(scroll.querySelectorAll('.cturn')).find(function(n){return n.getBoundingClientRect().bottom>top;});
    return node?{key:node.dataset.turnIdentity,offset:node.getBoundingClientRect().top-top}:null;
  }
  function hasPrependedTurns(scroll,turns,agent) {
    var first=scroll&&scroll.querySelector('.cturn');
    return first&&turns.length&&first.dataset.turnIdentity!==conversationIdentity(turns[0],agent)&&turns.some(function(t){return conversationIdentity(t,agent)===first.dataset.turnIdentity;});
  }
  function restoreReadingAnchor(scroll,anchor) {
    if(!anchor)return;
    var node=Array.from(scroll.querySelectorAll('.cturn')).find(function(n){return n.dataset.turnIdentity===anchor.key;});
    if(node)scroll.scrollTop+=node.getBoundingClientRect().top-scroll.getBoundingClientRect().top-anchor.offset;
  }
  function conversationTurn(t, currentAgent, idx, expanded, separator, focused, onUpdate) {
    var turnKey = turnKeyFor(t, currentAgent, idx);
    var ct = document.createElement('article'); ct.className = 'cturn'; ct.dataset.turnIdentity=conversationIdentity(t,currentAgent); ct.dataset.turnIndex = String(idx); if (focused) ct.id = 'cturn-' + idx;
    if (separator) ct.appendChild(sepEl(separator));
    if (t.kind === 'command') {
      var segOut = turnSegments(t).map(function (s) { return s.text || ''; }).filter(Boolean).join('\n') || t.response || '';
      ct.classList.add('cturn-command');
      ct.appendChild(commandEventRowEl({
        testId: 'chat-command-row',
        command: t.prompt || '',
        output: segOut,
        status: 'done',
      }));
      return ct;
    }
    if (t.prompt) {
      if (isSystemWakePrompt(t.prompt, t.from)) {
        var sw = document.createElement('div');
        sw.className = 'system-wake-row';
        sw.setAttribute('data-testid', 'chat-system-wake');
        var swHead = document.createElement('div');
        swHead.className = 'system-wake-head';
        var swIcon = document.createElement('span');
        swIcon.className = 'system-wake-icon';
        swIcon.setAttribute('aria-hidden', 'true');
        swIcon.innerHTML = '<svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M9 1.5L3.5 9h4.5l-1 5.5L12.5 7H8l1-5.5z"/></svg>';
        var swLabel = document.createElement('span');
        swLabel.className = 'system-wake-label';
        swLabel.textContent = T('gtmux · System wake', 'gtmux · 系统唤醒');
        swHead.appendChild(swIcon);
        swHead.appendChild(swLabel);
        var swBody = document.createElement('div');
        swBody.className = 'system-wake-body';
        swBody.textContent = t.prompt;
        sw.appendChild(swHead);
        sw.appendChild(swBody);
        sw.appendChild(messageMeta(t.prompt, t.time, null));
        ct.appendChild(sw);
      } else {
        var ur = document.createElement('div'); ur.className = 'urow';
        var us = document.createElement('div'); us.className = 'message-stack user-message';
        var ub = document.createElement('div'); ub.className = 'ububble'; ub.appendChild(mdRender(t.prompt, {codeKey: 'prompt-'+turnKey, session_id: t.session_id || currentAgent.session_id, home_id: currentAgent.home_id || ''})); us.appendChild(ub);
        us.appendChild(messageMeta(t.prompt, t.time, t.from));
        ur.appendChild(us); ur.appendChild(speakerAvatar(t.from ? t.from.kind : 'user', t.from || {}, t.from ? senderAvatarEl(t.from, 26) : userAvatarEl(26))); ct.appendChild(ur);
      }
    }
    // A stitched HQ history may contain several different agent sessions.
    var a = Object.assign({}, currentAgent, {agent: t.agent || currentAgent.agent, profileTurn: {session_id: t.session_id, time: t.time}});
    turnSegments(t).forEach(function (seg, k) {
      if (seg.text) {
        var ar = document.createElement('div'); ar.className = 'arow'; ar.appendChild(speakerAvatar('agent', a, avatarEl(a, 28, false)));
        var as = document.createElement('div'); as.className = 'message-stack assistant-message';
        var ab = document.createElement('div'); ab.className = 'abubble'; ab.appendChild(mdRender(seg.text, {codeKey: 'reply-'+turnKey+'-'+k, session_id: t.session_id || currentAgent.session_id, home_id: currentAgent.home_id || ''})); as.appendChild(ab);
        as.appendChild(messageMeta(seg.text)); ar.appendChild(as); ct.appendChild(ar);
      }
      if (seg.steps && seg.steps.length) {
        var key = turnKey + '-' + k;
        ct.appendChild(toolStepsEl(seg.steps, !!expanded[key], function () {
          expanded[key] = !expanded[key];
          if (onUpdate) onUpdate(); else if (focused) drawChat(lastTurns);
        }, key, expanded, {session_id:t.session_id || currentAgent.session_id,home_id:currentAgent.home_id || ''}));
      }
    });
    return ct;
  }
  function messageMeta(value, timestamp, from) {
    var meta = document.createElement('div'); meta.className = 'message-meta';
    if (from) meta.appendChild(senderNoteEl(from));
    var date = timestamp && new Date(timestamp);
    if (date && !isNaN(date.getTime())) {
      var time = document.createElement('time'); time.setAttribute('datetime', date.toISOString()); time.textContent = sepTime(date); meta.appendChild(time);
    }
    meta.appendChild(bubbleActions(value)); return meta;
  }
  var dialogSequence = 0;
  function hqMattersButton() {
    var btn = el('button', 'hq-matters-btn', T('HQ Hub', 'HQ 中心'));
    btn.type = 'button';
    btn.setAttribute('aria-label', T('Open HQ Hub', '打开 HQ 中心'));
    btn.setAttribute('data-testid', 'hq-hub-btn');
    btn.onclick = function (e) { e.stopPropagation(); openHQMatters(); };
    return btn;
  }
  function findWritableHQ() {
    var supervisors = lastAgents.filter(isHQPane);
    var hq = supervisors[0];
    return (hq && paneCanInput(hq.pane_id)) ? hq : null;
  }
  function hqUnavailableNotice() {
    var supervisors = lastAgents.filter(isHQPane);
    return supervisors.length
      ? T('HQ session is read-only. Open a writable HQ session to send instructions.', '当前 HQ 会话为只读，无法预填指令。')
      : T('HQ session is offline. Start gtmux hq to send instructions.', 'HQ 会话当前离线，请先启动 gtmux hq。');
  }
  function prefillHQComposer(text) {
    var hq = findWritableHQ();
    if (!hq) return false;
    openAgent(hq, 'chat');
    if (paneComposer && paneComposer.el) {
      var preservedExisting = false;
      if (window.GtmuxHQHub && typeof window.GtmuxHQHub.applyComposerPrefill === 'function') {
        var prefillResult = window.GtmuxHQHub.applyComposerPrefill(paneComposer, text);
        preservedExisting = !!(prefillResult && prefillResult.preservedExisting);
      } else {
        if (typeof paneComposer.focus === 'function') paneComposer.focus();
        var ta = paneComposer.input || paneComposer.el.querySelector('textarea');
        if (ta) {
          var hasExisting = !!(ta.value && ta.value.trim());
          if (!hasExisting) {
            ta.value = text;
            ta.dispatchEvent(new Event('input', {bubbles: true}));
          } else if (text != null && String(text).trim()) {
            preservedExisting = true;
          }
          var placeCaretAtEnd = function () {
            if (ta.isConnected === false) return;
            if (typeof paneComposer.focus === 'function') paneComposer.focus();
            else ta.focus();
            var end = ta.value.length;
            if (typeof ta.setSelectionRange === 'function') ta.setSelectionRange(end, end);
            ta.scrollTop = ta.scrollHeight;
          };
          placeCaretAtEnd();
          if (typeof requestAnimationFrame === 'function') requestAnimationFrame(placeCaretAtEnd);
          setTimeout(placeCaretAtEnd, 0);
        }
      }
      if (preservedExisting) {
        var noticeText = T('Kept your existing draft in the composer.', '已保留输入框中的原有草稿。');
        if (typeof paneComposer.showNotice === 'function') {
          paneComposer.showNotice(noticeText);
        } else {
          var noteEl = paneComposer.el.querySelector('.cx-note');
          if (noteEl) {
            noteEl.textContent = noticeText;
            noteEl.className = 'cx-note info';
            noteEl.hidden = false;
          }
        }
      }
    }
    return true;
  }
  var HQ_HUB_GEOM_KEY = 'gtmux.hqHub.geometry';
  var HQ_HUB_MIN_W = 420;
  var HQ_HUB_MIN_H = 340;
  var HQ_HUB_MARGIN = 12;
  var HQ_HUB_WIDE_W = 880;
  var activeHQHub = null;

  function defaultHQHubGeometry(vw, vh) {
    var maxW = Math.max(320, vw - 2 * HQ_HUB_MARGIN);
    var maxH = Math.max(260, vh - 2 * HQ_HUB_MARGIN);
    var w = Math.min(maxW, Math.max(Math.min(760, maxW), Math.min(1080, Math.round(vw * 0.64))));
    var h = Math.min(maxH, Math.max(Math.min(540, maxH), Math.min(860, Math.round(vh * 0.8))));
    return {
      left: Math.max(HQ_HUB_MARGIN, Math.round((vw - w) / 2)),
      top: Math.max(HQ_HUB_MARGIN, Math.round((vh - h) / 2)),
      width: w,
      height: h,
      maximized: false,
    };
  }
  function clampHQHubGeometry(geom, vw, vh) {
    var def = defaultHQHubGeometry(vw, vh);
    if (!geom || typeof geom !== 'object') return def;
    var maxW = Math.max(320, vw - 2 * HQ_HUB_MARGIN);
    var maxH = Math.max(260, vh - 2 * HQ_HUB_MARGIN);
    var minW = Math.min(HQ_HUB_MIN_W, maxW);
    var minH = Math.min(HQ_HUB_MIN_H, maxH);
    var rawW = Number(geom.width), rawH = Number(geom.height);
    var width = isFinite(rawW) && rawW > 0 ? Math.round(Math.max(minW, Math.min(maxW, rawW))) : def.width;
    var height = isFinite(rawH) && rawH > 0 ? Math.round(Math.max(minH, Math.min(maxH, rawH))) : def.height;
    var maxLeft = Math.max(HQ_HUB_MARGIN, vw - width - HQ_HUB_MARGIN);
    var maxTop = Math.max(HQ_HUB_MARGIN, vh - height - HQ_HUB_MARGIN);
    var rawL = Number(geom.left), rawT = Number(geom.top);
    var left = isFinite(rawL) ? Math.round(Math.max(HQ_HUB_MARGIN, Math.min(maxLeft, rawL))) : Math.max(HQ_HUB_MARGIN, Math.round((vw - width) / 2));
    var top = isFinite(rawT) ? Math.round(Math.max(HQ_HUB_MARGIN, Math.min(maxTop, rawT))) : Math.max(HQ_HUB_MARGIN, Math.round((vh - height) / 2));
    return {left: left, top: top, width: width, height: height, maximized: !!geom.maximized};
  }
  function loadHQHubGeometry(vw, vh) {
    try {
      var raw = localStorage.getItem(HQ_HUB_GEOM_KEY);
      if (raw) return clampHQHubGeometry(JSON.parse(raw), vw, vh);
    } catch (e) {}
    return defaultHQHubGeometry(vw, vh);
  }
  function saveHQHubGeometry(geom) {
    try {
      localStorage.setItem(HQ_HUB_GEOM_KEY, JSON.stringify({
        left: Math.round(geom.left),
        top: Math.round(geom.top),
        width: Math.round(geom.width),
        height: Math.round(geom.height),
        maximized: !!geom.maximized,
      }));
    } catch (e) {}
  }

  function openHQMatters(initialMatterID, initialTab) {
    if (!SHARE.all || (!window.GtmuxHQMatter && !window.GtmuxHQHub && !window.GtmuxHQMachine && !window.GtmuxHQInsights)) return;
    if (activeHQHub && activeHQHub.sheet && activeHQHub.sheet.el && activeHQHub.sheet.el.open) {
      if (initialMatterID || initialTab) activeHQHub.navigate(initialMatterID, initialTab);
      if (activeHQHub.sheet.el.focus) activeHQHub.sheet.el.focus();
      return activeHQHub;
    }
    var vw = window.innerWidth || 1280;
    var vh = window.innerHeight || 800;
    var desktopFloating = vw > 600;
    var sheet = browserDialog(T('HQ Hub', 'HQ 中心'), {floating: desktopFloating});
    sheet.el.classList.add('hq-matters-dialog');
    var credential = token, closed = false, requestSeq = 0;
    var cleanupFloating = null;
    var syncMaxButton = null;
    sheet.onClose = function () {
      closed = true;
      requestSeq++;
      if (cleanupFloating) { cleanupFloating(); cleanupFloating = null; }
      if (activeHQHub && activeHQHub.sheet === sheet) activeHQHub = null;
    };
    function alive(seq) { return !closed && sheet.el.open && credential === token && seq === requestSeq; }

    if (desktopFloating) {
      sheet.el.classList.add('hq-hub-floating');
      sheet.el.setAttribute('data-testid', 'hq-hub-window');
      var geom = loadHQHubGeometry(vw, vh);
      var maxBtn = document.createElement('button');
      maxBtn.type = 'button';
      maxBtn.className = 'dialog-action hq-hub-max';
      maxBtn.setAttribute('data-testid', 'hq-hub-maximize');
      sheet.head.insertBefore(maxBtn, sheet.closeBtn);

      syncMaxButton = function () {
        var label = geom.maximized ? T('Restore size', '还原窗口大小') : T('Maximize', '最大化');
        maxBtn.innerHTML = uiIcon(geom.maximized ? 'shrink' : 'expand');
        maxBtn.title = label;
        maxBtn.setAttribute('aria-label', label);
        maxBtn.setAttribute('aria-pressed', String(!!geom.maximized));
      };
      function applyGeometry() {
        var curW = window.innerWidth || 1280;
        var curH = window.innerHeight || 800;
        geom = clampHQHubGeometry(geom, curW, curH);
        sheet.el.classList.toggle('is-maximized', !!geom.maximized);
        var effectiveW = geom.maximized ? Math.max(320, curW - 2 * HQ_HUB_MARGIN) : geom.width;
        sheet.el.classList.toggle('is-wide', effectiveW >= HQ_HUB_WIDE_W);
        if (!geom.maximized) {
          sheet.el.style.left = geom.left + 'px';
          sheet.el.style.top = geom.top + 'px';
          sheet.el.style.width = geom.width + 'px';
          sheet.el.style.height = geom.height + 'px';
        } else {
          sheet.el.style.left = '';
          sheet.el.style.top = '';
          sheet.el.style.width = '';
          sheet.el.style.height = '';
        }
        syncMaxButton();
      }
      function toggleMaximize() {
        geom.maximized = !geom.maximized;
        applyGeometry();
        saveHQHubGeometry(geom);
      }
      maxBtn.onclick = function (e) { e.stopPropagation(); toggleMaximize(); };

      var interactionCleanup = null;
      function beginInteraction(mode, dir, startEv) {
        if (startEv.button !== undefined && startEv.button !== 0) return;
        startEv.preventDefault();
        var curW = window.innerWidth || 1280;
        var curH = window.innerHeight || 800;
        if (geom.maximized) {
          if (mode === 'drag') {
            geom.maximized = false;
            geom = clampHQHubGeometry({
              left: Math.round(startEv.clientX - geom.width / 2),
              top: Math.max(HQ_HUB_MARGIN, Math.round(startEv.clientY - 22)),
              width: geom.width,
              height: geom.height,
              maximized: false,
            }, curW, curH);
          } else {
            var r = sheet.el.getBoundingClientRect ? sheet.el.getBoundingClientRect() : null;
            geom.maximized = false;
            geom = clampHQHubGeometry({
              left: r && r.width > 0 ? r.left : HQ_HUB_MARGIN,
              top: r && r.height > 0 ? r.top : HQ_HUB_MARGIN,
              width: r && r.width > 0 ? r.width : (curW - 2 * HQ_HUB_MARGIN),
              height: r && r.height > 0 ? r.height : (curH - 2 * HQ_HUB_MARGIN),
              maximized: false,
            }, curW, curH);
          }
          applyGeometry();
        }
        var startX = startEv.clientX;
        var startY = startEv.clientY;
        var startGeom = {left: geom.left, top: geom.top, width: geom.width, height: geom.height};
        var maxW = Math.max(320, curW - 2 * HQ_HUB_MARGIN);
        var maxH = Math.max(260, curH - 2 * HQ_HUB_MARGIN);
        var minW = Math.min(HQ_HUB_MIN_W, maxW);
        var minH = Math.min(HQ_HUB_MIN_H, maxH);
        sheet.el.classList.add('is-interacting');
        function onMove(ev) {
          var dx = ev.clientX - startX;
          var dy = ev.clientY - startY;
          if (mode === 'drag') {
            geom.left = startGeom.left + dx;
            geom.top = startGeom.top + dy;
          } else {
            var left = startGeom.left, top = startGeom.top, width = startGeom.width, height = startGeom.height;
            if (dir.indexOf('e') !== -1) {
              width = Math.max(minW, Math.min(curW - HQ_HUB_MARGIN - left, startGeom.width + dx));
            }
            if (dir.indexOf('s') !== -1) {
              height = Math.max(minH, Math.min(curH - HQ_HUB_MARGIN - top, startGeom.height + dy));
            }
            if (dir.indexOf('w') !== -1) {
              var right = startGeom.left + startGeom.width;
              left = Math.max(HQ_HUB_MARGIN, Math.min(right - minW, startGeom.left + dx));
              width = right - left;
            }
            if (dir.indexOf('n') !== -1) {
              var bottom = startGeom.top + startGeom.height;
              top = Math.max(HQ_HUB_MARGIN, Math.min(bottom - minH, startGeom.top + dy));
              height = bottom - top;
            }
            geom.left = left; geom.top = top; geom.width = width; geom.height = height;
          }
          applyGeometry();
        }
        function endInteraction() {
          sheet.el.classList.remove('is-interacting');
          if (interactionCleanup) { interactionCleanup(); interactionCleanup = null; }
          saveHQHubGeometry(geom);
        }
        window.addEventListener('pointermove', onMove);
        window.addEventListener('pointerup', endInteraction);
        window.addEventListener('pointercancel', endInteraction);
        interactionCleanup = function () {
          window.removeEventListener('pointermove', onMove);
          window.removeEventListener('pointerup', endInteraction);
          window.removeEventListener('pointercancel', endInteraction);
        };
      }

      sheet.head.addEventListener('pointerdown', function (ev) {
        if (ev.target && ev.target.closest && ev.target.closest('button')) return;
        beginInteraction('drag', '', ev);
      });
      sheet.head.addEventListener('dblclick', function (ev) {
        if (ev.target && ev.target.closest && ev.target.closest('button')) return;
        toggleMaximize();
      });
      ['n', 's', 'e', 'w', 'ne', 'nw', 'se', 'sw'].forEach(function (dir) {
        var handle = document.createElement('div');
        handle.className = 'hq-hub-resize hq-hub-resize-' + dir;
        handle.setAttribute('data-resize', dir);
        handle.setAttribute('data-testid', 'hq-hub-resize-' + dir);
        handle.setAttribute('aria-hidden', 'true');
        handle.addEventListener('pointerdown', function (ev) {
          ev.stopPropagation();
          beginInteraction('resize', dir, ev);
        });
        sheet.el.appendChild(handle);
      });

      function onWinResize() { applyGeometry(); }
      window.addEventListener('resize', onWinResize);
      cleanupFloating = function () {
        if (interactionCleanup) { interactionCleanup(); interactionCleanup = null; }
        window.removeEventListener('resize', onWinResize);
      };
      applyGeometry();
    }

    var tabs = [
      {id: 'matters', label: T('Matters', '事项')},
      {id: 'board', label: T('Board', '态势板')},
      {id: 'knowledge', label: T('Knowledge', '知识库')},
      {id: 'events', label: T('Events', '事件流')},
      {id: 'machine', label: T('Machine', '机器')},
      {id: 'insights', label: T('Insights', '会话洞察')},
    ];
    var activeTab = initialTab && tabs.some(function (tb) { return tb.id === initialTab; }) ? initialTab : 'matters';
    var boardState = {data: null};
    var kbState = {query: '', topic: '', sort: 'recent', data: null, subtab: 'knowledge'};
    var calState = {
      data: null,
      error: '',
      notice: '',
      busyAbout: '',
      omissionSubmitting: false,
      omissionError: '',
      omissionDraft: {what: '', about: '', harm: 'medium', why: ''},
      savingFeedbackIds: {},
      savedFeedbackIds: {},
    };
    var eventsState = {severity: '', acts: false};
    var machineState = {sortBy: 'rss', ascending: false, showIdle: false, copiedPid: null, data: null};
    var insightsState = {
      days: 30,
      agent: '',
      project: '',
      showDormant: false,
      loading: false,
      error: '',
      data: null,
      reviewLoading: false,
      reviewError: '',
      kbError: '',
      savingRecIds: {},
      savedRecIds: {},
    };

    var tablist = document.createElement('div');
    tablist.className = 'hq-hub-tabs';
    tablist.setAttribute('role', 'tablist');
    tablist.setAttribute('aria-label', T('HQ sections', 'HQ 分区'));
    var panelId = 'hq-hub-panel-' + (++dialogSequence);
    sheet.body.id = panelId;
    sheet.body.setAttribute('role', 'tabpanel');

    var tabButtons = {};
    function syncTabState() {
      tabs.forEach(function (tb) {
        var btn = tabButtons[tb.id];
        var on = tb.id === activeTab;
        btn.classList.toggle('is-active', on);
        btn.setAttribute('aria-selected', String(on));
        btn.tabIndex = on ? 0 : -1;
      });
      if (tabButtons[activeTab]) {
        sheet.body.setAttribute('aria-labelledby', tabButtons[activeTab].id);
      }
    }

    var hubNotice = el('div', 'hq-hub-notice');
    hubNotice.setAttribute('role', 'status');
    hubNotice.setAttribute('data-testid', 'hq-hub-notice');
    hubNotice.hidden = true;
    function showHQHubNotice(msg) {
      hubNotice.textContent = msg || '';
      hubNotice.hidden = !msg;
    }
    function clearHQHubNotice() {
      hubNotice.textContent = '';
      hubNotice.hidden = true;
    }

    function selectTab(id) {
      clearHQHubNotice();
      activeTab = id;
      syncTabState();
      if (id === 'matters') loadList();
      else if (id === 'board') loadBoard();
      else if (id === 'knowledge') {
        if (kbState.subtab === 'calibration') loadCalibration();
        else loadKnowledge();
      }
      else if (id === 'events') loadEvents();
      else if (id === 'machine') loadMachine();
      else if (id === 'insights') loadInsights(false);
    }

    tabs.forEach(function (tb, idx) {
      var btn = el('button', 'hq-hub-tab', tb.label);
      btn.type = 'button';
      btn.id = panelId + '-tab-' + tb.id;
      btn.setAttribute('role', 'tab');
      btn.setAttribute('aria-controls', panelId);
      btn.setAttribute('data-hq-tab', tb.id);
      btn.onclick = function () { selectTab(tb.id); };
      btn.onkeydown = function (e) {
        var next = -1;
        if (e.key === 'ArrowRight') next = (idx + 1) % tabs.length;
        else if (e.key === 'ArrowLeft') next = (idx - 1 + tabs.length) % tabs.length;
        else if (e.key === 'Home') next = 0;
        else if (e.key === 'End') next = tabs.length - 1;
        if (next >= 0) {
          e.preventDefault();
          var target = tabButtons[tabs[next].id];
          target.focus();
          selectTab(tabs[next].id);
        }
      };
      tabButtons[tb.id] = btn;
      tablist.appendChild(btn);
    });
    sheet.el.insertBefore(tablist, sheet.body);
    sheet.el.insertBefore(hubNotice, sheet.body);
    syncTabState();

    function renderTabError(msg, retryFn, leadingEl) {
      sheet.body.innerHTML = '';
      if (leadingEl) sheet.body.appendChild(leadingEl);
      var box = el('div', 'hq-hub-error');
      box.appendChild(el('p', 'hq-matters-empty', msg));
      if (typeof retryFn === 'function') {
        var retry = el('button', 'dialog-secondary', T('Retry', '重试'));
        retry.type = 'button';
        retry.onclick = retryFn;
        box.appendChild(retry);
      }
      sheet.body.appendChild(box);
    }

    var proposalState = { data: null, busyId: '', error: '' };
    function renderMattersAndProposals() {
      if (!proposalState.data || closed || activeTab !== 'matters') return;
      sheet.body.innerHTML = '';
      var proposals = proposalState.data.overview && Array.isArray(proposalState.data.overview.proposals)
        ? proposalState.data.overview.proposals
        : [];
      var tray = null;
      if (proposals.length && window.GtmuxHQHub && typeof window.GtmuxHQHub.renderProposalsTray === 'function') {
        tray = window.GtmuxHQHub.renderProposalsTray(document, proposals, {
          zh: ZH,
          busyId: proposalState.busyId,
          error: proposalState.error,
          onAct: actOnProposal,
          onOpenCalibration: function () {
            kbState.subtab = 'calibration';
            selectTab('knowledge');
          },
        });
      }
      sheet.body.appendChild(window.GtmuxHQMatter.renderMatterList(document, proposalState.data, {
        zh: ZH,
        afterBlocking: tray,
        onSelect: function (id) { loadMatter(id); },
      }));
    }
    function actOnProposal(proposal, action, extra) {
      if (!proposal || !proposal.id || proposalState.busyId) return;
      proposalState.busyId = proposal.id;
      proposalState.error = '';
      renderMattersAndProposals();
      var payload = {id: proposal.id, action: action};
      var reason = extra && typeof extra === 'object'
        ? String(extra.reason || '').trim()
        : (typeof extra === 'string' ? extra.trim() : '');
      if (reason) payload.reason = reason;
      return api('/api/hq/proposals/act', {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify(payload),
      }).then(function (res) {
        if (closed) return;
        if (res.status === 401) { token = null; sheet.el.close(); gate('expired'); return; }
        if (!res.ok) throw new Error('status-' + res.status);
        proposalState.busyId = '';
        proposalState.error = '';
        loadList();
      }).catch(function () {
        if (closed) return;
        proposalState.busyId = '';
        proposalState.error = T('Could not update proposal. Please retry.', '暂时无法处理该建议，请重试。');
        renderMattersAndProposals();
      });
    }
    function loadList() {
      var seq = ++requestSeq;
      sheet.body.innerHTML = '';
      sheet.body.appendChild(el('p', 'hq-matters-empty', T('Loading HQ matters…', '正在加载 HQ 事项…')));
      api('/api/hq/workspace').then(function (res) {
        if (!alive(seq)) return null;
        if (res.status === 401) { token = null; sheet.el.close(); gate('expired'); return null; }
        if (!res.ok) throw new Error('status-' + res.status);
        return res.json();
      }).then(function (data) {
        if (!data || !alive(seq)) return;
        proposalState.data = data;
        proposalState.busyId = '';
        proposalState.error = '';
        renderMattersAndProposals();
      }).catch(function () {
        if (!alive(seq)) return;
        renderTabError(T('Unable to load HQ matters.', '暂时无法读取 HQ 事项。'), loadList);
      });
    }
    function loadMatter(id) {
      var seq = ++requestSeq;
      sheet.body.innerHTML = '';
      sheet.body.appendChild(el('p', 'hq-matters-empty', T('Loading matter…', '正在加载事项…')));
      api('/api/hq/workspace?matter=' + encodeURIComponent(id)).then(function (res) {
        if (!alive(seq)) return null;
        if (res.status === 401) { token = null; sheet.el.close(); gate('expired'); return null; }
        if (!res.ok) throw new Error('status-' + res.status);
        return res.json();
      }).then(function (detail) {
        if (!detail || !alive(seq)) return;
        var supervisors = lastAgents.filter(isHQPane);
        var canPrefill = !!(supervisors[0] && paneCanInput(supervisors[0].pane_id));
        sheet.body.innerHTML = '';
        sheet.body.appendChild(window.GtmuxHQMatter.renderMatterDetail(document, detail, {
          zh: ZH,
          canPrefill: canPrefill,
          onBack: loadList,
          onPrefill: function (text) {
            if (!findWritableHQ()) return showHQHubNotice(hqUnavailableNotice());
            sheet.restoreFocus = false;
            sheet.el.close();
            prefillHQComposer(text);
          },
        }));
      }).catch(function () {
        if (!alive(seq)) return;
        renderTabError(T('Unable to load this matter.', '暂时无法读取该事项。'), function () { loadMatter(id); });
      });
    }
    function focusHQHubPane(pane) {
      if (!pane) return;
      var target = byId(lastAgents, pane) || {pane_id: pane, source: 'tmux'};
      sheet.restoreFocus = false;
      sheet.el.close();
      if (WB.on && isWide()) {
        var tile = addTile(target);
        if (tile) flashTile(tile);
      } else {
        openAgent(target);
      }
    }
    function renderBoard(data) {
      if (!data || closed || activeTab !== 'board') return;
      sheet.body.innerHTML = '';
      sheet.body.appendChild(window.GtmuxHQHub.renderBoardView(document, data, {
        zh: ZH,
        renderMarkdown: function (src) {
          return mdRender(src, {
            onWikilink: function (ref) {
              kbState.subtab = 'knowledge';
              kbState.query = ref;
              selectTab('knowledge');
            },
          });
        },
        onFocusPane: focusHQHubPane,
        onPrefillHQ: function (promptText) {
          if (!findWritableHQ()) return showHQHubNotice(hqUnavailableNotice());
          sheet.restoreFocus = false;
          sheet.el.close();
          prefillHQComposer(promptText);
        },
        onRefresh: loadBoard,
      }));
    }
    function loadBoard() {
      var seq = ++requestSeq;
      sheet.body.innerHTML = '';
      sheet.body.appendChild(el('p', 'hq-matters-empty', T('Loading situation board…', '正在加载态势板…')));
      api('/api/hq/board').then(function (res) {
        if (!alive(seq)) return null;
        if (res.status === 401) { token = null; sheet.el.close(); gate('expired'); return null; }
        if (!res.ok) throw new Error('status-' + res.status);
        return res.json();
      }).then(function (data) {
        if (!data || !alive(seq)) return;
        boardState.data = data;
        renderBoard(data);
      }).catch(function () {
        if (!alive(seq)) return;
        renderTabError(T('Unable to load situation board.', '暂时无法读取态势板。'), loadBoard);
      });
    }
    function makeKnowledgeSubtabs() {
      var bar = document.createElement('div');
      bar.className = 'hq-kb-subtabs';
      bar.setAttribute('role', 'tablist');
      bar.setAttribute('aria-label', T('Knowledge and calibration views', '知识与调教视图'));
      [
        {id: 'knowledge', label: T('Knowledge Base', '知识库'), testid: 'hq-kb-subtab-knowledge'},
        {id: 'calibration', label: T('HQ Calibration', 'HQ 调教'), testid: 'hq-kb-subtab-calibration'},
      ].forEach(function (st) {
        var on = kbState.subtab === st.id;
        var btn = el('button', 'hq-kb-subtab' + (on ? ' is-active' : ''), st.label);
        btn.type = 'button';
        btn.setAttribute('role', 'tab');
        btn.setAttribute('aria-selected', String(on));
        btn.setAttribute('data-testid', st.testid);
        btn.onclick = function () {
          if (kbState.subtab === st.id) return;
          kbState.subtab = st.id;
          if (st.id === 'calibration') loadCalibration();
          else loadKnowledge();
        };
        bar.appendChild(btn);
      });
      return bar;
    }
    function renderCalibration() {
      if (closed || activeTab !== 'knowledge' || kbState.subtab !== 'calibration') return;
      sheet.body.innerHTML = '';
      sheet.body.appendChild(makeKnowledgeSubtabs());
      if (!calState.data || !window.GtmuxHQHub || typeof window.GtmuxHQHub.renderCalibrationPanel !== 'function') {
        sheet.body.appendChild(el('p', 'hq-matters-empty', T('Calibration data unavailable.', '暂时无法读取 HQ 调教数据。')));
        return;
      }
      sheet.body.appendChild(window.GtmuxHQHub.renderCalibrationPanel(document, calState.data, {
        zh: ZH,
        busyAbout: calState.busyAbout,
        omissionSubmitting: calState.omissionSubmitting,
        omissionError: calState.omissionError,
        omissionDraft: calState.omissionDraft,
        savingFeedbackIds: calState.savingFeedbackIds,
        savedFeedbackIds: calState.savedFeedbackIds,
        notice: calState.notice,
        error: calState.error,
        onRefresh: loadCalibration,
        onOverride: updateCalibrationOverride,
        onOmissionDraftChange: function (draft) { calState.omissionDraft = draft; },
        onReportOmission: reportCalibrationOmission,
        onSaveToKB: saveFeedbackToKB,
      }));
    }
    function loadCalibration() {
      var seq = ++requestSeq;
      calState.error = '';
      sheet.body.innerHTML = '';
      sheet.body.appendChild(makeKnowledgeSubtabs());
      sheet.body.appendChild(el('p', 'hq-matters-empty', T('Loading HQ calibration…', '正在加载 HQ 调教数据…')));
      api('/api/hq/calibration').then(function (res) {
        if (!alive(seq)) return null;
        if (res.status === 401) { token = null; sheet.el.close(); gate('expired'); return null; }
        if (!res.ok) throw new Error('status-' + res.status);
        return res.json();
      }).then(function (snap) {
        if (!snap || !alive(seq)) return;
        calState.data = snap;
        calState.busyAbout = '';
        calState.omissionSubmitting = false;
        calState.omissionError = '';
        renderCalibration();
      }).catch(function () {
        if (!alive(seq)) return;
        sheet.body.innerHTML = '';
        sheet.body.appendChild(makeKnowledgeSubtabs());
        var box = el('div', 'hq-hub-error');
        box.appendChild(el('p', 'hq-matters-empty', T('Unable to load HQ calibration.', '暂时无法读取 HQ 调教数据。')));
        var retry = el('button', 'dialog-secondary', T('Retry', '重试'));
        retry.type = 'button';
        retry.onclick = loadCalibration;
        box.appendChild(retry);
        sheet.body.appendChild(box);
      });
    }
    function updateCalibrationOverride(about, mode) {
      if (!about || calState.busyAbout) return;
      calState.busyAbout = about;
      calState.error = '';
      calState.notice = '';
      renderCalibration();
      api('/api/hq/calibration/override', {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({about: about, mode: mode}),
      }).then(function (res) {
        if (closed) return null;
        if (res.status === 401) { token = null; sheet.el.close(); gate('expired'); return null; }
        if (!res.ok) throw new Error('status-' + res.status);
        return res.json();
      }).then(function (snap) {
        if (!snap || closed) return;
        calState.busyAbout = '';
        calState.data = snap;
        calState.notice = T('Updated category proactivity override.', '已更新分类主动度设置。');
        renderCalibration();
      }).catch(function () {
        if (closed) return;
        calState.busyAbout = '';
        calState.error = T('Could not update category override. Please retry.', '更新分类设置失败，请重试。');
        renderCalibration();
      });
    }
    function reportCalibrationOmission(payload) {
      if (!payload || !payload.what || calState.omissionSubmitting) return;
      calState.omissionDraft = {
        what: payload.what || '',
        about: payload.about || '',
        harm: payload.harm || 'medium',
        why: payload.why || '',
      };
      calState.omissionSubmitting = true;
      calState.omissionError = '';
      calState.error = '';
      calState.notice = '';
      renderCalibration();
      api('/api/hq/calibration/omission', {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({
          what: payload.what,
          about: payload.about || '',
          harm: payload.harm || 'medium',
          why: payload.why || '',
        }),
      }).then(function (res) {
        if (closed) return null;
        if (res.status === 401) { token = null; sheet.el.close(); gate('expired'); return null; }
        if (!res.ok) throw new Error('status-' + res.status);
        return res.json();
      }).then(function (snap) {
        if (!snap || closed) return;
        calState.omissionSubmitting = false;
        calState.omissionError = '';
        calState.omissionDraft = {what: '', about: '', harm: 'medium', why: ''};
        calState.data = (snap && snap.snapshot && typeof snap.snapshot === 'object') ? snap.snapshot : snap;
        calState.notice = T('Recorded HQ omission for calibration.', '已记录漏报并更新校准状态。');
        renderCalibration();
      }).catch(function () {
        if (closed) return;
        calState.omissionSubmitting = false;
        calState.omissionError = T('Could not record omission. Please retry.', '提交漏报失败，请重试。');
        renderCalibration();
      });
    }
    function saveFeedbackToKB(item) {
      if (!item) return;
      var fid = String(item.id || '');
      if (fid && (calState.savingFeedbackIds[fid] || calState.savedFeedbackIds[fid])) return;
      var parts = [];
      if (item.about) parts.push('[' + item.about + ']');
      if (item.what) parts.push(String(item.what).trim());
      var feedbackNote = String(item.words || item.why || '').trim();
      if (feedbackNote) parts.push('— ' + feedbackNote);
      var lesson = parts.join(' ').trim();
      if (!lesson) return;
      if (fid) calState.savingFeedbackIds[fid] = true;
      calState.error = '';
      calState.notice = '';
      renderCalibration();
      var topic = String(item.outcome || '').toLowerCase() === 'taken' ? 'best-practices' : 'corrections';
      api('/api/hq/knowledge/capture', {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({topic: topic, lesson: lesson}),
      }).then(function (res) {
        if (closed) return null;
        if (res.status === 401) { token = null; sheet.el.close(); gate('expired'); return null; }
        return res.json().catch(function () { return {}; }).then(function (body) {
          return {ok: res.ok, status: res.status, body: body};
        });
      }).then(function (result) {
        if (!result || closed) return;
        if (fid) delete calState.savingFeedbackIds[fid];
        if (!result.ok) {
          calState.error = (result.body && result.body.error) || T('Could not save feedback to Knowledge Base.', '保存到知识库失败，请重试。');
          renderCalibration();
          return;
        }
        if (fid) calState.savedFeedbackIds[fid] = true;
        calState.notice = T('Saved to Knowledge Base inbox for HQ to organize.', '已保存到知识库待处理线索，HQ 将整理为长期规则。');
        renderCalibration();
      }).catch(function () {
        if (closed) return;
        if (fid) delete calState.savingFeedbackIds[fid];
        calState.error = T('Could not save feedback to Knowledge Base.', '保存到知识库失败，请重试。');
        renderCalibration();
      });
    }
    function renderKnowledgeList(data) {
      sheet.body.innerHTML = '';
      sheet.body.appendChild(makeKnowledgeSubtabs());
      sheet.body.appendChild(window.GtmuxHQHub.renderKnowledgeIndex(document, data, {
        zh: ZH,
        query: kbState.query,
        topic: kbState.topic,
        sort: kbState.sort,
        onQueryChange: function (q) { kbState.query = q; loadKnowledge(); },
        onTopicChange: function (tp) { kbState.topic = tp; loadKnowledge(); },
        onSortChange: function (sort) { kbState.sort = sort; if (kbState.data) renderKnowledgeList(kbState.data); else loadKnowledge(); },
        onRefresh: loadKnowledge,
        onOpenWorkspace: function () { sheet.el.close(); openKnowledgeWorkspace(); },
        onSelect: loadKnowledgeEntry,
      }));
    }
    function loadKnowledge() {
      var seq = ++requestSeq;
      sheet.body.innerHTML = '';
      sheet.body.appendChild(makeKnowledgeSubtabs());
      sheet.body.appendChild(el('p', 'hq-matters-empty', T('Loading knowledge base…', '正在加载知识库…')));
      var params = [];
      if (kbState.query) params.push('q=' + encodeURIComponent(kbState.query));
      if (kbState.topic) params.push('topic=' + encodeURIComponent(kbState.topic));
      var url = '/api/hq/knowledge' + (params.length ? '?' + params.join('&') : '');
      api(url).then(function (res) {
        if (!alive(seq)) return null;
        if (res.status === 401) { token = null; sheet.el.close(); gate('expired'); return null; }
        if (!res.ok) throw new Error('status-' + res.status);
        return res.json();
      }).then(function (data) {
        if (!data || !alive(seq)) return;
        kbState.data = data;
        renderKnowledgeList(data);
      }).catch(function () {
        if (!alive(seq)) return;
        renderTabError(T('Unable to load knowledge base.', '暂时无法读取知识库。'), loadKnowledge, makeKnowledgeSubtabs());
      });
    }
    function loadKnowledgeEntry(id) {
      var seq = ++requestSeq;
      sheet.body.innerHTML = '';
      sheet.body.appendChild(makeKnowledgeSubtabs());
      sheet.body.appendChild(el('p', 'hq-matters-empty', T('Loading entry…', '正在加载知识条目…')));
      api('/api/hq/knowledge/entry?id=' + encodeURIComponent(id)).then(function (res) {
        if (!alive(seq)) return null;
        if (res.status === 401) { token = null; sheet.el.close(); gate('expired'); return null; }
        if (!res.ok) throw new Error('status-' + res.status);
        return res.json();
      }).then(function (entry) {
        if (!entry || !alive(seq)) return;
        sheet.body.innerHTML = '';
        sheet.body.appendChild(makeKnowledgeSubtabs());
        sheet.body.appendChild(window.GtmuxHQHub.renderKnowledgeDetail(document, entry, {
          zh: ZH,
          renderMarkdown: mdRender,
          onBack: function () { if (kbState.data) renderKnowledgeList(kbState.data); else loadKnowledge(); },
        }));
      }).catch(function () {
        if (!alive(seq)) return;
        renderTabError(T('Unable to load this entry.', '暂时无法读取该知识条目。'), function () { loadKnowledgeEntry(id); }, makeKnowledgeSubtabs());
      });
    }
    function loadEvents() {
      var seq = ++requestSeq;
      sheet.body.innerHTML = '';
      sheet.body.appendChild(el('p', 'hq-matters-empty', T('Loading HQ events…', '正在加载 HQ 事件…')));
      var params = ['limit=60'];
      if (eventsState.severity) params.push('severity=' + encodeURIComponent(eventsState.severity));
      if (eventsState.acts) params.push('acts=1');
      api('/api/hq/events?' + params.join('&')).then(function (res) {
        if (!alive(seq)) return null;
        if (res.status === 401) { token = null; sheet.el.close(); gate('expired'); return null; }
        if (!res.ok) throw new Error('status-' + res.status);
        return res.json();
      }).then(function (rows) {
        if (!rows || !alive(seq)) return;
        sheet.body.innerHTML = '';
        sheet.body.appendChild(window.GtmuxHQHub.renderEventsView(document, rows, {
          zh: ZH,
          severity: eventsState.severity,
          acts: eventsState.acts,
          onSeverityChange: function (sev) { eventsState.severity = sev; loadEvents(); },
          onActsChange: function (nextActs) { eventsState.acts = nextActs; loadEvents(); },
          onRefresh: loadEvents,
        }));
      }).catch(function () {
        if (!alive(seq)) return;
        renderTabError(T('Unable to load HQ events.', '暂时无法读取 HQ 事件。'), loadEvents);
      });
    }
    function renderMachine(data) {
      sheet.body.innerHTML = '';
      sheet.body.appendChild(window.GtmuxHQMachine.renderMachineView(document, data, {
        zh: ZH,
        agents: lastAgents,
        sortBy: machineState.sortBy,
        ascending: machineState.ascending,
        showIdle: machineState.showIdle,
        copiedPid: machineState.copiedPid,
        onSortChange: function (key, asc) {
          machineState.sortBy = key;
          machineState.ascending = asc;
          if (machineState.data) renderMachine(machineState.data);
        },
        onToggleIdle: function (next) {
          machineState.showIdle = next;
          if (machineState.data) renderMachine(machineState.data);
        },
        onFocusPane: focusHQHubPane,
        onCopyCommand: function (cmd, pid) {
          copyText(cmd).then(function (ok) {
            if (!ok || closed) return;
            machineState.copiedPid = pid;
            if (machineState.data && activeTab === 'machine') renderMachine(machineState.data);
            setTimeout(function () {
              if (machineState.copiedPid === pid) {
                machineState.copiedPid = null;
                if (!closed && machineState.data && activeTab === 'machine') renderMachine(machineState.data);
              }
            }, 1800);
          });
        },
        onRefresh: loadMachine,
      }));
    }
    function loadMachine() {
      var seq = ++requestSeq;
      sheet.body.innerHTML = '';
      sheet.body.appendChild(el('p', 'hq-matters-empty', T('Loading host diagnostics…', '正在加载本机诊断…')));
      api('/api/usage').then(function (res) {
        if (!alive(seq)) return null;
        if (res.status === 401) { token = null; sheet.el.close(); gate('expired'); return null; }
        if (!res.ok) throw new Error('status-' + res.status);
        return res.json();
      }).then(function (data) {
        if (!data || !alive(seq)) return;
        machineState.data = data;
        renderMachine(data);
      }).catch(function () {
        if (!alive(seq)) return;
        renderTabError(T('Unable to load host diagnostics.', '暂时无法读取本机诊断数据。'), loadMachine);
      });
    }
    var insightsReviewSeq = 0;
    function generateInsightsReview() {
      if (insightsState.reviewLoading) return;
      var reqDays = insightsState.days;
      var reqAgent = insightsState.agent || '';
      var reqProject = insightsState.project || '';
      var reqCredential = token;
      var reqRemote = ACTIVE_REMOTE_ID;
      var reqSeq = ++insightsReviewSeq;
      function reviewScopeMatches() {
        return !closed && reqCredential === token && reqRemote === ACTIVE_REMOTE_ID && reqSeq === insightsReviewSeq
          && insightsState.days === reqDays
          && (insightsState.agent || '') === reqAgent
          && (insightsState.project || '') === reqProject;
      }
      insightsState.reviewLoading = true;
      insightsState.reviewError = '';
      insightsState.kbError = '';
      renderInsights();
      api('/api/insights/review', {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({
          days: reqDays,
          agent: reqAgent,
          project: reqProject,
        }),
      }).then(function (res) {
        if (!reviewScopeMatches()) {
          if (!closed && reqSeq === insightsReviewSeq) {
            insightsState.reviewLoading = false;
            if (activeTab === 'insights') renderInsights();
          }
          return null;
        }
        if (res.status === 401) { token = null; sheet.el.close(); gate('expired'); return null; }
        if (!res.ok) throw new Error('status-' + res.status);
        return res.json();
      }).then(function (review) {
        if (!review) return;
        if (!reviewScopeMatches()) {
          if (!closed && reqSeq === insightsReviewSeq) {
            insightsState.reviewLoading = false;
            if (activeTab === 'insights') renderInsights();
          }
          return;
        }
        insightsState.reviewLoading = false;
        insightsState.reviewError = '';
        insightsState.savedRecIds = {};
        if (!insightsState.data) insightsState.data = {};
        insightsState.data.latest_review = review;
        if (activeTab === 'insights') renderInsights();
      }).catch(function () {
        if (closed) return;
        if (!reviewScopeMatches()) {
          if (reqSeq === insightsReviewSeq) {
            insightsState.reviewLoading = false;
            if (activeTab === 'insights') renderInsights();
          }
          return;
        }
        insightsState.reviewLoading = false;
        insightsState.reviewError = T('Unable to generate coaching review. Please retry.', '暂时无法生成深度复盘建议，请重试。');
        if (activeTab === 'insights') renderInsights();
      });
    }
    function saveInsightsRecommendation(rec, review) {
      if (!rec || !rec.topic || !rec.lesson) return;
      var recId = String(rec.id || '');
      if (rec.saved_to_kb || (recId && (insightsState.savedRecIds[recId] || insightsState.savingRecIds[recId]))) return;
      if (recId) insightsState.savingRecIds[recId] = true;
      insightsState.kbError = '';
      renderInsights();
      api('/api/insights/kb', {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({
          topic: rec.topic,
          lesson: rec.lesson,
          review_id: (review && review.id) || '',
          recommendation_id: recId,
        }),
      }).then(function (res) {
        if (closed) return null;
        if (res.status === 401) { token = null; sheet.el.close(); gate('expired'); return null; }
        if (!res.ok) throw new Error('status-' + res.status);
        return res.json();
      }).then(function (out) {
        if (!out || closed) return;
        if (recId) delete insightsState.savingRecIds[recId];
        if (out.ok || out.saved_to_kb) {
          if (recId) insightsState.savedRecIds[recId] = true;
          rec.saved_to_kb = true;
        }
        if (activeTab === 'insights') renderInsights();
      }).catch(function () {
        if (closed) return;
        if (recId) delete insightsState.savingRecIds[recId];
        insightsState.kbError = T('Could not save recommendation to KB. Please retry.', '暂时无法存入知识库，请重试。');
        if (activeTab === 'insights') renderInsights();
      });
    }
    function renderInsights() {
      if (!window.GtmuxHQInsights || typeof window.GtmuxHQInsights.renderInsightsView !== 'function') {
        renderTabError(T('Session insights module is unavailable.', '会话洞察模块暂不可用。'), function () { loadInsights(false); });
        return;
      }
      window.GtmuxHQInsights.renderInsightsView(sheet.body, insightsState, {
        zh: ZH,
        onDaysChange: function (nextDays) {
          insightsState.days = nextDays;
          insightsReviewSeq++;
          insightsState.reviewLoading = false;
          insightsState.reviewError = '';
          loadInsights(false);
        },
        onAgentChange: function (nextAgent) {
          insightsState.agent = nextAgent;
          insightsReviewSeq++;
          insightsState.reviewLoading = false;
          insightsState.reviewError = '';
          loadInsights(false);
        },
        onProjectChange: function (nextProject) {
          insightsState.project = nextProject;
          insightsReviewSeq++;
          insightsState.reviewLoading = false;
          insightsState.reviewError = '';
          loadInsights(false);
        },
        onToggleDormant: function (nextOpen) {
          insightsState.showDormant = !!nextOpen;
          renderInsights();
        },
        onRefresh: function () {
          loadInsights(true);
        },
        onGenerateReview: generateInsightsReview,
        onSaveKB: saveInsightsRecommendation,
        onDiscussHQ: function (promptText) {
          if (!findWritableHQ()) return showHQHubNotice(hqUnavailableNotice());
          sheet.restoreFocus = false;
          sheet.el.close();
          prefillHQComposer(promptText);
        },
      });
    }
    function loadInsights(refresh) {
      var seq = ++requestSeq;
      insightsState.loading = true;
      insightsState.error = '';
      renderInsights();
      var params = [
        'days=' + encodeURIComponent(String(insightsState.days)),
        'agent=' + encodeURIComponent(insightsState.agent || ''),
        'project=' + encodeURIComponent(insightsState.project || ''),
        'refresh=' + (refresh ? '1' : '0'),
      ];
      api('/api/insights?' + params.join('&')).then(function (res) {
        if (!alive(seq)) return null;
        if (res.status === 401) { token = null; sheet.el.close(); gate('expired'); return null; }
        if (!res.ok) throw new Error('status-' + res.status);
        return res.json();
      }).then(function (data) {
        if (!data || !alive(seq)) return;
        insightsState.loading = false;
        insightsState.error = '';
        insightsState.data = data;
        renderInsights();
      }).catch(function () {
        if (!alive(seq)) return;
        insightsState.loading = false;
        insightsState.error = T('Unable to load session insights.', '暂时无法读取会话洞察数据。');
        renderInsights();
      });
    }

    activeHQHub = {
      sheet: sheet,
      navigate: function (nextMatterID, nextTab) {
        if (nextMatterID) {
          activeTab = 'matters';
          syncTabState();
          loadMatter(nextMatterID);
        } else if (nextTab && tabs.some(function (tb) { return tb.id === nextTab; })) {
          selectTab(nextTab);
        }
      },
      refreshLanguage: function () {
        if (closed || !sheet.el.open) return;
        var titleNode = sheet.head && sheet.head.querySelector ? sheet.head.querySelector('h2') : null;
        if (titleNode) titleNode.textContent = T('HQ Hub', 'HQ 中心');
        if (sheet.closeBtn) {
          sheet.closeBtn.title = T('Close', '关闭');
          sheet.closeBtn.setAttribute('aria-label', sheet.closeBtn.title);
        }
        tablist.setAttribute('aria-label', T('HQ sections', 'HQ 分区'));
        var tabLabels = {
          matters: T('Matters', '事项'),
          board: T('Board', '态势板'),
          knowledge: T('Knowledge', '知识库'),
          events: T('Events', '事件流'),
          machine: T('Machine', '机器'),
          insights: T('Insights', '会话洞察'),
        };
        tabs.forEach(function (tb) {
          tb.label = tabLabels[tb.id] || tb.label;
          if (tabButtons[tb.id]) tabButtons[tb.id].textContent = tb.label;
        });
        if (typeof syncMaxButton === 'function') syncMaxButton();
        if (activeTab === 'matters' && proposalState.data) renderMattersAndProposals();
        else if (activeTab === 'board' && boardState.data) renderBoard(boardState.data);
        else if (activeTab === 'knowledge') {
          if (kbState.subtab === 'calibration') renderCalibration();
          else if (kbState.data) renderKnowledge(kbState.data);
          else loadKnowledge();
        }
        else if (activeTab === 'machine' && machineState.data) renderMachine(machineState.data);
        else if (activeTab === 'insights' && insightsState.data) renderInsights();
        else if (activeTab === 'events') loadEvents();
      },
    };
    if (initialMatterID) loadMatter(initialMatterID);
    else selectTab(activeTab);
    return activeHQHub;
  }

  function browserDialog(title, opts) {
    var floating = !!(opts && opts.floating);
    var previousFocus = document.activeElement, dialog = document.createElement('dialog'); dialog.className = 'browser-dialog';
    var head = document.createElement('header'); head.className = 'dialog-head';
    var heading = document.createElement('h2'); heading.id = 'dialog-title-' + (++dialogSequence); heading.textContent = title; head.appendChild(heading); dialog.setAttribute('aria-labelledby', heading.id);
    var close = document.createElement('button'); close.type = 'button'; close.className = 'dialog-close'; close.innerHTML = uiIcon('close'); close.title = T('Close', '关闭'); close.setAttribute('aria-label', close.title); head.appendChild(close);
    var body = document.createElement('div'); body.className = 'dialog-body';
    var foot = document.createElement('footer'); foot.className = 'dialog-foot'; foot.hidden = true;
    dialog.appendChild(head); dialog.appendChild(body); dialog.appendChild(foot); document.body.appendChild(dialog);
    close.onclick = function () { dialog.close(); };
    dialog.addEventListener('keydown', function (e) {
      e.stopPropagation();
      if (floating && e.key === 'Escape') { e.preventDefault(); dialog.close(); }
    });
    var result = {el: dialog, head: head, closeBtn: close, body: body, foot: foot, restoreFocus: true, close: function () { dialog.close(); }, onClose: null};
    var cleaned = false;
    function cleanup() { if (cleaned) return; cleaned = true; if (result.onClose) result.onClose(); dialog.remove(); if (result.restoreFocus && previousFocus && previousFocus.isConnected && previousFocus.focus) previousFocus.focus(); }
    // Revocation must discard content and cancel reads before the gate is visible.
    dialog.retire = function () { result.restoreFocus = false; dialog.close(); cleanup(); };
    dialog.addEventListener('close', cleanup);
    if (!floating) {
      dialog.addEventListener('click', function (e) { var rect = dialog.getBoundingClientRect(); if (e.target === dialog && (e.clientX < rect.left || e.clientX > rect.right || e.clientY < rect.top || e.clientY > rect.bottom)) dialog.close(); });
      dialog.showModal();
    } else if (typeof dialog.show === 'function') {
      dialog.show();
    } else {
      dialog.open = true;
      dialog.setAttribute('open', '');
    }
    return result;
  }
  function speakerAvatar(kind, source, avatar) {
    var button = document.createElement('button'); button.type = 'button'; button.className = 'speaker-avatar';
    var name = kind === 'user' ? T('User', '用户') : source.label || (isHQPane(source) ? 'HQ' : source.agent) || T('Agent', 'Agent');
    button.title = T('View profile: ', '查看资料：') + name; button.setAttribute('aria-label', button.title); button.appendChild(avatar);
    button.onclick = function (e) { e.stopPropagation(); showSpeakerProfile(kind, source); };
    return button;
  }
  // ---- standalone main-workspace Knowledge Base view (kb-kms-phase1) ----
  var kbWS = null, kbWSFromWB = false, kbWSQueryTimer = null, kbWSListSeq = 0, kbWSEntrySeq = 0;
  function initialKBWSState() {
    return {
      view: 'all', topic: '', kind: '', sort: 'recent', query: '',
      selectedID: '', data: null, health: null, entry: null,
      loadingList: false, loadingEntry: false, listError: false, entryError: false,
      inspectorOpen: false, healthOpen: false, langOverride: '', copied: false,
      pendingAction: null, actionNotice: '',
      captureOpen: false, captureTopic: '', captureLesson: '', captureSubmitting: false, captureError: '',
      editing: null, historyOpen: false, historyLoading: false, historyRows: [],
    };
  }
  var kbWSState = initialKBWSState();
  function retireKnowledgeWorkspace() {
    clearTimeout(kbWSQueryTimer);
    kbWSQueryTimer = null;
    kbWSListSeq++;
    kbWSEntrySeq++;
    kbWSFromWB = false;
    kbWSState = initialKBWSState();
    kbWS = null;
    var host = $('kb-workspace');
    if (host) {
      host.innerHTML = '';
      host.hidden = true;
    }
  }
  function closeKnowledgeWorkspace() {
    clearTimeout(kbWSQueryTimer);
    kbWSQueryTimer = null;
    if (kbWSFromWB && isWide()) { kbWSFromWB = false; startWorkbench(); }
    else startRadar();
  }
  function resolveWikilinkTarget(ref, links, entries) {
    ref = String(ref || '').trim();
    if (!ref) return '';
    if (Array.isArray(links)) {
      for (var i = 0; i < links.length; i++) {
        if (links[i] && (links[i].ref === ref || links[i].id === ref)) return links[i].id;
      }
    }
    if (Array.isArray(entries)) {
      var exact = entries.find(function (e) { return e && e.id === ref; });
      if (exact) return exact.id;
      if (ref.indexOf('/') === -1) {
        var matches = entries.filter(function (e) {
          if (!e || !e.id) return false;
          var slug = e.id.indexOf('/') >= 0 ? e.id.slice(e.id.indexOf('/') + 1) : e.id;
          return slug === ref;
        });
        if (matches.length === 1) return matches[0].id;
      }
    }
    return '';
  }
  function renderKBWorkspaceUI() {
    if (!kbWS) return;
    kbWSState.zh = ZH;
    kbWS.update(kbWSState);
  }
  function fetchKBWorkspaceHealth() {
    var credential = token, remote = ACTIVE_REMOTE_ID, seq = kbWSListSeq;
    api('/api/hq/knowledge/health').then(function (r) {
      if (credential !== token || remote !== ACTIVE_REMOTE_ID || seq !== kbWSListSeq) return null;
      if (!r.ok) return null;
      return r.json();
    }).then(function (h) {
      if (!h || credential !== token || remote !== ACTIVE_REMOTE_ID || seq !== kbWSListSeq) return;
      kbWSState.health = h;
      renderKBWorkspaceUI();
    }).catch(function () {});
  }
  function fetchKBWorkspaceList(preserveEntry) {
    var credential = token, remote = ACTIVE_REMOTE_ID, seq = ++kbWSListSeq;
    if (!kbWSState.data) { kbWSState.loadingList = true; renderKBWorkspaceUI(); }
    kbWSState.listError = false;
    var params = [];
    if (kbWSState.query.trim()) params.push('q=' + encodeURIComponent(kbWSState.query.trim()));
    var url = '/api/hq/knowledge' + (params.length ? '?' + params.join('&') : '');
    api(url).then(function (r) {
      if (credential !== token || remote !== ACTIVE_REMOTE_ID || seq !== kbWSListSeq) return null;
      if (r.status === 401) { token = null; gate('expired'); return null; }
      if (!r.ok) throw Object.assign(new Error('status-' + r.status), {status: r.status});
      return r.json();
    }).then(function (data) {
      if (!data || credential !== token || remote !== ACTIVE_REMOTE_ID || seq !== kbWSListSeq) return;
      kbWSState.data = data;
      kbWSState.loadingList = false;
      if (!preserveEntry && !kbWSState.selectedID && Array.isArray(data.entries) && data.entries.length) {
        fetchKBWorkspaceEntry(data.entries[0].id, false);
      }
      renderKBWorkspaceUI();
    }).catch(function (err) {
      if (credential !== token || remote !== ACTIVE_REMOTE_ID || seq !== kbWSListSeq) return;
      kbWSState.loadingList = false;
      var st = err && err.status;
      kbWSState.listError = st === 403 ? 'forbidden' : st === 404 ? 'not_found' : true;
      renderKBWorkspaceUI();
    });
  }
  function fetchKBWorkspaceEntry(id, reveal, keepNotice) {
    if (!id) return;
    var credential = token, remote = ACTIVE_REMOTE_ID, seq = ++kbWSEntrySeq;
    var switched = kbWSState.selectedID !== id;
    kbWSState.selectedID = id;
    kbWSState.loadingEntry = true;
    kbWSState.entryError = false;
    if (switched) {
      kbWSState.langOverride = '';
      kbWSState.editing = null;
      kbWSState.historyOpen = false;
      kbWSState.historyRows = [];
    }
    kbWSState.pendingAction = null;
    if (!keepNotice) kbWSState.actionNotice = '';
    renderKBWorkspaceUI();
    var url = '/api/hq/knowledge/entry?id=' + encodeURIComponent(id) + '&reveal=' + (reveal ? '1' : '0');
    api(url).then(function (r) {
      if (credential !== token || remote !== ACTIVE_REMOTE_ID || seq !== kbWSEntrySeq) return null;
      if (r.status === 401) { token = null; gate('expired'); return null; }
      if (!r.ok) throw Object.assign(new Error('status-' + r.status), {status: r.status});
      return r.json();
    }).then(function (entry) {
      if (!entry || credential !== token || remote !== ACTIVE_REMOTE_ID || seq !== kbWSEntrySeq) return;
      kbWSState.entry = entry;
      kbWSState.loadingEntry = false;
      renderKBWorkspaceUI();
    }).catch(function (err) {
      if (credential !== token || remote !== ACTIVE_REMOTE_ID || seq !== kbWSEntrySeq) return;
      kbWSState.loadingEntry = false;
      var st = err && err.status;
      kbWSState.entryError = st === 403 ? 'forbidden' : st === 404 ? 'not_found' : true;
      renderKBWorkspaceUI();
    });
  }
  function runKBWorkspaceAction(act) {
    if (!act || !act.op || (act.op !== 'sync' && !act.id)) return;
    var credential = token, remote = ACTIVE_REMOTE_ID, seq = kbWSListSeq;
    if ((act.op === 'withdraw' || act.op === 'retire' || act.op === 'promote' || act.op === 'dismiss') && !String(act.why || '').trim()) {
      act = Object.assign({}, act, {
        why: window.GtmuxHQHub && typeof window.GtmuxHQHub.defaultKnowledgeReason === 'function'
          ? window.GtmuxHQHub.defaultKnowledgeReason(act.op, act.audience)
          : 'Updated from knowledge workspace',
      });
    }
    if (act.op === 'promote' && act.audience === 'repo' && !String(act.repo || '').trim()) {
      if (kbWSState.pendingAction) {
        kbWSState.pendingAction.error = T('Please enter the repository path.', '请填写目标仓库路径。');
        renderKBWorkspaceUI();
      }
      return;
    }
    if (act.op === 'land' && !String(act.ref || '').trim()) {
      if (kbWSState.pendingAction) {
        kbWSState.pendingAction.error = T('Please enter where this was recorded.', '请填写应用位置或链接。');
        renderKBWorkspaceUI();
      }
      return;
    }
    if (kbWSState.pendingAction) { kbWSState.pendingAction.submitting = true; kbWSState.pendingAction.error = ''; renderKBWorkspaceUI(); }
    api('/api/hq/knowledge/act', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify(act),
    }).then(function (r) {
      if (credential !== token || remote !== ACTIVE_REMOTE_ID || seq !== kbWSListSeq) return null;
      if (r.status === 401) { token = null; gate('expired'); return null; }
      return r.json().catch(function () { return {}; }).then(function (j) { return {ok: r.ok, body: j}; });
    }).then(function (res) {
      if (!res || credential !== token || remote !== ACTIVE_REMOTE_ID || seq !== kbWSListSeq) return;
      if (!res.ok) {
        var msg = (res.body && res.body.error) || T('Action could not be completed.', '操作未能完成。');
        if (kbWSState.pendingAction) { kbWSState.pendingAction.submitting = false; kbWSState.pendingAction.error = msg; }
        else kbWSState.actionNotice = msg;
        renderKBWorkspaceUI();
        return;
      }
      kbWSState.pendingAction = null;
      if (act.op === 'retire') {
        kbWSState.entry = null;
        kbWSState.selectedID = '';
        kbWSState.editing = null;
        kbWSState.historyOpen = false;
        kbWSState.historyRows = [];
        kbWSState.actionNotice = T('Archived entry.', '已归档该条目。');
        fetchKBWorkspaceList(false);
        renderKBWorkspaceUI();
      } else if (act.op === 'dismiss') {
        kbWSState.actionNotice = T('Dismissed captured note.', '已忽略该条线索。');
        fetchKBWorkspaceList(true);
        renderKBWorkspaceUI();
      } else if (act.op === 'sync') {
        kbWSState.actionNotice = T('Synced local agent rules.', '已同步本机 Agent 规则。');
        renderKBWorkspaceUI();
      } else if (act.op === 'confirm') {
        kbWSState.actionNotice = T('Confirmed entry.', '已确认条目。');
        fetchKBWorkspaceList(true);
        fetchKBWorkspaceEntry(act.id, false, true);
      } else if (act.op === 'promote') {
        kbWSState.actionNotice = act.carry_now && res.body && res.body.ref
          ? T('Applied rule to ' + res.body.ref, '已写入规则文件：' + res.body.ref)
          : T('Rule promotion saved.', '已保存规则设置。');
        fetchKBWorkspaceList(true);
        fetchKBWorkspaceEntry(act.id, false, true);
      } else {
        kbWSState.actionNotice = act.op === 'carry' ? T('Written to rule files.', '已写入规则文件。') : T('Saved.', '已保存。');
        fetchKBWorkspaceList(true);
        fetchKBWorkspaceEntry(act.id, false, true);
      }
      fetchKBWorkspaceHealth();
    }).catch(function () {
      if (credential !== token || remote !== ACTIVE_REMOTE_ID || seq !== kbWSListSeq) return;
      var netMsg = T('Network error. Please retry.', '网络异常，请重试。');
      if (kbWSState.pendingAction) {
        kbWSState.pendingAction.submitting = false;
        kbWSState.pendingAction.error = netMsg;
      } else {
        kbWSState.actionNotice = netMsg;
      }
      renderKBWorkspaceUI();
    });
  }
  function runKBWorkspaceCapture(payload) {
    var credential = token, remote = ACTIVE_REMOTE_ID, seq = kbWSListSeq;
    var topic = String((payload && payload.topic) || '').trim();
    var lesson = String((payload && payload.lesson) || '').trim();
    if (!topic || !lesson) {
      kbWSState.captureError = T('Please enter a lesson.', '请填写要记录的经验。');
      renderKBWorkspaceUI();
      return;
    }
    kbWSState.captureSubmitting = true;
    kbWSState.captureError = '';
    renderKBWorkspaceUI();
    api('/api/hq/knowledge/capture', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({topic: topic, lesson: lesson}),
    }).then(function (r) {
      if (credential !== token || remote !== ACTIVE_REMOTE_ID || seq !== kbWSListSeq) return null;
      if (r.status === 401) { token = null; gate('expired'); return null; }
      return r.json().catch(function () { return {}; }).then(function (j) { return {ok: r.ok, body: j}; });
    }).then(function (res) {
      if (!res || credential !== token || remote !== ACTIVE_REMOTE_ID || seq !== kbWSListSeq) return;
      kbWSState.captureSubmitting = false;
      if (!res.ok) {
        kbWSState.captureError = (res.body && res.body.error) || T('Could not save note.', '保存失败，请重试。');
        renderKBWorkspaceUI();
        return;
      }
      kbWSState.captureOpen = false;
      kbWSState.captureLesson = '';
      kbWSState.captureError = '';
      kbWSState.actionNotice = T('Saved note to Inbox for HQ to organize.', '已保存到待处理线索，HQ 将整理入库。');
      fetchKBWorkspaceList(true);
      fetchKBWorkspaceHealth();
      renderKBWorkspaceUI();
    }).catch(function () {
      if (credential !== token || remote !== ACTIVE_REMOTE_ID || seq !== kbWSListSeq) return;
      kbWSState.captureSubmitting = false;
      kbWSState.captureError = T('Network error. Please retry.', '网络异常，请重试。');
      renderKBWorkspaceUI();
    });
  }
  function fetchKBWorkspaceHistory(id) {
    if (!id) return;
    var credential = token, remote = ACTIVE_REMOTE_ID, seq = kbWSEntrySeq;
    kbWSState.historyLoading = true;
    kbWSState.historyRows = [];
    renderKBWorkspaceUI();
    api('/api/hq/knowledge/history?id=' + encodeURIComponent(id) + '&reveal=0').then(function (r) {
      if (credential !== token || remote !== ACTIVE_REMOTE_ID || seq !== kbWSEntrySeq) return null;
      if (!r.ok) return {revisions: []};
      return r.json().catch(function () { return {revisions: []}; });
    }).then(function (j) {
      if (!j || credential !== token || remote !== ACTIVE_REMOTE_ID || seq !== kbWSEntrySeq || kbWSState.selectedID !== id) return;
      kbWSState.historyLoading = false;
      kbWSState.historyRows = (j && Array.isArray(j.revisions)) ? j.revisions : [];
      renderKBWorkspaceUI();
    }).catch(function () {
      if (credential !== token || remote !== ACTIVE_REMOTE_ID || seq !== kbWSEntrySeq || kbWSState.selectedID !== id) return;
      kbWSState.historyLoading = false;
      renderKBWorkspaceUI();
    });
  }
  function runKBWorkspaceRevise(payload) {
    if (!kbWSState.editing || !payload || !payload.id) return;
    var credential = token, remote = ACTIVE_REMOTE_ID, seq = kbWSEntrySeq;
    var title = String(payload.title || '').trim();
    if (!title) {
      kbWSState.editing.error = T('Title cannot be empty.', '标题不能为空。');
      kbWSState.editing.conflict = false;
      renderKBWorkspaceUI();
      return;
    }
    kbWSState.editing.submitting = true;
    kbWSState.editing.error = '';
    kbWSState.editing.conflict = false;
    renderKBWorkspaceUI();
    api('/api/hq/knowledge/revise', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify(payload),
    }).then(function (r) {
      if (credential !== token || remote !== ACTIVE_REMOTE_ID || seq !== kbWSEntrySeq) return null;
      if (r.status === 401) { token = null; gate('expired'); return null; }
      return r.json().catch(function () { return {}; }).then(function (j) { return {ok: r.ok, status: r.status, body: j}; });
    }).then(function (res) {
      if (!res || credential !== token || remote !== ACTIVE_REMOTE_ID || seq !== kbWSEntrySeq || !kbWSState.editing) return;
      kbWSState.editing.submitting = false;
      if (!res.ok) {
        kbWSState.editing.conflict = res.status === 409;
        kbWSState.editing.error = res.status === 409
          ? T('This entry changed elsewhere while you were editing. Reload the latest version to compare before saving.', '编辑期间该条目已被更新，请先加载最新版本核对后再保存。')
          : ((res.body && res.body.error) || T('Could not save revision.', '保存修订失败，请重试。'));
        renderKBWorkspaceUI();
        return;
      }
      var wasSensitive = !!(kbWSState.entry && (kbWSState.entry.sensitive || kbWSState.entry.encrypted));
      var pendingCarriers = res.body && Array.isArray(res.body.pending_carriers) ? res.body.pending_carriers : [];
      kbWSState.editing = null;
      kbWSState.actionNotice = pendingCarriers.length
        ? T('Revision saved. This standing rule was updated — click Write instructions or Sync local agents to refresh rule files.', '修订已保存。该常驻规则内容已变更，请点击「写入规则文件」或「同步本机 Agent」刷新本地规则。')
        : T('Revision saved.', '修订已保存。');
      fetchKBWorkspaceList(true);
      fetchKBWorkspaceEntry(payload.id, wasSensitive, true);
      if (kbWSState.historyOpen) fetchKBWorkspaceHistory(payload.id);
      renderKBWorkspaceUI();
    }).catch(function () {
      if (credential !== token || remote !== ACTIVE_REMOTE_ID || seq !== kbWSEntrySeq || !kbWSState.editing) return;
      kbWSState.editing.submitting = false;
      kbWSState.editing.error = T('Network error. Your draft was preserved.', '网络异常，草稿已保留，请重试。');
      renderKBWorkspaceUI();
    });
  }
  function openKnowledgeWorkspace(initialEntryID) {
    if (!SHARE.all || !window.GtmuxHQHub || typeof window.GtmuxHQHub.createKnowledgeWorkspace !== 'function') return;
    kbWSFromWB = !!WB.on;
    show('kb-workspace');
    $('bar').hidden = true;
    clearInterval(radarTimer); radarTimer = null;
    clearInterval(paneTimer); paneTimer = null;
    clearInterval(chatTimer); chatTimer = null;
    var host = $('kb-workspace');
    if (!kbWS) {
      kbWS = window.GtmuxHQHub.createKnowledgeWorkspace(document, {
        onClose: closeKnowledgeWorkspace,
        onRefresh: function () { fetchKBWorkspaceList(true); fetchKBWorkspaceHealth(); if (kbWSState.selectedID) fetchKBWorkspaceEntry(kbWSState.selectedID, false); },
        onToggleHealth: function () { kbWSState.healthOpen = !kbWSState.healthOpen; renderKBWorkspaceUI(); if (kbWSState.healthOpen) fetchKBWorkspaceHealth(); },
        onToggleCapture: function () { kbWSState.captureOpen = !kbWSState.captureOpen; kbWSState.captureError = ''; renderKBWorkspaceUI(); },
        onCaptureChange: function (patch) {
          if (!patch) return;
          if (Object.prototype.hasOwnProperty.call(patch, 'topic')) kbWSState.captureTopic = patch.topic;
          if (Object.prototype.hasOwnProperty.call(patch, 'lesson')) kbWSState.captureLesson = patch.lesson;
        },
        onCapture: runKBWorkspaceCapture,
        onViewChange: function (v) { kbWSState.view = v; kbWSState.topic = ''; renderKBWorkspaceUI(); },
        onTopicChange: function (tp) { kbWSState.topic = tp; if (tp) kbWSState.view = 'all'; renderKBWorkspaceUI(); },
        onSortChange: function (s) { kbWSState.sort = s; renderKBWorkspaceUI(); },
        onQueryInput: function (q) {
          kbWSState.query = q;
          clearTimeout(kbWSQueryTimer);
          kbWSQueryTimer = setTimeout(function () { fetchKBWorkspaceList(true); }, 180);
        },
        onSelect: function (id) { kbWSState.editing = null; kbWSState.historyOpen = false; kbWSState.historyRows = []; fetchKBWorkspaceEntry(id, false); },
        onReveal: function (id) { fetchKBWorkspaceEntry(id, true); },
        onToggleLang: function (next) { kbWSState.langOverride = next || ''; renderKBWorkspaceUI(); },
        onToggleInspector: function () { kbWSState.inspectorOpen = !kbWSState.inspectorOpen; renderKBWorkspaceUI(); },
        onToggleHistory: function (id) {
          kbWSState.historyOpen = !kbWSState.historyOpen;
          renderKBWorkspaceUI();
          if (kbWSState.historyOpen) fetchKBWorkspaceHistory(id);
        },
        onStartEdit: function (entry, ctx) {
          kbWSState.pendingAction = null;
          var hasAlt = !!(entry.alt_title || entry.alt_body);
          var showingAlt = !!(ctx && ctx.showingAlt && hasAlt);
          kbWSState.editing = {
            id: entry.id,
            baseRevision: entry.revision || '',
            half: showingAlt ? 'alt' : 'primary',
            title: entry.title || '',
            body: entry.body || '',
            altLang: (ctx && ctx.altLang) || entry.alt_lang || '',
            altTitle: entry.alt_title || '',
            altBody: entry.alt_body || '',
            why: '',
            preview: false,
            submitting: false,
            error: '',
            conflict: false,
          };
          renderKBWorkspaceUI();
        },
        onEditChange: function (patch) {
          if (!kbWSState.editing) return;
          Object.assign(kbWSState.editing, patch);
          if (patch && (Object.prototype.hasOwnProperty.call(patch, 'preview') || Object.prototype.hasOwnProperty.call(patch, 'half'))) renderKBWorkspaceUI();
        },
        onCancelEdit: function () { kbWSState.editing = null; renderKBWorkspaceUI(); },
        onRevise: runKBWorkspaceRevise,
        onReloadAfterConflict: function (id) {
          var wasSensitive = !!(kbWSState.entry && (kbWSState.entry.sensitive || kbWSState.entry.encrypted));
          kbWSState.editing = null;
          fetchKBWorkspaceEntry(id, wasSensitive);
        },
        onCopy: function (txt, btn) {
          var credential = token, remote = ACTIVE_REMOTE_ID;
          copyText(String(txt || '')).then(function (ok) {
            if (credential !== token || remote !== ACTIVE_REMOTE_ID) return;
            var targetBtn = btn && btn.isConnected !== false ? btn : ($('kb-workspace') && $('kb-workspace').querySelector('[data-testid="kb-ws-copy"]'));
            if (!targetBtn) return;
            targetBtn.textContent = ok ? T('Copied', '已复制') : T('Copy failed', '复制失败');
            setTimeout(function () {
              if (credential !== token || remote !== ACTIVE_REMOTE_ID) return;
              if (targetBtn && targetBtn.isConnected !== false) targetBtn.textContent = T('Copy', '复制');
            }, 1500);
          });
        },
        onAskHQRevise: function (entry) {
          if (!findWritableHQ()) {
            kbWSState.actionNotice = hqUnavailableNotice();
            renderKBWorkspaceUI();
            return;
          }
          closeKnowledgeWorkspace();
          var titleText = window.GtmuxHQHub && typeof window.GtmuxHQHub.resolveKnowledgeTitle === 'function'
            ? window.GtmuxHQHub.resolveKnowledgeTitle(entry, ZH).text
            : (entry.title || '');
          var prompt = window.GtmuxHQHub && typeof window.GtmuxHQHub.knowledgeRefinePrompt === 'function'
            ? window.GtmuxHQHub.knowledgeRefinePrompt(entry.id, titleText, ZH)
            : (ZH
              ? '> **【知识库 · ' + entry.id + '】**' + titleText + '\n\n请精炼整理该条目：顶部保留 2–3 条简明核心规则，其余历史排查经过与出处归并到「## 证据与历史」（最多 3 条）；若已过时请直接建议退休并说明原因。'
              : '> **[Knowledge · ' + entry.id + ']**' + (titleText ? ' ' + titleText : '') + '\n\nPlease refine this entry into two parts: top 2–3 concise core rules, with remaining logs/citations under "## Evidence & history" (at most 3). If obsolete, recommend retiring it with a brief reason.');
          prefillHQComposer(prompt);
        },
        onAskHQWriteUp: function (cands) {
          if (!findWritableHQ()) {
            kbWSState.actionNotice = hqUnavailableNotice();
            renderKBWorkspaceUI();
            return;
          }
          closeKnowledgeWorkspace();
          var n = Array.isArray(cands) ? cands.length : 0;
          var prompt = window.GtmuxHQHub && typeof window.GtmuxHQHub.knowledgeWriteUpPrompt === 'function'
            ? window.GtmuxHQHub.knowledgeWriteUpPrompt(n, ZH)
            : (ZH
              ? '> **【知识库 · 待提炼线索】**共 ' + n + ' 条\n\n请整理这些待提炼线索并写入知识库。'
              : '> **[Knowledge · Pending Notes]** ' + n + ' captured notes\n\nPlease review and write up the pending captured notes into the knowledge base.');
          prefillHQComposer(prompt);
        },
        onStartAction: function (op, entry) {
          var isSens = !!(entry && (entry.sensitive || entry.encrypted));
          kbWSState.pendingAction = {
            op: op,
            id: entry.id,
            audience: isSens ? 'hq' : (entry.audience || 'hq'),
            repo: entry.audience_repo || '',
            carryNow: !isSens,
            value: '',
            error: '',
            submitting: false,
          };
          renderKBWorkspaceUI();
        },
        onActionChange: function (patch) {
          if (!kbWSState.pendingAction || !patch) return;
          Object.assign(kbWSState.pendingAction, patch);
          if (Object.prototype.hasOwnProperty.call(patch, 'audience')) renderKBWorkspaceUI();
        },
        onCancelAction: function () { kbWSState.pendingAction = null; renderKBWorkspaceUI(); },
        onRunAction: runKBWorkspaceAction,
        renderMarkdown: function (src, ctx) {
          return mdRender(src, {
            onWikilink: function (ref) {
              var target = resolveWikilinkTarget(ref, ctx && ctx.links, kbWSState.data && kbWSState.data.entries);
              if (target) fetchKBWorkspaceEntry(target, false);
            },
          });
        },
      });
      host.innerHTML = '';
      host.appendChild(kbWS.el);
    }
    if (initialEntryID) fetchKBWorkspaceEntry(initialEntryID, false);
    fetchKBWorkspaceList(!!initialEntryID);
    fetchKBWorkspaceHealth();
  }

  function showSpeakerProfile(kind, source) {
    var hq = kind === 'hq' || source.kind === 'hq' || isHQPane(source), pane = source.pane || source.pane_id;
    var live = pane ? byId(lastAgents, pane) : source.session_id && lastAgents.find(function (a) { return a.session_id === source.session_id && (a.home_id || '') === (source.home_id || ''); });
    // An old stitched turn identifies its own agent; never assign another tool's live state.
    if (source.profileTurn || source.kind === 'agent' || source.kind === 'hq' || live && source.agent && live.agent && source.agent.toLowerCase() !== live.agent.toLowerCase()) live = null;
    var agent = live || {agent: source.agent}, name = kind === 'user' ? T('User', '用户') : source.label || (hq ? 'gtmux HQ' : source.agent || agent.agent || 'Agent');
    var sheet = browserDialog(T('Profile', '资料')); sheet.el.classList.add('participant-profile');
    var copy = window.GtmuxParticipantPresentation, human = kind === 'user';
    if (human) name = copy.human.name[ZH ? 1 : 0];
    var hero = document.createElement('div'); hero.className = 'profile-hero' + (human ? ' profile-human' : ' profile-agent');
    hero.appendChild(kind === 'user' ? userAvatarEl(56) : avatarEl(Object.assign({}, agent, hq ? {role: 'supervisor'} : {}), 40, false));
    var identity = el('div', 'profile-identity'); hero.appendChild(identity);
    var heading = document.createElement('h3'); heading.textContent = name; identity.appendChild(heading);
    var role = el('p', '', human ? copy.human.subtitle[ZH ? 1 : 0] : hq ? T('gtmux coordinating agent', 'gtmux 协调 Agent') : source.profileTurn || source.kind ? T('Recorded for this message', '这条消息的记录') : T('Current conversation · recorded facts', '当前会话 · 已记录资料'));
    identity.appendChild(role); sheet.body.appendChild(hero);
    var facts = document.createElement('dl'); facts.className = 'profile-facts';
    function fact(label, value) { if (!value) return; var dt = document.createElement('dt'); dt.textContent = label; var dd = document.createElement('dd'); dd.textContent = value; facts.appendChild(dt); facts.appendChild(dd); }
    if (human) {
      var quote = el('blockquote', 'profile-quote'); quote.appendChild(el('p', '', '“' + copy.human.quote[ZH ? 1 : 0] + '”')); quote.appendChild(el('cite', '', copy.human.attribution[ZH ? 1 : 0])); sheet.body.appendChild(quote);
    } else {
      if (hq) {
        sheet.body.appendChild(el('p', 'profile-hq-description', T('Coordinates agents, follows progress, reviews their reports and brings decisions back to you.', '协调各个 Agent 的工作，跟进进度、审阅回执，把需要你决定的事带回来。')));
        fact(source.kind === 'hq' ? T('Agent at delivery', '发信时的 Agent') : T('Agent', 'Agent'), source.agent || T('Not recorded', '未记录'));
        sheet.body.appendChild(facts);
        if (source.kind === 'hq') {
          var currentHQ = el('details', 'profile-provenance'); currentHQ.appendChild(makeDisclosureSummary(T('Current HQ', '当前 HQ')));
          var supervisors = lastAgents.filter(isHQPane); currentHQ.appendChild(el('p', '', supervisors.length === 1 ? supervisors[0].agent : T('No confirmed connected instance', '暂无已确认的在线实例')));
          currentHQ.appendChild(el('p', '', T('Current information; the agent at delivery may differ.', '当前信息；发信时的 Agent 可能不同。'))); sheet.body.appendChild(currentHQ);
        }
        if (SHARE.all) {
          var openMattersBtn = el('button', 'dialog-secondary hq-matters-open', T('Open HQ Hub', '打开 HQ 中心'));
          openMattersBtn.type = 'button';
          openMattersBtn.onclick = function () { sheet.el.close(); openHQMatters(); };
          sheet.body.appendChild(openMattersBtn);
        }
      }
      if (kind === 'agent') loadSpeakerFacts(sheet, source, heading);
    }
  }
  function loadSpeakerFacts(sheet, source, heading) {
    var turn = source.profileTurn, pane = source.pane_id, session = turn ? turn.session_id : source.session_id;
    var note = el('p', 'profile-note'); note.setAttribute('role','status'); sheet.body.appendChild(note);
    if (!SHARE.all) { note.textContent = T('Recorded profiles are unavailable for this connection.', '此连接无法查看已记录资料。'); return; }
    if (!source.agent || turn && (!turn.session_id || !turn.time) || !pane && !session) { note.textContent = T('No recorded profile is available for this message.', '未记录这条消息当时的资料。'); return; }
    var request = {id: isNative(source) ? '' : pane, session_id: session, home_id: source.home_id, at: turn && turn.time};
    var query = Object.keys(request).filter(function (key) { return request[key]; }).map(function (key) { return key + '=' + encodeURIComponent(request[key]); }).join('&');
    var credential = token, controller = new AbortController(), closed = false, timer, attempt = 0;
    sheet.onClose = function () { closed = true; attempt++; clearTimeout(timer); controller.abort(); };
    var labels = {}; Object.keys(window.GtmuxParticipantPresentation.labels).forEach(function (key) { labels[key] = window.GtmuxParticipantPresentation.labels[key][ZH ? 1 : 0]; });
    var sources = {session_log:T('Session log','本会话日志'),verified_binding:T('Verified client binding','已核验的客户端绑定'),session_rate_limits:T('Rate limits recorded in this session','本会话当时的额度记录'),runtime_package:T('Runtime package','运行实例加载包'),native_hook:T('Native hook','原生 hook')};
    function current(generation) { return !closed && sheet.el.open && credential === token && (generation === undefined || generation === attempt); }
    function failed(generation) {
      if (!current(generation)) return;
      note.textContent = T('Recorded profile unavailable. You can retry.', '暂时无法读取已记录资料，可重试。');
      var retry = el('button', 'dialog-secondary', T('Retry', '重试')); retry.type = 'button'; retry.onclick = read; note.appendChild(retry);
    }
    function read() {
      if (!current()) return;
      var generation = ++attempt;
      controller.abort(); controller = new AbortController(); var requestController = controller;
      note.textContent = T('Loading recorded profile…', '正在读取已记录资料…');
      clearTimeout(timer); var ownTimer = setTimeout(function () { requestController.abort(); failed(generation); }, 15000); timer = ownTimer;
      api('/api/participant-profile?' + query, {signal: requestController.signal}).then(function (response) {
        if (!current(generation)) return null;
        if (response.status === 401) { token = null; gate('expired'); return null; }
        if (!response.ok) throw new Error('profile'); return response.json();
      }).then(function (profile) {
        if (!profile || !current(generation)) return;
        clearTimeout(ownTimer);
        if (typeof profile.agent !== 'string' || typeof profile.name !== 'string' || !Array.isArray(profile.facts) || session && profile.session_id !== session) throw new Error('identity');
        heading.textContent = isHQPane(source) ? 'gtmux HQ' : profile.name || source.agent;
        var values = profile.facts.slice(0, 32).filter(function (value) { return value && typeof value.key === 'string' && Object.prototype.hasOwnProperty.call(labels,value.key) && typeof value.value === 'string' && value.value && typeof value.source === 'string'; });
        values.sort(function (a,b) { return Object.keys(labels).indexOf(a.key) - Object.keys(labels).indexOf(b.key); });
        note.textContent = profile.historical ? T('Recorded for this message', '这条消息的记录') : T('Current conversation · recorded facts', '当前会话 · 已记录资料');
        if (!values.length) { note.textContent = T('Version, model and other details were not recorded for this participant.', '这位参与者的版本、模型等细节未记录。'); renderProfileChain(sheet, source, profile); return; }
        var facts = el('div','profile-grid profile-recorded'), provenance = el('details','profile-provenance');
        provenance.appendChild(makeDisclosureSummary(T('Sources and observation times','来源与记录时间')));
        values.forEach(function (value) {
          var brands = {openai:'OpenAI',anthropic:'Anthropic',deepseek:'DeepSeek','deepseek-official':'DeepSeek','deepseek-account':'DeepSeek Account',google:'Google'};
          var item = el('dl', 'profile-field'); item.appendChild(el('dt','',labels[value.key])); item.appendChild(el('dd','',value.key === 'provider' ? brands[value.value.toLowerCase()] || value.value : value.value)); facts.appendChild(item);
          var line = el('p','',labels[value.key] + ' · ' + (sources[value.source] || T('Recorded source','已记录来源')));
          if (Number.isFinite(value.observed_at) && value.observed_at > 0) line.appendChild(el('time','', ' · ' + new Date(value.observed_at).toLocaleString()));
          provenance.appendChild(line);
        });
        note.hidden = true; sheet.body.appendChild(facts); renderProfileChain(sheet, source, profile); sheet.body.appendChild(provenance);
      }).catch(function () { clearTimeout(ownTimer); failed(generation); });
    }
    read();
  }
  function groupProfileChain(chain) {
    var groups = [];
    chain.slice(0, 8).forEach(function (p) {
      if (!p || typeof p.name !== 'string') return;
      var path = typeof p.path === 'string' ? p.path : undefined;
      var args = Array.isArray(p.arguments) ? p.arguments.filter(function (v) {return typeof v === 'string';}).slice(0,16) : [];
      var previous = groups[groups.length - 1];
      if (previous && previous.name === p.name && previous.path === path && JSON.stringify(previous.arguments) === JSON.stringify(args)) previous.count++;
      else groups.push({name:p.name, path:path, arguments:args, count:1});
    });
    return groups;
  }
  function renderProfileChain(sheet, source, profile) {
    var section = el('details', 'profile-provenance profile-chain'), content = el('div');
    section.appendChild(makeDisclosureSummary(T('Launch processes', '启动进程'))); section.appendChild(content); sheet.body.appendChild(section);
    var turn = source.profileTurn, credential = token, closed = false, controller, timer, loaded = false;
    var priorClose = sheet.onClose; sheet.onClose = function () { closed = true; clearTimeout(timer); if (controller) controller.abort(); if (priorClose) priorClose(); };
    function current() { return !closed && sheet.el.open && token === credential; }
    function render(value) {
      if (!current()) return; content.textContent = '';
      var chain = value.historical === false && Array.isArray(value.execution_chain) ? value.execution_chain : [];
      content.appendChild(el('p', '', chain.length ? T('Last observed', '最近采集') + (Number.isFinite(value.chain_observed_at) && value.chain_observed_at > 0 ? ' · ' + new Date(value.chain_observed_at).toLocaleString() : '') : T('No process details available.', '暂无进程信息。')));
      groupProfileChain(chain).forEach(function (process) {
        if (!process || typeof process.name !== 'string') return;
        var command = [typeof process.path === 'string' ? process.path : process.name].concat(Array.isArray(process.arguments) ? process.arguments.filter(function (v) { return typeof v === 'string'; }) : []).join(' ');
        var row = el('div', 'profile-process'); row.appendChild(el('strong', '', process.name + (process.count > 1 ? ' ×' + process.count : '')));
        var line = el('div', 'profile-command'), status = el('span', 'action-status'), button = el('button', 'profile-copy'); status.setAttribute('role', 'status');
        button.type = 'button'; button.innerHTML = uiIcon('copy'); button.setAttribute('aria-label', T('Copy process details', '复制进程信息'));
        button.onclick = function () { copyWithFeedback(button, command, button.getAttribute('aria-label'), 'copy', status); };
        line.appendChild(el('pre', '', command)); line.appendChild(button); row.appendChild(line); row.appendChild(status); content.appendChild(row);
      });
    }
    function failed() {
      if (!current()) return; content.textContent = '';
      content.appendChild(el('p', '', T('Process details could not be verified.', '未能加载进程信息。')));
      var retry = el('button', 'dialog-secondary', T('Retry', '重试')); retry.type = 'button'; retry.onclick = read; content.appendChild(retry);
    }
    function read() {
      loaded = true; clearTimeout(timer); if (controller) controller.abort(); controller = new AbortController();
      content.textContent = T('Reading launch-chain observations…', '正在读取启动链…');
      var request = {id: isNative(source) ? '' : source.pane_id, session_id: turn.session_id, home_id: source.home_id};
      var query = Object.keys(request).filter(function (key) { return request[key]; }).map(function (key) { return key + '=' + encodeURIComponent(request[key]); }).join('&');
      var requestController = controller, ownTimer = setTimeout(function () { if (controller === requestController) { requestController.abort(); failed(); } }, 15000); timer = ownTimer;
      api('/api/participant-profile?' + query, {signal: requestController.signal}).then(function (r) { if (!current() || controller !== requestController) return; if (r.status === 401) { token = null; gate('expired'); return; } if (!r.ok) throw Error('chain'); return r.json(); }).then(function (value) {
        clearTimeout(ownTimer); if (!current() || controller !== requestController || !value) return;
        if (value.historical !== false || value.session_id !== turn.session_id || value.agent !== profile.agent || value.unavailable && !(value.execution_chain || []).length) throw Error('chain identity');
        render(value);
      }).catch(function () { clearTimeout(ownTimer); if (controller === requestController) failed(); });
    }
    var canRead = turn && turn.session_id && (!source.session_id || source.session_id === turn.session_id) && (isNative(source) ? source.session_id : source.pane_id);
    if (!turn) render(profile);
    else if (!canRead) content.textContent = T('Launch chain not recorded for this message.', '这条消息未记录启动链。');
    else { content.textContent = T('Latest observations for this conversation', '当前会话最近记录'); section.addEventListener('toggle', function () { if (section.open && !loaded && current()) read(); }); }
  }
  function makeDisclosureSummary(label) {
    var summary = document.createElement('summary');
    var chev = el('span', 'disclosure-chev');
    chev.setAttribute('aria-hidden', 'true');
    chev.innerHTML = uiIcon('right');
    summary.appendChild(chev);
    summary.appendChild(el('span', 'disclosure-label', label));
    return summary;
  }
  // One optical grid and stroke weight for navigation, composer and message actions.
  function uiIcon(kind) {
    // Lucide 0.468.0 (ISC); attribution: vendor/lucide.LICENSE.
    var paths = {
      "bookmark": '<path d="M19 21l-7-4-7 4V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2z"/>',
      "sun": "<circle cx=\"12\" cy=\"12\" r=\"4\"/><path d=\"M12 2v2m0 16v2M2 12h2m16 0h2M4.93 4.93l1.42 1.42m11.3 11.3 1.42 1.42M4.93 19.07l1.42-1.42m11.3-11.3 1.42-1.42\"/>",
      "moon": "<path d=\"M20.9 13A9 9 0 0 1 11 3.1 9 9 0 1 0 20.9 13Z\"/>",
      "monitor": "<rect x=\"2\" y=\"3\" width=\"20\" height=\"14\" rx=\"2\"/><path d=\"M8 21h8m-4-4v4\"/>",
      "terminal": "<rect x=\"3\" y=\"3\" width=\"18\" height=\"18\" rx=\"2\"/><path d=\"m7 8 4 4-4 4m6 0h4\"/>",
      "tools": "<path d=\"M14 5a6 6 0 0 0-7 7l-5 5 5 5 5-5a6 6 0 0 0 7-7l-4 3-4-4 3-4Z\"/>",
      "trace": "<path d=\"M4 5h16M4 12h16M4 19h16\"/><circle cx=\"8\" cy=\"5\" r=\"2\"/><circle cx=\"16\" cy=\"12\" r=\"2\"/><circle cx=\"10\" cy=\"19\" r=\"2\"/>",
      "diff": "<path d=\"M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8Z M14 2v6h6 M9 12h6 M12 9v6 M9 18h6\"/>",
      "collapseRight": "<path d=\"m9 6 6 6-6 6\"/>",
      "copy": "<rect width=\"14\" height=\"14\" x=\"8\" y=\"8\" rx=\"2\" ry=\"2\" /> <path d=\"M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2\" />",
      "done": "<path d=\"M20 6 9 17l-5-5\" />",
      "error": "<circle cx=\"12\" cy=\"12\" r=\"10\" /> <line x1=\"12\" x2=\"12\" y1=\"8\" y2=\"12\" /> <line x1=\"12\" x2=\"12.01\" y1=\"16\" y2=\"16\" />",
      "focus": "<path d=\"M8 3H5a2 2 0 0 0-2 2v3\" /> <path d=\"M21 8V5a2 2 0 0 0-2-2h-3\" /> <path d=\"M3 16v3a2 2 0 0 0 2 2h3\" /> <path d=\"M16 21h3a2 2 0 0 0 2-2v-3\" />",
      "close": "<path d=\"M18 6 6 18\" /> <path d=\"m6 6 12 12\" />",
      "sidebarClose": "<rect width=\"18\" height=\"18\" x=\"3\" y=\"3\" rx=\"2\" /> <path d=\"M9 3v18\" /> <path d=\"m16 15-3-3 3-3\" />",
      "sidebarOpen": "<rect width=\"18\" height=\"18\" x=\"3\" y=\"3\" rx=\"2\" /> <path d=\"M9 3v18\" /> <path d=\"m14 9 3 3-3 3\" />",
      "surface": "<path d=\"M15 3h6v6\" /> <path d=\"M10 14 21 3\" /> <path d=\"M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6\" />",
      "layout": "<rect width=\"18\" height=\"18\" x=\"3\" y=\"3\" rx=\"2\" /> <path d=\"M3 9h18\" /> <path d=\"M9 21V9\" />",
      "chevron": "<path d=\"m6 9 6 6 6-6\" />",
      "plus": "<path d=\"M5 12h14\" /> <path d=\"M12 5v14\" />",
      "slash": "<path d=\"M15 6 9 18\" />",
      "send": "<path d=\"m5 12 7-7 7 7\" /> <path d=\"M12 19V5\" />",
      "left": "<path d=\"m15 18-6-6 6-6\" />",
      "right": "<path d=\"m9 18 6-6-6-6\" />",
      "up": "<path d=\"m5 12 7-7 7 7\" /> <path d=\"M12 19V5\" />",
      "down": "<path d=\"M12 5v14\" /> <path d=\"m19 12-7 7-7-7\" />",
      "keyboard": "<path d=\"M10 8h.01\" /> <path d=\"M12 12h.01\" /> <path d=\"M14 8h.01\" /> <path d=\"M16 12h.01\" /> <path d=\"M18 8h.01\" /> <path d=\"M6 8h.01\" /> <path d=\"M7 16h10\" /> <path d=\"M8 12h.01\" /> <rect width=\"20\" height=\"16\" x=\"2\" y=\"4\" rx=\"2\" />",
      "eye": "<path d=\"M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0\" /> <circle cx=\"12\" cy=\"12\" r=\"3\" />",
      "search": "<circle cx=\"11\" cy=\"11\" r=\"8\" /> <path d=\"m21 21-4.3-4.3\" />",
      "grip": "<circle cx=\"9\" cy=\"12\" r=\"1\" /> <circle cx=\"9\" cy=\"5\" r=\"1\" /> <circle cx=\"9\" cy=\"19\" r=\"1\" /> <circle cx=\"15\" cy=\"12\" r=\"1\" /> <circle cx=\"15\" cy=\"5\" r=\"1\" /> <circle cx=\"15\" cy=\"19\" r=\"1\" />",
      "back": "<path d=\"m12 19-7-7 7-7\" /> <path d=\"M19 12H5\" />",
      "settings": "<path d=\"M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z\" /> <circle cx=\"12\" cy=\"12\" r=\"3\" />",
      "return": "<polyline points=\"9 10 4 15 9 20\" /> <path d=\"M20 4v7a4 4 0 0 1-4 4H4\" />",
      "backspace": "<path d=\"M10 5a2 2 0 0 0-1.344.519l-6.328 5.74a1 1 0 0 0 0 1.481l6.328 5.741A2 2 0 0 0 10 19h10a2 2 0 0 0 2-2V7a2 2 0 0 0-2-2z\" /> <path d=\"m12 9 6 6\" /> <path d=\"m18 9-6 6\" />",
      "expand": "<path d=\"m21 21-6-6m6 6v-4.8m0 4.8h-4.8\" /> <path d=\"M3 16.2V21m0 0h4.8M3 21l6-6\" /> <path d=\"M21 7.8V3m0 0h-4.8M21 3l-6 6\" /> <path d=\"M3 7.8V3m0 0h4.8M3 3l6 6\" />",
      "shrink": "<path d=\"M4 14h6v6\" /> <path d=\"M20 10h-6V4\" /> <path d=\"m14 10 7-7\" /> <path d=\"m3 21 7-7\" />",
      "history": "<path d=\"M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8\" /> <path d=\"M3 3v5h5\" /> <path d=\"M12 7v5l4 2\" />",
      "snippets": "<path d=\"M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z\" /> <path d=\"M13 8H7\" /> <path d=\"M17 12H7\" />",
      "camera": "<path d=\"M14.5 4h-5L7 7H4a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2V9a2 2 0 0 0-2-2h-3l-2.5-3z\" /> <circle cx=\"12\" cy=\"13\" r=\"3\" />",
      "file": "<path d=\"M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z\" /> <path d=\"M14 2v4a2 2 0 0 0 2 2h4\" />",
      "image": "<rect width=\"18\" height=\"18\" x=\"3\" y=\"3\" rx=\"2\" ry=\"2\" /> <circle cx=\"9\" cy=\"9\" r=\"2\" /> <path d=\"m21 15-3.086-3.086a2 2 0 0 0-2.828 0L6 21\" />",
      "paste": "<path d=\"M15 2H9a1 1 0 0 0-1 1v2c0 .6.4 1 1 1h6c.6 0 1-.4 1-1V3c0-.6-.4-1-1-1Z\" /> <path d=\"M8 4H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2M16 4h2a2 2 0 0 1 2 2v2M11 14h10\" /> <path d=\"m17 10 4 4-4 4\" />",
      "pen": "<path d=\"M21.174 6.812a1 1 0 0 0-3.986-3.987L3.842 16.174a2 2 0 0 0-.5.83l-1.321 4.352a.5.5 0 0 0 .623.622l4.353-1.32a2 2 0 0 0 .83-.497z\" /> <path d=\"m15 5 4 4\" />",
      "undo": "<path d=\"M9 14 4 9l5-5\" /> <path d=\"M4 9h10.5a5.5 5.5 0 0 1 5.5 5.5a5.5 5.5 0 0 1-5.5 5.5H11\" />",
      "square": "<rect width=\"18\" height=\"18\" x=\"3\" y=\"3\" rx=\"2\" />",
      "arrow": "<path d=\"M13 5H19V11\" /> <path d=\"M19 5L5 19\" />",
      "loading": "<path d=\"M21 12a9 9 0 1 1-6.219-8.56\" />",
      "redact": "<path d=\"M12 3v18\" /> <path d=\"M3 12h18\" /> <rect x=\"3\" y=\"3\" width=\"18\" height=\"18\" rx=\"2\" />",
      "clear": "<path d=\"M3 6h18\" /> <path d=\"M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6\" /> <path d=\"M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2\" /> <line x1=\"10\" x2=\"10\" y1=\"11\" y2=\"17\" /> <line x1=\"14\" x2=\"14\" y1=\"11\" y2=\"17\" />"
    };
    return '<svg class="ui-icon" viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">' + paths[kind] + '</svg>';
  }
  function bubbleActions(value) {
    var bar = document.createElement('div'); bar.className = 'bub-act';
    var status = document.createElement('span'); status.className = 'action-status'; status.setAttribute('role', 'status'); status.setAttribute('aria-live', 'polite');
    function add(kind, label, text) {
      var b = document.createElement('button');
      b.type = 'button'; b.innerHTML = uiIcon(kind); b.title = label; b.setAttribute('aria-label', label);
      b.onclick = function (e) {
        e.stopPropagation(); copyWithFeedback(b, text, label, kind, status);
      }; bar.appendChild(b);
    }
    add('copy', T('Copy', '复制'), value);
    bar.appendChild(status);
    return bar;
  }
  function copyWithFeedback(button, value, label, kind, status) {
    var attempt = (button.copyAttempt || 0) + 1; button.copyAttempt = attempt; clearTimeout(button.copyReset);
    return copyText(value).then(function (ok) {
      if (button.copyAttempt !== attempt) return;
      var feedback = ok ? T('Copied', '已复制') : T('Copy failed', '复制失败');
      button.innerHTML = uiIcon(ok ? 'done' : 'error'); button.title = feedback; button.dataset.state = ok ? 'done' : 'error';
      if (status) status.textContent = feedback;
      button.copyReset = setTimeout(function () { button.innerHTML = uiIcon(kind); button.title = label; delete button.dataset.state; if (status) status.textContent = ''; }, 1600);
      return ok;
    });
  }
  function elButton(label, icon, action) {
    var button = el('button'); button.type = 'button'; button.title = label; button.setAttribute('aria-label', label); button.innerHTML = uiIcon(icon);
    button.onclick = function (event) { event.stopPropagation(); action(); }; return button;
  }
  var pendingChatJump = null;
  function applyChatJump(container, event) {
    if (!container || !event) return false;
    var nodes = Array.from(container.querySelectorAll('.cturn'));
    if (!nodes.length) return false;
    var match = null;
    if (typeof event.sourceIndex === 'number' && event.sourceIndex >= 0 && nodes[event.sourceIndex]) {
      match = nodes[event.sourceIndex];
    }
    if (!match && event.turnKey) {
      match = nodes.find(function (node) { return node.dataset.turnIdentity === event.turnKey; }) || null;
    }
    if (!match && event.turn > 0 && nodes[event.turn - 1]) match = nodes[event.turn - 1];
    if (!match) return false;
    if (match.scrollIntoView) match.scrollIntoView({block: 'center', behavior: 'smooth'});
    match.classList.add('turn-jump-highlight');
    setTimeout(function () { match.classList.remove('turn-jump-highlight'); }, 1500);
    match.tabIndex = -1;
    if (match.focus) match.focus({preventScroll: true});
    return true;
  }
  function jumpToChatTurn(agent, tile, event) {
    if (!event) return;
    if (tile) {
      tile.pendingChatJump = event;
      if (tile.mode !== 'chat') setTileMode(tile, 'chat');
    } else {
      pendingChatJump = event;
      if (paneMode !== 'chat') setMode('chat');
    }
    var container = tile ? tile.body : $('chat');
    function locate() {
      if (applyChatJump(container, event)) {
        if (tile) tile.pendingChatJump = null;
        else pendingChatJump = null;
      }
    }
    setTimeout(locate, 40);
  }
  // Tools sit above a session. The base Chat/Terminal DOM, draft and scroll stay mounted.
  function showSessionTools(agent, tile, kind) {
    if (!agent || !hasPane(agent) && !readableConversation(agent)) return;
    if (kind === 'diff' && !hasPane(agent) || kind === 'trace' && !agent.agent && !readableConversation(agent)) return;
    if (activeSessionTool) activeSessionTool.sheet.el.retire();
    var sheet = browserDialog(T('Session tools', '会话工具'));
    var state = {sheet: sheet, trace: {}, diffState: {openPaths: new Set(), wrap: true}, traceEtag: '', closed: false, kind: '', agent: Object.assign({}, agent), tile: tile};
    activeSessionTool = state;
    var epoch = viewEpoch, credential = token, timer = null, signature = '', lastValue = null;
    sheet.onClose = function () {
      state.closed = true; clearInterval(timer); cancelRead('session-tool'); resetTrace(state.trace);
      if (activeSessionTool === state) activeSessionTool = null;
      document.body.classList.remove('has-session-tool');
      if (state.reflowPending && sheet.restoreFocus && credential === token && epoch === viewEpoch && $('pane').hidden && $('chat').hidden) home();
      updatePageTitle();
    };
    function valid() { return !state.closed && epoch === viewEpoch && credential === token && (!tile || !tile.removed); }
    function present(value) {
      if (!valid()) return;
      lastValue = value;
      var roster = tile ? tile.agent : curAgent;
      var ctx = state.kind === 'trace' ? Object.assign({}, roster || agent, {width: sheet.body.clientWidth, dropped: readableConversation(agent) ? tile ? tile.dropped || 0 : externalDropped : 0}) : null;
      var next = state.kind === 'trace'
        ? JSON.stringify([value, ctx.status || '', !!ctx.error, primary(ctx), ctx.dropped || 0, ctx.width || 0])
        : JSON.stringify(value);
      if (signature === next) return; signature = next;
      if (state.kind === 'trace') {
        var view = traceView(value, state.trace, ctx, function (ev) {
          sheet.el.retire();
          jumpToChatTurn(roster || agent, tile, ev);
        });
        if (view.parentNode !== sheet.body) { sheet.body.replaceChildren(view); }
      } else renderDiff(sheet.body, value.diff || '', state.diffState);
    }
    function renderToolError() {
      var box = recoveryPanel(T('Could not load records.', '暂时无法读取。'), 'trace');
      box.appendChild(el('span', '', T('Check the server connection and retry.', '请检查服务器连接，然后重试。')));
      var retry = el('button', 'conversation-reload', T('Retry', '重试'));
      retry.type = 'button'; retry.onclick = function () { signature = ''; lastValue = null; state.traceEtag = ''; sheet.body.replaceChildren(brandLoaderEl(null)); poll(); };
      box.appendChild(retry);
      sheet.body.replaceChildren(box);
    }
    function poll() {
      if (isDocHidden()) return;
      if (!valid()) { sheet.el.retire(); return; }
      if (state.kind === 'trace') {
        if (tile && tile.mode === 'chat' && tile.chatSig) { present(tile.lastTurns || []); return; }
        if (!tile && paneMode === 'chat' && chatSig) { present(lastTurns); return; }
      }
      runRead('session-tool', function (signal) {
        var path = state.kind === 'diff' ? '/api/diff?id=' + encodeURIComponent(agent.pane_id)
          : hasPane(agent) ? '/api/transcript?id=' + encodeURIComponent(agent.pane_id) : '/api/session/transcript' + conversationQuery(agent);
        var headers = state.kind === 'trace' && state.traceEtag ? {'If-None-Match': state.traceEtag} : {};
        return api(path, {signal: signal, headers: headers}).then(function (response) {
          if (!valid() || signal.aborted) return null;
          if (response.status === 401) { token = null; safeStorageRemove(TOKEN_KEY); gate('expired'); return null; }
          if (response.status === 403) { sheet.body.replaceChildren(el('p', 'chat-empty', T('This connection cannot view these records.', '当前连接没有查看权限。'))); state.trace = resetTrace(state.trace); clearInterval(timer); return null; }
          if (response.status === 304) return lastValue;
          if (response.status === 404 && state.kind === 'trace') return [];
          if (!response.ok) throw new Error('tool unavailable');
          if (state.kind === 'trace' && response.headers && response.headers.get) {
            var tag = response.headers.get('ETag');
            if (tag) state.traceEtag = tag;
          }
          return response.json();
        }).then(function (value) { if (value !== null && valid() && !signal.aborted) present(value); })
          .catch(function () { if (valid() && !signature) renderToolError(); });
      });
    }
    function choose(kind) {
      state.kind = kind; signature = ''; lastValue = null; sheet.el.classList.add('session-tool'); updatePageTitle();
      sheet.el.querySelector('h2').textContent = (kind === 'trace' ? T('Trace', '轨迹') : 'Diff') + ' · ' + primary(agent);
      sheet.body.replaceChildren(brandLoaderEl(null)); document.body.classList.add('has-session-tool'); poll(); timer = setInterval(poll, 2500);
    }
    choose(kind);
  }
  function codePanelEl(source, options) {
    options = options || {};
    var parts = options.embedded === false ? [{id: 'original', source: source, hint: options.hint, path: ''}] : window.GtmuxCodeFormat.codeParts(source, options.hint);
    var outline=window.GtmuxCodeFormat.commandOutline(parts);
    var current = options.preferEmbedded && outline.length===1 ? parts.find(function(p){return p.id===outline[0].partID;}) || parts[0] : parts[0], formatted = options.formatted !== false;
    var singleCommand=options.compact && options.preferEmbedded && parts.length===2 && parts[1].hint==='shell' && outline.length===1;
    var root = el('section', 'code-panel' + (options.compact ? ' compact' : '')), toolbar = el('div', 'step-toolbar code-panel-toolbar');
    var language = el('span', 'code-language'); toolbar.appendChild(language);
    var rawToggle;
    if(singleCommand) {rawToggle=el('button','code-raw-toggle','');rawToggle.type='button';rawToggle.onclick=function(){current=current.id==='original'?parts[1]:parts[0];draw();};toolbar.appendChild(rawToggle);}
    var format;
    if (options.allowFormat !== false) {
      format = el('button', 'code-format', '{ }'); format.type = 'button'; if(options.focusKey)format.dataset.chatFocus=options.focusKey+'-format';
      format.onclick = function () { formatted = !formatted; draw(); }; toolbar.appendChild(format);
    }
    if (!options.disabled && options.copy !== false) toolbar.appendChild(clipboardAction(options.copyLabel || T('Copy recorded input', '复制调用原文'), '', options.copySource === undefined ? source : options.copySource, options.focusKey && options.focusKey + '-copy'));
    root.appendChild(toolbar);
    var tabs = el('div', 'code-parts'); tabs.setAttribute('role', 'tablist'); tabs.hidden = parts.length < 2 || singleCommand;
    var tabButtons = parts.map(function(part) {
      var name = part.id === 'original' ? T('Full call', '完整调用') : window.GtmuxCodeReading.codeLabel(part.source, part.hint) + ' · ' + (part.path || T('Script', '脚本'));
      var button = el('button', '', name); button.type = 'button'; button.setAttribute('role', 'tab'); if(options.focusKey)button.dataset.chatFocus=options.focusKey+'-part-'+part.id;
      button.onclick = function () { current = part; draw(); }; tabs.appendChild(button); return button;
    });
    tabs.onkeydown = function(event) {
      if(event.altKey || event.ctrlKey || event.metaKey || event.shiftKey || !['ArrowLeft','ArrowRight','Home','End'].includes(event.key)) return;
      event.preventDefault(); event.stopPropagation();
      var i = parts.indexOf(current), next = event.key === 'Home' ? 0 : event.key === 'End' ? parts.length-1 : (i + (event.key === 'ArrowRight' ? 1 : -1) + parts.length) % parts.length;
      current = parts[next]; draw(); tabButtons[next].focus();
    };
    var outline=window.GtmuxCodeFormat.commandOutline(parts);
    if(outline.length>(options.compact?1:0)){
      var commands=el('details','code-call-outline');commands.open=!options.compact;
      commands.appendChild(makeDisclosureSummary(T('Commands in code','代码内命令')+' · '+outline.length));
      var list=el('div','code-call-commands');
      outline.forEach(function(item){var button=el('button','code-call-command');button.type='button';button.appendChild(activityIcon(item.operation));button.appendChild(el('span','',item.preview));button.onclick=function(){current=parts.find(function(p){return p.id===item.partID;});draw();};list.appendChild(button);});
      commands.appendChild(list);root.appendChild(commands);
    }
    root.appendChild(tabs);
    var pre = el('pre', options.className || 'step-input'); pre.tabIndex = 0;
    pre.setAttribute('role', 'region'); pre.setAttribute('aria-label', options.label || T('Recorded code', '已记录代码'));
    if(options.focusKey) pre.dataset.chatFocus = options.focusKey;
    root.appendChild(pre);
    function draw() {
      var syntax=window.GtmuxCodeReading.codeLabel(current.source,current.hint); language.textContent = singleCommand && current.id==='original' ? T('Original arguments','原始参数') : options.headerLabel || syntax;
      if(rawToggle) {rawToggle.textContent=current.id==='original'?T('Command','命令'):T('Arguments','参数');rawToggle.setAttribute('aria-label',current.id==='original'?T('View command','查看命令'):T('View original arguments','查看原始参数'));rawToggle.setAttribute('aria-expanded',String(current.id==='original'));}
      if(format) format.hidden = !['JavaScript','TypeScript','JSON','HTML','CSS','YAML','Python'].includes(syntax);
      if(format) { format.setAttribute('aria-pressed',String(formatted)); format.title = T(formatted ? 'Show original' : 'Format code', formatted ? '查看原文' : '格式化代码'); format.setAttribute('aria-label',format.title); }
      tabButtons.forEach(function(button,i) { var selected = parts[i] === current; button.setAttribute('aria-selected',String(selected)); button.tabIndex = selected ? 0 : -1; });
      renderCode(pre, formatted && options.allowFormat !== false ? window.GtmuxCodeFormat.formatCode(current.source,current.hint || window.GtmuxCodeReading.codeLanguage(current.source)) : current.source,current.hint);
    }
    root.readingKey=options.focusKey;
    root.readingState=function(){return {source:source,part:current.id,formatted:formatted};};
    root.restoreReadingState=function(state){if(state.source!==source)return;current=parts.find(function(part){return part.id===state.part;})||parts[0];formatted=state.formatted;draw();};
    draw(); return root;
  }
  function renderCode(node, source, hint) {
    var reading = window.GtmuxCodeReading;
    node.replaceChildren();
    reading.codeTokens(source, reading.codeLanguage(source, hint)).forEach(function (token) {
      var span = el('span', 'tok-' + token.kind, token.text);
      span.style.color = 'var(--syn-' + token.kind + ')';
      node.appendChild(span);
    });
  }
  function renderDiff(host, diff, state) {
    state = state || {openPaths: new Set(), wrap: true};
    var prevScroll = host.scrollTop || 0;
    var root = el('div', 'session-diff diff-view'); root.tabIndex = 0; root.setAttribute('aria-label', T('Working tree changes', '工作区改动'));
    if (!diff) { root.textContent = T('No changes, or this session is outside a Git repository.', '没有改动，或当前会话不在 Git 仓库中。'); host.replaceChildren(root); return; }
    var model=window.GtmuxDiffModel, context=model.diffContext(diff), files=model.diffFiles(diff);
    if(context.worktree||context.branch){var identity=el('div','diff-context');identity.appendChild(el('strong','',context.worktree?context.worktree.split('/').filter(Boolean).pop()||'/':T('Working tree','工作区改动')));if(context.branch)identity.appendChild(el('span','',context.branch+' · HEAD'));if(context.worktree)identity.appendChild(el('small','',context.worktree));root.appendChild(identity);}
    if(context.truncated)root.appendChild(el('p','diff-partial',T('Partial diff loaded. Counts exclude content not loaded.','仅加载了部分改动，以下统计不包含未加载内容。')));
    if (!files.length) { var body=model.diffTreePresentation(diff).lines.join('\n');if(!body.trim()){root.appendChild(el('p','diff-meta',T('No changes in this worktree.','当前工作树没有改动。')));host.replaceChildren(root);return;}var raw = el('pre', ''); body.split('\n').forEach(function(line){raw.appendChild(el('span',line[0]==='+'?'add':line[0]==='-'?'del':'',line+'\n'));}); root.appendChild(raw); host.replaceChildren(root); return; }
    var maximumLine = 1; files.forEach(function(file){file.rows.forEach(function(row){maximumLine=Math.max(maximumLine,row.meta.old||0,row.meta.next||0);});}); root.style.setProperty('--diff-gutter',Math.max(26,String(maximumLine).length*7+6)+'px');
    var stats = el('div', 'diff-summary'); stats.appendChild(el('span', '', T('Working tree', '工作区改动') + ' · ' + files.length + T(files.length === 1 ? ' file' : ' files', ' 个文件'))); stats.appendChild(el('span', 'diff-added', '+' + files.reduce(function(n,f){return n+f.added;},0))); stats.appendChild(el('span', 'diff-removed', '−' + files.reduce(function(n,f){return n+f.removed;},0))); stats.appendChild(clipboardAction(T('Copy complete diff', '复制完整改动'), '', diff));
    var wrapped = state.wrap !== false;
    root.classList.toggle('diff-no-wrap', !wrapped);
    var wrap = el('button', 'diff-wrap', T('Wrap lines', '自动换行')); wrap.type = 'button';wrap.setAttribute('aria-pressed',String(wrapped));wrap.onclick=function(){wrapped=!wrapped;state.wrap=wrapped;root.classList.toggle('diff-no-wrap',!wrapped);wrap.setAttribute('aria-pressed',String(wrapped));};stats.appendChild(wrap);
    root.appendChild(stats);
    var allDetails = [];
    function trackDetail(node, key, onOpen) {
      node.dataset.diffPath = key;
      node.open = state.openPaths.has(key);
      node.ontoggle = function () {
        if (node.open) { state.openPaths.add(key); if (onOpen) onOpen(); }
        else state.openPaths.delete(key);
        syncFoldButton();
      };
      allDetails.push({node: node, key: key, onOpen: onOpen});
      if (node.open && onOpen) onOpen();
    }
    function diffChevron() {
      var c = el('span', 'diff-chevron');
      c.setAttribute('aria-hidden', 'true');
      c.innerHTML = uiIcon('right');
      return c;
    }
    function fileCard(file){
      var card=el('details','diff-file');
      var heading=el('summary','diff-file-heading'),names=el('span','diff-file-names');heading.appendChild(diffChevron());names.appendChild(el('strong','',file.path.split('/').pop()));names.appendChild(el('small','',file.untracked?T('Untracked · line count unavailable','未跟踪 · 未计入增删行数'):file.path.split('/').slice(0,-1).join('/')||'.'));heading.appendChild(names);heading.appendChild(el('span','diff-added','+'+file.added));heading.appendChild(el('span','diff-removed','−'+file.removed));card.appendChild(heading);
      trackDetail(card, 'file:' + file.path);
      var current = null, hunkIdx = 0;
      file.rows.forEach(function(row){
        if(row.meta.kind==='hunk'){
          current={node:el('details','diff-hunk'),rows:[],mounted:0};
          var hunkTitle=el('summary','diff-hunk-heading');hunkTitle.appendChild(diffChevron());hunkTitle.appendChild(el('span','diff-hunk-label',T('Lines ','行 ')+window.GtmuxDiffModel.hunkRange(row.text)));hunkTitle.appendChild(el('span','diff-hunk-count','+'+row.meta.added+' −'+row.meta.removed));current.node.appendChild(hunkTitle);
          var hunk=current, hKey='hunk:'+file.path+':'+(hunkIdx++);
          function fill(){var end=Math.min(hunk.rows.length,hunk.mounted+400);for(;hunk.mounted<end;hunk.mounted++)appendRow(hunk.node,hunk.rows[hunk.mounted]);if(hunk.more)hunk.more.remove();if(hunk.mounted<hunk.rows.length){hunk.more=el('button','diff-more',T('Show more lines','展开更多行')+' · '+hunk.mounted+'/'+hunk.rows.length);hunk.more.onclick=fill;hunk.node.appendChild(hunk.more);}}
          hunk.fill=fill;
          trackDetail(hunk.node, hKey, function () { if (!hunk.mounted) fill(); });
          card.appendChild(hunk.node);
        }else if(current)current.rows.push(row);else card.appendChild(el('pre','diff-meta',row.text));
      });
      // Fill any restored open hunks after all rows have been attached.
      allDetails.forEach(function (item) { if (item.key.indexOf('hunk:' + file.path + ':') === 0 && item.node.open && item.onOpen) item.onOpen(); });
      if(file.untracked)card.appendChild(el('p','diff-meta',T('Untracked file. Contents are not included in this diff.','未跟踪文件，当前 diff 未包含文件内容。')));
      return card;
      function appendRow(parent,row){var line=el('div','diff-line '+(row.meta.role||'meta'));var number=row.meta.role==='del'?row.meta.old:row.meta.next;line.appendChild(el('span','diff-line-number',number===undefined?'':String(number)));line.appendChild(el('span','diff-sign',row.meta.role?row.text[0]:''));var code=el('code','diff-code');renderCode(code,row.meta.role?row.text.slice(1):row.text,file.path.split('.').pop());line.appendChild(code);parent.appendChild(line);}
    }
    function appendTree(parent,nodes,prefix){nodes.forEach(function(node){if(node.file){parent.appendChild(fileCard(node.file));return;}var dirPath=(prefix?prefix+'/':'')+node.name;var folder=el('details','diff-directory'),heading=el('summary','diff-directory-heading');heading.appendChild(diffChevron());heading.appendChild(el('strong','',node.name+'/'));heading.appendChild(el('span','diff-folder-count',String(node.fileCount)));heading.appendChild(el('span','diff-added','+'+node.added));heading.appendChild(el('span','diff-removed','−'+node.removed));folder.appendChild(heading);trackDetail(folder,'dir:'+dirPath);var children=el('div','diff-directory-children');appendTree(children,node.children,dirPath);folder.appendChild(children);parent.appendChild(folder);});}
    var collapse=el('button','diff-collapse',T('Expand all','全部展开'));collapse.type='button';
    function syncFoldButton(){var anyOpen=allDetails.some(function(item){return item.node.open;});collapse.textContent=anyOpen?T('Collapse all','全部折叠'):T('Expand all','全部展开');}
    collapse.onclick=function(){var anyOpen=allDetails.some(function(item){return item.node.open;});allDetails.forEach(function(item){item.node.open=!anyOpen;if(!anyOpen){state.openPaths.add(item.key);if(item.onOpen)item.onOpen();}else state.openPaths.delete(item.key);});syncFoldButton();};
    stats.appendChild(collapse);
    var untracked=files.filter(function(file){return file.untracked;}).length;if(untracked)stats.appendChild(el('span','diff-folder-count',untracked+T(' untracked',' 个未跟踪')));
    appendTree(root,model.diffTree(files),'');
    syncFoldButton();
    host.replaceChildren(root);
    host.scrollTop = prevScroll;
  }
  function resetTrace(state) { if (state && state.view) state.view.dispose(); return {}; }
  function traceView(turns, state, context, onJumpToTurn) {
    if (!state.view) {
      state.view = window.GtmuxTraceView.create({T: T, markdown: mdRender, actions: bubbleActions, icon: uiIcon, activityIcon: activityIcon, senderAvatar: senderAvatarEl, sessionTitle: primary, onJumpToTurn: onJumpToTurn, profileAvatar: function (event, agent) {
        var from = event.kind === 'user' ? event.from : null;
        var source = from || Object.assign({}, agent, {agent:event.agent, session_id:event.session, profileTurn:true});
        return speakerAvatar(event.kind === 'user' ? from ? from.kind : 'user' : 'agent', source, event.kind === 'user' ? from ? senderAvatarEl(from,28) : userAvatarEl(28) : avatarEl(source,28,false));
      }, formatTime: sepTime, toolInput: readToolInput, toolDetails: toolDetailsEl, formatCode: formatToolInput, renderCode: renderCode, codePanel: codePanelEl, history: function (before, agent) {
        var epoch = viewEpoch, credential = token;
        var path = hasPane(agent) ? '/api/transcript?id=' + encodeURIComponent(agent.pane_id) : '/api/session/transcript' + conversationQuery(agent);
        return api(path + '&before=' + encodeURIComponent(before)).then(function(r) {
          if(epoch!==viewEpoch || credential!==token || !r.ok || r.headers.get('X-Gtmux-History-Page')!=='1') throw Object.assign(new Error('history unavailable'),{status:r.status});
          return r.json();
        });
      }, status: function (agent) { return LABEL[agent.status] ? {text: agent.error ? LABEL.errored : LABEL[agent.status], color: agent.error ? '#F59E0B' : COLORS[agent.status]} : null; }});
      state.el = state.view.el;
    }
    state.view.update(turns, context || curAgent || {}); return state.el;
  }
  function collapseAllSteps() { chatExpanded = {}; drawChat(lastTurns); }
  function expandAllSteps() {
    var next = {};
    var a = curAgent || {};
    (lastTurns || []).forEach(function (t, idx) {
      var tk = turnKeyFor(t, a, idx);
      turnSegments(t).forEach(function (s, si) {
        if (s.steps && s.steps.length) next[tk + '-' + si] = true;
      });
    });
    chatExpanded = next;
    drawChat(lastTurns);
  }
  // waiting approval card — shows the agent's 1/2/3 options (from /api/options).
  // When this caller may type into the pane (WEB §11), the rows are LIVE — one
  // click sends the digit (no Enter, like the phone's ApprovalCard). Otherwise
  // view-only with the reply-elsewhere hint. The server gate stays authoritative.
  function renderChatInteraction() {
    var root = $('chat-interaction');
    var visible = !!curPane && !$('chat').hidden && curAgent && curAgent.status === 'waiting';
    root.hidden = !visible;
    if (!visible) {root.innerHTML = ''; interactionRenderSig = ''; interactionCollapsed = false; interactionQuestion = ''; interactionPeek = false; return;}
    var question = lastOpts.length ? JSON.stringify(lastOpts) : '';
    if (question && question !== interactionQuestion) {interactionQuestion = question; interactionCollapsed = false;}
    var sig = JSON.stringify([curPane, curAgent && curAgent.status, lastOpts, lastInteraction, interactionFailed, interactionPeek, interactionCollapsed, paneCanInput(curPane)]);
    if (sig === interactionRenderSig) return;
    interactionRenderSig = sig;
    var previous = root.querySelector('.interaction-screen');
    var position = previous ? [previous.scrollLeft, previous.scrollTop] : null;
    root.innerHTML = ''; root.appendChild(approvalCard());
    var next = root.querySelector('.interaction-screen');
    if (next && position) {next.scrollLeft = position[0]; next.scrollTop = position[1];}
  }
  function approvalCard() {
    var can = paneCanInput(curPane), pane = curPane;
    var card = document.createElement('div'); card.className = 'appr-card' + (can ? ' appr-live' : '');
    var hd = el('div', 'appr-head');
    var title = el('button', 'interaction-toggle', T('Needs your reply', '需要你回应'));
    title.type = 'button'; title.setAttribute('aria-expanded', String(!interactionCollapsed)); title.onclick = function () {interactionCollapsed = !interactionCollapsed; renderChatInteraction();}; hd.appendChild(title);
    card.appendChild(hd);
    if (interactionCollapsed) return card;
    var opts = lastOpts || [];
    var body = el('div', 'interaction-body');
    opts.forEach(function (o) {
      var row = el('button', 'appr-opt');row.type = 'button';row.disabled = !can;
      row.appendChild(el('span', 'appr-key', String(o.n)));row.appendChild(el('span', 'appr-label', o.label || ''));
      row.onclick = function () {
        if (!can || curPane !== pane || !paneCanInput(pane) || Date.now() - interactionAnsweredAt < 1500 || paneComposer && paneComposer.keys && paneComposer.keys.blocked()) return;
        interactionAnsweredAt = Date.now();
        if (paneComposer && paneComposer.keys) paneComposer.keys.digit(o.n); else sendPane({text: String(o.n)});
        interactionCollapsed = true; lastOpts = []; renderChatInteraction();
      };body.appendChild(row);
    });
    if (opts.length) {var toggle = el('button', 'interaction-peek', interactionPeek ? T('Hide current prompt', '收起当前提示') : T('View current prompt', '查看当前提示'));toggle.type = 'button';toggle.onclick = function () {interactionPeek = !interactionPeek;renderChatInteraction();};body.appendChild(toggle);}
    if (interactionPeek || !opts.length) {
      body.appendChild(el('div', 'appr-empty', T('Current terminal screen', '当前终端画面')));
      if (lastInteraction && !interactionFailed) {
        if (lastInteraction.text) {var pre = el('pre', 'interaction-screen', lastInteraction.text);pre.tabIndex = 0;pre.setAttribute('aria-label', T('Current terminal screen', '当前终端画面'));body.appendChild(pre);}
        else body.appendChild(el('p', 'appr-empty', lastInteraction.unavailable ? T('This Mac does not provide the current screen. Keys remain available.', '这台 Mac 暂未提供当前画面，按键仍可使用。') : T('The current screen has no text. Use keys to continue.', '当前画面没有文字，可用按键继续操作。')));
        if (lastInteraction.truncated) body.appendChild(el('p', 'appr-empty', T('Long screen; only its final portion is shown.', '画面较长，仅显示末尾部分。')));
      } else {
        var retry = el('button', 'interaction-peek', interactionFailed ? T('Prompt unavailable. Retry', '暂时无法读取提示，重试') : T('Reading current prompt…', '正在读取当前提示…'));retry.type = 'button';retry.onclick = pollOptions;body.appendChild(retry);
      }
    }
    card.appendChild(body);
    if (!can) card.appendChild(el('div', 'appr-hint', T('This conversation is read-only.', '此会话为只读。')));
    return card;
  }

  var pendingDocument = null;
  function takeDocumentAddress() {
    const hash = location.hash;
    if (!new URLSearchParams(hash.slice(1)).has('document')) return false;
    pendingDocument = window.GtmuxArtifactOpen.startupDocument(hash);
    try { history.replaceState(null, '', location.pathname + location.search); } catch (e) {}
    return true;
  }
  function retireDocumentReaders() {
    document.querySelectorAll('.conversation-document').forEach(dialog => dialog.retire());
  }

  function openPendingDocument() {
    if (!pendingDocument) return;
    retireDocumentReaders();
    var request = pendingDocument;
    pendingDocument = null;
    showConversationDocument(request.reference, request, true);
  }

  function showConversationDocument(reference, scope, verifyAccess) {
    var model = window.GtmuxDocuments, target = model && model.documentReference(reference);
    if (!target || !scope.session_id) return;
    var sheet = browserDialog(target.name || T('File', '文件')), credential = token, epoch = viewEpoch;
    sheet.el.classList.add('conversation-document');
    var controller = new AbortController(), objectURL = '', closed = false;
    sheet.onClose = function () {
      closed = true;
      controller.abort();
      if (objectURL) URL.revokeObjectURL(objectURL);
    };
    function valid() { return !closed && credential === token && epoch === viewEpoch; }
    function unavailable(reason) {
      if (!valid()) return;
      sheet.body.replaceChildren(el('p', 'document-error', reason === 'unsupported' ? T('This format cannot be previewed in the browser.', '此格式暂不支持浏览器预览。') : model.documentErrorMessage(reason, ZH)));
      sheet.body.appendChild(clipboardAction(T('Copy path', '复制路径'), '', reference, 'document-path'));
    }
    sheet.body.appendChild(el('p', '', T('Opening file…', '正在打开文件…')));
    async function readFile(reference, parentID, limit) {
      if (!valid()) throw new Error('retired');
      const body = {reference, session_id: scope.session_id, home_id: scope.home_id || ''};
      if (parentID) body.parent_id = parentID;
      const options = {redirect: 'error', signal: controller.signal};
      const metadata = await api('/api/artifacts/resolve', Object.assign({}, options, {
        method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify(body)
      }));
      function requireOK(response) {
        if (response.status === 401 || response.status === 403) throw new Error('forbidden');
        if (response.status === 404) throw new Error('unpublished');
        if (response.status === 507) throw new Error('storage_full');
        if (!response.ok) throw new Error('failed');
      }
      requireOK(metadata);
      const file = model.parseDocument(await metadata.json(), body.session_id, body.home_id);
      if (!file || (!parentID && reference.startsWith('gtmux-file:') && reference !== 'gtmux-file:' + file.id)) throw new Error('failed');
      if (parentID && file.kind !== 'image') throw new Error('failed');
      if (file.kind === 'image') limit = Math.min(limit, window.GtmuxArtifactOpen.maxImageBytes);
      if (!valid()) throw new Error('retired');
      if (parentID && file.bytes > limit) return null;
      if (file.bytes > limit) throw new Error('failed');
      const query = new URLSearchParams({id: file.id, session_id: body.session_id, home_id: body.home_id});
      const response = await api('/api/artifacts/content?' + query, options);
      requireOK(response);
      if (!response.body || !valid()) throw new Error('failed');
      const reader = response.body.getReader(), bytes = new Uint8Array(file.bytes);
      let offset = 0;
      try {
        while (true) {
          const part = await reader.read();
          if (part.done) break;
          if (!valid() || part.value.length > bytes.length - offset) {
            await reader.cancel();
            throw new Error('failed');
          }
          bytes.set(part.value, offset);
          offset += part.value.length;
        }
      } finally { reader.releaseLock(); }
      if (offset !== file.bytes || !valid()) throw new Error('failed');
      const hash = await crypto.subtle.digest('SHA-256', bytes);
      const digest = Array.from(new Uint8Array(hash), b => b.toString(16).padStart(2, '0')).join('');
      if (digest !== file.sha256 || !valid()) throw new Error('failed');
      return {file, bytes};
    }
    async function preview() {
      if (verifyAccess) {
        const permission = await api('/api/share', {redirect: 'error', signal: controller.signal});
        if (!permission.ok || (await permission.json()).all !== true) throw new Error('forbidden');
      } else if (!SHARE.all) throw new Error('forbidden');
      const {file, bytes} = await readFile(target.reference, '', model.MAX_DOCUMENT_BYTES);
      if (!valid()) return;
      sheet.el.querySelector('h2').textContent = file.name; sheet.body.replaceChildren();
      if (file.kind === 'image' && rasterType(bytes) === file.media_type) {
        var type = file.media_type;
        objectURL = URL.createObjectURL(new Blob([bytes], {type: type}));
        var image = el('img', 'document-image'); image.alt = file.name; image.src = objectURL;
        image.onerror = function () { unavailable('failed'); }; sheet.body.appendChild(image);
      } else if (file.kind === 'html' && window.GtmuxArtifactOpen) {
        var rendered = await window.GtmuxArtifactOpen.htmlDocument(new TextDecoder().decode(bytes), rasterType, async function (src, limit) {
          try {
            const child = await readFile(src, file.id, limit);
            return child && {bytes: child.bytes, type: child.file.media_type};
          } catch (error) {
            if (error.message === 'unpublished') return null;
            throw error;
          }
        }, controller.signal);
        if (!valid()) return;
        var frame = el('iframe', 'document-html'); frame.title = file.name; frame.setAttribute('sandbox', ''); frame.referrerPolicy = 'no-referrer'; frame.srcdoc = rendered; sheet.body.appendChild(frame);
        sheet.body.appendChild(el('p', 'document-preview-note', T('Static preview. Scripts, external resources and links are disabled.', '静态预览：脚本、外部资源和链接已停用。')));
      } else if (file.kind === 'pdf' && new TextDecoder().decode(bytes.slice(0, 5)) === '%PDF-') {
        objectURL = URL.createObjectURL(new Blob([bytes], {type: 'application/pdf'}));
        var pdf = el('a', 'document-pdf', T('Preview PDF in browser', '在浏览器中预览 PDF')); pdf.href = objectURL; pdf.target = '_blank'; pdf.rel = 'noopener noreferrer'; sheet.body.appendChild(pdf);
      } else if (file.kind === 'markdown' || file.kind === 'text') {
        var truncated = bytes.length > MAX_DOCUMENT_PREVIEW_BYTES;
        var previewBytes = truncated ? trimIncompleteUtf8Tail(bytes.subarray(0, MAX_DOCUMENT_PREVIEW_BYTES)) : bytes;
        var text = new TextDecoder().decode(previewBytes);
        if (truncated) {
          var notice = el('p', 'document-preview-note document-truncated-note', T('Preview truncated to 512 KB.', '预览已截断至 512 KB。'));
          notice.setAttribute('role', 'status');
          sheet.body.appendChild(notice);
        }
        sheet.body.appendChild(file.kind === 'markdown' ? mdRender(text) : el('pre', 'document-text', text));
      } else { unavailable('unsupported'); }
    }
    preview().catch(function (error) { unavailable(['forbidden', 'unpublished', 'unsupported', 'storage_full'].includes(error.message) ? error.message : 'failed'); });
  }
  var MAX_DOCUMENT_PREVIEW_BYTES = 512 * 1024;
  // Drop a split trailing multi-byte UTF-8 sequence before decoding a byte-sliced preview.
  function trimIncompleteUtf8Tail(bytes) {
    if (!bytes || !bytes.length) return bytes;
    var len = bytes.length, i = len - 1, minIndex = Math.max(0, len - 4);
    while (i > minIndex && (bytes[i] & 0xc0) === 0x80) i--;
    var lead = bytes[i], expected = 0;
    if ((lead & 0x80) === 0) expected = 1;
    else if ((lead & 0xe0) === 0xc0) expected = 2;
    else if ((lead & 0xf0) === 0xe0) expected = 3;
    else if ((lead & 0xf8) === 0xf0) expected = 4;
    else return bytes;
    return len - i < expected ? bytes.subarray(0, i) : bytes;
  }
  // Inspect PNG/JPEG dimensions before allowing a decoder to allocate the bitmap.
  function rasterType(bytes) {
    var view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength), width = 0, height = 0;
    if (bytes.length >= 45 && view.getUint32(0) === 0x89504e47 && view.getUint32(4) === 0x0d0a1a0a) {
      if (view.getUint32(8) !== 13 || view.getUint32(12) !== 0x49484452) return null;
      width = view.getUint32(16); height = view.getUint32(20);
      // Require a complete static PNG container before handing bytes to a decoder.
      let offset = 33, data = false, ended = false;
      while (offset + 12 <= bytes.length) {
        const length = view.getUint32(offset), kind = view.getUint32(offset + 4);
        offset += 12 + length;
        if (offset > bytes.length || kind === 0x6163544c) return null; // acTL is animated
        if (kind === 0x49444154 && length) data = true;
        if (kind === 0x49454e44) { ended = length === 0 && offset === bytes.length; break; }
      }
      if (!data || !ended) return null;
    } else if (bytes.length >= 4 && bytes[0] === 255 && bytes[1] === 216 &&
               bytes[bytes.length - 2] === 255 && bytes[bytes.length - 1] === 217) {
      var i = 2;
      while (i + 9 < bytes.length) {
        if (bytes[i++] !== 255) break; while (bytes[i] === 255) i++;
        var marker = bytes[i++]; if (marker === 0xda || marker === 0xd9) break;
        if (marker === 0x01 || marker >= 0xd0 && marker <= 0xd8) continue;
        if (i + 2 > bytes.length) break; var size = view.getUint16(i); if (size < 2 || i + size > bytes.length) break;
        if ([0xc0,0xc1,0xc2,0xc3,0xc5,0xc6,0xc7,0xc9,0xca,0xcb,0xcd,0xce,0xcf].includes(marker) && size >= 8) { height = view.getUint16(i + 3); width = view.getUint16(i + 5); break; } i += size;
      }
    }
    if (!width || !height || width > 16384 || height > 16384 || width * height > 24000000) return null;
    return bytes[0] === 137 ? 'image/png' : 'image/jpeg';
  }

  // ---- markdown (vanilla → DOM) -----------------------------------------
  // A tiny Markdown subset matching the phone's markdown.ts: **bold**/*italic*/
  // `code`/[links]/<autolinks>/bare http(s) inline; heading/para/fenced-code/list/quote/hr/pipe-table
  // blocks. Underscore emphasis is intentionally OFF (snake_case). Built as DOM
  // with textContent (never innerHTML) so agent output can't inject markup.
  var MD_BARE_TRAILING = /[.,;:!?'，。；：！？、）】》」』]+$/;
  var MD_BARE_PREV = /[A-Za-z0-9+.:/@-]/;
  function mdTrimBareUrl(raw) {
    var s = raw;
    while (s.length > 0) {
      var last = s.charAt(s.length - 1);
      if (last === ')' && (s.match(/\(/g) || []).length < (s.match(/\)/g) || []).length) { s = s.slice(0, -1); continue; }
      if (last === ']' && (s.match(/\[/g) || []).length < (s.match(/\]/g) || []).length) { s = s.slice(0, -1); continue; }
      if (last === '}' && (s.match(/\{/g) || []).length < (s.match(/\}/g) || []).length) { s = s.slice(0, -1); continue; }
      if (MD_BARE_TRAILING.test(last)) { s = s.slice(0, -1); continue; }
      break;
    }
    return s;
  }
  function mdValidDomain(host, requireMulti) {
    var labels = host.split('.');
    if (requireMulti && labels.length < 2) return false;
    for (var i = 0; i < labels.length; i++) {
      var label = labels[i];
      if (!label || label.charAt(0) === '-' || label.charAt(label.length - 1) === '-' || label.charAt(0) === '_' || label.charAt(label.length - 1) === '_') return false;
      if (!/^[\p{L}\p{N}_-]+$/u.test(label) || !/[\p{L}\p{N}]/u.test(label)) return false;
    }
    if (labels.length >= 2) {
      var tld = labels[labels.length - 1];
      if (tld.length < 2 || !/\p{L}/u.test(tld)) return false;
    }
    return true;
  }
  function mdValidHttpUrl(raw, maxAllowed) {
    if (!raw || raw.length > (maxAllowed || 4096) || !/^https?:\/\//i.test(raw) || /[\s<>`\u0000-\u001f\u007f]/.test(raw)) return false;
    var rest = raw.replace(/^https?:\/\//i, ''), cut = rest.search(/[/?#]/);
    var authority = cut >= 0 ? rest.slice(0, cut) : rest;
    if (!authority || authority.indexOf('@') !== -1) return false;
    var v6 = /^\[([0-9a-fA-F:]+)\](?::(\d{1,5}))?$/.exec(authority);
    if (v6) {
      if (v6[1].indexOf(':') === -1) return false;
      if (v6[2] !== undefined) { var p6 = Number(v6[2]); if (!Number.isSafeInteger(p6) || p6 < 1 || p6 > 65535) return false; }
      return true;
    }
    var hp = /^([^:]+)(?::(\d{1,5}))?$/.exec(authority);
    if (!hp) return false;
    var host = hp[1], hasPort = hp[2] !== undefined;
    if (hasPort) { var p = Number(hp[2]); if (!Number.isSafeInteger(p) || p < 1 || p > 65535) return false; }
    if (host.toLowerCase() === 'localhost') return true;
    if (/^\d{1,3}(?:\.\d{1,3}){3}$/.test(host)) return host.split('.').every(function (part) { return Number(part) <= 255; });
    return mdValidDomain(host, !hasPort);
  }
  function mdValidMailto(raw) {
    if (!raw || raw.length > 4096 || /[\s<>`\u0000-\u001f\u007f]/.test(raw)) return false;
    var m = /^mailto:([^\s<>@?#/]+)@([^\s<>@?#/]+)(?:\?[^\s<>]*)?$/i.exec(raw);
    if (!m) return false;
    return m[2].toLowerCase() === 'localhost' || mdValidDomain(m[2], true);
  }
  function mdFindAngleAutolink(s) {
    var re = /<(https?:\/\/[^\s<>`\u0000-\u001f\u007f]+|mailto:[^\s<>`\u0000-\u001f\u007f]+)>/gi, m;
    while ((m = re.exec(s)) !== null) {
      if (mdValidHttpUrl(m[1]) || mdValidMailto(m[1])) return {idx: m.index, len: m[0].length, kind: 'autolink', href: m[1]};
    }
    return null;
  }
  function mdFindBareHttpUrl(s, cutAtEnd) {
    var re = /https?:\/\/[A-Za-z0-9\-._~:/?#[\]@!$&'()*+,;=%]+/gi, m;
    while ((m = re.exec(s)) !== null) {
      if (m.index > 0 && MD_BARE_PREV.test(s.charAt(m.index - 1))) continue;
      if (cutAtEnd && m.index + m[0].length >= s.length) continue;
      var trimmed = mdTrimBareUrl(m[0]);
      if (mdValidHttpUrl(trimmed)) return {idx: m.index, len: trimmed.length, kind: 'autolink', href: trimmed};
    }
    return null;
  }
  function mdInline(s, context, depth, inLink, cutAtEnd) {
    depth = depth || 0;
    if (depth >= 12) return document.createTextNode(String(s));
    var frag = document.createDocumentFragment(), rest = String(s);
    while (rest.length) {
      var best = null;
      var probe = function (re, kind) {
        var m = re.exec(rest);
        if (m && (!best || m.index < best.idx)) best = {idx: m.index, len: m[0].length, kind: kind, m: m};
      };
      probe(/`([^`]+)`/, 'code');
      if (!inLink && context && typeof context.onWikilink === 'function') probe(/\[\[([^\]\n]{1,120})\]\]/, 'wikilink');
      probe(/!?\[([^\]]+)\]\((<[^>]+>|[^)\s]+)\)/, 'link');
      if (!inLink) {
        var angle = mdFindAngleAutolink(rest);
        if (angle && (!best || angle.idx < best.idx)) best = angle;
        var bare = mdFindBareHttpUrl(rest, cutAtEnd);
        if (bare && (!best || bare.idx < best.idx)) best = bare;
      }
      probe(/\*\*([^*]+)\*\*/, 'b');
      probe(/\*([^*\n]+)\*/, 'i');
      probe(/(?:^|(?<=[\s(\[（]))_([^_\n]+)_(?=$|[\s.,;:!?)\]）])/, 'i');
      probe(/~~([^~]+)~~/, 'del');
      if (!best) { frag.appendChild(document.createTextNode(rest)); break; }
      if (best.idx > 0) frag.appendChild(document.createTextNode(rest.slice(0, best.idx)));
      var m = best.m, el;
      if (best.kind === 'code') { el = document.createElement('code'); el.className = 'md-ic'; el.textContent = m[1]; }
      else if (best.kind === 'wikilink') {
        el = document.createElement('button'); el.type = 'button'; el.className = 'kb-wikilink'; el.textContent = m[1];
        (function (ref, cb) { el.onclick = function () { cb(ref); }; })(m[1], context.onWikilink);
      }
      else if (best.kind === 'autolink') { el = document.createElement('a'); el.href = best.href; el.target = '_blank'; el.rel = 'noopener noreferrer'; el.appendChild(document.createTextNode(best.href)); }
      else if (best.kind === 'link') {
        var reference = m[2].replace(/^<|>$/g, '');
        if (!inLink && context && context.session_id && window.GtmuxDocuments && window.GtmuxDocuments.documentReference(reference)) {
          el = document.createElement('button'); el.type = 'button'; el.className = 'conversation-file';
          el.innerHTML = uiIcon('file'); var filename = document.createElement('span'); filename.appendChild(mdInline(m[1], null, depth + 1, true)); el.appendChild(filename); el.title = T('Open file: ', '打开文件：') + m[1];
          (function (path, scope) { el.onclick = function () { showConversationDocument(path, scope); }; })(reference, context);
        } else {
          var safeLink = !inLink && (mdValidHttpUrl(reference, 16384) || mdValidMailto(reference));
          el = document.createElement(safeLink ? 'a' : 'span');
          if (safeLink) { el.href = reference; el.target = '_blank'; el.rel = 'noopener noreferrer'; }
          el.appendChild(mdInline(m[1], null, depth + 1, true));
        }
      }
      else { el = document.createElement(best.kind === 'b' ? 'strong' : best.kind === 'del' ? 'del' : 'em'); el.appendChild(mdInline(m[1], context, depth + 1, inLink, cutAtEnd && best.idx + best.len >= rest.length)); }
      frag.appendChild(el);
      rest = rest.slice(best.idx + best.len);
    }
    return frag;
  }
  // Reuse the message renderer, then trim visible text rather than Markdown
  // source: an abbreviated URL must never become a different link target.
  function mdPreview(source) {
    var text = String(source), limit = 8192;
    while (limit < text.length && limit < 12288 && !/\s/.test(text.charAt(limit))) limit++;
    var cutMidToken = limit < text.length && !/\s/.test(text.charAt(limit));
    var root = mdRender(text.slice(0, limit), null, {preview: true, cutMidToken: cutMidToken});
    var walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT), nodes = [], node, remaining = 320;
    while ((node = walker.nextNode())) nodes.push(node);
    nodes.forEach(function (text) {
      if (remaining <= 0) { text.remove(); return; }
      var value = text.textContent;
      if (value.length > remaining) { text.textContent = value.slice(0, remaining).replace(/[\uD800-\uDBFF]$/, '') + '…'; remaining = 0; }
      else remaining -= value.length;
    });
    Array.from(root.querySelectorAll('*')).reverse().forEach(function (el) { if (!el.textContent) el.remove(); });
    return root;
  }
  function mdRender(src, context, options) {
    var root = document.createElement('div'); root.className = 'md';
    var lines = String(src).replace(/\r\n/g, '\n').split('\n'), i = 0, fence = 0;
    var FENCE = /^\s*```(.*)$/, HR = /^\s*([-*_])(\s*\1){2,}\s*$/, HEADING = /^\s*(#{1,6})\s+(.*)$/;
    var QUOTE = /^\s*>\s?/, BULLET = /^\s*[-*+]\s+/, ORDERED = /^\s*\d+\.\s+/;
    var TABLE_SEP = /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$/;
    function isTableStart(idx) { return lines[idx].indexOf('|') !== -1 && idx + 1 < lines.length && lines[idx + 1].indexOf('|') !== -1 && TABLE_SEP.test(lines[idx + 1]); }
    function trimPipes(s) { s = s.trim(); if (s.charAt(0) === '|') s = s.slice(1); if (s.charAt(s.length - 1) === '|') s = s.slice(0, -1); return s; }
    function splitRow(line) { return trimPipes(line).split('|').map(function (c) { return c.trim(); }); }
    function parseAlign(line) {
      return trimPipes(line).split('|').map(function (c) {
        var t = c.trim(), l = t.charAt(0) === ':', r = t.charAt(t.length - 1) === ':';
        return l && r ? 'center' : r ? 'right' : 'left';
      });
    }
    var cutEnd = !!(options && options.cutMidToken);
    function inline(text, atEnd) { return mdInline(text, context, 0, false, !!(cutEnd && atEnd)); }
    while (i < lines.length) {
      var line = lines[i], fm = FENCE.exec(line);
      if (fm) {
        var body = []; i++;
        while (i < lines.length && !/^\s*```/.test(lines[i])) { body.push(lines[i]); i++; }
        i++;
        if (options && options.preview) { var pre = document.createElement('pre'), code = document.createElement('code'); pre.className = 'md-pre'; renderCode(code, body.join('\n'), fm[1].trim()); pre.appendChild(code); root.appendChild(pre); }
        else root.appendChild(codePanelEl(body.join('\n'), {hint: fm[1].trim(), formatted: false, className: 'md-pre', focusKey:context && context.codeKey && context.codeKey+'-fence-'+fence++})); continue;
      }
      if (line.trim() === '') { i++; continue; }
      if (HR.test(line)) { root.appendChild(document.createElement('hr')); i++; continue; }
      var h = HEADING.exec(line);
      if (h) { i++; var he = document.createElement('div'); he.className = 'md-h md-h' + h[1].length; he.appendChild(inline(h[2].trim(), i >= lines.length)); root.appendChild(he); continue; }
      if (QUOTE.test(line)) {
        var q = []; while (i < lines.length && QUOTE.test(lines[i])) { q.push(lines[i].replace(QUOTE, '')); i++; }
        var bq = document.createElement('blockquote'); bq.className = 'md-q'; bq.appendChild(inline(q.join(' '), i >= lines.length)); root.appendChild(bq); continue;
      }
      if (BULLET.test(line)) {
        var ul = document.createElement('ul'); ul.className = 'md-list';
        while (i < lines.length && BULLET.test(lines[i])) { var bl = lines[i].replace(BULLET, ''); i++; var li = document.createElement('li'); li.appendChild(inline(bl, i >= lines.length)); ul.appendChild(li); }
        root.appendChild(ul); continue;
      }
      if (ORDERED.test(line)) {
        var ol = document.createElement('ol'); ol.className = 'md-list';
        while (i < lines.length && ORDERED.test(lines[i])) { var olLine = lines[i].replace(ORDERED, ''); i++; var li2 = document.createElement('li'); li2.appendChild(inline(olLine, i >= lines.length)); ol.appendChild(li2); }
        root.appendChild(ol); continue;
      }
      if (isTableStart(i)) {
        var header = splitRow(lines[i]), align = parseAlign(lines[i + 1]); i += 2;
        var rows = []; while (i < lines.length && lines[i].trim() !== '' && lines[i].indexOf('|') !== -1) { rows.push(splitRow(lines[i])); i++; }
        var wrap = document.createElement('div'); wrap.className = 'md-tablewrap';
        var tbl = document.createElement('table'); tbl.className = 'md-table';
        var thead = document.createElement('thead'), htr = document.createElement('tr');
        header.forEach(function (c, ci) { var th = document.createElement('th'); th.style.textAlign = align[ci] || 'left'; th.appendChild(mdInline(c, context)); htr.appendChild(th); });
        thead.appendChild(htr); tbl.appendChild(thead);
        var tb = document.createElement('tbody');
        rows.forEach(function (r, ri) { var tr = document.createElement('tr'); r.forEach(function (c, ci) { var td = document.createElement('td'); td.style.textAlign = align[ci] || 'left'; td.appendChild(inline(c, i >= lines.length && ri === rows.length - 1 && ci === r.length - 1)); tr.appendChild(td); }); tb.appendChild(tr); });
        tbl.appendChild(tb); wrap.appendChild(tbl); root.appendChild(wrap); continue;
      }
      var para = [];
      while (i < lines.length && lines[i].trim() !== '' && !/^\s*```/.test(lines[i]) && !HR.test(lines[i]) && !HEADING.test(lines[i]) && !QUOTE.test(lines[i]) && !BULLET.test(lines[i]) && !ORDERED.test(lines[i]) && !isTableStart(i)) { para.push(lines[i]); i++; }
      var p = document.createElement('p'); p.className = 'md-p'; p.appendChild(inline(para.join(' '), i >= lines.length)); root.appendChild(p);
    }
    return root;
  }

  // ======================================================================
  // Desktop workbench (WEB.md §1–§3): a session tree rail + a freeform board of
  // CONCURRENT pane mirrors. Wide screens only; <900px keeps the single column.
  // Tiles share the existing pane/transcript/diff APIs and scope-gated composer.
  // ======================================================================
  var WB = {on: false, agents: [], tiles: [], railW: 232, railCollapsed: false, snap: false, presetCur: ''};
  var WB_KEY = 'gtmux.board';
  function wbKey() { return ACTIVE_REMOTE_ID ? (WB_KEY + ':' + ACTIVE_REMOTE_ID) : WB_KEY; }
  function isWide() { return window.innerWidth >= 900; }
  function wbLoad() {
    try {
      var s = JSON.parse(localStorage.getItem(wbKey()) || '{}');
      WB.railW = Math.max(170, Math.min(360, s.railW || 232));
      WB.railCollapsed = !!s.railCollapsed; WB.snap = !!s.snap;
      WB.saved = Array.isArray(s.tiles) ? s.tiles : [];
    } catch (e) { WB.saved = []; }
  }
  function wbSave() {
    try {
      localStorage.setItem(wbKey(), JSON.stringify({
        railW: WB.railW, railCollapsed: WB.railCollapsed, snap: WB.snap,
        tiles: WB.tiles.map(function (t) { return {id: t.id, x: t.x, y: t.y, w: t.w, h: t.h, mode: t.mode}; }),
      }));
    } catch (e) {}
  }

  function startWorkbench() {
    retireDocumentReaders(); cancelReads(); viewEpoch++;
    curPane = null; curAgent = null; lastTurns = []; chatLoaded = false; resetPin();
    syncFocusSessionHeader(false);
    WB.on = true; updatePageTitle('workbench'); lastTreeSig = '';
    ['gate', 'radar', 'panes', 'pane', 'chat', 'chat-input', 'kb-workspace'].forEach(function (id) { var n = $(id); if (n) n.hidden = true; });
    clearInterval(panesTimer); panesTimer = null;
    $('workbench').hidden = false; $('session-toolbar').hidden = true;
    $('bar').hidden = true; // the workbench has its own #wb-bar
    $('back').hidden = true; $('mode').hidden = true; $('gear').hidden = true; hideFocusChrome();
    clearInterval(paneTimer); paneTimer = null; clearInterval(chatTimer); chatTimer = null;
    applyRail();
    $('board').classList.toggle('snap', WB.snap);
    setToggle($('wb-snap'), WB.snap);
    updatePresetLabel();
    WB.tiles.forEach(tileInputSync);
    updateEmpty();
    // restore saved tiles once agents arrive (need their status/agent); poll now.
    if (!$('tree').children.length) $('tree').appendChild(brandLoaderEl(T('Loading sessions…', '正在加载会话…')));
    pollWB(); clearInterval(radarTimer); radarTimer = setInterval(pollWB, 2000);
  }
  function setToggle(btn, on) { btn.classList.toggle('on', !!on); btn.setAttribute('aria-pressed', String(!!on)); }
  function setWbConn(ok) { renderConn($('wb-conn'), connStateFor(ok)); }

  function pollWB() {
    if (isDocHidden()) return;
    runRead('workbench', function (signal) {
      var current = currentRead('workbench', signal);
      return api('/api/agents', {signal: signal}).then(function (r) {
        if (!current()) return null;
        if (r.status === 401) { token = null; safeStorageRemove(TOKEN_KEY); gate('expired'); return null; }
        if (!r.ok) throw new Error('agents'); rememberServerClock(r); return r.json();
      }).then(function (agents) {
        if (!current(true)) return;
        if (!Array.isArray(agents)) throw new Error('agents');
        setWbConn(true); WB.agents = agents; lastAgents = agents;
        if (WB.saved) { restoreTiles(agents); WB.saved = null; }
        if (PENDING_REMOTE_PANE) {
          var targetPane = PENDING_REMOTE_PANE; PENDING_REMOTE_PANE = '';
          var matched = byId(agents, targetPane) || {pane_id: targetPane, name: targetPane};
          var openedTile = addTile(matched);
          if (openedTile) flashTile(openedTile);
        }
        renderTree(agents); fetchShare();
        WB.tiles.forEach(function (t) {
          var a = byId(agents, t.id);
          if (a) {
            var scopeChanged = chatScope(a) !== chatScope(t.agent);
            if (!scopeChanged) {
              a.history_read_only = t.agent.history_read_only;
            } else {
              t.lastTurns = []; t.chatLoaded = false; t.history = null; t.chatEtag = ''; t.chatEtagScope = ''; t.chatSig = ''; t.chatReadFailure = '';
            }
            t.agent = a;
          }
          else if (readableConversation(t.agent)) { removeTile(t); return; }
          else if (t.agent.agent && (t.agent.status || t.agent.error)) t.agent = withoutRosterState(t.agent);
          else return;
          updateTileHead(t);
        });
      }).catch(function () { if (current()) rosterFailure(true); });
    }, 15000, function () { rosterFailure(true); });
  }
  function flashTile(t) {
    if (!t || !t.el) return;
    t.el.classList.add('flash'); t.el.style.zIndex = ++zTop;
    try { t.el.scrollIntoView({block: 'nearest', behavior: 'smooth'}); } catch (e) {}
    setTimeout(function () { if (t.el) t.el.classList.remove('flash'); }, 1600);
  }
  function tileKey(a) { return hasPane(a) ? a.pane_id : readableConversation(a) ? 'session:' + JSON.stringify([a.home_id || '', a.session_id]) : ''; }
  function byId(agents, id) { for (var i = 0; i < agents.length; i++) if (tileKey(agents[i]) === id) return agents[i]; return null; }
  function restoreTiles(agents) {
    WB.saved.forEach(function (s) { var a = byId(agents, s.id); if (a) addTile(a, s); });
  }

  // ---- tree -------------------------------------------------------------
  function renderTree(agents) {
    var root = $('tree');
    var q = ($('rail-search').value || '').trim().toLowerCase();
    var treeSig = JSON.stringify([
      q,
      !!SHARE.all,
      !!SHARE.known,
      ZH,
      Array.from(collapsedSections).sort(),
      agents.map(function (a) {
        return [a.pane_id, a.source, a.session_id, a.home_id, a.current_client, a.observed_conversation, a.launch_host, a.client, a.follow, a.project, a.terminal, a.session, a.loc, a.agent, a.role, a.status, a.task, a.icon, a.error, a.error_text, a.bg, a.bg_count, a.bg_text, a.bg_items, a.queued_prompts, a.needs_review, a.review_source, a.review_at];
      }),
    ]);
    if (treeSig === lastTreeSig && root.children.length > 0) return;
    lastTreeSig = treeSig;
    var focused = document.activeElement,
      focusedPane = focused && focused.dataset && focused.dataset.treePane,
      focusedSection = focused && focused.dataset && focused.dataset.section,
      focusedHQHub = !!(focused && focused.getAttribute && focused.getAttribute('data-testid') === 'hq-hub-btn');
    var match = function (a) { return !q || (primary(a) + ' ' + (a.agent || '') + ' ' + (a.session || '') + ' ' + (a.pane_id || '')).toLowerCase().indexOf(q) !== -1; };
    var owner = canUseReviewFlags();
    var by = {waiting: [], errored: [], working: [], idle: []}, natives = [], supervisors = [];
    agents.forEach(function (a) {
      if (!match(a)) return;
      if (isHQPane(a)) { supervisors.push(a); return; }
      if (!hasPane(a)) { natives.push(a); return; }
      // Same rule as the radar: an idle turn that ended on a failure is not finished.
      if (a.status === 'idle' && a.error) { by.errored.push(a); return; }
      var st = sectionStatus(a.status);
      by[st].push(a);
    });
    if (owner) {
      by.idle.sort(function (x, y) {
        var xu = !!x.needs_review, yu = !!y.needs_review;
        if (xu !== yu) return xu ? -1 : 1;
        if (xu) {
          var diff = (y.review_at || y.since || 0) - (x.review_at || x.since || 0);
          if (diff !== 0) return diff;
        }
        return (y.since || 0) - (x.since || 0);
      });
    }
    root.innerHTML = '';
    if (supervisors.length) {
      var hq = rosterSection(root, 'hq', T('Headquarters', 'HQ'), supervisors.length, true, 'tree-hq');
      hq.parentElement.setAttribute('aria-label', 'gtmux HQ');
      supervisors.forEach(function (a) { hq.appendChild(treeRow(a, false)); });
      if (SHARE.all) hq.parentElement.appendChild(hqMattersButton());
    }
    var nWait = (by.waiting || []).length + supervisors.filter(function (a) { return a.status === 'waiting'; }).length;
    $('rail-tab-n').textContent = nWait ? nWait : '';
    ORDER.forEach(function (st) {
      var list = by[st]; if (!list.length) return;
      var hasUnread = st === 'idle' && owner && list.some(function (a) { return !!(a && a.needs_review); });
      var body = rosterSection(root, st, LABEL[st], list.length, true, '', hasUnread);
      // group by window (session:window) so a window expands to its panes
      var wins = {}; var order = [];
      list.forEach(function (a) { var w = (a.session || '') + ':' + ((a.loc || '').split(':')[1] || '').split('.')[0]; if (!wins[w]) { wins[w] = []; order.push(w); } wins[w].push(a); });
      order.forEach(function (w) {
        var panes = wins[w];
        if (panes.length > 1) {
          var wh = document.createElement('div'); wh.className = 'tree-win';
          wh.innerHTML = '<span class="tree-win-chev" aria-hidden="true">' + uiIcon('down') + '</span><span>' + esc(w) + '</span>'; body.appendChild(wh);
        }
        panes.forEach(function (a) { body.appendChild(treeRow(a, panes.length > 1)); });
      });
    });
    if (natives.length) {
      var external = natives.filter(function (a) { return a.current_client === 'unconfirmed' || a.client === 'chatgpt_desktop'; });
      var elsewhere = natives.filter(function (a) { return external.indexOf(a) < 0; });
      [['native', T('Elsewhere', '不在 tmux'), elsewhere], ['external', T('External conversations', '外部会话'), external]].forEach(function (part) {
        if (!part[2].length) return; var body = rosterSection(root, part[0], part[1], part[2].length, true); part[2].forEach(function (a) { body.appendChild(treeRow(a, false)); });
      });
    }
    if (!root.children.length) { var e = document.createElement('div'); e.className = 'tree-group'; e.textContent = q ? T('No matching sessions', '未找到匹配的会话') : emptyAgentsText(); root.appendChild(e); }
    if (focusedHQHub) { var hubBtn = root.querySelector('[data-testid="hq-hub-btn"]'); if (hubBtn) hubBtn.focus(); }
    if (focusedSection) { var sectionButton = root.querySelector('[data-section="' + focusedSection + '"]'); if (sectionButton) sectionButton.focus(); }
    if (focusedPane) root.querySelectorAll('.tree-row').forEach(function (row) { if (row.dataset.treePane === focusedPane) row.focus(); });
  }
  function esc(s) { var d = document.createElement('span'); d.textContent = s == null ? '' : s; return d.innerHTML; }
  function treeRow(a, nested) {
    var st = COLORS[a.status] ? a.status : 'running';
    var row = document.createElement('div'); row.className = 'tree-row' + (nested ? ' nested' : '') + (st === 'waiting' ? ' waiting' : '');
    row.draggable = !!tileKey(a);
    row.appendChild(avatarEl(a, 24, true));
    var tx = document.createElement('div'); tx.className = 'tr-text';
    var nm = document.createElement('div'); nm.className = 'tr-name';
    nm.appendChild(el('span', 'tr-name-label', primary(a)));
    var trb = reviewBadgeEl(a);
    if (trb) nm.appendChild(trb);
    var sb = document.createElement('div'); sb.className = 'tr-sub'; sb.textContent = secondary(a);
    rowSummary(a, sb);
    tx.appendChild(nm); tx.appendChild(sb); row.appendChild(tx);
    if (!hasPane(a)) { row.classList.add('native'); if(!readableConversation(a)) return row; }
    var trToggle = reviewToggleBtn(a);
    if (trToggle) row.appendChild(trToggle);
    var g = document.createElement('span'); g.className = 'tr-grip'; g.innerHTML = uiIcon('grip'); row.appendChild(g);
    row.addEventListener('dragstart', function (e) { e.dataTransfer.setData('text/pane', tileKey(a)); e.dataTransfer.effectAllowed = 'copy'; });
    row.ondblclick = function () { addTile(a); };
    row.dataset.treePane = tileKey(a);
    keyboardLink(row, function () { var tile = addTile(a); if (tile) tile.el.querySelector('[data-action="focus"]').focus(); });
    return row;
  }
  function keyboardLink(element, activate) {
    element.tabIndex = 0; element.setAttribute('role', 'link');
    element.addEventListener('keydown', function (e) {
      if (e.target === element && e.key === 'Enter') { e.preventDefault(); e.stopPropagation(); activate(); }
    });
  }

  // ---- rail collapse / resize -------------------------------------------
  function applyRail() {
    $('workbench').classList.toggle('rail-collapsed', WB.railCollapsed);
    $('rail-tab').hidden = !WB.railCollapsed;
    if (!WB.railCollapsed) $('rail').style.width = WB.railW + 'px';
  }
  function setupRail() {
    $('rail-collapse').onclick = function () { WB.railCollapsed = true; applyRail(); wbSave(); $('rail-tab').focus(); };
    $('rail-tab').onclick = function () { WB.railCollapsed = false; applyRail(); wbSave(); $('rail-collapse').focus(); };
    $('rail-search').oninput = function () { renderTree(WB.agents); };
    var rz = $('rail-resize'), dragging = false;
    rz.addEventListener('mousedown', function (e) { e.preventDefault(); dragging = true; document.body.style.cursor = 'col-resize'; });
    document.addEventListener('mousemove', function (e) {
      if (!dragging) return;
      WB.railW = Math.max(170, Math.min(360, e.clientX - $('rail').getBoundingClientRect().left));
      $('rail').style.width = WB.railW + 'px';
    });
    document.addEventListener('mouseup', function () { if (dragging) { dragging = false; document.body.style.cursor = ''; wbSave(); } });
    $('wb-snap').onclick = function () { WB.snap = !WB.snap; setToggle($('wb-snap'), WB.snap); $('board').classList.toggle('snap', WB.snap); wbSave(); };
    // layout presets dropdown
    $('wb-preset').onclick = function (e) { e.stopPropagation(); var m = $('wb-preset-menu'); if (m.hidden) showPresetMenu(); else hidePresetMenu(); };
    document.addEventListener('click', function (e) { if (!$('wb-preset-menu').hidden && !$('wb-preset-wrap').contains(e.target)) hidePresetMenu(); });
    $('wb-preset-wrap').addEventListener('keydown', function (e) { if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); hidePresetMenu(); $('wb-preset').focus(); } });
    // ⌘K command palette input: ↑/↓ select, Enter pick, Esc close
    var ci = $('cmdk-input');
    ci.addEventListener('input', function () { renderCmdk(ci.value); });
    ci.addEventListener('keydown', function (e) {
      if (e.key === 'Escape') { e.preventDefault(); closeCmdk(); }
      else if (e.key === 'Tab') { e.preventDefault(); ci.focus(); }
      else if (e.key === 'ArrowDown') { e.preventDefault(); if (cmdkSel < cmdkRows.length - 1) { cmdkSel++; markCmdk(); } }
      else if (e.key === 'ArrowUp') { e.preventDefault(); if (cmdkSel > 0) { cmdkSel--; markCmdk(); } }
      else if (e.key === 'Enter') { if (e.isComposing || e.keyCode === 229) return; e.preventDefault(); if (cmdkRows[cmdkSel]) pickCmdk(cmdkRows[cmdkSel]); }
    });
    $('cmdk').addEventListener('mousedown', function (e) { if (e.target === $('cmdk')) closeCmdk(); }); // click backdrop
    // accept drops from the tree
    var board = $('board');
    board.addEventListener('dragover', function (e) { if (e.dataTransfer.types.indexOf('text/pane') !== -1) { e.preventDefault(); e.dataTransfer.dropEffect = 'copy'; } });
    board.addEventListener('drop', function (e) {
      var id = e.dataTransfer.getData('text/pane'); if (!id) return; e.preventDefault();
      var a = byId(WB.agents, id); if (!a) return;
      var r = board.getBoundingClientRect();
      addTile(a, {x: e.clientX - r.left - 60, y: e.clientY - r.top - 16});
    });
  }

  // ---- tiles ------------------------------------------------------------
  var SNAP = 20;
  function snapv(v) { return WB.snap ? Math.round(v / SNAP) * SNAP : v; }
  function nextTilePosition(board) {
    var margin = 14, width = 560, height = 480;
    if (!WB.tiles.length) return {x: margin, y: margin, w: width, h: height};
    var right = 0, bottom = 0;
    WB.tiles.forEach(function (tile) {
      right = Math.max(right, tile.x + tile.w);
      bottom = Math.max(bottom, tile.y + tile.h);
    });
    var beside = board.clientWidth - right - 2 * margin;
    if (beside >= 400 && board.clientHeight >= height + 2 * margin) {
      return {x: right + margin, y: margin, w: Math.min(width, beside), h: height};
    }
    var below = board.clientHeight - bottom - 2 * margin;
    if (below >= 320 && board.clientWidth >= width + 2 * margin) {
      return {x: margin, y: bottom + margin, w: width, h: Math.min(height, below)};
    }
    var offset = margin + (WB.tiles.length % 4) * 28;
    return {x: offset, y: offset, w: width, h: height};
  }
  function addTile(a, pos) {
    if (!tileKey(a)) return null;
    if (canUseReviewFlags() && hasPane(a) && a.needs_review && a.review_source === 'auto') {
      postReviewFlag(a.pane_id, 'auto_clear');
    }
    var existing = null; WB.tiles.forEach(function (t) { if (t.id === tileKey(a)) existing = t; });
    if (existing) { existing.el.style.zIndex = ++zTop; return existing; }
    var board = $('board');
    pos = pos || nextTilePosition(board);
    var initialMode = readableConversation(a)
      ? 'chat'
      : a.agent
        ? (pos.mode === 'chat' || pos.mode === 'trace' ? 'chat' : pos.mode === 'term' ? 'term' : preferredPaneMode)
        : 'term';
    var t = {
      id: tileKey(a), agent: a, mode: initialMode,
      x: pos.x != null ? Math.max(0, pos.x) : 14 + (WB.tiles.length % 4) * 28,
      y: pos.y != null ? Math.max(0, pos.y) : 14 + (WB.tiles.length % 4) * 28,
      w: pos.w || 560, h: pos.h || 480,
      term: null, fit: null, lastText: '', pending: null, scrolling: false, scrollIdle: null, timer: null, chatSig: '', chatLoaded: false, expanded: {},
    };
    buildTile(t); WB.tiles.push(t); board.classList.remove('has-empty'); updateEmpty();
    setTileMode(t, t.mode); wbSave();
    return t;
  }
  var zTop = 10;
  function removeTile(t, skipSave) {
    if (maxedTile === t) restoreBoard();
    cancelRead('tile:' + t.id);
    cancelRead('live:' + t.id);
    if(t.history) cancelRead('chat-history:' + t.history.scope);
    if(activeSessionTool && activeSessionTool.tile === t) activeSessionTool.sheet.el.retire();
    t.removed = true;
    if(t.conversationMapDispose) t.conversationMapDispose();
    clearInterval(t.timer); clearTimeout(t.scrollIdle); t.scrollIdle = null; if (t.inputDispose) t.inputDispose(); if (t.termBoundsDispose) { t.termBoundsDispose(); t.termBoundsDispose = null; } if (t.term) { try { disposeTerminal(t.term); } catch (e) {} }
    t.el.remove(); WB.tiles = WB.tiles.filter(function (x) { return x !== t; });
    updateEmpty(); if (!skipSave) wbSave();
  }
  function updateEmpty() {
    var board = $('board'), ex = board.querySelector('.board-empty');
    if (!WB.tiles.length) { if (!ex) {
      var e = el('div', 'board-empty'), welcome = el('div', 'workspace-welcome');
      var mark = el('span', 'workspace-mark'); mark.innerHTML = uiIcon('layout'); welcome.appendChild(mark);
      welcome.appendChild(el('h1', '', T('Start with a session', '从一个会话开始')));
      welcome.appendChild(el('p', 'workspace-help', T('Choose a session from the sidebar, or bring several together here.', '打开左侧会话，在这里一起查看和处理。')));
      var choose = el('button', 'dialog-primary', T('Choose a session', '选择会话')); choose.type = 'button'; choose.onclick = openCmdk; welcome.appendChild(choose);
      var quote = el('blockquote', 'workspace-quote');
      quote.appendChild(el('p', '', T('“A beginning is the time for taking the most delicate care…”', '“初始之际，尤须审慎……”')));
      var cite = el('cite'), source = el('a', '', T('Frank Herbert · Dune · opening epigraph (excerpt)', '弗兰克·赫伯特 ·《沙丘》开篇题记（节译）'));
      source.href = 'https://sites.prh.com/dune/read-an-excerpt'; source.target = '_blank'; source.rel = 'noopener noreferrer'; cite.appendChild(source); quote.appendChild(cite);
      welcome.appendChild(quote); e.appendChild(welcome); board.appendChild(e);
    } }
    else if (ex) ex.remove();
  }
  function buildTile(t) {
    var el = document.createElement('div'); el.className = 'tile'; t.el = el;
    el.style.left = t.x + 'px'; el.style.top = t.y + 'px'; el.style.width = t.w + 'px'; el.style.height = t.h + 'px'; el.style.zIndex = ++zTop;
    var head = document.createElement('div'); head.className = 'tile-head';
    head.appendChild(t.agent.agent ? speakerAvatar('agent', t.agent, avatarEl(t.agent, 24, true)) : avatarEl(t.agent, 24, false));
    var identity = document.createElement('div'); identity.className = 'tile-identity'; head.appendChild(identity);
    var heading = document.createElement('div'); heading.className = 'tile-heading'; identity.appendChild(heading);
    var nm = document.createElement('span'); nm.className = 'tile-name'; heading.appendChild(nm);
    var id = document.createElement('span'); id.className = 'tile-id'; heading.appendChild(id);
    var state = document.createElement('span'); state.className = 'session-state'; identity.appendChild(state);
    // Read-only capabilities remain visible when there is no composer.
    var cap = document.createElement('span'); cap.className = 'cap-chip'; cap.hidden = true; t.capEl = cap; identity.appendChild(cap);
    var controls = document.createElement('div'); controls.className = 'tile-controls';
    var modes = document.createElement('span'); modes.className = 'tile-modes';
    // "diff" stays a developer's word in both languages, as git and every review tool use
    // it; its tooltip says what it shows.
    var choices = hasPane(t.agent) ? [['term', T('Terminal', '终端')]] : [];
    if (t.agent.agent || readableConversation(t.agent)) choices.unshift(['chat', T('Chat', '对话')]);
    choices.forEach(function (m) {
      var b = document.createElement('button'); b.textContent = m[1]; b.setAttribute('data-m', m[0]); if (m[2]) b.title = m[2];
      b.onclick = function (e) { e.stopPropagation(); setTileMode(t, m[0]); }; modes.appendChild(b);
    });
    controls.appendChild(modes);
    var tools = document.createElement('div'); tools.className = 'session-actions';
    (readableConversation(t.agent) ? ['trace'] : t.agent.agent ? ['trace', 'diff'] : ['diff']).forEach(function (kind) {
      var label = kind === 'trace' ? T('Trace', '轨迹') : 'Diff';
      var button = elButton(label, kind, function () { showSessionTools(t.agent, t, kind); });
      button.dataset.tool = kind; button.appendChild(document.createTextNode(label)); tools.appendChild(button);
    });
    controls.appendChild(tools);
    var windowControls = document.createElement('div'); windowControls.className = 'tile-window-controls';
    var revBtn = document.createElement('button'); revBtn.type = 'button'; revBtn.className = 'tile-btn review-toggle-btn'; revBtn.hidden = true; t.reviewBtn = revBtn; windowControls.appendChild(revBtn);
    var max = document.createElement('button'); max.type = 'button'; max.className = 'tile-btn'; max.dataset.action = 'focus'; max.innerHTML = uiIcon('focus'); max.title = T('Open conversation', '打开会话'); max.setAttribute('aria-label', max.title); max.onclick = function (e) { e.stopPropagation(); openAgent(t.agent, t.mode); }; windowControls.appendChild(max);
    var cl = document.createElement('button'); cl.type = 'button'; cl.className = 'tile-btn'; cl.innerHTML = uiIcon('close'); cl.title = T('Close panel', '关闭面板'); cl.setAttribute('aria-label', cl.title); cl.onclick = function (e) { e.stopPropagation(); removeTile(t); }; windowControls.appendChild(cl);
    var actions = document.createElement('button'); actions.type = 'button'; actions.className = 'dialog-secondary tile-actions-menu';
    actions.textContent = T('Pane actions', '窗格操作'); actions.setAttribute('aria-haspopup', 'dialog');
    actions.onclick = function (e) { e.stopPropagation(); openTileActions(t, actions); };
    head.appendChild(windowControls); head.appendChild(controls); head.appendChild(actions);
    el.appendChild(head);
    var body = document.createElement('div'); body.className = 'tile-body'; t.body = body; el.appendChild(body);
    var tileInteraction = document.createElement('div'); tileInteraction.className = 'tile-interaction'; tileInteraction.hidden = true; t.interactionEl = tileInteraction; el.appendChild(tileInteraction);
    // shared-input row (web-shared-input): the SAME composer as the single-pane view,
    // in its compact variant — shown for a pane the host allowed.
    if (hasPane(t.agent)) {
      var tc = makeComposer((function (tid) { return function () { return tid; }; })(t.agent.pane_id), function (text) {
        if (t.term) tileWrite(t, text);
        if (t.mode === 'chat') tilePollChat(t);
      }, true, function (action) {
        if (action && action.id === 'codex.view-question' && t.mode !== 'term') setTileMode(t, 'term');
      }, function () { return t.mode === 'term' ? 'terminal' : 'chat'; });
      tc.el.hidden = true; t.inputEl = tc.el; t.composer = tc; t.inputSync = tc.sync; t.inputDispose = tc.dispose;
      el.appendChild(tc.el);
    }
    // read-only note — states WHY there's no input row instead of leaving a gap
    var ro = document.createElement('div'); ro.className = 'tile-ro'; ro.hidden = true;
    ro.textContent = readableConversation(t.agent) ? T('Read-only conversation', '只读对话') : T('🔒 Input is not allowed in this pane', '🔒 此窗格不允许输入'); t.roEl = ro; el.appendChild(ro);
    el.addEventListener('mousedown', function () { el.style.zIndex = ++zTop; });
    dragMove(t, head); installTileResize(t);
    $('board').appendChild(el);
    t.head = head; t.headState = state; t.headNm = nm; t.headId = id; t.headBadge = head.querySelector('.avatar .badge');
    updateTileHead(t);
  }
  function openTileActions(t, opener) {
    var sheet = browserDialog(opener.textContent); sheet.el.classList.add('tile-actions-dialog');
    t.head.querySelectorAll('.tile-window-controls button, .tile-controls button').forEach(function (source) {
      if (source.hidden) return;
      var label = source.getAttribute('aria-label') || source.textContent;
      var action = el('button', 'dialog-secondary', label); action.type = 'button'; action.disabled = source.disabled;
      if (source.hasAttribute('aria-pressed')) action.setAttribute('aria-pressed', source.getAttribute('aria-pressed'));
      action.onclick = function () {
        sheet.el.retire();
        if (t.removed || !source.isConnected) return;
        opener.focus();
        source.click();
      };
      sheet.body.appendChild(action);
    });
  }
  function updateTileHead(t) {
    var previous = t.head.dataset.sessionState;
    var state = paintSessionHeader(t.head, t.headState, t.agent, readableConversation(t.agent));
    t.el.classList.toggle('waiting', state === 'waiting');
    var name = primary(t.agent);
    var pane = hasPane(t.agent);
    var id = pane ? t.agent.pane_id : nativeSourceLabel(t.agent);
    t.headId.classList.toggle('tile-pane-id', pane);
    t.headNm.textContent = t.headNm.title = name;
    t.headId.textContent = t.headId.title = id || '';
    t.headId.hidden = !id || id === name;
    if (t.reviewBtn) syncReviewToggleButton(t.reviewBtn, t.agent);
    if (t.composer && !t.inputEl.hidden) t.composer.sync();
    if (t.headBadge && state !== previous) {
      t.headBadge.hidden = state === 'unknown' || state === 'terminal';
      if (!t.headBadge.hidden) {
        t.headBadge.innerHTML = badgeSVG(state, state === 'errored');
        t.headBadge.setAttribute('aria-label', LABEL[state]);
      }
    }
    var host = t.body && t.body.querySelector('.conversation-main');
    if (t.mode === 'chat' && host) syncChatLive(host, t.agent, function () { return WB.on && !t.removed && t.mode === 'chat' && !!t.agent.status; });
    syncTileInteraction(t);
  }
  function renderTileInteraction(t, opts) {
    if (!t.interactionEl) return;
    var pane = hasPane(t.agent) ? t.agent.pane_id : '';
    var visible = !!pane && t.agent && t.agent.status === 'waiting';
    t.interactionEl.hidden = !visible;
    if (!visible) { t.interactionEl.replaceChildren(); t.interactionSig = ''; return; }
    var can = paneCanInput(pane);
    var items = Array.isArray(opts) ? opts : (t.waitingOpts || []);
    var sig = JSON.stringify([pane, can, items]);
    if (sig === t.interactionSig) return;
    t.interactionSig = sig;
    var bar = el('div', 'appr-card tile-appr-card' + (can ? ' appr-live' : ''));
    bar.appendChild(el('div', 'appr-head', T('Needs your reply', '需要你回应')));
    if (items.length) {
      var list = el('div', 'tile-appr-opts');
      var optButtons = [];
      items.forEach(function (o) {
        if (can) {
          var b = el('button', 'appr-btn', o.n + ' · ' + (o.label || ''));
          b.type = 'button';
          optButtons.push(b);
          b.onclick = function (e) {
            if (e && e.stopPropagation) e.stopPropagation();
            if (!can || !paneCanInput(pane) || Date.now() - (t.interactionAnsweredAt || 0) < 1500 || (t.composer && t.composer.keys && typeof t.composer.keys.blocked === 'function' && t.composer.keys.blocked())) return;
            t.interactionAnsweredAt = Date.now();
            optButtons.forEach(function (btn) { btn.disabled = true; });
            if (t.composer && t.composer.keys && t.composer.keys.digit) t.composer.keys.digit(o.n);
            else postSend(pane, {text: String(o.n)}).then(function (r) {
              if (r && r.status === 401) { gate('expired'); return; }
              if (r && r.ok) tilePollChat(t);
            }).catch(function () {});
            t.waitingOpts = [];
            renderTileInteraction(t, []);
          };
          list.appendChild(b);
        } else {
          list.appendChild(el('span', 'rb-chip', o.n + ' · ' + (o.label || '')));
        }
      });
      bar.appendChild(list);
    } else if (!can) {
      bar.appendChild(el('span', 'rb-hint', T('Read-only.', '当前为只读。')));
    }
    t.interactionEl.replaceChildren(bar);
  }
  function syncTileInteraction(t) {
    if (!t || t.removed || !t.interactionEl) return;
    var pane = hasPane(t.agent) ? t.agent.pane_id : '';
    if (!pane || t.agent.status !== 'waiting') {
      t.waitingOpts = [];
      t.waitingOptsAt = 0;
      t.interactionAnsweredAt = 0;
      renderTileInteraction(t, []);
      return;
    }
    renderTileInteraction(t, t.waitingOpts || []);
    var now = Date.now();
    if (t.waitingOptsAt && now - t.waitingOptsAt < 1800) return;
    t.waitingOptsAt = now;
    api('/api/options?id=' + encodeURIComponent(pane)).then(function (r) { return r.ok ? r.json() : null; }).then(function (d) {
      if (t.removed || !d || !t.agent || t.agent.status !== 'waiting') return;
      t.waitingOpts = Date.now() - (t.interactionAnsweredAt || 0) < 1500 ? [] : (d.options || []);
      renderTileInteraction(t, t.waitingOpts);
    }).catch(function () {});
  }
  function setTileMode(t, m) {
    if (m === t.mode && t.body && t.body.querySelector(m === 'term' ? '.xt' : '.tile-chat')) return;
    if(readableConversation(t.agent)) m = 'chat';
    else if (m !== 'chat' || !t.agent.agent) m = 'term';
    t.mode = m;
    cancelRead('tile:' + t.id);
    cancelRead('live:' + t.id);
    t.readEpoch = (t.readEpoch || 0) + 1;
    Array.prototype.forEach.call(t.el.querySelectorAll('.tile-modes button'), function (b) { var selected = b.getAttribute('data-m') === m; b.classList.toggle('on', selected); b.setAttribute('aria-pressed', String(selected)); });
    if(t.conversationMapDispose) {t.conversationMapDispose();t.conversationMapDispose=null;}
    clearInterval(t.timer); t.timer = null; clearTimeout(t.scrollIdle); t.scrollIdle = null; t.body.innerHTML = '';
    if (t.termBoundsDispose) { t.termBoundsDispose(); t.termBoundsDispose = null; } if (t.term) { try { disposeTerminal(t.term); } catch (e) {} t.term = null; }
    t.body.appendChild(brandLoaderEl(null)); // cleared on first frame (or by a chat/diff re-render)
    if (m === 'term') { t.chatEtag = ''; t.chatEtagScope = ''; tileTermStart(t); }
    else { t.chatSig = ''; t.chatEtag = ''; t.chatEtagScope = ''; tilePollChat(t); t.timer = setInterval(function () { tilePollChat(t); }, 2500); }
    tileInputSync(t); // show the input row only in term mode for an allowed pane
    wbSave();
  }

  // per-tile terminal (own xterm; same incremental write + scroll-lock as #pane)
  function tileTermStart(t) {
    var xt = document.createElement('div'); xt.className = 'xt'; t.body.appendChild(xt);
    t.term = new Terminal({convertEol: true, cursorBlink: false, disableStdin: true, cursorInactiveStyle: 'none', scrollback: 4000, allowProposedApi: true, fontFamily: resolveFont(), fontSize: termSize(), theme: xtermTheme()});
    t.fit = new FitAddon.FitAddon(); t.term.loadAddon(t.fit);
    try { var u = new Unicode11Addon.Unicode11Addon(); t.term.loadAddon(u); t.term.unicode.activeVersion = '11'; } catch (e) {}
    t.term.open(xt); t.lastText = '';
    t.termBoundsDispose = observeTerminalBounds(xt, t.term, t.fit);
    var mark = function () { t.scrolling = true; clearTimeout(t.scrollIdle); t.scrollIdle = setTimeout(function () { t.scrollIdle = null; if (t.removed || !t.term || t.mode !== 'term') return; t.scrolling = false; if (t.pending !== null) { var x = t.pending; t.pending = null; tileWrite(t, x); } }, 900); };
    xt.addEventListener('wheel', mark, {passive: true});
    xt.addEventListener('touchmove', mark, {passive: true});
    setTimeout(function () { if(t.removed || !t.term || !t.term.element || !t.term.element.isConnected || t.mode !== 'term') return; try { t.fit.fit(); } catch (e) {} }, 0);
    tilePollPane(t); t.timer = setInterval(function () { tilePollPane(t); }, 1300);
  }
  function tileWrite(t, text) {
    text = normalize(text || ''); if (text === t.lastText) return;
    if (t.scrolling) { t.pending = text; return; }
    var prev = t.lastText; t.lastText = text;
    if (prev && text.length > prev.length && text.lastIndexOf(prev, 0) === 0) { t.term.write(text.slice(prev.length)); return; }
    var b = t.term.buffer.active, wasBottom = b.viewportY >= b.baseY, fromBottom = b.baseY - b.viewportY;
    t.term.reset();
    t.term.write(text, function () { var nb = t.term.buffer.active; if (wasBottom) t.term.scrollToBottom(); else { try { t.term.scrollToLine(Math.max(0, nb.baseY - fromBottom)); } catch (e) {} } });
  }
  function tilePollPane(t) {
    if (t.removed || !WB.on || isDocHidden()) return;
    runRead('tile:' + t.id, function (signal) {
      var epoch = t.readEpoch;
      return api('/api/pane?id=' + encodeURIComponent(t.id), {signal: signal}).then(function (r) { return r.ok ? r.json() : null; })
        .then(function (j) {
          if (!signal.aborted && j && !t.removed && epoch === t.readEpoch && t.mode === 'term' && t.term) {
            t.el.classList.remove('off'); tileWrite(t, j.text);
            var ld = t.body.querySelector('.brandload'); if (ld) ld.remove(); // first frame in
          }
        })
        .catch(function () {});
    });
  }

  function reloadTileConversation(t) {
    t.chatReload = {busy: true, attempted: true}; cancelRead('tile:' + t.id);
    t.chatEtag = ''; t.chatEtagScope = '';
    t.chatSig = ''; renderTileChat(t, t.lastTurns || []); tilePollChat(t);
  }
  function tilePollChat(t) {
    if (t.removed || !WB.on || isDocHidden()) return;
    if (t.mode === 'chat') { var host = t.body.querySelector('.conversation-main'); if (host) syncChatLive(host, t.agent, function () { return WB.on && !t.removed && t.mode === 'chat' && !!t.agent.status; }); }
    var reload = t.chatReload, readEpoch = t.readEpoch, readScope = chatScope(t.agent);
    runRead('tile:' + t.id, function (signal) {
      var epoch = t.readEpoch, scope = chatScope(t.agent), reset;
      var sendEtag = t.chatEtagScope === scope && t.chatEtag ? t.chatEtag : '';
      var headers = sendEtag ? {'If-None-Match': sendEtag} : {};
      return api(transcriptPath(t.agent), {signal: signal, headers: headers}).then(function (r) {
        if(signal.aborted || t.removed || epoch !== t.readEpoch || scope !== chatScope(t.agent)) return null;
        if(r.status === 401) {t.chatEtag='';t.chatEtagScope='';token=null;safeStorageRemove(TOKEN_KEY);gate('expired');return null;}
        if(r.status === 403 || readableConversation(t.agent) && (r.status === 404 || r.status === 422)) {t.chatEtag='';t.chatEtagScope='';removeTile(t);return null;}
        if(r.status === 304) {
          if (r.headers && r.headers.get) {
            var tag304 = r.headers.get('ETag');
            if (tag304) { t.chatEtag = tag304; t.chatEtagScope = scope; }
            if (r.headers.get('X-Gtmux-Conversation-State')) {
              t.agent.history_read_only = r.headers.get('X-Gtmux-Conversation-State') === 'last-known';
              tileInputSync(t);
            }
          }
          return UNCHANGED_CHAT;
        }
        t.agent.history_read_only = r.headers.get('X-Gtmux-Conversation-State') === 'last-known'; tileInputSync(t);
        t.dropped = Number(r.headers.get('X-Gtmux-Turns-Dropped') || 0) || 0;
        reset = liveResetMarker(r);
        if (r.status === 404) { t.chatEtag = ''; t.chatEtagScope = ''; return []; }
        return chatReadResponse(r).then(function (turns) {
          var tag = (r.headers && r.headers.get && r.headers.get('ETag')) || '';
          if (!signal.aborted && !t.removed && epoch === t.readEpoch && scope === chatScope(t.agent)) {
            t.chatEtag = tag; t.chatEtagScope = tag ? scope : '';
          }
          return turns;
        });
      }).then(function (turns) {
        if (signal.aborted || turns === null || t.removed || epoch !== t.readEpoch || scope !== chatScope(t.agent) || t.mode !== 'chat') return;
        if (turns === UNCHANGED_CHAT) {
          if (t.chatReadFailure) { t.chatReadFailure = ''; t.chatSig = ''; renderTileChat(t, t.lastTurns || []); }
          return;
        }
        if (!Array.isArray(turns)) throw new Error('transcript');
        if (confirmLiveTranscript(t.agent, turns, reset)) t.chatSig = '';
        t.chatReadFailure = ''; t.history = historyState(t.history, t.agent); turns = chatTail(t.history, turns);
        var sig = JSON.stringify([turns, t.dropped || 0, t.chatReadFailure, observedReadOnly(t.agent)]); if (sig === t.chatSig) return; t.chatSig = sig; renderTileChat(t, turns);
      }).catch(function (error) {
        if (!signal.aborted && !t.removed && epoch === t.readEpoch && scope === chatScope(t.agent) && t.mode === 'chat') {
          t.chatEtag = ''; t.chatEtagScope = '';
          releaseUnconfirmedLive(t.agent, error.association);
          t.chatReadFailure = error.association ? 'association' : 'failed'; t.chatSig = ''; renderTileChat(t, t.lastTurns || []);
        }
      });
    }, 15000, function () {
      if (!t.removed && readEpoch === t.readEpoch && readScope === chatScope(t.agent) && t.mode === 'chat') {t.chatEtag = ''; t.chatEtagScope = ''; releaseUnconfirmedLive(t.agent, false); t.chatReadFailure = 'failed'; t.chatSig = ''; renderTileChat(t, t.lastTurns || []);}
    }, function () {
      if (!t.removed && reload && reload === t.chatReload && readEpoch === t.readEpoch && readScope === chatScope(t.agent) && t.mode === 'chat') {
        reload.busy = false; if (t.chatReadFailure) {t.chatSig = ''; renderTileChat(t, t.lastTurns || []);}
      }
    });
  }

  function renderTileChat(t, turns) {
    t.lastTurns = turns; reconcilePendingPrompts(t.id, turns);
    if (!t.chatReadFailure) {
      t.chatLoaded = true;
      backfillPaneReceiptTailKeys(t.id, turns);
    }
    var preserved = snapshotToolState(t.body), mapState=t.conversationMapDispose && t.conversationMapDispose.snapshot && t.conversationMapDispose.snapshot();
    var old = t.body.querySelector('.tile-chat');
    var atBottom = !old || old.scrollHeight - old.scrollTop - old.clientHeight < 48;
    var top = old ? old.scrollTop : 0, anchor=readingAnchor(old), prepended=hasPrependedTurns(old,turns,t.agent);
    var wrap = document.createElement('div'); wrap.className = 'tile-chat';
    if (observedReadOnly(t.agent)) wrap.appendChild(lastKnownBanner());
    if (t.chatReadFailure) wrap.appendChild(chatReadBanner(t.chatReadFailure, function () { reloadTileConversation(t); }, t.chatReload, {
      hasTurns: turns.length > 0,
      hasPending: !!(pendingPrompts[t.id] || []).length || !!((t.agent && t.agent.queued_prompts) || []).length,
      readOnly: readableConversation(t.agent) || !paneCanInput(t.id),
      onTerminal: hasPane(t.agent) ? function () { setTileMode(t, 'term'); } : null,
    }));
    if (!t.chatReadFailure && !turns.length && !(pendingPrompts[t.id] || []).length && !visibleWebCommandReceipts(t.id, turns).length && !((t.agent && t.agent.queued_prompts) || []).length) { var e = document.createElement('div'); e.className = 'chat-empty'; e.textContent = T('No conversation yet.', '还没有对话。'); wrap.appendChild(e); }
    var history = chatHistoryControl(t.history, t.agent, function () { t.chatSig = JSON.stringify(t.history.turns); renderTileChat(t, t.history.turns); }, function () { return WB.on && !t.removed && t.mode === 'chat' && t.history && t.history.scope === chatScope(t.agent); });
    if(history) wrap.appendChild(history);
    if(readableConversation(t.agent) && t.dropped > 0 && !(turns[0] && turns[0].history_before)) wrap.appendChild(el('p', 'chat-source-note', T('Earlier messages omitted by the source: ', '源记录省略了更早消息：') + t.dropped));
    var seps = sepLabels(turns);
    turns.forEach(function (tn, idx) { wrap.appendChild(conversationTurn(tn, t.agent || {}, idx, t.expanded || (t.expanded = {}), seps[idx], false, function () { renderTileChat(t, t.lastTurns || []); })); });
    appendPendingPrompts(wrap, t.id, t.agent || {}, turns);
    var tileErrCard = buildChatErrorCard(t.agent || {}, {
      onRetry: function () {
        var resumePrompt = T('continue', '继续');
        postSend(t.agent.pane_id, {text: resumePrompt, enter: true}).then(function (r) {
          if (r && r.ok) { tilePollChat(t); }
        }).catch(function () {});
      },
      onTerminal: function () { setTileMode(t, 'term'); },
    });
    if (tileErrCard) wrap.appendChild(tileErrCard);
    if(t.conversationMapDispose) t.conversationMapDispose();
    var main = mountConversationScroll(t.body, wrap);
    syncChatLive(main, t.agent || {}, function () { return WB.on && !t.removed && t.mode === 'chat' && !!t.agent.status; });
    restoreToolState(t.body, preserved);
    t.conversationMapDispose = window.GtmuxConversationMap ? window.GtmuxConversationMap.mount(main,wrap,turns,T,mdPreview,mapOptions(t.agent,mapState)) : null;
    wrap.scrollTop = atBottom && !prepended ? wrap.scrollHeight : top;
    if(prepended || !atBottom)restoreReadingAnchor(wrap,anchor);
    if (t.pendingChatJump && applyChatJump(t.body, t.pendingChatJump)) t.pendingChatJump = null;
  }
  // Drag the header or resize the frame, with optional snap-to-grid.
  function dragMove(t, handle) {
    handle.addEventListener('mousedown', function (e) {
      if (e.target.closest('button')) return; e.preventDefault();
      if (maxedTile) return; // maximized → head is not draggable
      var sx = e.clientX, sy = e.clientY, ox = t.x, oy = t.y, moved = false;
      function mv(ev) { if (Math.abs(ev.clientX - sx) + Math.abs(ev.clientY - sy) > 4) moved = true; t.x = Math.max(0, snapv(ox + ev.clientX - sx)); t.y = Math.max(0, snapv(oy + ev.clientY - sy)); t.el.style.left = t.x + 'px'; t.el.style.top = t.y + 'px'; }
      function up() { document.removeEventListener('mousemove', mv); document.removeEventListener('mouseup', up); if (moved) wbSave(); else maximizeTile(t); }
      document.addEventListener('mousemove', mv); document.addEventListener('mouseup', up);
    });
  }
  function resizeTileAxis(start, size, delta, side, bound, minimum) {
    size = Math.max(minimum, Math.min(size, bound));
    start = Math.max(0, Math.min(start, bound - size));
    if (!side || !delta) return [start, size];
    var end = start + size;
    if (side < 0) start = Math.max(0, Math.min(end - minimum, snapv(start + delta)));
    else end = Math.max(start + minimum, Math.min(bound, snapv(end + delta)));
    return [start, end - start];
  }
  function paintTileBounds(t, x, y) {
    if (t.x === x[0] && t.w === x[1] && t.y === y[0] && t.h === y[1]) return;
    t.x = x[0]; t.w = x[1]; t.y = y[0]; t.h = y[1];
    t.el.style.left = t.x + 'px'; t.el.style.top = t.y + 'px';
    t.el.style.width = t.w + 'px'; t.el.style.height = t.h + 'px';
    var live = t.body.querySelector('.chat-live');
    if (live) paintLiveHeight(live, chatLive[live.dataset.pane]);
    if (t.fit && t.mode === 'term') { try { t.fit.fit(); } catch (e) {} }
  }
  function installTileResize(t) {
    var drag = null, board = $('board');
    function finish(event) {
      if (!drag || drag.id !== event.pointerId) return;
      drag = null;
      var handle = event.currentTarget;
      if (handle.hasPointerCapture(event.pointerId)) handle.releasePointerCapture(event.pointerId);
      if (t.removed) return;
      if (t.fit && t.mode === 'term' && t.lastText) { var text = t.lastText; t.lastText = ''; tileWrite(t, text); }
      wbSave();
    }
    ['n', 'ne', 'e', 'se', 's', 'sw', 'w', 'nw'].forEach(function (edge) {
      var handle = el('div', 'tile-resize-handle');
      handle.dataset.edge = edge;
      handle.setAttribute('aria-hidden', 'true');
      if (edge === 'se') { handle.classList.add('tile-resize'); handle.textContent = '⌟'; }
      t.el.appendChild(handle);
      var horizontal = edge.includes('w') ? -1 : edge.includes('e') ? 1 : 0;
      var vertical = edge.includes('n') ? -1 : edge.includes('s') ? 1 : 0;
      handle.onpointerdown = function (event) {
        if (event.button !== 0 || drag || maxedTile || t.removed) return;
        event.preventDefault(); event.stopPropagation();
        t.el.style.zIndex = ++zTop;
        // A saved frame can outlive the board dimensions it was placed in.
        paintTileBounds(t, resizeTileAxis(t.x, t.w, 0, 0, board.clientWidth, 180),
          resizeTileAxis(t.y, t.h, 0, 0, board.clientHeight, 120));
        drag = {id: event.pointerId, sx: event.clientX, sy: event.clientY, x: t.x, y: t.y, w: t.w, h: t.h};
        handle.setPointerCapture(event.pointerId);
      };
      handle.onpointermove = function (event) {
        if (!drag || drag.id !== event.pointerId || t.removed || maxedTile) return;
        var x = resizeTileAxis(drag.x, drag.w, event.clientX - drag.sx, horizontal, board.clientWidth, 180);
        var y = resizeTileAxis(drag.y, drag.h, event.clientY - drag.sy, vertical, board.clientHeight, 120);
        paintTileBounds(t, x, y);
      };
      handle.onpointerup = handle.onpointercancel = handle.onlostpointercapture = finish;
    });
  }

  // ---- focus pane (§02): toolbar + jump-to-latest + read-only reply bar ----
  function focusVisibleText() {
    var b = term.buffer.active, out = [];
    for (var i = 0; i < term.rows; i++) { var ln = b.getLine(b.viewportY + i); if (ln) out.push(ln.translateToString(true).replace(/\s+$/, '')); }
    return out.join('\n').replace(/\n+$/, '');
  }
  function copyScreen() {
    if (!term) return;
    copyWithFeedback($('copy-screen'), term.getSelection() || focusVisibleText(), T('Copy visible screen', '复制屏幕内容'), 'copy', $('screen-copy-status'));
  }
  function cyclePane(d) {
    var panes = lastAgents.filter(hasPane);
    if (!curAgent || !panes.length) return;
    var i = -1; for (var k = 0; k < panes.length; k++) if (panes[k].pane_id === curAgent.pane_id) { i = k; break; }
    if (i < 0) return; openAgent(panes[(i + d + panes.length) % panes.length], paneMode);
  }
  // jump pill — shown when scrolled up; a dot marks new content while away from bottom.
  function updateJump(newContent) {
    if ($('pane').hidden || paneMode !== 'term' || !term) { $('jump').hidden = true; return; }
    var b = term.buffer.active, atBottom = b.viewportY >= b.baseY - 1;
    if (atBottom) { $('jump').hidden = true; $('jump').querySelector('.jdot').hidden = true; }
    else { $('jump').hidden = false; if (newContent) $('jump').querySelector('.jdot').hidden = false; }
  }
  // waiting options — drive BOTH the term reply bar and the chat approval card.
  function pollOptions() {
    if (isDocHidden()) return;
    if (!curPane) return;
    var inTerm = !$('pane').hidden && paneMode === 'term';
    var inChat = !$('chat').hidden && paneMode !== 'term';
    if (!inTerm && !inChat) return;
    if (!curAgent || curAgent.status !== 'waiting') {
      cancelRead('options');
      lastInteraction = null; interactionFailed = false; renderChatInteraction();
      if (inTerm) hideReply();
      if (lastOpts.length) { lastOpts = []; lastOptsSig = ''; if (inChat) drawChat(lastTurns); }
      return;
    }
    // The answer is for the pane it was asked about: one that arrives after the reader has
    // moved to another pane is dropped. A request that FAILS clears the choices like an
    // empty answer does: the old ones stayed live and a click still sent their digit
    // (%12's re-verification of #1385).
    runRead('options', function (signal) {
      var asked = curPane, current = currentRead('options', signal);
      var apply = function (opts) {
        if (!current(true) || curPane !== asked || !curAgent || curAgent.status !== 'waiting') return;
        if (inTerm) { renderReply(opts); return; }
        var sig = JSON.stringify(opts); // chat: only redraw the card when options change
        if (sig !== lastOptsSig) { lastOptsSig = sig; lastOpts = opts; drawChat(lastTurns); }
      };
      var route = inChat ? '/api/interaction?id=' : '/api/options?id=';
      return api(route + encodeURIComponent(asked), {signal: signal}).then(function (r) {
        if (inChat && (r.status === 404 || r.status === 501)) return api('/api/options?id=' + encodeURIComponent(asked), {signal: signal}).then(function (old) {if (!old.ok) throw new Error('prompt');return old.json();}).then(function (j) {return {text: '', options: j.options || [], unavailable: true};});
        if (!r.ok) throw new Error('prompt');return r.json();
      }).then(function (j) {
        if (!current(true) || curPane !== asked) return;
        if (inChat) {lastInteraction = j;interactionFailed = false;lastOpts = Date.now() - interactionAnsweredAt < 1500 ? [] : j.options || [];renderChatInteraction();}
        else apply(j.options || []);
      }, function () {
        if (!current(true) || curPane !== asked) return;
        if (inChat) {lastInteraction = null;interactionFailed = true;lastOpts = [];renderChatInteraction();} else apply([]);
      });
    }, 15000, function () { setConn(false); hideReply(); lastInteraction = null; interactionFailed = true; lastOpts = []; lastOptsSig = ''; if (paneMode === 'chat') renderChatInteraction(); });
  }

  function renderReply(opts) {
    var had = !$('reply-bar').hidden;
    $('pane').classList.add('has-reply'); $('reply-bar').hidden = false;
    // A typable pane's 1/2/3 are LIVE buttons (one tap → /api/send, digit with no
    // Enter — same as the phone's ApprovalCard); a read-only pane keeps the
    // view-only chips + the reply-elsewhere hint. Server gate stays authoritative.
    var can = paneCanInput(curPane);
    var lead = document.querySelector('#reply-bar .rb-lead');
    if (lead) lead.textContent = can
      ? T('Reply:', '回复：')
      : T('Read-only · awaiting reply:', '只读 · 等待回复：');
    var hint = document.querySelector('#reply-bar .rb-hint');
    if (hint) hint.hidden = can;
    var box = $('reply-opts'); box.innerHTML = '';
    // Only the choices the server parsed are buttons. With none, this drew 1 Yes /
    // 2 Always / 3 No anyway, and a click typed that digit into whatever was asking: a
    // waiting pane may be asking an open question, and the server answers an empty list
    // exactly when nothing on screen takes a number (2026-10-06 audit, %12).
    if (!opts.length) {
      var none = document.createElement('span'); none.className = 'rb-none';
      none.textContent = can
        ? T('Enter your reply below', '请在下方输入回复')
        : T('No reply options', '暂无回复选项');
      box.appendChild(none);
    }
    opts.forEach(function (o) {
      var s = document.createElement(can ? 'button' : 'span'); if (can) s.type = 'button'; s.className = can ? 'rb-opt live' : 'rb-opt'; s.textContent = o.n + ' ' + (o.label || '');
      if (can) s.onclick = function () { sendPane({text: String(o.n)}); };
      box.appendChild(s);
    });
    if (term) $('reply-size').textContent = term.cols + ' × ' + term.rows;
    if (!had) { try { fit.fit(); } catch (e) {} }
  }
  function hideReply() { if ($('reply-bar').hidden) return; $('reply-bar').hidden = true; $('pane').classList.remove('has-reply'); try { fit.fit(); } catch (e) {} }
  function showFocusChrome(isTerm) {
    $('focus-nav').hidden = false;
    $('focus-ctl').hidden = !isTerm;
    if (!isTerm) { hideReply(); $('jump').hidden = true; }
    // both term (reply bar) and chat (approval card) poll the waiting options.
    lastOpts = []; lastOptsSig = '';
    pollOptions(); clearInterval(optTimer); optTimer = setInterval(pollOptions, 2000);
  }
  function hideFocusChrome() { interactionQuestion = ''; lastInteraction = null; interactionFailed = false; interactionPeek = false; interactionCollapsed = false; interactionRenderSig = ''; $('chat-input').hidden = true; $('chat-interaction').hidden = true; $('focus-nav').hidden = true; $('focus-ctl').hidden = true; if ($('focus-review-btn')) $('focus-review-btn').hidden = true; hideReply(); $('jump').hidden = true; var cap = $('cap'); if (cap) cap.hidden = true; clearInterval(optTimer); optTimer = null; lastOpts = []; lastOptsSig = ''; }
  // placeSettings opens the appearance panel just under the bar its button sits in. A fixed
  // top sat over the bar's own bottom row, and over the controls once a narrow bar wraps.
  function placeSettings(bar) {
    var b = bar && bar.getBoundingClientRect();
    if (b && b.height) { var top = Math.round(b.bottom + 4) + 'px'; $('settings').style.top = top; $('settings').style.setProperty('--settings-top', top); }
  }
  function setupFocus() {
    ['trace', 'diff'].forEach(function (kind) { $('session-' + kind).onclick = function () { showSessionTools(curAgent, null, kind); }; });
    $('copy-screen').onclick = copyScreen;
    $('pane-prev').onclick = function () { cyclePane(-1); };
    $('pane-next').onclick = function () { cyclePane(1); };
    // Shared composer (multiline + attach/upload + key strip) → POST /api/send. The
    // server gate (guest consent + allowlist) stays authoritative; this just targets
    // the current pane and echoes the post-send screen.
    paneComposer = makeComposer(function () { return curPane; }, function (text) { if (paneMode === 'term') { renderPane(text); hidePaneLoader(); } else { pollChat(); } }, false, function (action) {
      if (action.id === 'codex.view-question' && paneMode !== 'term') {paneMode = 'term'; applyMode();}
    }, function () { return paneMode === 'term' ? 'terminal' : 'chat'; });
    if ($('pane-input')) $('pane-input').appendChild(paneComposer.el);
    $('jump').onclick = function () { if (term) term.scrollToBottom(); updateJump(false); };
  }

  // ---- board: single-click a tile to maximize it to fill the board (§05) ----
  var maxedTile = null;
  // `f` — fullscreen the front-most tile (highest z); toggles if already max.
  function focusTopTile() {
    if (maxedTile) { restoreBoard(); return; }
    if (!WB.tiles.length) return;
    var top = WB.tiles[0];
    WB.tiles.forEach(function (t) { if ((parseInt(t.el.style.zIndex, 10) || 0) >= (parseInt(top.el.style.zIndex, 10) || 0)) top = t; });
    maximizeTile(top);
  }
  function maximizeTile(t) {
    var header = t && t.el && t.el.querySelector('.tile-head');
    if (!header) return;
    if (maxedTile === t) { restoreBoard(); return; }
    if (maxedTile) restoreBoard();
    maxedTile = t; t.prevRect = {w: t.w, h: t.h};
    var board = $('board'), br = board.getBoundingClientRect();
    board.classList.add('maximized'); t.el.classList.add('max'); t.el.style.zIndex = ++zTop;
    t.el.style.width = (br.width - 16) + 'px'; t.el.style.height = (br.height - 16) + 'px';
    refitTile(t);
    var label = T('Restore layout', '恢复布局'), ex = document.createElement('button'); ex.type = 'button'; ex.className = 'max-exit'; ex.id = 'max-exit'; ex.innerHTML = uiIcon('back'); ex.setAttribute('aria-label', label); ex.title = label;
    var caption = document.createElement('span'); caption.className = 'max-exit-label'; caption.textContent = label; ex.appendChild(caption);
    ex.onclick = restoreBoard; header.insertBefore(ex, header.firstChild);
  }
  function restoreBoard() {
    if (!maxedTile) return; var t = maxedTile; maxedTile = null;
    $('board').classList.remove('maximized'); t.el.classList.remove('max');
    t.el.style.width = t.prevRect.w + 'px'; t.el.style.height = t.prevRect.h + 'px';
    var ex = document.getElementById('max-exit'); if (ex) ex.remove();
    refitTile(t);
  }
  function refitTile(t) {
    if (t.fit && t.mode === 'term') setTimeout(function () { if(t.removed || !t.term || !t.term.element || !t.term.element.isConnected || t.mode !== 'term') return; try { t.fit.fit(); } catch (e) {} }, 0);
  }

  // ---- layout presets (WEB.md §7) ---------------------------------------
  // A preset = a named board layout (which panes, position, size, mode) + rail
  // state. Stored in localStorage; the top-bar dropdown + [ ] switch between them.
  var PRESETS_KEY = 'gtmux.presets';
  function loadPresets() { try { var a = JSON.parse(localStorage.getItem(PRESETS_KEY) || '[]'); return Array.isArray(a) ? a : []; } catch (e) { return []; } }
  function savePresets(a) { try { localStorage.setItem(PRESETS_KEY, JSON.stringify(a)); } catch (e) {} }
  function captureLayout() {
    return {
      tiles: WB.tiles.map(function (t) { return {id: t.id, x: t.x, y: t.y, w: t.w, h: t.h, mode: t.mode}; }),
      railW: WB.railW, railCollapsed: WB.railCollapsed, snap: WB.snap,
    };
  }
  function applyPreset(p) {
    if (!p) return;
    if (maxedTile) restoreBoard();
    WB.tiles.slice().forEach(removeTile); // clear board
    (p.tiles || []).forEach(function (s) { var a = byId(WB.agents, s.id); if (a) addTile(a, s); });
    if (typeof p.railW === 'number') { WB.railW = Math.max(170, Math.min(360, p.railW)); }
    if (typeof p.railCollapsed === 'boolean') WB.railCollapsed = p.railCollapsed;
    if (typeof p.snap === 'boolean') { WB.snap = p.snap; $('board').classList.toggle('snap', WB.snap); setToggle($('wb-snap'), WB.snap); }
    applyRail(); WB.presetCur = p.name; updatePresetLabel(); wbSave();
  }
  function updatePresetLabel() { $('wb-preset-cur').textContent = WB.presetCur ? ' · ' + WB.presetCur : ''; }
  function cyclePreset(dir) {
    var ps = loadPresets(); if (!ps.length) return;
    var i = -1; for (var k = 0; k < ps.length; k++) if (ps[k].name === WB.presetCur) { i = k; break; }
    applyPreset(ps[(i + dir + ps.length) % ps.length]);
  }
  function openSavePresetDialog(defaultName, onSave) {
    hidePresetMenu();
    var sheet = browserDialog(T('Save layout', '保存布局'));
    sheet.el.classList.add('wb-preset-dialog');
    var form = document.createElement('form');
    form.className = 'wb-preset-form';
    var inputId = 'wb-preset-name-input-' + (++dialogSequence);
    var label = el('label', 'wb-preset-label', T('Layout name', '布局名称'));
    label.setAttribute('for', inputId);
    var input = document.createElement('input');
    input.id = inputId;
    input.type = 'text';
    input.className = 'wb-preset-input';
    input.maxLength = 64;
    input.autocomplete = 'off';
    input.value = defaultName || '';
    input.setAttribute('data-testid', 'wb-preset-input');
    var hint = el('p', 'wb-preset-hint', T('Existing layouts with the same name will be updated.', '同名布局将被覆盖更新。'));
    var err = el('p', 'wb-preset-error', '');
    err.setAttribute('role', 'alert');
    err.hidden = true;
    var actions = document.createElement('div');
    actions.className = 'wb-preset-actions';
    var cancelBtn = el('button', 'dialog-secondary', T('Cancel', '取消'));
    cancelBtn.type = 'button';
    cancelBtn.onclick = function () { sheet.el.close(); };
    var submitBtn = el('button', 'dialog-primary', T('Save', '保存'));
    submitBtn.type = 'submit';
    submitBtn.setAttribute('data-testid', 'wb-preset-save-submit');
    actions.appendChild(cancelBtn);
    actions.appendChild(submitBtn);
    form.appendChild(label);
    form.appendChild(input);
    form.appendChild(hint);
    form.appendChild(err);
    form.appendChild(actions);
    input.oninput = function () {
      if (!err.hidden) { err.hidden = true; err.textContent = ''; }
    };
    form.onsubmit = function (e) {
      if (e && e.preventDefault) e.preventDefault();
      var name = (input.value || '').trim();
      if (!name) {
        err.textContent = T('Please enter a layout name.', '请输入布局名称。');
        err.hidden = false;
        input.focus();
        return;
      }
      if (typeof onSave === 'function') onSave(name);
      sheet.el.close();
    };
    sheet.body.appendChild(form);
    input.focus();
    if (input.select) input.select();
    return sheet;
  }
  function saveNamedPreset(name) {
    var trimmed = String(name || '').trim();
    if (!trimmed) return false;
    var arr = loadPresets().filter(function (x) { return x.name !== trimmed; });
    var lay = captureLayout(); lay.name = trimmed; arr.push(lay); savePresets(arr);
    WB.presetCur = trimmed; updatePresetLabel(); renderPresetMenu();
    return true;
  }
  function renderPresetMenu() {
    var menu = $('wb-preset-menu'); menu.innerHTML = '';
    var ps = loadPresets();
    if (!ps.length) { var em = document.createElement('div'); em.className = 'pm-empty'; em.textContent = T('No saved layouts', '暂无已保存的布局'); menu.appendChild(em); }
    ps.forEach(function (p) {
      var row = document.createElement('div'); row.className = 'pm-row' + (p.name === WB.presetCur ? ' on' : '');
      var nm = document.createElement('button'); nm.type = 'button'; nm.className = 'pm-name'; nm.textContent = p.name;
      nm.onclick = function () { applyPreset(p); hidePresetMenu(); }; row.appendChild(nm);
      var del = document.createElement('button'); del.type = 'button'; del.className = 'pm-del'; del.innerHTML = uiIcon('close'); del.title = T('Delete layout: ', '删除布局：') + p.name; del.setAttribute('aria-label', del.title);
      del.onclick = function (e) { e.stopPropagation(); var rest = loadPresets().filter(function (x) { return x.name !== p.name; }); savePresets(rest); if (WB.presetCur === p.name) { WB.presetCur = ''; updatePresetLabel(); } renderPresetMenu(); };
      row.appendChild(del); menu.appendChild(row);
    });
    var save = document.createElement('button'); save.type = 'button'; save.className = 'pm-save'; save.innerHTML = uiIcon('plus') + T('Save current layout…', '保存当前布局…');
    save.onclick = function () {
      var fallbackName = WB.presetCur || (T('Layout ', '布局 ') + (ps.length + 1));
      openSavePresetDialog(fallbackName, saveNamedPreset);
    };
    menu.appendChild(save);
  }
  function showPresetMenu() { renderPresetMenu(); $('wb-preset-menu').hidden = false; $('wb-preset').setAttribute('aria-expanded', 'true'); }
  function hidePresetMenu() { $('wb-preset-menu').hidden = true; $('wb-preset').setAttribute('aria-expanded', 'false'); }

  // ---- ⌘K command palette (WEB.md §8) -----------------------------------
  var cmdkSel = 0, cmdkRows = [], cmdkTrigger = null;
  function openCmdk() {
    if ($('workbench').hidden) return; // workbench-only
    cmdkTrigger = document.activeElement;
    $('cmdk').hidden = false; var inp = $('cmdk-input'); inp.setAttribute('aria-expanded', 'true'); inp.value = ''; cmdkSel = 0;
    renderCmdk(''); setTimeout(function () { inp.focus(); }, 0);
  }
  function closeCmdk() { var wasOpen = !$('cmdk').hidden; $('cmdk').hidden = true; $('cmdk-input').setAttribute('aria-expanded', 'false'); $('cmdk-input').setAttribute('aria-activedescendant', ''); if (wasOpen && cmdkTrigger && cmdkTrigger.focus) cmdkTrigger.focus(); }
  function renderCmdk(q) {
    q = (q || '').trim().toLowerCase();
    var list = $('cmdk-list'); list.innerHTML = '';
    cmdkRows = (WB.agents || []).filter(function (a) { return hasPane(a) || readableConversation(a); }).filter(function (a) {
      return !q || (primary(a) + ' ' + (a.agent || '') + ' ' + (a.session || '') + ' ' + (a.pane_id || '')).toLowerCase().indexOf(q) !== -1;
    }).slice(0, 50);
    var kbSearchHay = (T('knowledge kb rules vault', 'knowledge kb 知识库 规则 保险库')).toLowerCase();
    if (SHARE.all && (!q || kbSearchHay.indexOf(q) !== -1)) {
      cmdkRows.unshift({__kbWorkspace: true});
    }
    if (cmdkSel >= cmdkRows.length) cmdkSel = Math.max(0, cmdkRows.length - 1);
    cmdkRows.forEach(function (a, i) {
      var row = document.createElement('div'); row.className = 'ck-row' + (i === cmdkSel ? ' on' : '');
      row.id = 'cmdk-result-' + i; row.setAttribute('role', 'option'); row.setAttribute('aria-selected', String(i === cmdkSel));
      if (a.__kbWorkspace) {
        var tx0 = document.createElement('div'); tx0.className = 'ck-tx';
        var nm0 = document.createElement('div'); nm0.className = 'ck-nm'; nm0.textContent = T('Open Knowledge Base', '打开知识库'); tx0.appendChild(nm0);
        var sb0 = document.createElement('div'); sb0.className = 'ck-sb'; sb0.textContent = T('Standalone Knowledge Management workspace', '独立知识库与规则管理工作区'); tx0.appendChild(sb0);
        row.appendChild(tx0);
        row.onmousemove = function () { if (cmdkSel !== i) { cmdkSel = i; markCmdk(); } };
        row.onclick = function () { closeCmdk(); openKnowledgeWorkspace(); };
        list.appendChild(row);
        return;
      }
      row.appendChild(avatarEl(a, 22, true));
      var tx = document.createElement('div'); tx.className = 'ck-tx';
      var nm = document.createElement('div'); nm.className = 'ck-nm'; nm.textContent = primary(a); tx.appendChild(nm);
      var sb = document.createElement('div'); sb.className = 'ck-sb'; sb.textContent = (a.pane_id || nativeSourceLabel(a)) + ' · ' + (a.agent || '') + ' · ' + (a.error ? LABEL.errored : LABEL[a.status] || a.status || ''); tx.appendChild(sb);
      row.appendChild(tx);
      var dot = document.createElement('span'); dot.className = 'ck-dot'; dot.style.background = COLORS[a.status] || COLORS.running; row.appendChild(dot);
      row.onmousemove = function () { if (cmdkSel !== i) { cmdkSel = i; markCmdk(); } };
      row.onclick = function () { pickCmdk(a); };
      list.appendChild(row);
    });
    $('cmdk-input').setAttribute('aria-activedescendant', cmdkRows.length ? 'cmdk-result-' + cmdkSel : '');
    $('cmdk-status').textContent = cmdkRows.length + T(cmdkRows.length === 1 ? ' session found' : ' sessions found', ' 个匹配会话');
    if (!cmdkRows.length) { var e = document.createElement('div'); e.className = 'ck-empty'; e.textContent = q ? T('no pane matches that', '没有匹配的窗格') : emptyAgentsText(); list.appendChild(e); }
  }
  function markCmdk() { Array.prototype.forEach.call($('cmdk-list').children, function (c, i) { c.classList.toggle('on', i === cmdkSel); c.setAttribute('aria-selected', String(i === cmdkSel)); }); $('cmdk-input').setAttribute('aria-activedescendant', cmdkRows.length ? 'cmdk-result-' + cmdkSel : ''); }
  function pickCmdk(a) { closeCmdk(); if (a && a.__kbWorkspace) { openKnowledgeWorkspace(); return; } var t = addTile(a); flashTile(t); maximizeTile(t); }

  // ---- boot -------------------------------------------------------------
  // setupSettings wires the appearance panel (font + size), persisted locally.
  var settingsTrigger = null;
  var settingsOpen = false;
  function isSettingsPanelOpen() {
    var s = $('settings');
    if (!s || s.hidden) return false;
    if (settingsOpen) return true;
    return (s.tagName && String(s.tagName).toUpperCase() === 'SECTION') ||
      (typeof s.getAttribute === 'function' && s.getAttribute('role') === 'region');
  }
  function resetDisconnectConfirm() {
    var box = $('settings-disconnect-confirm'), btn = $('settings-disconnect');
    if (box) box.hidden = true;
    if (btn) btn.hidden = false;
  }
  function disconnectBrowser() {
    resetDisconnectConfirm();
    setSettingsOpen(false);
    token = null;
    try { localStorage.removeItem(TOKEN_KEY); } catch (e) {}
    clearSavedComposeData();
    gate('unpaired');
  }
  var settingsResetTimer = null;
  function refreshTileLanguage(t) {
    if (!t || t.removed || !t.el) return;
    if (t.head && t.head.querySelectorAll) {
      Array.prototype.forEach.call(t.head.querySelectorAll('.tile-modes button'), function (b) {
        var m = b.getAttribute('data-m');
        if (m === 'chat') b.textContent = T('Chat', '对话');
        else if (m === 'term') b.textContent = T('Terminal', '终端');
      });
      var actionsBtn = t.head.querySelector('.tile-actions-menu');
      if (actionsBtn) actionsBtn.textContent = T('Pane actions', '窗格操作');
      var focusBtn = t.head.querySelector('[data-action="focus"]');
      if (focusBtn) {
        focusBtn.title = T('Open conversation', '打开会话');
        focusBtn.setAttribute('aria-label', focusBtn.title);
      }
    }
    if (t.roEl) {
      t.roEl.textContent = readableConversation(t.agent) ? T('Read-only conversation', '只读对话') : T('🔒 Input is not allowed in this pane', '🔒 此窗格不允许输入');
    }
    t.interactionSig = '';
    updateTileHead(t);
    if (t.mode === 'chat') {
      t.chatSig = '';
      renderTileChat(t, t.lastTurns || []);
    }
  }
  function applyLanguagePref(next) {
    langPref = ['system', 'en', 'zh'].includes(next) ? next : 'system';
    try {
      if (langPref === 'system') localStorage.removeItem('gtmux.lang');
      else localStorage.setItem('gtmux.lang', langPref);
    } catch (e) {}
    ZH = resolveZH(langPref);
    refreshLabels();
    labelChrome();
    var panel = $('settings');
    if (panel) panel.setAttribute('aria-label', T('Settings', '设置'));
    syncSettings();
    lastSig = ''; lastTreeSig = ''; chatSig = ''; panesSig = '';
    if (WB.on && WB.agents) renderTree(WB.agents);
    else if (lastAgents && !$('radar').hidden) renderRadar(lastAgents);
    if ($('panes') && !$('panes').hidden) renderPanes();
    if ($('kb-workspace') && !$('kb-workspace').hidden && kbWS) renderKBWorkspaceUI();
    if (WB.on && WB.tiles && WB.tiles.length) {
      WB.tiles.forEach(function (t) {
        refreshTileLanguage(t);
        if (t.composer && typeof t.composer.refreshLanguage === 'function') t.composer.refreshLanguage();
      });
    }
    if (paneComposer && typeof paneComposer.refreshLanguage === 'function') paneComposer.refreshLanguage();
    var pinCopy = $('pinned') && $('pinned').querySelector && $('pinned').querySelector('.pin-copy');
    if (pinCopy) {
      pinCopy.title = T('Copy prompt', '复制本轮消息');
      pinCopy.setAttribute('aria-label', pinCopy.title);
    }
    if (activeHQHub && typeof activeHQHub.refreshLanguage === 'function') {
      activeHQHub.refreshLanguage();
    }
    if (curAgent && !$('chat').hidden) drawChat(lastTurns);
    syncFocusSessionHeader(!!curAgent);
  }
  function syncSettings() {
    $('size-rng').value = String(termSize()); $('size-val').textContent = termSize() + ' px'; $('size-rng').setAttribute('aria-valuetext', termSize() + ' px');
    $('chat-size-rng').value = String(chatSizePref); $('chat-size-val').textContent = chatSizePref + ' px'; $('chat-size-rng').setAttribute('aria-valuetext', chatSizePref + ' px');
    if ($('lang-sel')) $('lang-sel').value = langPref;
    if ($('default-mode-sel')) $('default-mode-sel').value = preferredPaneMode;
    var hint = $('return-send-hint'); hint.textContent = '';
    var sends = $('return-sends').checked;
    hint.appendChild(el('kbd', '', sends ? 'Shift + Enter' : '⌘/Ctrl + Enter')); hint.appendChild(document.createTextNode(sends ? T(' new line', ' 换行') : T(' sends', ' 发送')));
    var connActions = $('settings-connection-actions');
    if (connActions) connActions.hidden = !token;
    var connSummary = $('settings-conn-summary');
    if (connSummary) {
      var roleLabel = SHARE && SHARE.known
        ? (SHARE.all ? T('Owner access', '所有者访问') : T('Guest access', '访客访问'))
        : T('Owner access', '所有者访问');
      var hostLabel = (typeof location !== 'undefined' && location.host) ? location.host : '';
      connSummary.textContent = hostLabel ? roleLabel + ' · ' + hostLabel : roleLabel;
    }
    renderSettingsRemotes();
  }
  function setSettingsOpen(open, trigger) {
    settingsOpen = !!open;
    $('settings').hidden = !open;
    if (!open) {
      resetDisconnectConfirm();
      if ($('settings-reset-status')) $('settings-reset-status').textContent = '';
    }
    if (trigger) settingsTrigger = trigger;
    ['gear', 'wb-gear'].forEach(function (id) { $(id).setAttribute('aria-expanded', String(open && $(id) === settingsTrigger)); });
  }
  function toggleSettings(anchor, trigger) {
    placeSettings(anchor);
    setSettingsOpen($('settings').hidden, trigger);
    if (!$('settings').hidden) {
      syncSettings();
      var checked = $('appearance-options') && $('appearance-options').querySelector('input:checked');
      if (checked && checked.focus) checked.focus();
    }
  }
  function setupSettings() {
    applyAppearance();
    var gear = $('gear'), panel = $('settings'), sel = $('font-sel'), rng = $('size-rng');
    gear.hidden = false;
    var appearance = $('appearance-options');
    appearance.onchange = function () { appearancePref = appearance.querySelector('input:checked').value; try { localStorage.setItem('gtmux.appearance', appearancePref); } catch (e) {} applyWebAppearance(); };
    if ($('lang-sel')) {
      $('lang-sel').value = langPref;
      $('lang-sel').onchange = function () { applyLanguagePref(this.value); };
    }
    if ($('default-mode-sel')) {
      $('default-mode-sel').value = preferredPaneMode;
      $('default-mode-sel').onchange = function () {
        preferredPaneMode = this.value === 'term' ? 'term' : 'chat';
        try { localStorage.setItem('gtmux.paneMode', preferredPaneMode); } catch (e) {}
      };
    }
    sel.value = fontPref;
    function syncSize() { syncSettings(); }
    syncSize();
    panel.setAttribute('aria-label', T('Settings', '设置'));
    var returnSend = $('return-sends'); returnSend.checked = lsGet('gtmux.returnSends', '0') === '1'; syncSettings();
    returnSend.onchange = function () { try { localStorage.setItem('gtmux.returnSends', returnSend.checked ? '1' : '0'); } catch (e) {} document.querySelectorAll('.cx-input').forEach(function (input) { input.setAttribute('enterkeyhint', returnSend.checked ? 'send' : 'enter'); }); syncSettings(); };
    if (panel.dataset.ready) return; panel.dataset.ready = '1';
    panel.querySelectorAll('[data-appearance-icon]').forEach(function (node) { node.innerHTML = uiIcon(node.dataset.appearanceIcon); });
    var settingsBody = panel.querySelector('.settings-body'), navigation = panel.querySelector('nav');
    function markSection(id) { if (!navigation) return; navigation.querySelectorAll('button').forEach(function (button) { if (button.dataset.settingsSection === id) button.setAttribute('aria-current', 'location'); else button.removeAttribute('aria-current'); }); }
    if (navigation) navigation.onclick = function (event) {
      var button = event.target.closest('[data-settings-section]'); if (!button) return;
      var target = $(button.dataset.settingsSection); target.scrollIntoView({block: 'start'}); target.focus({preventScroll: true}); markSection(target.id);
    };
    if (settingsBody) settingsBody.addEventListener('scroll', function () {
      var sections = Array.prototype.slice.call(settingsBody.querySelectorAll('fieldset'));
      if (!sections.length) return;
      var top = settingsBody.getBoundingClientRect().top + 28, selected = sections[0].id;
      sections.forEach(function (section) { if (section.getBoundingClientRect().top <= top) selected = section.id; });
      if (settingsBody.scrollHeight - settingsBody.scrollTop - settingsBody.clientHeight < 4) selected = sections[sections.length - 1].id;
      markSection(selected);
    }, {passive: true});
    $('settings-close').onclick = function () { setSettingsOpen(false); if (settingsTrigger) settingsTrigger.focus(); };
    $('chat-size-rng').oninput = function () { chatSizePref = Number(this.value); try { localStorage.setItem('gtmux.chatFontSize', String(chatSizePref)); } catch (e) {} applyAppearance(); syncSettings(); };
    $('settings-reset').onclick = function () {
      fontPref = 'auto'; sizePref = 0; chatSizePref = 14; appearancePref = 'system'; preferredPaneMode = 'chat';
      ['gtmux.fontPref', 'gtmux.fontSize', 'gtmux.chatFontSize', 'gtmux.appearance', 'gtmux.returnSends', 'gtmux.lang', 'gtmux.paneMode'].forEach(function (key) { try { localStorage.removeItem(key); } catch (e) {} });
      sel.value = fontPref; returnSend.checked = false; returnSend.onchange(); applyWebAppearance(); applyAppearance(); applyLanguagePref('system');
      var status = $('settings-reset-status');
      if (status) {
        status.textContent = T('Defaults restored', '已恢复默认');
        clearTimeout(settingsResetTimer);
        settingsResetTimer = setTimeout(function () { if (status) status.textContent = ''; }, 2400);
      }
    };
    if ($('settings-disconnect')) {
      $('settings-disconnect').onclick = function (e) {
        e.stopPropagation();
        $('settings-disconnect').hidden = true;
        $('settings-disconnect-confirm').hidden = false;
        $('settings-disconnect-yes').focus();
      };
    }
    if ($('settings-disconnect-no')) {
      $('settings-disconnect-no').onclick = function (e) {
        e.stopPropagation();
        resetDisconnectConfirm();
        $('settings-disconnect').focus();
      };
    }
    if ($('settings-disconnect-yes')) {
      $('settings-disconnect-yes').onclick = function (e) {
        e.stopPropagation();
        disconnectBrowser();
      };
    }
    gear.onclick = function (e) { e.stopPropagation(); toggleSettings($('bar'), gear); syncSize(); };
    document.addEventListener('click', function (e) {
      if (!panel.hidden && !panel.contains(e.target) && e.target !== gear && e.target !== $('wb-gear')) setSettingsOpen(false);
    });
    document.addEventListener('keydown', function (e) {
      if (e.key === 'Escape' && !panel.hidden) {
        e.preventDefault(); e.stopPropagation();
        setSettingsOpen(false);
        if (settingsTrigger && settingsTrigger.focus) settingsTrigger.focus();
      }
    }, true);
    window.addEventListener('resize', function () {
      if (!panel.hidden) placeSettings(WB.on ? $('wb-bar') : $('bar'));
    });
    sel.onchange = function () {
      fontPref = sel.value;
      try { localStorage.setItem('gtmux.fontPref', fontPref); } catch (e) {}
      applyAppearance();
    };
    rng.oninput = function () {
      sizePref = parseInt(rng.value, 10); syncSettings();
      try { localStorage.setItem('gtmux.fontSize', String(sizePref)); } catch (e) {}
      applyAppearance();
    };
  }

  // setupMode wires the pane-view tab switcher (对话 / 终端).
  function setupMode() {
    var bs = $('mode').querySelectorAll('button');
    Array.prototype.forEach.call(bs, function (b) { b.onclick = function () { setMode(b.getAttribute('data-mode')); }; });
  }

  // home() = the top-level view for the current width: the workbench on wide
  // screens, the single-column radar on narrow. The back button + the responsive
  // switch both route through here.
  function home() { if (isWide()) startWorkbench(); else startRadar(); }

  function refreshVisibleView() {
    if (isDocHidden()) return;
    if (WB.on) {
      pollWB();
      WB.tiles.forEach(function (t) {
        if (t.removed) return;
        if (t.mode === 'term') tilePollPane(t);
        else if (t.mode === 'chat') tilePollChat(t);
      });
      return;
    }
    if (curPane && !$('pane').hidden) { pollPane(); pollOptions(); return; }
    if ((curPane || readableConversation(curAgent)) && !$('chat').hidden) {
      if (readableConversation(curAgent)) pollConversation(); else pollChat();
      if (curPane) pollOptions();
      return;
    }
    if (!$('panes').hidden && panesTimer) { pollPanes(); return; }
    if (!$('radar').hidden && token) pollRadar();
  }
  function setupVisibility() {
    if (typeof document !== 'undefined' && document.addEventListener) {
      document.addEventListener('visibilitychange', refreshVisibleView);
    }
  }

  function boot() {
    setupVisibility();
    window.addEventListener('pagehide', function () { flushCompose(composeCache); });
    if (window.visualViewport) {
      var viewport = window.visualViewport;
      var resizeComposerViewport = function () { if (viewport.scale === 1) { document.documentElement.style.setProperty('--viewport-height', Math.round(viewport.height) + 'px'); document.documentElement.style.setProperty('--visual-bottom', Math.max(0, window.innerHeight - viewport.height - viewport.offsetTop) + 'px'); } document.documentElement.classList.toggle('keyboard-open', window.innerHeight - viewport.height > 120); };
      viewport.addEventListener('resize', resizeComposerViewport); resizeComposerViewport();
    }
    setupWebAppearance();
    labelChrome(); // before anything renders, so no frame shows the untranslated markup
    setupSettings();
    $('back').onclick = function () { if (focusFromWB && isWide()) startWorkbench(); else startRadar(); };
    $('panes-btn').onclick = function () { openPanes(); };
    if ($('wb-panes')) $('wb-panes').onclick = function () { openPanes(); };
    if ($('wb-knowledge')) $('wb-knowledge').onclick = function () { openKnowledgeWorkspace(); };
    if ($('kb-btn')) $('kb-btn').onclick = function () { openKnowledgeWorkspace(); };
    $('panes-back').onclick = function () { if (panesFromWB && isWide()) { panesFromWB = false; startWorkbench(); } else startRadar(); };
    $('panes-search').oninput = function () { panesSig = ''; renderPanes(); };
    setupKeyboard();
    setupPin();
    setupMode();
    setupFocus();
    wbLoad();
    setupRail();
    $('wb-gear').onclick = function (e) { e.stopPropagation(); toggleSettings($('wb-bar'), $('wb-gear')); };
    // responsive: cross the 900px threshold → switch top-level layout (only when
    // at a top-level view, not inside a focused pane/chat).
    var lastWide = isWide();
    window.addEventListener('resize', function () {
      var w = isWide(); if (w === lastWide) return; lastWide = w;
      if (activeSessionTool) { activeSessionTool.reflowPending = true; return; }
      // Reflow focused Chat without changing its conversation or mode.
      if (!$('chat').hidden) { chatSig = ''; drawChat(lastTurns); return; }
      if (!$('pane').hidden || !$('gate').hidden) return; // mid-focus / gated
      // All panes is a view of its own at either width: crossing the line keeps the reader
      // in it. It used to go home, and the workbench drew under a browser left showing.
      if (!$('panes').hidden) return;
      if ($('kb-workspace') && !$('kb-workspace').hidden) return;
      home();
    });
    // All tabs at this workspace share pairing. Discard the previous view
    // and its reads before issuing any requests with the new identity.
    window.addEventListener('storage', function (event) {
      var area = null;
      try { area = localStorage; } catch (e) { return; }
      if (event.storageArea !== area || (event.key !== TOKEN_KEY && event.key !== null)) return;
      const current = safeStorageGet(TOKEN_KEY);
      if (current === token && (event.key !== null || !token)) return;
      // Finish a pending edit in its original namespace on a live switch.
      // A removal can follow an explicit clear and must never restore data.
      if (token && current && event.oldValue === token && event.newValue === current &&
          composeCache && composeCache.credential === token) {
        flushCompose(composeCache, current);
      }
      if (token) pendingDocument = null;
      token = current;
      gate('unpaired');
      if (token) {
        home(); fetchTheme(); fetchShare(); fetchRemotes(false); openPendingDocument();
      }
    });
    var authHash = takeDocumentAddress() ? '' : location.hash;
    window.addEventListener('hashchange', function () {
      if (takeDocumentAddress() && token) openPendingDocument();
    });
    try { token = localStorage.getItem(TOKEN_KEY); } catch (e) {}
    // A share link arrives as `#code=<code>`: the same eight characters someone would
    // read out, redeemed here for the link's own token. Links handed out before that
    // carried the token itself (#g=, legacy #t=) and still work, so both are read.
    var mc = /(?:^|[#&])code=([0-9a-z][0-9a-z-]{3,})/i.exec(authHash);
    var mt = /(?:^|[#&])[gt]=([a-f0-9]{16,})/i.exec(authHash);
    if (mt && mt[1]) { token = mt[1]; try { localStorage.setItem(TOKEN_KEY, token); } catch (e) {} try { history.replaceState(null, '', location.pathname + location.search); } catch (e) {} }
    var m = /(?:^|[#&])c=([a-f0-9]+)/i.exec(authHash);
    // A share code redeems the same way a pairing code does; whichever is in the URL.
    var code = (mc && mc[1]) || (m && m[1]);
    if (code) { try { history.replaceState(null, '', location.pathname + location.search); } catch (e) {} }
    try {
      var initialParams = new URLSearchParams(location.search || '');
      var wantedSrv = (initialParams.get('server') || '').trim();
      if (wantedSrv && wantedSrv !== 'local') ACTIVE_REMOTE_ID = wantedSrv;
      var paneMatch = /(?:^|[#&])pane=([^&]+)/i.exec(authHash || '');
      if (paneMatch && paneMatch[1]) {
        var decodedPane = decodeURIComponent(paneMatch[1]);
        if (/^%[0-9]+$/.test(decodedPane)) PENDING_REMOTE_PANE = decodedPane;
      }
    } catch (e) {}
    var ready = code ? pair(code).catch(function () { return null; }) : Promise.resolve();
    ready.then(function () {
      if (!token) return gate('unpaired');
      function bootHome() {
        wbLoad();
        fetchTheme(); // match the user's real terminal (async; the pane picks it up)
        fetchShare(); // learn which panes (if any) this caller may type into
        home();
        openPendingDocument();
      }
      if (ACTIVE_REMOTE_ID) {
        fetchRemotes(false).then(bootHome);
      } else {
        fetchRemotes(false);
        bootHome();
      }
    });
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', boot);
  else boot();
})();
