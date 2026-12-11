// Owner-only read-only HQ matter briefing, HITL prefill actions, and timeline
// denoising shared between the Web UI and Node contract tests.
(function (root, factory) {
  if (typeof module === 'object' && module.exports) {
    module.exports = factory();
  } else {
    root.GtmuxHQMatter = factory();
  }
})(typeof globalThis !== 'undefined' ? globalThis : this, function () {
  'use strict';

  var STALE_NO_SESSION_SECONDS = 24 * 3600;
  var STALE_DEFAULT_SECONDS = 48 * 3600;

  function t(zh, en, cn) {
    return zh ? cn : en;
  }

  function normAgentKey(value) {
    var s = String(value || '').trim().toLowerCase();
    if (s === 'agy' || s === 'antigravity') return 'agy';
    if (s === 'claude' || s === 'claude code') return 'claude';
    if (s === 'dsh' || s === 'deepseek harness') return 'dsh';
    return s;
  }

  function hasActiveExecution(matter, conversations) {
    if (!matter || !Array.isArray(matter.participants) || !Array.isArray(conversations) || !conversations.length) {
      return false;
    }
    return matter.participants.some(function (p) {
      if (!p || p.until || p.removed_at || p.role === 'reference') return false;
      var c = p.conversation;
      if (!c || !c.session_id) return false;
      return conversations.some(function (live) {
        return (
          live &&
          (live.status === 'working' || live.status === 'waiting') &&
          live.session_id === c.session_id &&
          normAgentKey(live.agent) === normAgentKey(c.agent) &&
          (!c.home_id || !live.home_id || live.home_id === c.home_id)
        );
      });
    });
  }

  function isHeldMatter(matter, conversations) {
    if (!matter || matter.state !== 'open' || !matter.responsibility || !matter.responsibility.hold) {
      return false;
    }
    if (matter.responsibility.hold.kind === 'external' && hasActiveExecution(matter, conversations)) {
      return false;
    }
    return true;
  }

  function matterStatusLabel(matter, zh, conversations) {
    if (!matter) return '';
    if (matter.state === 'needs-input') {
      if (!matter.user_input) return t(zh, 'HQ needs to clarify', '待 HQ 明确问题');
      return matter.user_input.answer_id
        ? t(zh, 'Reply saved · HQ following up', '答复已保存 · HQ 跟进中')
        : t(zh, 'Your reply needed', '请你答复');
    }
    if (matter.state === 'completed') return t(zh, 'Completed', '已完成');
    if (matter.state === 'closed') return t(zh, 'Closed', '已结束');
    if (matter.state === 'open') {
      var hold = matter.responsibility && matter.responsibility.hold;
      if (hold) {
        if (hold.kind === 'paused') return t(zh, 'Paused', '已暂缓');
        if (hold.kind === 'refused') return t(zh, 'On hold', '已暂停');
        if (hasActiveExecution(matter, conversations)) return t(zh, 'Following', '跟进中');
        return t(zh, 'Waiting externally', '等待外部');
      }
      return t(zh, 'Following', '跟进中');
    }
    return matter.state || '';
  }

  function formatBriefingAge(seconds, zh) {
    var clamped = Math.max(0, Math.floor(seconds || 0));
    if (clamped < 60) return t(zh, 'just now', '刚刚');
    if (clamped < 3600) {
      var mins = Math.floor(clamped / 60);
      return zh ? mins + ' 分钟' : mins + 'm';
    }
    if (clamped < 86400) {
      var hours = Math.floor(clamped / 3600);
      return zh ? hours + ' 小时' : hours + 'h';
    }
    var days = Math.floor(clamped / 86400);
    return zh ? days + ' 天' : days + 'd';
  }

  function summarizeMatterBriefing(matter, briefing, zh, nowSec) {
    var now = typeof nowSec === 'number' ? nowSec : Math.floor(Date.now() / 1000);
    var liveKnown = !!(briefing && briefing.live_sessions_known);
    var activeCount = briefing ? briefing.active_session_count || 0 : 0;
    var workingCount = briefing ? briefing.working_session_count || 0 : 0;
    var waitingCount = briefing ? briefing.waiting_session_count || 0 : 0;

    var lastAt = (briefing && briefing.last_activity_at) || (matter && matter.updated_at) || 0;
    var idleSec =
      briefing && typeof briefing.idle_seconds === 'number' && briefing.last_activity_at
        ? Math.max(0, briefing.idle_seconds)
        : lastAt > 0 && now > lastAt
        ? now - lastAt
        : 0;

    var health, isStale, humanActionNeeded;
    if (briefing && briefing.health) {
      health = briefing.health;
      isStale = !!briefing.stale;
      humanActionNeeded = !!briefing.human_action_needed;
    } else if (matter.state === 'completed' || matter.state === 'closed') {
      health = 'terminal';
      isStale = false;
      humanActionNeeded = false;
    } else if (matter.state === 'needs-input') {
      var unanswered = !!(matter.user_input && !matter.user_input.answer_id);
      health = unanswered ? 'needs-input' : 'quiet';
      isStale = unanswered && idleSec >= STALE_NO_SESSION_SECONDS;
      humanActionNeeded = unanswered;
    } else if (workingCount > 0 || waitingCount > 0) {
      health = 'active';
      isStale = false;
      humanActionNeeded = waitingCount > 0;
    } else if (
      (liveKnown && activeCount === 0 && idleSec >= STALE_NO_SESSION_SECONDS) ||
      idleSec >= STALE_DEFAULT_SECONDS
    ) {
      health = 'stale';
      isStale = true;
      humanActionNeeded = true;
    } else {
      health = 'quiet';
      isStale = false;
      humanActionNeeded = false;
    }

    var parts = [matterStatusLabel(matter, zh)];
    if (health === 'held') parts.push(t(zh, 'Held on external condition', '等待外部条件'));
    var followingLike =
      matter.state === 'open' ||
      (matter.state === 'needs-input' && !!(matter.user_input && matter.user_input.answer_id));
    if (followingLike) {
      if (isStale && lastAt > 0) {
        var staleAge = formatBriefingAge(idleSec, zh);
        parts.push(zh ? staleAge + '无更新' : 'No updates for ' + staleAge);
      }
      if (liveKnown) {
        if (workingCount > 0) {
          parts.push(
            zh
              ? workingCount + ' 个会话工作中'
              : workingCount + ' session' + (workingCount === 1 ? '' : 's') + ' working',
          );
        } else if (waitingCount > 0) {
          parts.push(
            zh
              ? waitingCount + ' 个会话等待输入'
              : waitingCount + ' session' + (waitingCount === 1 ? '' : 's') + ' waiting',
          );
        } else if (activeCount > 0) {
          parts.push(
            zh
              ? activeCount + ' 个活跃会话'
              : activeCount + ' active session' + (activeCount === 1 ? '' : 's'),
          );
        } else {
          parts.push(t(zh, 'No active sessions', '无活跃会话'));
        }
      }
      if (!isStale && lastAt > 0) {
        var age = formatBriefingAge(idleSec, zh);
        parts.push(idleSec < 60 ? t(zh, 'Updated just now', '刚刚更新') : zh ? age + '前更新' : 'Updated ' + age + ' ago');
      }
    } else if (lastAt > 0 && health !== 'terminal') {
      var age2 = formatBriefingAge(idleSec, zh);
      parts.push(idleSec < 60 ? t(zh, 'Updated just now', '刚刚更新') : zh ? age2 + '前更新' : 'Updated ' + age2 + ' ago');
    }

    var summaryText = ((briefing && briefing.summary) || matter.assessment || '').trim();
    var nextRaw = ((briefing && briefing.next_step) || '').trim();
    var nextStep = nextRaw && nextRaw !== summaryText ? nextRaw : '';

    return {
      statusLine: parts.join(' · '),
      health: health,
      isStale: isStale,
      isNeedsInput: health === 'needs-input',
      isActive: health === 'active',
      humanActionNeeded: humanActionNeeded,
      summaryText: summaryText,
      nextStep: nextStep,
    };
  }

  function resolveDecisionStatus(message, matter, messages) {
    if (message && message.decision_status) return message.decision_status;
    if (!message || message.speaker !== 'hq' || message.kind !== 'decision') return '';
    if (matter && matter.state === 'needs-input' && matter.user_input && matter.user_input.id === message.id) {
      return matter.user_input.answer_id ? 'answered' : 'active';
    }
    var list = Array.isArray(messages) ? messages : [];
    for (var i = 0; i < list.length; i++) {
      var m = list[i];
      if (m.speaker === 'user' && m.delivery !== 'cancelled' && m.reply_to === message.id) return 'answered';
    }
    for (var j = 0; j < list.length; j++) {
      var h = list[j];
      if (h.speaker === 'hq' && h.reply_to === message.id) return 'withdrawn';
    }
    return 'superseded';
  }

  function decisionBadgeLabel(status, zh) {
    if (status === 'withdrawn') return t(zh, 'Withdrawn', '已撤回');
    if (status === 'answered') return t(zh, 'Answered', '已答复');
    if (status === 'superseded') return t(zh, 'Resolved', '已处理');
    return '';
  }

  function structuredPrompt(header, lines, prompt) {
    var g = typeof globalThis !== 'undefined' ? globalThis : (typeof window !== 'undefined' ? window : null);
    if (g && g.GtmuxHQHub && typeof g.GtmuxHQHub.buildHQStructuredPrompt === 'function') {
      return g.GtmuxHQHub.buildHQStructuredPrompt(header, lines, prompt);
    }
    if (typeof module === 'object' && module.exports && typeof require === 'function') {
      try {
        var hub = require('./hq-hub.js');
        if (hub && typeof hub.buildHQStructuredPrompt === 'function') {
          return hub.buildHQStructuredPrompt(header, lines, prompt);
        }
      } catch (e) {}
    }
    var quoteLines = [];
    function pushLines(raw) {
      if (raw == null) return;
      String(raw).split(/\r?\n/).forEach(function (part) {
        var trimmed = part.trim();
        if (trimmed) quoteLines.push('> ' + trimmed);
      });
    }
    pushLines(header);
    if (Array.isArray(lines)) {
      lines.forEach(pushLines);
    } else if (lines != null && lines !== '') {
      pushLines(lines);
    }
    var body = prompt == null ? '' : String(prompt);
    if (!quoteLines.length) return body;
    return quoteLines.join('\n') + '\n\n' + body;
  }

  function matterHeader(title, zh) {
    var cleanTitle = String(title || '').trim();
    if (zh) return '**【事项】**' + cleanTitle;
    return '**[Matter]**' + (cleanTitle ? ' ' + cleanTitle : '');
  }

  function humanInputPrompt(questionPrompt, choice, zh) {
    var rawPrompt = String(questionPrompt || '').trim();
    var parts = rawPrompt
      ? rawPrompt.split(/\r?\n/).map(function (l) { return l.trim(); }).filter(Boolean)
      : [];
    var first = parts[0] || '';
    var rest = parts.slice(1);
    var header = zh
      ? '**【待确认问题】**' + first
      : '**[Matter · Question]**' + (first ? ' ' + first : '');
    var reply = choice != null && String(choice).trim()
      ? String(choice)
      : (zh ? '我的回复：' : 'My reply: ');
    return structuredPrompt(header, rest, reply);
  }

  function statusCheckPrompt(title, zh) {
    var body = zh
      ? '请核查该事项的最新进展，并按「目标与结论 → 当前进展与卡点 → 是否需要我介入」给出简洁进展简报。'
      : 'Please check the latest status of this matter and reply with a concise status briefing: goal & verdict, current progress & blockers, and whether my input is needed.';
    return structuredPrompt(matterHeader(title, zh), [], body);
  }

  function guidancePrompt(title, zh) {
    return structuredPrompt(matterHeader(title, zh), [], zh ? '补充指示：' : 'My guidance: ');
  }

  function lifecyclePrompt(title, target, zh) {
    var body;
    if (target === 'completed') {
      body = zh ? '请核验并将该事项标记为已完成。' : 'Please verify and mark this matter as completed.';
    } else if (target === 'closed') {
      body = zh ? '请结束事项，不再继续跟进。' : 'Please close this matter and stop following up.';
    } else {
      body = zh ? '请重新开启并继续跟进该事项。' : 'Please reopen and continue following this matter.';
    }
    return structuredPrompt(matterHeader(title, zh), [], body);
  }

  function makeEl(doc, tag, cls, text) {
    var node = doc.createElement(tag);
    if (cls) node.className = cls;
    if (text != null) node.textContent = text;
    return node;
  }

  function makeChevronIcon(doc, size) {
    var px = Math.max(14, Number(size) || 14);
    var svg = typeof doc.createElementNS === 'function'
      ? doc.createElementNS('http://www.w3.org/2000/svg', 'svg')
      : doc.createElement('svg');
    svg.setAttribute('class', 'hq-board-chevron');
    svg.setAttribute('viewBox', '0 0 24 24');
    svg.setAttribute('width', String(px));
    svg.setAttribute('height', String(px));
    svg.setAttribute('fill', 'none');
    svg.setAttribute('stroke', 'currentColor');
    svg.setAttribute('stroke-width', '2.1');
    svg.setAttribute('stroke-linecap', 'round');
    svg.setAttribute('stroke-linejoin', 'round');
    svg.setAttribute('aria-hidden', 'true');
    svg.setAttribute('focusable', 'false');
    var poly = typeof doc.createElementNS === 'function'
      ? doc.createElementNS('http://www.w3.org/2000/svg', 'polyline')
      : doc.createElement('polyline');
    poly.setAttribute('points', '9 6 15 12 9 18');
    svg.appendChild(poly);
    return svg;
  }

  function renderMatterList(doc, workspace, opts) {
    var zh = !!(opts && opts.zh);
    var afterBlocking = opts && opts.afterBlocking ? opts.afterBlocking : null;
    var root = makeEl(doc, 'div', 'hq-matters-list');
    var matters = (workspace && Array.isArray(workspace.matters) ? workspace.matters : []).filter(function (m) {
      return !m.merged_into;
    });
    if (!matters.length) {
      if (afterBlocking) root.appendChild(afterBlocking);
      root.appendChild(makeEl(doc, 'p', 'hq-matters-empty', t(zh, 'No HQ matters recorded yet.', '暂时还没有登记的 HQ 事项。')));
      return root;
    }
    var groups = [
      { key: 'needs-input', label: t(zh, 'Needs your decision · Blocking', '待你拍板 · 阻塞待决'), collapsible: false, items: [] },
      { key: 'open', label: t(zh, 'Following', '正在跟进'), collapsible: false, items: [] },
      { key: 'on-hold', label: t(zh, 'On hold', '等待与暂缓'), collapsible: true, items: [] },
      { key: 'ended', label: t(zh, 'Recently ended', '最近结束'), collapsible: false, items: [] },
    ];
    var conversations = workspace && Array.isArray(workspace.conversations) ? workspace.conversations : [];
    matters.forEach(function (m) {
      if (m.state === 'needs-input' && m.user_input && !m.user_input.answer_id) groups[0].items.push(m);
      else if (isHeldMatter(m, conversations)) groups[2].items.push(m);
      else if (m.state === 'open' || m.state === 'needs-input') groups[1].items.push(m);
      else groups[3].items.push(m);
    });
    var insertedAfterBlocking = false;
    groups.forEach(function (g) {
      if (g.key !== 'needs-input' && afterBlocking && !insertedAfterBlocking) {
        root.appendChild(afterBlocking);
        insertedAfterBlocking = true;
      }
      if (!g.items.length) return;
      var secCls = g.collapsible
        ? 'hq-matters-group hq-matters-group-held'
        : g.key === 'needs-input'
        ? 'hq-matters-group hq-matters-group-blocking'
        : 'hq-matters-group';
      var sec = g.collapsible
        ? makeEl(doc, 'details', secCls)
        : makeEl(doc, 'section', secCls);
      sec.setAttribute('data-group', g.key);
      if (g.collapsible) {
        var summary = makeEl(doc, 'summary', 'hq-matters-group-title hq-matters-group-summary');
        summary.appendChild(makeChevronIcon(doc, 14));
        summary.appendChild(makeEl(doc, 'span', '', g.label + ' (' + g.items.length + ')'));
        sec.appendChild(summary);
      } else {
        sec.appendChild(makeEl(doc, 'h4', 'hq-matters-group-title', g.label + ' (' + g.items.length + ')'));
      }
      var grid = makeEl(doc, 'div', 'hq-matters-grid');
      g.items.forEach(function (m) {
        var btn = makeEl(doc, 'button', 'hq-matter-row');
        btn.type = 'button';
        btn.setAttribute('data-matter-id', m.id);
        btn.appendChild(makeEl(doc, 'span', 'hq-matter-row-title', m.title));
        btn.appendChild(makeEl(doc, 'span', 'hq-matter-row-meta', matterStatusLabel(m, zh, conversations)));
        btn.onclick = function () {
          if (opts && typeof opts.onSelect === 'function') opts.onSelect(m.id);
        };
        grid.appendChild(btn);
      });
      sec.appendChild(grid);
      root.appendChild(sec);
      if (g.key === 'needs-input' && afterBlocking && !insertedAfterBlocking) {
        root.appendChild(afterBlocking);
        insertedAfterBlocking = true;
      }
    });
    if (afterBlocking && !insertedAfterBlocking) {
      root.appendChild(afterBlocking);
    }
    return root;
  }

  function renderMatterDetail(doc, detail, opts) {
    var zh = !!(opts && opts.zh);
    var nowSec = opts && typeof opts.nowSec === 'number' ? opts.nowSec : undefined;
    var canPrefill = !!(opts && opts.canPrefill && typeof opts.onPrefill === 'function');
    var root = makeEl(doc, 'div', 'hq-matter-detail');
    var matter = detail && detail.matter;
    if (!matter) {
      root.appendChild(makeEl(doc, 'p', 'hq-matters-empty', t(zh, 'Matter unavailable.', '事项暂不可读。')));
      return root;
    }

    if (opts && typeof opts.onBack === 'function') {
      var back = makeEl(doc, 'button', 'dialog-secondary hq-matter-back');
      back.type = 'button';
      var svg = typeof doc.createElementNS === 'function'
        ? doc.createElementNS('http://www.w3.org/2000/svg', 'svg')
        : doc.createElement('svg');
      svg.setAttribute('class', 'hq-hub-svg-icon hq-hub-svg-left');
      svg.setAttribute('viewBox', '0 0 24 24');
      svg.setAttribute('width', '14');
      svg.setAttribute('height', '14');
      svg.setAttribute('fill', 'none');
      svg.setAttribute('stroke', 'currentColor');
      svg.setAttribute('stroke-width', '2');
      svg.setAttribute('stroke-linecap', 'round');
      svg.setAttribute('stroke-linejoin', 'round');
      svg.setAttribute('aria-hidden', 'true');
      svg.setAttribute('focusable', 'false');
      var poly = typeof doc.createElementNS === 'function'
        ? doc.createElementNS('http://www.w3.org/2000/svg', 'polyline')
        : doc.createElement('polyline');
      poly.setAttribute('points', '15 18 9 12 15 6');
      svg.appendChild(poly);
      back.appendChild(svg);
      back.appendChild(makeEl(doc, 'span', '', t(zh, 'All matters', '返回事项列表')));
      back.onclick = opts.onBack;
      root.appendChild(back);
    }

    root.appendChild(makeEl(doc, 'h3', 'hq-matter-title', matter.title));

    // Pending human decision card stays prominently at the top.
    if (matter.state === 'needs-input') {
      var q = matter.user_input;
      var qCard = makeEl(doc, 'section', 'hq-human-input-card');
      qCard.setAttribute('data-testid', 'hq-current-human-request');
      qCard.appendChild(
        makeEl(
          doc,
          'div',
          'hq-card-kicker',
          q && q.answer_id
            ? t(zh, 'Reply saved', '答复已保存')
            : !q
            ? t(zh, 'HQ needs to clarify', '待 HQ 明确问题')
            : t(zh, 'Your decision needed', '请你拍板'),
        ),
      );
      qCard.appendChild(
        makeEl(
          doc,
          'div',
          'hq-human-prompt',
          q
            ? q.prompt
            : t(
                zh,
                'This older record has no specific question. HQ needs to check whether it still needs your input.',
                '这条旧记录没有具体问题和选项，需要 HQ 先核对是否仍需你处理。',
              ),
        ),
      );
      if (q && !q.answer_id) {
        if (q.why) qCard.appendChild(makeEl(doc, 'p', 'hq-human-why', q.why));
        if (q.impact) {
          var impactDetails = makeEl(doc, 'details', 'hq-human-impact');
          var impactSummary = makeEl(doc, 'summary', 'hq-human-impact-summary');
          impactSummary.appendChild(makeChevronIcon(doc, 14));
          impactSummary.appendChild(makeEl(doc, 'span', '', t(zh, 'Scope and impact', '范围与影响')));
          impactDetails.appendChild(impactSummary);
          impactDetails.appendChild(makeEl(doc, 'p', '', q.impact));
          qCard.appendChild(impactDetails);
        }
        if (Array.isArray(q.choices) && q.choices.length) {
          var choices = makeEl(doc, 'div', 'hq-human-choices');
          q.choices.forEach(function (choice) {
            var cBtn = makeEl(doc, 'button', 'dialog-secondary hq-choice-btn', choice);
            cBtn.type = 'button';
            cBtn.disabled = !canPrefill;
            cBtn.onclick = function () {
              if (canPrefill) opts.onPrefill(humanInputPrompt(q.prompt, choice, zh));
            };
            choices.appendChild(cBtn);
          });
          qCard.appendChild(choices);
        }
      }
      root.appendChild(qCard);
    }

    // Situation Briefing Card
    var briefing = summarizeMatterBriefing(matter, detail.projection && detail.projection.briefing, zh, nowSec);
    var tone = briefing.isNeedsInput ? 'is-needs-input' : briefing.isStale ? 'is-stale' : briefing.isActive ? 'is-active' : 'is-neutral';
    var card = makeEl(doc, 'section', 'hq-briefing-card ' + tone);
    card.setAttribute('data-testid', 'hq-matter-briefing-card');
    var head = makeEl(doc, 'div', 'hq-briefing-head');
    var statusEl = makeEl(doc, 'span', 'hq-briefing-status', briefing.statusLine);
    statusEl.setAttribute('data-testid', 'hq-briefing-status-line');
    head.appendChild(statusEl);
    var actionBadgeText = briefing.isNeedsInput
      ? t(zh, 'Decision needed', '请你拍板')
      : briefing.humanActionNeeded
      ? t(zh, 'Review suggested', '建议你介入')
      : briefing.health === 'terminal'
      ? t(zh, 'Ended', '已收口')
      : t(zh, 'No action needed', '暂无需介入');
    var badgeEl = makeEl(doc, 'span', 'hq-briefing-badge', actionBadgeText);
    badgeEl.setAttribute('data-testid', 'hq-briefing-action-badge');
    head.appendChild(badgeEl);
    card.appendChild(head);
    card.appendChild(
      makeEl(
        doc,
        'p',
        'hq-briefing-summary',
        briefing.summaryText ||
          t(zh, 'No summary recorded yet. Use Check latest status to ask HQ for a briefing.', '尚无当前评估，可点击「核查最新进度」向 HQ 获取最新进展简报。'),
      ),
    );
    if (briefing.nextStep) {
      card.appendChild(makeEl(doc, 'p', 'hq-briefing-next', t(zh, 'Next: ', '下一步：') + briefing.nextStep));
    }
    root.appendChild(card);

    // Explicit HITL Action Bar (read-only prefill into HQ composer; closure requires inline confirmation)
    var bar = makeEl(doc, 'div', 'hq-action-bar');
    bar.setAttribute('data-testid', 'hq-matter-action-bar');
    var confirmSlot = makeEl(doc, 'div', 'hq-confirm-slot');
    confirmSlot.hidden = true;

    function showConfirm(target) {
      confirmSlot.innerHTML = '';
      confirmSlot.hidden = false;
      var msg =
        target === 'completed'
          ? t(zh, 'Prepare completion instruction for “' + matter.title + '” in HQ composer?', '确认在 HQ 输入框填入「' + matter.title + '」的标记完成指令？')
          : t(zh, 'Prepare close instruction for “' + matter.title + '” in HQ composer?', '确认在 HQ 输入框填入「' + matter.title + '」的结束事项指令？');
      confirmSlot.appendChild(makeEl(doc, 'p', 'hq-confirm-text', msg));
      var btns = makeEl(doc, 'div', 'hq-confirm-actions');
      var okBtn = makeEl(
        doc,
        'button',
        'dialog-primary',
        target === 'completed' ? t(zh, 'Confirm complete', '确认标记完成') : t(zh, 'Confirm close', '确认结束事项'),
      );
      okBtn.type = 'button';
      okBtn.setAttribute('data-testid', 'hq-confirm-' + target);
      okBtn.onclick = function () {
        confirmSlot.hidden = true;
        if (canPrefill) opts.onPrefill(lifecyclePrompt(matter.title, target, zh));
      };
      var cancelBtn = makeEl(doc, 'button', 'dialog-secondary', t(zh, 'Cancel', '取消'));
      cancelBtn.type = 'button';
      cancelBtn.onclick = function () {
        confirmSlot.hidden = true;
      };
      btns.appendChild(cancelBtn);
      btns.appendChild(okBtn);
      confirmSlot.appendChild(btns);
    }

    var isActiveMatter = matter.state === 'open' || matter.state === 'needs-input';
    function addAction(id, label, handler) {
      var b = makeEl(doc, 'button', 'dialog-secondary hq-action-btn', label);
      b.type = 'button';
      b.setAttribute('data-testid', id);
      b.disabled = !canPrefill;
      b.onclick = handler;
      bar.appendChild(b);
    }

    if (isActiveMatter) {
      addAction('hq-action-check-status', t(zh, 'Check latest status', '核查最新进度'), function () {
        if (canPrefill) opts.onPrefill(statusCheckPrompt(matter.title, zh));
      });
      addAction('hq-action-add-guidance', t(zh, 'Add guidance', '补充指示'), function () {
        if (canPrefill) opts.onPrefill(guidancePrompt(matter.title, zh));
      });
      addAction('hq-action-mark-completed', t(zh, 'Mark completed', '标记完成'), function () {
        showConfirm('completed');
      });
      addAction('hq-action-close-matter', t(zh, 'Close matter', '结束事项'), function () {
        showConfirm('closed');
      });
    } else {
      addAction('hq-action-reopen-matter', t(zh, 'Continue following', '继续跟进'), function () {
        if (canPrefill) opts.onPrefill(lifecyclePrompt(matter.title, 'open', zh));
      });
    }
    root.appendChild(bar);
    root.appendChild(confirmSlot);
    if (!canPrefill) {
      root.appendChild(
        makeEl(
          doc,
          'p',
          'hq-readonly-hint',
          t(zh, 'Read-only view: open a writable HQ session to send instructions.', '只读视图：需打开可输入的 HQ 会话以发送指令。'),
        ),
      );
    }

    // Denoised Timeline
    var timeline = makeEl(doc, 'div', 'hq-timeline');
    timeline.appendChild(makeEl(doc, 'h4', 'hq-matters-group-title', t(zh, 'Updates', '进展与对话')));
    var messages = Array.isArray(detail.messages) ? detail.messages : [];
    if (!messages.length) {
      timeline.appendChild(makeEl(doc, 'p', 'hq-matters-empty', t(zh, 'No updates recorded yet.', '暂无进展记录。')));
    }
    messages.forEach(function (message) {
      var decStatus = resolveDecisionStatus(message, matter, messages);
      var decBadge = decisionBadgeLabel(decStatus, zh);
      if (decBadge) {
        var det = makeEl(doc, 'details', 'hq-historical-decision');
        det.setAttribute('data-testid', 'hq-historical-decision-' + message.id);
        var sum = makeEl(doc, 'summary', 'hq-historical-decision-summary');
        sum.appendChild(makeChevronIcon(doc, 14));
        sum.appendChild(makeEl(doc, 'span', 'hq-decision-badge', decBadge));
        var firstLine = (message.body || '').split('\n').map(function (l) { return l.trim(); }).filter(Boolean)[0] || '';
        sum.appendChild(makeEl(doc, 'span', 'hq-historical-decision-preview', firstLine));
        det.appendChild(sum);
        det.appendChild(makeEl(doc, 'div', 'hq-historical-decision-body', message.body || ''));
        timeline.appendChild(det);
        return;
      }
      var item = makeEl(doc, 'article', 'hq-timeline-item');
      item.appendChild(
        makeEl(
          doc,
          'div',
          'hq-timeline-meta',
          (message.speaker === 'hq' ? 'gtmux HQ' : t(zh, 'You', '你')) +
            (message.at ? ' · ' + new Date(message.at * 1000).toLocaleString(zh ? 'zh-CN' : 'en-US') : ''),
        ),
      );
      item.appendChild(makeEl(doc, 'div', 'hq-timeline-body', message.body || ''));
      timeline.appendChild(item);
    });
    root.appendChild(timeline);
    return root;
  }

  return {
    matterStatusLabel: matterStatusLabel,
    formatBriefingAge: formatBriefingAge,
    summarizeMatterBriefing: summarizeMatterBriefing,
    resolveDecisionStatus: resolveDecisionStatus,
    decisionBadgeLabel: decisionBadgeLabel,
    humanInputPrompt: humanInputPrompt,
    statusCheckPrompt: statusCheckPrompt,
    guidancePrompt: guidancePrompt,
    lifecyclePrompt: lifecyclePrompt,
    renderMatterList: renderMatterList,
    renderMatterDetail: renderMatterDetail,
  };
});
