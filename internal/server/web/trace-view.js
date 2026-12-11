/* A bounded reader for the public transcript index; input stays in Chat/Terminal. */
(function () {
  'use strict';
  window.GtmuxTraceView = {create: function (options) {
    var T = options.T, model = window.GtmuxTrace, pageSize = 200;
    var historyHeld = [], tailInput = [], historyLoading = false, historyError = false, historyChanged = false, historyEpoch = 0;
    var fullInputs = new Map(), inputPending = new Set(), inputFailed = new Set();
    var current = {events: [], sessions: []}, filtered = [], presented = [], context = {}, selected = '', page = 0;
    var expandedTurns = {}, expandedCalls = {}, defaults = {turns: false}, disclosureHold = false;
    var inspectorOpen = null, follow = true, inspecting = false, initialized = false, rowNodes = new Map(), lastDetail = '', lastDetailKey = '', deferred = null, lastInput = null, lastScope = '';
    var root = el('div', 'trace-view'), toolbar = el('div', 'trace-toolbar');
    var status = el('span', 'trace-status'); status.title = T('Current session status', '当前会话状态'); toolbar.appendChild(status);
    var count = el('span', 'trace-count'); count.setAttribute('role', 'status'); toolbar.appendChild(count);
    var search = el('input', 'trace-search'); search.type = 'search'; search.placeholder = T('Search trace', '搜索轨迹'); search.setAttribute('aria-label', search.placeholder); toolbar.appendChild(search);
    var kind = el('select', 'trace-filter'); kind.setAttribute('aria-label', T('Record type', '记录类型'));
    Object.keys(model.traceKindLabels).forEach(function (key) { kind.appendChild(option(key, model.traceKindLabels[key][T('en','zh') === 'zh' ? 1 : 0])); }); toolbar.appendChild(kind);
    var foldTurns = button('trace-fold-turns', T('Collapse all turns', '收起所有轮次'), function () { foldAll('turns'); }); toolbar.appendChild(foldTurns);
    var foldCalls = button('trace-fold-calls', T('Collapse all calls', '收起所有调用'), function () { foldAll('calls'); }); toolbar.appendChild(foldCalls);
    var session = el('select', 'trace-session'); session.setAttribute('aria-label', T('Conversation history', '历史会话')); toolbar.appendChild(session);
    var latest = button('trace-latest', T('Jump to latest', '回到最新记录'), function () { follow = true; inspecting = false; disclosureHold = false; selected = filtered.length ? filtered[filtered.length - 1].key : ''; reveal(filtered[filtered.length - 1]); page = Math.max(0, Math.floor((presented.length - 1) / pageSize)); if (compact()) panel(false); draw(true); list.scrollTop = list.scrollHeight; }); latest.innerHTML = options.icon('down');
    var toggle = button('trace-toggle', T('Show details', '查看详情'), function () { panel(!inspectorOpen); if (inspectorOpen) detail.focus(); }); toolbar.appendChild(toggle); root.appendChild(toolbar);
    var progress = el('div', 'trace-progress'), progressHead = el('div', 'trace-progress-head'), progressTurn = el('strong', 'trace-progress-turn'), progressEvent = el('span', 'trace-progress-event'), progressSession = el('div', 'trace-progress-session');
    progressHead.append(status, progressTurn, progressEvent); progress.append(progressHead, progressSession); root.insertBefore(progress, toolbar);
    var overview = el('div', 'trace-overview'), map = el('div', 'trace-map'); map.setAttribute('aria-hidden', 'true'); overview.appendChild(map);
    var scrub = el('input', 'trace-scrubber'); scrub.type = 'range'; scrub.min = '0'; scrub.step = '1'; scrub.setAttribute('aria-label', T('Locate a record', '定位记录')); overview.appendChild(scrub); root.appendChild(overview);
    var historyBar = el('div', 'trace-history-bar'), historyLabel = el('span'), historyLoad = button('trace-history-earlier', T('Load earlier records', '加载更早记录'), loadHistory), historyLatest = button('trace-history-latest', T('Records updated · View latest', '记录已更新 · 查看最新记录'), function () {historyHeld=[];follow=true;disclosureHold=false;historyError=false;historyChanged=false;lastInput=null;controller.update(tailInput,context);});
    historyLabel.setAttribute('role','status');historyBar.append(historyLabel,historyLoad,historyLatest);root.appendChild(historyBar);
    function loadHistory() {
      var before = historyHeld.length ? historyHeld[0].history_before : tailInput[0] && tailInput[0].history_before;
      if(!before || historyLoading || !options.history) return;
      historyLoading=true;historyError=false;historyChanged=false;follow=false;disclosureHold=true;
      var epoch=historyEpoch, held=model.mergeHistory(historyHeld,tailInput).turns;
      lastInput=null;controller.update(tailInput,context);
      options.history(before,context).then(function(page) {
        if(epoch!==historyEpoch) return;
        historyHeld=model.prependHistory(page,held);
      }).catch(function(error){if(epoch===historyEpoch) {historyError=true;historyChanged=error.status===409;}}).finally(function(){if(epoch===historyEpoch) {historyLoading=false;lastInput=null;controller.update(tailInput,context);}});
    }
    var body = el('div', 'trace-body'), list = el('div', 'trace-list'); list.setAttribute('aria-label', T('Trace events', '轨迹记录')); body.appendChild(list);
    var detail = el('section', 'trace-inspector'); detail.id = 'trace-detail-' + Math.random().toString(36).slice(2); detail.tabIndex = -1; detail.setAttribute('aria-label', T('Event details', '记录详情')); toggle.setAttribute('aria-controls', detail.id);
    var head = el('div', 'trace-detail-head'), identity = el('span', 'trace-detail-identity'), title = el('h3', 'trace-detail-title'); head.append(identity, title);
    var actions = el('div', 'trace-detail-actions'); head.appendChild(actions);
    var close = button('trace-close', T('Back to trace', '返回轨迹'), function () { inspecting = false; panel(false); (selectedRow() || toggle).focus({preventScroll: true}); }); close.innerHTML = options.icon('back'); head.insertBefore(close,identity); detail.appendChild(head);
    var metadata = el('p', 'trace-meta'); detail.appendChild(metadata);
    var path = el('div', 'trace-workdir'); detail.appendChild(path);
    var modes = el('div', 'trace-detail-modes'); modes.setAttribute('role', 'tablist'); modes.setAttribute('aria-label', T('Text presentation', '正文显示方式'));
    var overviewTab = button('trace-overview-mode', model.traceDetailLabels.overview[T('en','zh') === 'zh' ? 1 : 0], function () { detailMode = 'overview'; renderDetail(true); });
    var preview = button('trace-preview-mode', model.traceDetailLabels.preview[T('en','zh') === 'zh' ? 1 : 0], function () { detailMode = 'preview'; renderDetail(true); });
    var source = button('trace-source-mode', model.traceDetailLabels.raw[T('en','zh') === 'zh' ? 1 : 0], function () { detailMode = 'raw'; renderDetail(true); }); var origin = button('trace-origin-mode', model.traceDetailLabels.origin[T('en','zh') === 'zh' ? 1 : 0], function () { detailMode = 'origin'; renderDetail(true); });
    [overviewTab, preview, source, origin].forEach(function (tab) { tab.setAttribute('role', 'tab'); modes.appendChild(tab); }); detail.appendChild(modes);
    var detailMode = 'preview', warning = el('p', 'trace-truncated'); detail.appendChild(warning);
    var content = el('div', 'trace-detail-content'); content.id = detail.id + '-content'; content.setAttribute('role', 'tabpanel'); [overviewTab, preview, source, origin].forEach(function (tab, i) { tab.id = detail.id + '-tab-' + i; tab.setAttribute('aria-controls', content.id); }); detail.appendChild(content); body.appendChild(detail); body.appendChild(latest); root.appendChild(body);
    var footer = el('details', 'trace-limits'), summary = el('summary', 'trace-limits-summary');
    summary.appendChild(disclosureIcon(false));
    summary.appendChild(el('span', '', T('About these records', '记录范围')));
    footer.appendChild(summary);
    footer.appendChild(el('p', '', T('Conversation text, recorded context and tool calls. Results and timing appear when included in the source record; token usage is not inferred. Turn numbers keep their source positions when available.', '展示会话正文、已记录的上下文与工具调用。结果和耗时以源记录为准，不推算 Token 用量。轮次尽量保留源会话中的编号。'))); root.appendChild(footer);

    function el(tag, name, text) { var node = document.createElement(tag); if (name) node.className = name; if (text !== undefined) node.textContent = text; return node; }
    function option(value, label) { var node = el('option', '', label); node.value = value; return node; }
    function button(name, label, action) { var node = el('button', name, label); node.type = 'button'; node.title = label; node.setAttribute('aria-label', label); node.onclick = action; return node; }
    function label(event) { return model.traceEventLabel(event, T('en','zh')); }
    function turnLabel(event) { return T('Turn ', '第 ') + event.turn + T('', ' 轮'); }
    function compact() { return (root.clientWidth || context.width || window.innerWidth) < 700; }
    function updateStatus() {
      var historical = session.value && session.value !== 'all' && current.sessions.length && session.value !== current.sessions[current.sessions.length - 1].key;
      var presentation = options.status ? options.status(context) : null;
      status.hidden = !historical && !presentation;
      status.textContent = historical ? T('History', '历史会话') : presentation ? presentation.text : '';
      status.style.setProperty('--trace-state', historical ? 'var(--fg3)' : presentation ? presentation.color : 'var(--fg3)');
      var event = filtered[filtered.length - 1];
      progress.hidden = !event;
      progressTurn.textContent = event ? (searching() && !historical ? T('Filtered records', '筛选结果') + ' · ' : '') + turnLabel(event) : '';
      progressEvent.textContent = event ? label(event) : '';
      progressSession.textContent = options.sessionTitle ? options.sessionTitle(context) : '';
      progressSession.hidden = !progressSession.textContent;
      latest.hidden = historical || !current.events.length || follow || compact() && inspectorOpen;
      latest.style.left = Math.max(12, list.offsetLeft + list.offsetWidth - 60) + 'px';
    }
    function syncCompact() { var narrow = compact(), covered = narrow && inspectorOpen; root.classList.toggle('trace-compact', narrow); list.hidden = covered; list.inert = covered; close.title = narrow ? T('Back to trace', '返回轨迹') : T('Hide details', '收起详情'); close.setAttribute('aria-label',close.title); close.innerHTML = options.icon(narrow ? 'back' : 'collapseRight'); if(narrow) head.insertBefore(close,head.firstChild); else head.appendChild(close); updateStatus(); }
    function panel(open) {
      inspectorOpen = !!open; detail.hidden = !inspectorOpen; root.classList.toggle('inspector-closed', !inspectorOpen); root.classList.toggle('inspector-open', inspectorOpen);
      toggle.textContent = inspectorOpen ? T('Hide details', '收起详情') : T('Show details', '查看详情'); toggle.title = toggle.textContent; toggle.setAttribute('aria-label', toggle.title); toggle.setAttribute('aria-expanded', String(inspectorOpen));
      syncCompact();
    }
    function selectionHeld() {
      var value = window.getSelection && window.getSelection();
      return !!(value && !value.isCollapsed && content.contains(value.anchorNode)) || actions.contains(document.activeElement) || modes.contains(document.activeElement) || content.contains(document.activeElement);
    }
    function renderDetail(force) {
      var event = filtered.find(function (item) { return item.key === selected; });
      if (!event) { detail.hidden = true; toggle.disabled = true; return; }
      var originalEvent = event, recorded=event.step?model.recordedStep(event):null;
      var refs=recorded?model.toolDetailRefs(recorded):[], inputKey=recorded?JSON.stringify([event.session,context.home_id,event.step.inputRef,event.step.call && event.step.call.ref]):'';
      if (inputKey && fullInputs.has(inputKey)) { var full = fullInputs.get(inputKey); event = Object.assign({},event,{body:full.input || '',step:Object.assign({},event.step,{input:full.input || '',workdir:full.workdir || '',truncated:false,call:full.call})}); }
      if (inspectorOpen && inputKey && refs.length && !fullInputs.has(inputKey) && options.toolInput && !inputPending.has(inputKey) && !inputFailed.has(inputKey)) {
        inputPending.add(inputKey); var requestScope=lastScope;
        model.loadToolDetails(recorded,function(ref){return options.toolInput(event.session,context.home_id || '',ref);}).then(function(full) { inputPending.delete(inputKey); if(root.isConnected && lastScope===requestScope && selected===originalEvent.key) { fullInputs.clear(); fullInputs.set(inputKey,full); renderDetail(true); } }).catch(function() { inputPending.delete(inputKey); inputFailed.add(inputKey); if(root.isConnected && lastScope===requestScope && selected===originalEvent.key) renderDetail(true); });
      }
      toggle.disabled = false; detail.hidden = !inspectorOpen;
      // Loaded bodies are immutable under the exact record ref. Never serialize a large result on every transcript poll.
      var signature = JSON.stringify([originalEvent, detailMode, fullInputs.has(inputKey), inputPending.has(inputKey), inputFailed.has(inputKey)]);
      if (!force && signature === lastDetail) return;
      if (!force && event.key === lastDetailKey && selectionHeld()) {
        if (!deferred) deferred = setTimeout(function flush() { deferred = null; if (!root.isConnected) return; if (selectionHeld()) deferred = setTimeout(flush, 250); else renderDetail(false); }, 250);
        return;
      }
      lastDetail = signature; lastDetailKey = event.key;
      var scroll = detail.scrollTop;
      title.textContent = label(event);
      identity.replaceChildren();
      if (options.profileAvatar && event.kind !== 'context') identity.appendChild(options.profileAvatar(event, context));
      identity.hidden = !identity.childNodes.length;
      metadata.textContent = model.traceDetailMetadata(event, T('en','zh'), event.time && !isNaN(new Date(event.time).getTime()) ? options.formatTime(new Date(event.time)) : '');
      path.textContent = event.step && event.step.workdir ? T('Working directory: ', '工作目录：') + event.step.workdir : ''; path.hidden = !path.textContent;
      modes.hidden = false; [overviewTab, preview, source, origin].forEach(function (tab, i) { var active = detailMode === ['overview', 'preview', 'raw', 'origin'][i]; tab.setAttribute('aria-selected', String(active)); if (active) content.setAttribute('aria-labelledby', tab.id); tab.tabIndex = active ? 0 : -1; });
      warning.textContent = inputPending.has(inputKey) ? T('Loading full input…', '读取完整输入…') : inputFailed.has(inputKey) ? T('Could not load full input. Tap to retry.', '未能读取完整输入，点此重试。') : (event.context && event.context.truncated || event.step && event.step.truncated) ? T('Only the recorded portion is available.', '内容较长，仅展示已记录的部分。') : event.step && !event.step.input && !event.step.call ? T('Only a call summary was recorded.', '此调用仅记录了摘要。') : ''; warning.hidden = !warning.textContent; warning.onclick = function () { if(inputFailed.has(inputKey)){inputFailed.delete(inputKey);renderDetail(true);} }; warning.setAttribute('role',inputFailed.has(inputKey)?'button':'status'); warning.tabIndex=inputFailed.has(inputKey)?0:-1; warning.onkeydown=function(e){if(e.key==='Enter'||e.key===' '){e.preventDefault();warning.click();}};
      content.replaceChildren();
      if (detailMode === 'overview') {
        var facts = el('dl', 'trace-facts'); model.overviewFacts(event, T('en', 'zh')).forEach(function (fact) { facts.appendChild(el('dt', '', fact.label)); facts.appendChild(el('dd', '', fact.value)); }); content.appendChild(facts); content.appendChild(el('p', 'trace-excerpt', event.body.replace(/\s+/g, ' ').slice(0, 240)));
      } else if (detailMode === 'origin') {
        content.appendChild(el('p', 'trace-origin-note', T('Source information from the conversation record.', '会话记录中的来源信息。'))); var originText = el('pre', 'trace-origin', JSON.stringify(model.sourceInfo(event), null, 2)); originText.tabIndex = 0; content.appendChild(originText);
      } else if (event.kind !== 'tool' && !(event.kind === 'context' && event.title === 'Environment') && detailMode === 'preview') { var prose = el('div', 'trace-prose'); prose.appendChild(options.markdown(model.previewText(event), {session_id: event.session, home_id: context.home_id || ''})); content.appendChild(prose); }
      else if (event.step && event.step.call && options.toolDetails) {content.appendChild(options.toolDetails(model.recordedStep(event), detailMode==='raw', inputPending.has(inputKey) || inputFailed.has(inputKey) || !event.step.call.loaded));}
      else if (options.codePanel) { content.appendChild(options.codePanel(event.body, {className:'trace-source', copy:false, hint: detailMode === 'raw' ? 'text' : event.step && event.step.inputKind === 'code' ? 'javascript' : event.step && event.step.inputKind === 'command' ? 'shell' : event.step && event.step.inputKind, formatted: detailMode === 'preview', allowFormat: detailMode === 'preview', embedded: detailMode === 'preview', disabled: inputPending.has(inputKey) || !!(event.step && event.step.truncated)})); }
      else { var code = el('pre', 'trace-source' + (event.step && !event.step.input ? ' trace-summary' : ''), (detailMode === 'preview' ? options.formatCode ? options.formatCode(model.previewText(event), {input_kind:event.step && event.step.inputKind,operation:event.step && event.step.operation}) : model.previewText(event) : event.body) || T('No detail recorded.', '未记录详情。')); if(options.renderCode) options.renderCode(code, code.textContent, event.step && event.step.inputKind === 'code' ? 'javascript' : event.step && event.step.inputKind); code.tabIndex = 0; content.appendChild(code); }
      var detailActions = [];
      if (!(inputPending.has(inputKey) || inputFailed.has(inputKey) || event.step && (event.step.truncated || event.step.call && !event.step.call.loaded))) {
        detailActions.push(options.actions(detailMode === 'origin' ? JSON.stringify(model.sourceInfo(event), null, 2) : event.step && event.step.call ? model.callRaw(model.recordedStep(event)) : event.body || label(event)));
      }
      if (options.onJumpToTurn && (event.turnKey || event.turn)) {
        detailActions.push(button('trace-jump-chat', T('Jump to chat', '跳到对话'), function () { options.onJumpToTurn(event); }));
      }
      actions.replaceChildren.apply(actions, detailActions); detail.scrollTop = scroll;
    }
    function inspect(event, reveal) {
      if (!event) return;
      selected = event.key;
      rowNodes.forEach(function (row, key) { row.classList.toggle('on', key === selected); row.setAttribute('aria-pressed', String(key === selected)); });
      if (reveal) { follow = false; inspecting = true; detailMode = 'preview'; panel(true); }
      var position = filtered.findIndex(function (item) { return item.key === selected; });
      scrub.value = String(Math.max(0, position)); scrub.setAttribute('aria-valuetext', (position + 1) + ' / ' + filtered.length + ' · ' + turnLabel(event) + ' · ' + label(event));
      updateStatus(); renderDetail(!!reveal);
      if (reveal && compact()) detail.focus({preventScroll: true});
    }
    function rowFor(event) {
      var row = rowNodes.get(event.key);
      if (!row) {
        row = el('button', 'trace-event ' + event.kind); row.type = 'button'; row.dataset.key = event.key;
        var identity = el('span', 'trace-kind'); identity.setAttribute('aria-hidden','true'); if(event.kind === 'tool') identity.appendChild(options.activityIcon(model.traceEventIcon(event))); else if(event.kind === 'user' && event.from && options.senderAvatar) identity.appendChild(options.senderAvatar(event.from,20)); else { var svg=document.createElementNS('http://www.w3.org/2000/svg','svg'),path=document.createElementNS(svg.namespaceURI,'path');svg.setAttribute('viewBox','0 0 24 24');svg.setAttribute('class','activity-icon');path.setAttribute('d',model.traceRecordPaths[event.kind]);svg.appendChild(path);identity.appendChild(svg); } row.appendChild(identity);
        var text = el('span', 'trace-row-text'); text.appendChild(el('span', 'trace-row-title')); text.appendChild(el('span', 'trace-preview')); row.appendChild(text);
        rowNodes.set(event.key, row);
      }
      row.querySelector('.trace-row-title').textContent = label(event);
      row.querySelector('.trace-preview').textContent = model.traceEventPreview(event, T('en','zh'));
      row.setAttribute('aria-controls', detail.id); row.setAttribute('aria-pressed', String(event.key === selected)); row.classList.toggle('on', event.key === selected);
      row.onclick = function () { inspect(event, true); };
      return row;
    }
    function disclosureIcon(open) {
      var node = el('span', 'trace-chevron'); node.setAttribute('aria-hidden', 'true');
      node.innerHTML = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="m9 18 6-6-6-6"/></svg>';
      node.classList.toggle('open', !!open); return node;
    }
    function searching() { return !!search.value.trim() || kind.value !== 'all' || session.value !== 'all'; }
    function projection() { presented = model.timelineRows(model.groupTurns(filtered), expandedTurns, expandedCalls, searching(), defaults); }
    function positionFor(event) {
      if (!event) return 0;
      var index = presented.findIndex(function (row) { return row.type === 'event' && row.event.key === event.key; });
      if (index < 0) index = presented.findIndex(function (row) { return row.type === 'calls' && row.events.some(function (item) { return item.key === event.key; }); });
      if (index < 0) index = presented.findIndex(function (row) { return row.type === 'turn' && row.group.key === event.turnKey; });
      return Math.max(0, index);
    }
    function selectedRow() {
      var row = rowNodes.get(selected);
      if (row && row.isConnected) return row;
      var parent = presented[positionFor(filtered.find(function (event) { return event.key === selected; }))];
      return parent && Array.from(list.children).find(function (node) { return node.dataset.rowKey === parent.key; });
    }
    function reveal(event) {
      if (!event) return;
      expandedTurns[event.turnKey] = true;
      var groups = model.groupTurns(filtered), group = groups.find(function (value) { return value.key === event.turnKey; });
      if (group) {
        var start = null;
        group.events.forEach(function (item) { if (item.kind !== 'tool') start = null; else { if (!start) start = item; if (item.key === event.key) expandedCalls['calls:' + start.key] = true; } });
      }
      projection();
    }
    function foldAll(level) {
      if (searching()) return;
      var open = level === 'turns' ? model.groupTurns(filtered).every(function (group) { return expandedTurns[group.key] ?? defaults.turns; }) : model.timelineRows(model.groupTurns(filtered), {}, expandedCalls, false, {turns: true, calls: defaults.calls}).filter(function (row) { return row.type === 'calls'; }).every(function (row) { return row.open; });
      defaults[level] = !open;
      if (level === 'turns') expandedTurns = {}; else expandedCalls = {};
      follow = false; disclosureHold = true; draw(false);
    }
    function groupNode(row) {
      var turn = row.type === 'turn', group = turn ? row.group : null;
      var sessionNumber = turn ? current.sessions.findIndex(function (entry) { return entry.key === group.sessionKey; }) + 1 : 0;
      var text = turn ? (current.sessions.length > 1 ? T('Session ', '会话 ') + sessionNumber + ' · ' : '') + turnLabel(group) : row.events.length + T(row.events.length === 1 ? ' tool call' : ' tool calls', ' 个工具调用');
      var node = button(turn ? 'trace-turn' : 'trace-calls', text, function () {
        follow = false; disclosureHold = true;
        if (turn) expandedTurns[group.key] = !row.open; else expandedCalls[row.key] = !row.open;
        draw(false);
        var restored = Array.from(list.children).find(function (value) { return value.dataset.rowKey === row.key; });
        if (restored) restored.focus({preventScroll: true});
      });
      node.replaceChildren(disclosureIcon(row.open), el('span', 'trace-group-label', text));
      node.disabled = searching(); node.setAttribute('aria-expanded', String(row.open)); node.dataset.rowKey = row.key;
      node.dataset.turnKey = turn ? group.key : row.events[0].turnKey;
      if (turn && group.events[0].boundary) node.classList.add('trace-session-break');
      if (turn) {
        var time = group.time && !isNaN(new Date(group.time).getTime()) ? new Date(group.time).toLocaleTimeString(T('en-US','zh-CN'), {hour:'2-digit', minute:'2-digit'}) : '';
        node.appendChild(el('span', 'trace-group-meta', [current.sessions.length > 1 ? group.agent : '', time].filter(Boolean).join(' · ')));
      }
      if (turn && !row.open) {
        var summary = group.prompt ? group.prompt.body : group.events[0].body;
        node.appendChild(el('span', 'trace-group-summary', model.traceEventPreview(Object.assign({}, group.prompt || group.events[0], {body:summary}), T('en','zh'))));
      } else if (!turn) node.appendChild(el('span', 'trace-call-names', [...new Set(row.events.map(function (event) { return event.title; }))].join(', ')));
      if (turn) node.appendChild(el('span', 'trace-group-count', model.traceTurnSummary(group.events, T('en','zh'))));
      return node;
    }
    function pager(text, action) { var node = button('trace-page', text, action); list.appendChild(node); }
    function turnPage(delta) { follow = false; disclosureHold = true; page += delta; renderList(true); list.scrollTop = 0; updateStatus(); }
    function renderList(scrollToSelected) {
      var active = document.activeElement, focusedKey = active && active.dataset && active.dataset.rowKey;
      var top = list.scrollTop, anchor = null, listTop = list.getBoundingClientRect().top;
      if (!scrollToSelected) {
        var visible = Array.from(list.querySelectorAll('[data-row-key]')).find(function (row) { return row.getBoundingClientRect().bottom > listTop; });
        if (visible) {
          anchor = {key: visible.dataset.rowKey, turn: visible.dataset.turnKey, offset: visible.getBoundingClientRect().top - listTop};
          var anchorIndex = presented.findIndex(function (row) { return row.key === anchor.key; });
          if (anchorIndex < 0) anchorIndex = presented.findIndex(function (row) { return row.key === 'turn:' + anchor.turn; });
          if (anchorIndex >= 0) page = Math.floor(anchorIndex / pageSize);
        }
      }
      var from = page * pageSize, until = Math.min(presented.length, from + pageSize);
      list.replaceChildren();
      if (!filtered.length) {
        list.appendChild(el('p', 'chat-empty', kind.value === 'context' && !current.events.some(function (event) { return event.kind === 'context'; }) ? T('No readable context was recorded in this conversation log.', '此会话记录未包含可读取的上下文。') : current.events.length ? T('No matching records.', '没有匹配的记录。') : T('No conversation records yet.', '暂无会话记录。')));
        if (current.events.length) pager(T('Clear filters', '清除筛选'), function () { search.value = ''; kind.value = session.value = 'all'; changedFilter(); });
      }
      if (from > 0) pager(T('Previous ', '查看前 ') + pageSize + T(' records', ' 条'), function () { turnPage(-1); });
      var liveKeys = new Set();
      presented.slice(from, until).forEach(function (row) {
        var node;
        if (row.type === 'event') { node = rowFor(row.event); node.classList.toggle('trace-call-child', !!row.parentCall); node.classList.toggle('trace-call-last', !!row.parentCall && row.parentCall.index === row.parentCall.total); if(row.parentCall) {node.dataset.callParent=row.parentCall.key;node.setAttribute('aria-description',T('Call '+row.parentCall.index+' of '+row.parentCall.total+' in this group','本组第 '+row.parentCall.index+' 个调用，共 '+row.parentCall.total+' 个'));} else {delete node.dataset.callParent;node.removeAttribute('aria-description');} node.dataset.rowKey = row.key; node.dataset.turnKey = row.event.turnKey; liveKeys.add(row.key); }
        else node = groupNode(row);
        list.appendChild(node);
      });
      if (until < presented.length) pager(T('Next ', '查看后 ') + pageSize + T(' records', ' 条'), function () { turnPage(1); });
      function find(key) { return Array.from(list.children).find(function (node) { return node.dataset.rowKey === key; }); }
      list.scrollTop = top;
      if (anchor) {
        var anchored = find(anchor.key) || find('turn:' + anchor.turn);
        if (anchored) list.scrollTop += anchored.getBoundingClientRect().top - list.getBoundingClientRect().top - anchor.offset;
      }
      var focused = focusedKey && find(focusedKey); if (focused) focused.focus({preventScroll: true});
      if (scrollToSelected) {
        var target = selectedRow();
        if (target && target.isConnected) target.scrollIntoView({block: 'nearest'});
      }
      rowNodes.forEach(function (row, key) { if (!liveKeys.has(key)) rowNodes.delete(key); });
    }
    function draw(scrollToSelected) {
      filtered = model.filter(current.events, search.value, kind.value, session.value);
      if (follow || !filtered.some(function (event) { return event.key === selected; })) selected = filtered.length ? filtered[filtered.length - 1].key : '';
      projection();
      var position = filtered.findIndex(function (event) { return event.key === selected; });
      if (follow || scrollToSelected) page = Math.max(0, Math.floor(positionFor(filtered[position]) / pageSize));
      page = Math.min(page, Math.max(0, Math.floor((presented.length - 1) / pageSize)));
      count.textContent = model.traceWindowLabel(filtered, T('en','zh'));
      count.title = T('Counts describe loaded records only. Load earlier records to see more.', '统计仅包含已加载记录，可加载更早记录查看更多。');
      var turnsOpen = model.groupTurns(filtered).every(function (group) { return expandedTurns[group.key] ?? defaults.turns; });
      var callsOpen = model.timelineRows(model.groupTurns(filtered), {}, expandedCalls, false, {turns: true, calls: defaults.calls}).filter(function (row) { return row.type === 'calls'; }).every(function (row) { return row.open; });
      [[foldTurns, turnsOpen, T('Turns', '轮次'), 'turns'], [foldCalls, callsOpen, T('Calls', '调用'), 'calls']].forEach(function (value) {
        var control = value[0], open = value[1]; control.replaceChildren(disclosureIcon(open), el('span', '', value[2]));
        control.title = value[3] === 'turns' ? (open ? T('Collapse all turns', '收起所有轮次') : T('Expand all turns', '展开所有轮次')) : (open ? T('Collapse all calls', '收起所有调用') : T('Expand all calls', '展开所有调用'));
        control.setAttribute('aria-label', control.title); control.setAttribute('aria-expanded', String(open));
        control.disabled = searching() || !filtered.length || value[3] === 'calls' && !filtered.some(function (event) { return event.kind === 'tool'; });
      });
      updateStatus(); map.replaceChildren(); model.overview(filtered, 120).forEach(function (bucket) { map.appendChild(el('span', 'trace-mark ' + (bucket.dominant || bucket.kind))); });
      scrub.max = String(Math.max(0, filtered.length - 1)); scrub.disabled = !filtered.length; overview.hidden = filtered.length < 2;
      renderList(scrollToSelected); inspect(filtered[position], false);
      if (!filtered.length) { panel(false); detail.hidden = true; toggle.disabled = true; }
    }
    function changedFilter() { follow = false; inspecting = false; selected = ''; page = 0; lastDetail = ''; if (compact()) panel(false); draw(true); }
    search.oninput = kind.onchange = session.onchange = changedFilter;
    function stopFollowing() { follow = false; updateStatus(); }
    list.addEventListener('wheel', function () { disclosureHold = false; stopFollowing(); }, {passive: true});
    list.addEventListener('touchstart', function () { disclosureHold = false; stopFollowing(); }, {passive: true});
    list.addEventListener('scroll', function () {
      var tail = page === Math.max(0, Math.floor((presented.length - 1) / pageSize)) && list.scrollHeight - list.scrollTop - list.clientHeight < 60;
      if (!disclosureHold && !inspecting && !selectionHeld() && !search.value && kind.value === 'all' && session.value === 'all') follow = tail;
      updateStatus();
    }, {passive: true});
    list.onkeydown = function (event) {
      if (event.altKey || event.ctrlKey || event.metaKey || !event.target.matches('.trace-event') || !['ArrowUp', 'ArrowDown', 'Home', 'End'].includes(event.key)) return;
      var index = filtered.findIndex(function (item) { return item.key === event.target.dataset.key; });
      index = event.key === 'Home' ? 0 : event.key === 'End' ? filtered.length - 1 : Math.max(0, Math.min(filtered.length - 1, index + (event.key === 'ArrowUp' ? -1 : 1)));
      event.preventDefault(); stopFollowing(); selected = filtered[index].key; reveal(filtered[index]); page = Math.floor(positionFor(filtered[index]) / pageSize); renderList(true); inspect(filtered[index], false); rowNodes.get(selected).focus({preventScroll: true});
    };
    scrub.oninput = function () { follow = false; var event = filtered[Number(scrub.value)]; if (!event) return; selected = event.key; reveal(event); page = Math.floor(positionFor(event) / pageSize); renderList(true); inspect(event, false); var row = rowNodes.get(event.key); if (row) row.scrollIntoView({block: 'nearest'}); };
    modes.onkeydown = function (event) {
      if (event.altKey || event.ctrlKey || event.metaKey || !['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return;
      var tabs = [overviewTab, preview, source, origin], index = tabs.indexOf(document.activeElement);
      if (index < 0) return;
      index = event.key === 'Home' ? 0 : event.key === 'End' ? 3 : (index + (event.key === 'ArrowLeft' ? 3 : 1)) % 4;
      event.preventDefault(); tabs[index].click(); tabs[index].focus({preventScroll: true});
    };
    detail.onkeydown = function (event) { if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); close.click(); } };
    var resize = new ResizeObserver(syncCompact); resize.observe(root);
    var controller = {el: root, update: function (turns, nextContext) {
      context = nextContext || {};
      var scope = JSON.stringify([context.pane_id, context.session_id, context.home_id, context.agent]);
      if (lastInput === turns && lastScope === scope) { updateStatus(); return; }
      if (lastScope && lastScope !== scope) { historyEpoch++;historyHeld=[];historyLoading=false;historyError=false;historyChanged=false; initialized = false; selected = ''; page = 0; expandedTurns = {}; expandedCalls = {}; defaults = {turns: false}; disclosureHold = false; search.value = ''; kind.value = 'all'; session.value = 'all'; lastDetail = ''; lastDetailKey = ''; }
      lastInput = turns; lastScope = scope;
      tailInput=turns;
      var historyWindow=model.mergeHistory(historyHeld,turns), shown=historyWindow.turns, first=shown[0] || {}, remaining=first.turn_ordinal ? first.turn_ordinal-1 : context.dropped || 0;
      historyBar.hidden=!remaining && !historyWindow.gap && !historyError;
      historyLabel.textContent=historyError ? (historyChanged ? T('Source records changed. Your position is kept.','源记录已更新，当前阅读位置已保留。') : T('Could not load. Current records are kept.','暂时无法加载，当前记录已保留。')) : remaining ? T(remaining+' earlier turns','还有 '+remaining+' 轮更早记录') : '';
      historyLoad.hidden=historyChanged || !first.history_before || !options.history;historyLoad.disabled=historyLoading;historyLoad.setAttribute('aria-busy',String(historyLoading));historyLoad.textContent=historyLoading ? T('Loading…','正在加载…') : historyError ? T('Retry','重试') : T('Load earlier records','加载更早记录');
      historyLatest.hidden=!historyWindow.gap && !historyChanged;
      current = model.build(shown, context);
      var priorSession = session.value || 'all', sessionSignature = JSON.stringify(current.sessions.map(function (entry) { return [entry.key, entry.agent, entry.session]; }));
      if (session.dataset.signature !== sessionSignature) {
        session.dataset.signature = sessionSignature; session.replaceChildren(option('all', T('All sessions', '全部会话')));
        current.sessions.forEach(function (entry, i) { session.appendChild(option(entry.key, [entry.agent, T('Session ', '会话 ') + (i+1)].filter(Boolean).join(' · '))); });
        session.value = current.sessions.some(function (entry) { return entry.key === priorSession; }) ? priorSession : 'all';
      }
      session.hidden = current.sessions.length < 2;
      if (!initialized) { initialized = true; follow = true; inspecting = false; panel(false); }
      var present = new Set(current.events.map(function (event) { return event.key; })); rowNodes.forEach(function (row, key) { if (!present.has(key)) rowNodes.delete(key); });
      draw(follow || !selected);
    }, dispose: function () { historyEpoch++;clearTimeout(deferred); resize.disconnect(); rowNodes.clear(); fullInputs.clear(); inputPending.clear(); inputFailed.clear(); }};
    return controller;
  }};
})();
