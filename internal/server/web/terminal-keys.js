(function (scope) {
  'use strict';
  var modsOrder = ['control', 'alt', 'shift'];
  var quickCombos = [
    {id: 'ctrl-c', label: '^C', key: 'c', modifiers: ['control'], titleEn: 'Ctrl + c (interrupt)', titleZh: 'Ctrl + c（中断）'},
    {id: 'ctrl-d', label: '^D', key: 'd', modifiers: ['control'], titleEn: 'Ctrl + d (EOF / exit)', titleZh: 'Ctrl + d（结束输入）'},
    {id: 'ctrl-l', label: '^L', key: 'l', modifiers: ['control'], titleEn: 'Ctrl + l (clear screen)', titleZh: 'Ctrl + l（清屏）'},
    {id: 'ctrl-r', label: '^R', key: 'r', modifiers: ['control'], titleEn: 'Ctrl + r (search history)', titleZh: 'Ctrl + r（搜索历史）'},
  ];
  function ordered(mods) { return modsOrder.filter(function (m) { return mods.indexOf(m) >= 0; }); }
  function supports(key, mods) { var wanted = ordered(mods).join(','); return key.modifier_sets.some(function (set) { return ordered(set).join(',') === wanted; }); }
  function create(opts) {
    var zh = opts.zh, cap = null, target = '', mods = [], group = 'navigation', busy = false, uncertain = false, pending = null, pendingLabel = '', label = '', generation = 0, reading = false, clockOffset = 0;
    function T(en, zhText) { return zh ? zhText : en; }
    var button = document.createElement('button'); button.type = 'button'; button.className = 'tk-entry'; button.textContent = T('Keys', '按键'); button.title = T('Open terminal keys', '打开终端按键');
    var notice = document.createElement('div'); notice.className = 'tk-notice'; notice.hidden = true;
    var overlay = null, panelEl = null, titleEl = null, closeBtnEl = null, quickRowEl = null, categoryButtons = [], grid, feedback, modButtons = [], quickButtons = [], lastFocus = null, lastGridSig = '';
    function onDocKeydown(e) {
      if (!overlay) return;
      if (e.key === 'Escape') {
        e.preventDefault();
        if (e.stopPropagation) e.stopPropagation();
        close();
      }
    }
    function b(text, action, parent) { var el = document.createElement('button'); el.type = 'button'; el.textContent = text; el.onclick = action; parent.appendChild(el); return el; }
    function usable() { return !!cap && cap.can_input && opts.canInput() && getTarget() === target; }
    function getTarget() { return opts.getId() || ''; }
    function blocked() { return busy || uncertain; }
    function now() { return Date.now() + clockOffset; }
    function clearTarget() { generation++; target = getTarget(); cap = null; mods = []; pending = null; pendingLabel = ''; uncertain = false; busy = false; reading = false; label = ''; close(); drawNotice(); }
    function refresh() {
      if (getTarget() !== target) clearTarget();
      if (!target || reading) return Promise.resolve();
      var epoch = generation; reading = true;
      return opts.request('/api/input-capabilities?id=' + encodeURIComponent(target) + (cap ? '&catalog_version=' + cap.version + '&catalog_boot=' + encodeURIComponent(cap.context.boot) : '')).then(function (r) { var date = r && r.headers && r.headers.get('Date'); if (date && Number.isFinite(Date.parse(date))) clockOffset = Date.parse(date) - Date.now(); return r && r.ok ? r.json() : null; }).then(function (next) {
        if (epoch !== generation) return;
        if (next && next.version === 1 && next.context && Array.isArray(next.actions)) {
          next.keys = next.keys || (cap && cap.keys); next.legacy_events = next.legacy_events || (cap && cap.legacy_events); cap = next;
        } else cap = null;
        if (!cap || !cap.can_input) mods = [];
        drawNotice(); if (overlay) render();
      }).catch(function () { if (epoch === generation) {cap = null; drawNotice(); if (overlay) render();} }).finally(function () {if (epoch === generation) reading = false;});
    }
    function drawNotice() {
      notice.innerHTML = ''; notice.hidden = true;
      if (usable()) (cap.actions || []).forEach(function (a) { notice.hidden = false; var el = b((a.count || 1) + (zh ? ' 个问题 · 查看' : a.count > 1 ? ' questions · View' : ' question · View'), function () { if (fire(a.event, a) && opts.onAction) opts.onAction(a); }, notice); el.disabled = blocked(); });
      if (label) {notice.hidden = false;var p = document.createElement('span');p.textContent = label;p.setAttribute('role', 'status');notice.appendChild(p);}
      if (uncertain) b(zh ? '查看按键结果' : 'View key result', open, notice);
    }
    function say(text) { label = text; drawNotice(); if (feedback) feedback.textContent = text; }
    function eventLabel(event) { return ordered(event.modifiers).map(function (m) {return m === 'control' ? 'Ctrl' : m === 'alt' ? 'Alt' : 'Shift';}).concat([event.key]).join(' + '); }
    function keyRefusalMessage(status, j) {
      var err = String((j && j.error) || '').toLowerCase(), code = (j && j.code) || '';
      if (status === 403) return T('Input is not allowed in this pane', '此窗格不允许输入');
      if (status === 429) return T('Too many requests. Wait a moment and try again.', '请求过于频繁，请稍后再试。');
      if (status === 422) return T('This key combination is not supported by the current terminal.', '当前终端不支持此按键组合。');
      if (status === 409) {
        if (code === 'draft-present' || err.indexOf('unsent text') >= 0 || err.indexOf('draft') >= 0) return T('Unsent draft on Mac. Resolve it and try again.', 'Mac 上有未提交草稿，处理后重试。');
        if (code === 'input-awaiting-confirmation' || err.indexOf('question context') >= 0 || err.indexOf('asking') >= 0) return T('Question context changed. Check the screen first.', '当前问题状态已变化，请先核对画面。');
        if (err.indexOf('expired') >= 0) return T('Target context expired. Check the terminal and try again.', '目标信息已过期，请核对画面后重试。');
        if (err.indexOf('route changed') >= 0 || code === 'target-changed') return T('Pane input route changed. No key was sent.', '窗格输入目标已变化，按键未发送。');
        return T('Target state changed. Check the terminal before sending again.', '目标状态已变化，请先核对终端画面再重试。');
      }
      return (!zh && j && j.error) || T('The key could not be sent', '按键未能发送');
    }
    function deliver(body, text) {
      if (busy) return;
      var epoch = generation, id = target;
      busy = true; drawNotice(); if (overlay) render();
      return opts.send(id, body).then(function (r) {
        return (r ? r.json().catch(function () {return {};}) : Promise.resolve({})).then(function (j) {
          if (epoch !== generation) return;
          if (r && r.ok) { uncertain = false; pending = null; pendingLabel = ''; if (typeof j.text === 'string') opts.echo(j.text, j.cols); drawNotice(); say(text + ' · ' + T('Sent to terminal', '已发送到终端')); }
          else {
            uncertain = !r || r.status >= 500 || String(j.error || '').indexOf('unconfirmed') >= 0 || j.code === 'outcome-unconfirmed' || j.code === 'input-unconfirmed';
            pending = uncertain ? body : null; pendingLabel = uncertain ? text : '';
            drawNotice(); say(uncertain ? T('Result unconfirmed. Check the current screen first', '结果未确认，请先核对当前画面') : keyRefusalMessage(r && r.status, j));
          }
        });
      }).catch(function () { if (epoch === generation) {uncertain = true; pending = body; pendingLabel = text; drawNotice(); say(T('Result unconfirmed. Check the current screen first', '结果未确认，请先核对当前画面'));} }).finally(function () {
        if (epoch !== generation) return;
        busy = false; if (overlay) render(); refresh();
      });
    }
    function fire(event, action) {
      if (!usable() || blocked()) return;
      if (cap.context.expires_at * 1000 <= now()) {say(zh ? '目标信息已过期，请重新选择' : 'Target context expired. Select again'); refresh(); return;}
      var body = {send_id: 'key-' + Date.now() + '-' + Math.random().toString(36).slice(2), input_context: cap.context};
      if (action) body.action = {id: action.id, revision: action.revision}; else body.key_event = event;
      return deliver(body, eventLabel(event));
    }
    function close() {
      var wasOpen = !!overlay;
      mods = []; lastGridSig = '';
      document.removeEventListener('keydown', onDocKeydown);
      if (overlay) { overlay.remove(); overlay = null; }
      panelEl = null; titleEl = null; closeBtnEl = null; quickRowEl = null; categoryButtons = [];
      var targetFocus = lastFocus;
      lastFocus = null;
      if (wasOpen && targetFocus && targetFocus.isConnected) targetFocus.focus();
      feedback = null;
    }
    function render() {
      if (!overlay) return;
      var activeEl = document.activeElement;
      var activeKey = activeEl && activeEl.dataset && activeEl.dataset.key && Array.prototype.indexOf.call(grid.children, activeEl) >= 0 ? activeEl.dataset.key : '';
      var isUsable = usable(), isBlocked = blocked(), activeMods = ordered(mods);
      var groupKeys = ((cap && cap.keys) || []).filter(function (k) {return k.group === group;});
      var gridSig = JSON.stringify([group, !!zh, !!cap, isUsable, isBlocked, activeMods, groupKeys.map(function (k) { return [k.key, k.label, k.label_zh, k.modifier_sets]; })]);
      grid.dataset.group = group;
      modButtons.forEach(function (el, i) {var selected = mods.indexOf(modsOrder[i]) >= 0; el.textContent = (selected ? '✓ ' : '') + ['Ctrl', 'Alt', 'Shift'][i]; el.setAttribute('aria-pressed', String(selected)); el.disabled = !isUsable || isBlocked;});
      quickButtons.forEach(function (el, i) {
        var qc = quickCombos[i];
        var match = cap && Array.isArray(cap.keys) && cap.keys.find(function (k) { return k.key === qc.key; });
        var valid = !!(match && supports(match, qc.modifiers));
        el.disabled = !isUsable || isBlocked || !valid;
      });
      if (gridSig !== lastGridSig) {
        lastGridSig = gridSig;
        grid.innerHTML = '';
        if (!cap) {var empty = document.createElement('p'); empty.textContent = zh ? '通用按键暂不可用，原有快捷键仍可使用' : 'General keys unavailable; existing shortcuts remain available';grid.appendChild(empty);}
        if (group === 'characters') {var aliases = document.createElement('p');aliases.className = 'tk-aliases';aliases.textContent = 'Ctrl+I = Tab · Ctrl+M = Return · Ctrl+[ = Esc';grid.appendChild(aliases);}
        groupKeys.forEach(function (k) {
          var event = {key: k.key, modifiers: activeMods.slice()}, valid = supports(k, mods);
          var el = b(zh ? k.label_zh : k.label, function () {mods = [];fire(event);render();}, grid);
          el.disabled = !isUsable || isBlocked || !valid;el.title = eventLabel(event) + (valid ? '' : zh ? '：当前终端不支持此组合' : ': unsupported combination');el.setAttribute('aria-label', el.title);el.dataset.key = k.key;
        });
        if (activeKey) {
          var restored = Array.prototype.find.call(grid.children, function (c) { return c && c.dataset && c.dataset.key === activeKey && !c.disabled; });
          if (restored && restored.focus) restored.focus();
        }
      }
      feedback.innerHTML = ''; var text = document.createElement('p'); text.setAttribute('role', 'status'); text.textContent = busy ? (zh ? '发送中…' : 'Sending…') : label;feedback.appendChild(text);
      if (uncertain) {
        var canRetry = pending && (!pending.input_context
          ? (getTarget() === target && opts.canInput())
          : !!(cap && cap.context && pending.input_context.boot === cap.context.boot && pending.input_context.pane_binding === cap.context.pane_binding && pending.input_context.expires_at * 1000 > now()));
        if (canRetry) b(T('Retry same key', '重试同一按键'), function () {deliver(pending, pendingLabel || label);}, feedback).disabled = busy;
        b(T('Continue without retry', '不重试，继续操作'), function () {uncertain = false;pending = null;pendingLabel = '';label = '';drawNotice();render();}, feedback).disabled = busy;
      }
    }
    function open() {
      lastFocus = document.activeElement;mods = [];
      if (overlay) return;
      overlay = document.createElement('div');overlay.className = 'tk-backdrop';
      overlay.onclick = function (e) {if (e.target === overlay) close();};
      var panel = document.createElement('section');panel.className = 'tk-panel';panel.setAttribute('role', 'dialog');panel.setAttribute('aria-modal', 'true');panel.setAttribute('aria-label', zh ? '终端按键' : 'Terminal keys'); panelEl = panel;
      var head = document.createElement('header');var title = document.createElement('strong');title.textContent = (zh ? '终端按键 ' : 'Terminal keys ') + getTarget(); titleEl = title; head.appendChild(title);var closeButton = b(zh ? '关闭' : 'Close', close, head); closeBtnEl = closeButton; panel.appendChild(head);
      var modifierRow = document.createElement('div');modifierRow.className = 'tk-modifiers';modButtons = modsOrder.map(function (m) {return b(m, function () {mods = mods.indexOf(m) >= 0 ? mods.filter(function (x) {return x !== m;}) : mods.concat([m]);render();}, modifierRow);});panel.appendChild(modifierRow);
      var quickRow = document.createElement('div');quickRow.className = 'tk-quick-combos';quickRow.setAttribute('aria-label', zh ? '常用组合键' : 'Quick control shortcuts'); quickRowEl = quickRow;
      quickButtons = quickCombos.map(function (qc) {
        var btn = b(qc.label, function () { mods = []; fire({key: qc.key, modifiers: qc.modifiers.slice()}); render(); }, quickRow);
        btn.title = zh ? qc.titleZh : qc.titleEn;
        btn.setAttribute('aria-label', btn.title);
        btn.dataset.quickCombo = qc.id;
        return btn;
      });
      panel.appendChild(quickRow);
      var categories = document.createElement('div');categories.className = 'tk-categories';
      categoryButtons = [['navigation', zh ? '导航' : 'Navigation'], ['function', zh ? '功能' : 'Function'], ['characters', zh ? '字符' : 'Characters']].map(function (g) {var tab = b(g[1], function () {group = g[0];Array.prototype.forEach.call(categories.children, function (child) {child.setAttribute('aria-pressed', String(child === tab));});render();}, categories);tab.setAttribute('aria-pressed', String(group === g[0])); return tab;});panel.appendChild(categories);
      grid = document.createElement('div');grid.className = 'tk-grid';panel.appendChild(grid);feedback = document.createElement('div');feedback.className = 'tk-feedback';panel.appendChild(feedback);overlay.appendChild(panel);document.body.appendChild(overlay);
      overlay.addEventListener('keydown', function (e) {
        if (e.key === 'Escape') {e.preventDefault();close();}
        if (e.key !== 'Tab') return;
        var focusable = panel.querySelectorAll('button:not([disabled])'), first = focusable[0], last = focusable[focusable.length - 1];
        if (!first || !last) return;
        if (e.shiftKey && document.activeElement === first) {e.preventDefault();last.focus();} else if (!e.shiftKey && document.activeElement === last) {e.preventDefault();first.focus();}
      });
      lastGridSig = '';
      document.addEventListener('keydown', onDocKeydown);
      render();closeButton.focus();refresh();
    }
    button.onclick = open;
    function visibility() { if (document.hidden) {mods = []; if (overlay) render();} else refresh(); }
    document.addEventListener('visibilitychange', visibility);
    function dispose() {generation++; clearInterval(timer); document.removeEventListener('visibilitychange', visibility); close();}

    function setLanguage(nextZh) {
      zh = !!nextZh;
      button.textContent = T('Keys', '按键');
      button.title = T('Open terminal keys', '打开终端按键');
      drawNotice();
      if (overlay) {
        if (panelEl) panelEl.setAttribute('aria-label', zh ? '终端按键' : 'Terminal keys');
        if (titleEl) titleEl.textContent = (zh ? '终端按键 ' : 'Terminal keys ') + getTarget();
        if (closeBtnEl) closeBtnEl.textContent = zh ? '关闭' : 'Close';
        if (quickRowEl) quickRowEl.setAttribute('aria-label', zh ? '常用组合键' : 'Quick control shortcuts');
        quickButtons.forEach(function (btn, i) {
          var qc = quickCombos[i];
          if (!qc) return;
          btn.title = zh ? qc.titleZh : qc.titleEn;
          btn.setAttribute('aria-label', btn.title);
        });
        var catLabels = [zh ? '导航' : 'Navigation', zh ? '功能' : 'Function', zh ? '字符' : 'Characters'];
        categoryButtons.forEach(function (tab, i) { if (catLabels[i]) tab.textContent = catLabels[i]; });
        lastGridSig = '';
        render();
      }
    }
    var timer = setInterval(function () {if (!button.isConnected) {dispose();return;} if (document.hidden) {mods = [];return;} if (getTarget() !== target) clearTarget(); if (!opts.canInput()) close(); if (button.offsetParent !== null || (notice.parentElement && notice.parentElement.offsetParent !== null)) refresh();}, 8000);
    Promise.resolve().then(function () {if (button.isConnected) refresh();});
    function sync(visible) {var changed = getTarget() !== target;if (changed) clearTarget();if (visible && opts.canInput() && changed) refresh();if (!visible || !opts.canInput()) {mods = []; close(); drawNotice();}}
    return {open: open, key: function (event) {if (!usable()) return false;fire(event);return true;}, sync: sync, setLanguage: setLanguage, button: button, notice: notice, blocked: blocked, refresh: refresh, dispose: dispose,
      legacy: function (key) {if (blocked() || !opts.canInput()) return true;var event = cap && cap.legacy_events && cap.legacy_events[key];if (event) fire(event);else if (!cap) deliver({key: key, send_id: 'key-' + Date.now() + '-' + Math.random().toString(36).slice(2)}, key);return true;},
      digit: function (n) {if (blocked() || !opts.canInput() || !Number.isInteger(n) || n < 0 || n > 9) return;if (cap) fire({key: String(n), modifiers: []});else deliver({text: String(n), send_id: 'key-' + Date.now() + '-' + Math.random().toString(36).slice(2)}, String(n));}};
  }
  var api = {create: create, supports: supports};
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  else scope.GtmuxTerminalKeys = api;
})(typeof window === 'undefined' ? globalThis : window);
