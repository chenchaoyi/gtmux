// Owner-only Session Insights renderer shared between the Web UI and Node unit
// tests. Deterministic analytics plus opt-in redacted Coaching Review.
(function (root, factory) {
  if (typeof module === 'object' && module.exports) {
    module.exports = factory();
  } else {
    root.GtmuxHQInsights = factory();
  }
})(typeof globalThis !== 'undefined' ? globalThis : this, function () {
  'use strict';

  var SVG_NS = 'http://www.w3.org/2000/svg';
  var BUCKET_ORDER = ['grounded', 'structured', 'medium', 'short_vague'];
  var DAY_LABELS_EN = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];
  var DAY_LABELS_ZH = ['一', '二', '三', '四', '五', '六', '日'];
  var DAY_FULL_EN = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday', 'Sunday'];
  var DAY_FULL_ZH = ['周一', '周二', '周三', '周四', '周五', '周六', '周日'];

  function t(zh, en, cn) {
    return zh ? cn : en;
  }

  function makeEl(doc, tag, cls, text) {
    var node = doc.createElement(tag);
    if (cls) node.className = cls;
    if (text != null) node.textContent = String(text);
    return node;
  }

  function makeSvgEl(doc, tag, attrs) {
    var node = typeof doc.createElementNS === 'function'
      ? doc.createElementNS(SVG_NS, tag)
      : doc.createElement(tag);
    if (attrs) {
      Object.keys(attrs).forEach(function (k) {
        node.setAttribute(k, String(attrs[k]));
      });
    }
    return node;
  }

  function makeChevronSvg(doc, open) {
    var svg = makeSvgEl(doc, 'svg', {
      class: 'hq-ins-chevron' + (open ? ' is-open' : ''),
      viewBox: '0 0 24 24',
      width: '14',
      height: '14',
      fill: 'none',
      stroke: 'currentColor',
      'stroke-width': '2.1',
      'stroke-linecap': 'round',
      'stroke-linejoin': 'round',
      'aria-hidden': 'true',
      focusable: 'false',
    });
    svg.appendChild(makeSvgEl(doc, 'polyline', {points: '9 6 15 12 9 18'}));
    return svg;
  }

  function makeRefreshSvg(doc) {
    var svg = makeSvgEl(doc, 'svg', {
      class: 'hq-ins-icon',
      viewBox: '0 0 24 24',
      width: '14',
      height: '14',
      fill: 'none',
      stroke: 'currentColor',
      'stroke-width': '2',
      'stroke-linecap': 'round',
      'stroke-linejoin': 'round',
      'aria-hidden': 'true',
      focusable: 'false',
    });
    svg.appendChild(makeSvgEl(doc, 'path', {d: 'M21 12a9 9 0 1 1-2.64-6.36'}));
    svg.appendChild(makeSvgEl(doc, 'polyline', {points: '21 3 21 9 15 9'}));
    return svg;
  }

  function makeFindingSvg(doc) {
    var svg = makeSvgEl(doc, 'svg', {
      class: 'hq-ins-finding-icon',
      viewBox: '0 0 24 24',
      width: '15',
      height: '15',
      fill: 'none',
      stroke: 'currentColor',
      'stroke-width': '1.9',
      'stroke-linecap': 'round',
      'stroke-linejoin': 'round',
      'aria-hidden': 'true',
      focusable: 'false',
    });
    svg.appendChild(makeSvgEl(doc, 'circle', {cx: '12', cy: '12', r: '9'}));
    svg.appendChild(makeSvgEl(doc, 'path', {d: 'M12 10v6'}));
    svg.appendChild(makeSvgEl(doc, 'path', {d: 'M12 7.5h.01'}));
    return svg;
  }

  function makeStrokeSvg(doc, cls, size) {
    var s = String(size || 14);
    return makeSvgEl(doc, 'svg', {
      class: cls || 'hq-ins-icon',
      viewBox: '0 0 24 24',
      width: s,
      height: s,
      fill: 'none',
      stroke: 'currentColor',
      'stroke-width': '1.9',
      'stroke-linecap': 'round',
      'stroke-linejoin': 'round',
      'aria-hidden': 'true',
      focusable: 'false',
    });
  }

  function makeShieldSvg(doc) {
    var svg = makeStrokeSvg(doc, 'hq-ins-icon', 14);
    svg.appendChild(makeSvgEl(doc, 'path', {d: 'M12 3l7 3v5c0 4.5-3 8.4-7 10-4-1.6-7-5.5-7-10V6l7-3z'}));
    svg.appendChild(makeSvgEl(doc, 'path', {d: 'M9.5 12.2l1.8 1.8 3.6-3.8'}));
    return svg;
  }

  function makeCheckCircleSvg(doc) {
    var svg = makeStrokeSvg(doc, 'hq-ins-col-icon', 15);
    svg.appendChild(makeSvgEl(doc, 'circle', {cx: '12', cy: '12', r: '9'}));
    svg.appendChild(makeSvgEl(doc, 'path', {d: 'M8.8 12.3l2.2 2.2 4.3-4.6'}));
    return svg;
  }

  function makeAlertSvg(doc) {
    var svg = makeStrokeSvg(doc, 'hq-ins-col-icon', 15);
    svg.appendChild(makeSvgEl(doc, 'path', {d: 'M10.3 4.2L2.8 17.5a2 2 0 0 0 1.7 3h15a2 2 0 0 0 1.7-3L13.7 4.2a2 2 0 0 0-3.4 0z'}));
    svg.appendChild(makeSvgEl(doc, 'path', {d: 'M12 9.5v4.2'}));
    svg.appendChild(makeSvgEl(doc, 'path', {d: 'M12 17h.01'}));
    return svg;
  }

  function makeCompassSvg(doc) {
    var svg = makeStrokeSvg(doc, 'hq-ins-col-icon', 15);
    svg.appendChild(makeSvgEl(doc, 'circle', {cx: '12', cy: '12', r: '9'}));
    svg.appendChild(makeSvgEl(doc, 'polygon', {points: '15.6 8.4 13.7 13.7 8.4 15.6 10.3 10.3 15.6 8.4'}));
    return svg;
  }

  function makeBookmarkSvg(doc, saved) {
    var svg = makeStrokeSvg(doc, 'hq-ins-icon', 14);
    if (saved) {
      svg.appendChild(makeSvgEl(doc, 'path', {d: 'M5 12.5l4.5 4.5L19 7.5'}));
    } else {
      svg.appendChild(makeSvgEl(doc, 'path', {d: 'M6 4h12v16l-6-4-6 4V4z'}));
    }
    return svg;
  }

  function makeChatSvg(doc) {
    var svg = makeStrokeSvg(doc, 'hq-ins-icon', 14);
    svg.appendChild(makeSvgEl(doc, 'path', {d: 'M21 12a8 8 0 0 1-8 8H5l-2 2V12a8 8 0 0 1 8-8h2a8 8 0 0 1 8 8z'}));
    return svg;
  }

  function formatCount(n) {
    var safe = Math.max(0, Math.round(Number(n) || 0));
    return String(safe).replace(/\B(?=(\d{3})+(?!\d))/g, ',');
  }

  function formatTokens(n) {
    var safe = Math.max(0, Number(n) || 0);
    if (safe >= 1e9) return (safe / 1e9).toFixed(1).replace(/\.0$/, '') + 'B';
    if (safe >= 1e6) return (safe / 1e6).toFixed(1).replace(/\.0$/, '') + 'M';
    if (safe >= 1e3) return (safe / 1e3).toFixed(1).replace(/\.0$/, '') + 'K';
    return String(Math.round(safe));
  }

  function formatBytes(n) {
    var safe = Math.max(0, Number(n) || 0);
    if (safe >= 1048576) return (safe / 1048576).toFixed(1) + ' MB';
    if (safe >= 1024) return (safe / 1024).toFixed(1) + ' KB';
    return Math.round(safe) + ' B';
  }

  function formatPct(rate) {
    var num = Number(rate);
    if (!isFinite(num) || num <= 0) return '0%';
    if (num > 1) num = 1;
    var pct = Math.round(num * 1000) / 10;
    return (pct % 1 === 0 ? pct.toFixed(0) : pct.toFixed(1)) + '%';
  }

  function formatDecimal(val) {
    var num = Number(val);
    if (!isFinite(num) || num <= 0) return '0';
    var rounded = Math.round(num * 10) / 10;
    return rounded % 1 === 0 ? rounded.toFixed(0) : rounded.toFixed(1);
  }

  function pad2(n) {
    var v = Math.max(0, Math.floor(Number(n) || 0));
    return v < 10 ? '0' + v : String(v);
  }

  function formatHourRange(start, end) {
    return pad2(start % 24) + ':00–' + pad2(end % 24) + ':00';
  }

  function formatTimestamp(sec) {
    var ts = Number(sec) || 0;
    if (ts <= 0) return '';
    var d = new Date(ts * 1000);
    if (isNaN(d.getTime())) return '';
    return pad2(d.getMonth() + 1) + '-' + pad2(d.getDate()) + ' ' + pad2(d.getHours()) + ':' + pad2(d.getMinutes());
  }

  function shortSessionId(id) {
    var s = String(id || '').trim();
    if (s.length <= 14) return s;
    return s.slice(0, 12) + '…';
  }

  function bucketLabel(id, zh) {
    if (id === 'grounded') return t(zh, 'Grounded (files / logs / images)', '具象上下文（文件/报错/截图）');
    if (id === 'structured') return t(zh, 'Structured (detailed / multi-line)', '结构化长指令');
    if (id === 'medium') return t(zh, 'Medium (single intent)', '中等单意图');
    if (id === 'short_vague') return t(zh, 'Short (<20 chars)', '短提示（不足 20 字）');
    return String(id || '');
  }

  function reasonLabel(reason, zh) {
    var raw = String(reason || '').trim();
    if (!raw) return '';
    if (raw === 'long_rework_session') return t(zh, 'Long rework session', '长返工会话');
    var idx = raw.indexOf(':');
    if (idx > 0) {
      var key = raw.slice(0, idx);
      var val = raw.slice(idx + 1);
      if (key === 'tool_loop') return zh ? '工具循环 ×' + val : 'Tool loop ×' + val;
      if (key === 'high_rework') return zh ? '高返工 ' + val : 'High rework ' + val;
      if (key === 'tool_errors') return zh ? '工具报错 ×' + val : 'Tool errors ×' + val;
    }
    return raw;
  }

  function heatmapLevel(val, maxCell) {
    var v = Number(val) || 0;
    var max = Number(maxCell) || 0;
    if (v <= 0 || max <= 0) return 0;
    var ratio = v / max;
    if (ratio <= 0.25) return 1;
    if (ratio <= 0.50) return 2;
    if (ratio <= 0.75) return 3;
    return 4;
  }

  function normalizeIdMap(input) {
    var out = Object.create(null);
    if (!input) return out;
    if (Array.isArray(input)) {
      input.forEach(function (id) {
        if (id) out[String(id)] = true;
      });
    } else if (typeof input === 'object') {
      Object.keys(input).forEach(function (k) {
        if (input[k]) out[k] = true;
      });
    }
    return out;
  }

  function normalizeState(state) {
    var st = state && typeof state === 'object' ? state : {};
    var data = st.data || st.report || (st.summary ? st : null);
    var days = st.days != null ? Number(st.days) : (data && data.days != null ? Number(data.days) : 30);
    if (!isFinite(days) || days < 0) days = 30;
    var review = st.review !== undefined ? st.review : (data && data.latest_review ? data.latest_review : null);
    return {
      loading: !!st.loading,
      error: st.error ? String(st.error) : '',
      data: data,
      days: days,
      agent: st.agent != null ? String(st.agent) : (data && data.filter_agent ? String(data.filter_agent) : ''),
      project: st.project != null ? String(st.project) : (data && data.filter_project ? String(data.filter_project) : ''),
      showDormant: !!st.showDormant,
      review: review,
      reviewLoading: !!st.reviewLoading,
      reviewError: st.reviewError ? String(st.reviewError) : '',
      kbError: st.kbError ? String(st.kbError) : '',
      savingRecIds: normalizeIdMap(st.savingRecIds),
      savedRecIds: normalizeIdMap(st.savedRecIds),
    };
  }

  function recommendationKindLabel(kind, zh) {
    var k = String(kind || '').trim();
    if (k === 'kb_rule') return t(zh, 'KB rule', 'KB 规则');
    if (k === 'skill_prune') return t(zh, 'Skill hygiene', 'Skill 精简');
    if (k === 'workflow_fix') return t(zh, 'Workflow', '工作流');
    return k;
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

  function reviewScopeLabel(review, zh) {
    return review && Number(review.days) > 0
      ? (zh ? '近 ' + review.days + ' 天' : review.days + 'd')
      : (zh ? '全部窗口' : 'all-time');
  }

  function buildDiscussPrompt(rec, review, zh) {
    var title = String((rec && rec.title) || '').trim();
    var topic = String((rec && rec.topic) || '').trim();
    var lesson = String((rec && rec.lesson) || '').trim();
    var evidence = String((rec && rec.evidence) || '').trim();
    var scope = reviewScopeLabel(review, zh);
    var meta = topic ? scope + ' · @' + topic : scope;
    var header = zh
      ? '**【会话洞察 · 建议】**（' + meta + '）'
      : '**[Session Insights · Recommendation]** (' + meta + ')';
    var lines = [];
    if (title) lines.push(title);
    if (lesson) lines.push('- ' + lesson);
    if (evidence) lines.push((zh ? '- 依据：' : '- Evidence: ') + evidence);
    return structuredPrompt(header, lines, zh ? '我的想法 / 问题：' : 'My thoughts / question: ');
  }

  function buildReviewDiscussPrompt(review, zh) {
    var scope = reviewScopeLabel(review, zh);
    var headline = String((review && review.headline) || '').trim();
    var header = zh
      ? '**【会话洞察 · 深度复盘】**（' + scope + '）'
      : '**[Session Insights · Coaching Review]** (' + scope + ')';
    var lines = headline ? [headline] : [];
    return structuredPrompt(header, lines, zh ? '我的想法 / 问题：' : 'My thoughts / question: ');
  }

  function buildReviewItemList(doc, items, emptyText, isImprovements, zh) {
    var list = makeEl(doc, 'div', 'hq-ins-review-list');
    if (!items.length) {
      list.appendChild(makeEl(doc, 'p', 'hq-ins-empty-inline', emptyText));
      return list;
    }
    items.forEach(function (item) {
      if (!item) return;
      var sev = String(item.severity || '').trim();
      var box = makeEl(doc, 'article', 'hq-ins-review-item');
      box.setAttribute('data-testid', isImprovements ? 'hq-ins-improvement-item' : 'hq-ins-strength-item');

      var top = makeEl(doc, 'div', 'hq-ins-review-item-head');
      top.appendChild(makeEl(doc, 'div', 'hq-ins-review-item-title', item.title || ''));
      if (isImprovements && sev === 'high') {
        top.appendChild(makeEl(doc, 'strong', 'hq-ins-review-metric', t(zh, 'High priority', '优先处理')));
      }
      if (item.metric) {
        top.appendChild(makeEl(doc, 'span', 'hq-ins-review-metric', item.metric));
      }
      box.appendChild(top);

      if (item.detail) {
        box.appendChild(makeEl(doc, 'p', 'hq-ins-review-detail', item.detail));
      }
      if (item.evidence && String(item.evidence).trim() !== String(item.metric || '').trim()) {
        box.appendChild(makeEl(doc, 'div', 'hq-ins-review-evidence', item.evidence));
      }
      list.appendChild(box);
    });
    return list;
  }

  function buildCoachingCard(doc, st, zh, opts) {
    var review = st.review && typeof st.review === 'object' ? st.review : null;
    var card = makeEl(doc, 'section', 'hq-ins-card hq-ins-coaching');
    card.setAttribute('data-testid', 'hq-ins-coaching');

    var head = makeEl(doc, 'div', 'hq-ins-coaching-head');
    var titleWrap = makeEl(doc, 'div', 'hq-ins-coaching-title-wrap');
    titleWrap.appendChild(makeEl(doc, 'h4', 'hq-ins-card-title', t(zh, 'Session review', '会话复盘')));

    var redactedHits = review ? Math.max(0, Math.round(Number(review.redacted_hits) || 0)) : 0;
    var privacyLabel = review
      ? (zh ? '本地已脱敏 ' + formatCount(redactedHits) + ' 处' : '' + formatCount(redactedHits) + ' masked locally')
      : t(zh, 'Local masking', '本地脱敏');
    var privacyPill = makeEl(doc, 'span', 'hq-ins-privacy-pill');
    privacyPill.setAttribute('data-testid', 'hq-ins-privacy-pill');
    privacyPill.appendChild(makeShieldSvg(doc));
    privacyPill.appendChild(makeEl(doc, 'span', '', privacyLabel));
    titleWrap.appendChild(privacyPill);
    head.appendChild(titleWrap);

    var actions = makeEl(doc, 'div', 'hq-ins-coaching-actions');
    if (review && typeof opts.onDiscussHQ === 'function') {
      var reviewDiscussBtn = makeEl(doc, 'button', 'hq-ins-rec-btn is-discuss');
      reviewDiscussBtn.type = 'button';
      reviewDiscussBtn.setAttribute('data-ins-action', 'discuss-review-hq');
      reviewDiscussBtn.setAttribute('data-testid', 'hq-ins-discuss-review-hq');
      reviewDiscussBtn.appendChild(makeChatSvg(doc));
      reviewDiscussBtn.appendChild(makeEl(doc, 'span', '', t(zh, 'Discuss with HQ', '与 HQ 讨论')));
      reviewDiscussBtn.onclick = function () {
        opts.onDiscussHQ(buildReviewDiscussPrompt(review, zh), null, review);
      };
      actions.appendChild(reviewDiscussBtn);
    }
    var genBtn = makeEl(doc, 'button', 'hq-ins-coaching-btn');
    genBtn.type = 'button';
    genBtn.disabled = st.reviewLoading;
    genBtn.setAttribute('data-ins-action', 'generate-review');
    genBtn.setAttribute('data-testid', 'hq-ins-generate-review');
    if (review) genBtn.appendChild(makeRefreshSvg(doc));
    var btnLabel = st.reviewLoading
      ? t(zh, 'Generating…', '正在生成…')
      : (review ? t(zh, 'Regenerate', '重新生成') : t(zh, 'Generate review', '生成复盘'));
    genBtn.appendChild(makeEl(doc, 'span', '', btnLabel));
    genBtn.onclick = function () {
      if (genBtn.disabled) return;
      if (typeof opts.onGenerateReview === 'function') opts.onGenerateReview();
    };
    actions.appendChild(genBtn);
    head.appendChild(actions);
    card.appendChild(head);

    var inlineErr = st.reviewError || st.kbError;
    if (inlineErr) {
      var errEl = makeEl(doc, 'div', 'hq-ins-coaching-error', inlineErr);
      errEl.setAttribute('role', 'alert');
      errEl.setAttribute('data-testid', 'hq-ins-coaching-error');
      card.appendChild(errEl);
    }

    if (!review) {
      var emptyWrap = makeEl(doc, 'div', 'hq-ins-coaching-empty');
      emptyWrap.setAttribute('data-testid', 'hq-ins-coaching-empty');
      emptyWrap.appendChild(makeEl(
        doc,
        'p',
        'hq-ins-coaching-empty-text',
        t(
          zh,
          'Find recurring problems across sessions. Logs stay on this computer.',
          '对比会话，找出反复出现的问题。原始记录留在本机。'
        )
      ));
      card.appendChild(emptyWrap);
      return card;
    }

    // Populated Coaching Review metadata and headline.
    var metaBits = [];
    var genTs = formatTimestamp(review.generated_at);
    if (genTs) metaBits.push((zh ? '生成于 ' : 'Generated ') + genTs);
    if (review.sampled_sessions != null) {
      metaBits.push(zh
        ? '抽样 ' + formatCount(review.sampled_sessions) + ' 个会话'
        : formatCount(review.sampled_sessions) + ' sampled sessions');
    }
    if (review.days != null) {
      metaBits.push(Number(review.days) > 0
        ? (zh ? '近 ' + review.days + ' 天' : review.days + 'd window')
        : t(zh, 'All time', '全部时间'));
    }
    if (review.agent) metaBits.push(review.agent);
    if (review.project) metaBits.push(review.project);
    if (metaBits.length > 0) {
      var metaEl = makeEl(doc, 'div', 'hq-ins-coaching-meta', metaBits.join(' · '));
      metaEl.setAttribute('data-testid', 'hq-ins-coaching-meta');
      card.appendChild(metaEl);
    }

    if (review.headline) {
      var headline = makeEl(doc, 'div', 'hq-ins-coaching-headline', review.headline);
      headline.setAttribute('data-testid', 'hq-ins-coaching-headline');
      card.appendChild(headline);
    }

    var grid = makeEl(doc, 'div', 'hq-ins-review-grid');
    grid.setAttribute('data-testid', 'hq-ins-review-grid');

    var strengths = Array.isArray(review.strengths) ? review.strengths : [];
    var colStrengths = makeEl(doc, 'section', 'hq-ins-review-col is-strengths');
    colStrengths.setAttribute('data-testid', 'hq-ins-col-strengths');
    var sHead = makeEl(doc, 'div', 'hq-ins-review-col-head');
    sHead.appendChild(makeCheckCircleSvg(doc));
    sHead.appendChild(makeEl(doc, 'h5', 'hq-ins-review-col-title', t(zh, 'What worked', '有效做法')));
    sHead.appendChild(makeEl(doc, 'span', 'hq-ins-review-col-count', String(strengths.length)));
    colStrengths.appendChild(sHead);
    colStrengths.appendChild(buildReviewItemList(
      doc,
      strengths,
      t(zh, 'No clear pattern yet.', '暂未发现规律。'),
      false, zh
    ));
    grid.appendChild(colStrengths);

    var improvements = Array.isArray(review.improvements) ? review.improvements : [];
    var colImprovements = makeEl(doc, 'section', 'hq-ins-review-col is-improvements');
    colImprovements.setAttribute('data-testid', 'hq-ins-col-improvements');
    var iHead = makeEl(doc, 'div', 'hq-ins-review-col-head');
    iHead.appendChild(makeAlertSvg(doc));
    iHead.appendChild(makeEl(doc, 'h5', 'hq-ins-review-col-title', t(zh, 'Problems', '遇到的问题')));
    iHead.appendChild(makeEl(doc, 'span', 'hq-ins-review-col-count', String(improvements.length)));
    colImprovements.appendChild(iHead);
    colImprovements.appendChild(buildReviewItemList(
      doc,
      improvements,
      t(zh, 'No recurring problems.', '暂无重复出现的问题。'),
      true, zh
    ));
    grid.appendChild(colImprovements);

    var recs = Array.isArray(review.recommendations) ? review.recommendations : [];
    var colRecs = makeEl(doc, 'section', 'hq-ins-review-col is-recommendations');
    colRecs.setAttribute('data-testid', 'hq-ins-col-recommendations');
    var rHead = makeEl(doc, 'div', 'hq-ins-review-col-head');
    rHead.appendChild(makeCompassSvg(doc));
    rHead.appendChild(makeEl(doc, 'h5', 'hq-ins-review-col-title', t(zh, 'Next steps', '下一步')));
    rHead.appendChild(makeEl(doc, 'span', 'hq-ins-review-col-count', String(recs.length)));
    colRecs.appendChild(rHead);

    var recList = makeEl(doc, 'div', 'hq-ins-review-list');
    if (recs.length === 0) {
      recList.appendChild(makeEl(doc, 'p', 'hq-ins-empty-inline', t(zh, 'No suggestions yet.', '暂无建议。')));
    } else {
      recs.forEach(function (rec) {
        if (!rec) return;
        var recId = String(rec.id || '');
        var isSaved = !!(rec.saved_to_kb || (recId && st.savedRecIds[recId]));
        var isSaving = !!(recId && st.savingRecIds[recId]);

        var item = makeEl(doc, 'article', 'hq-ins-review-item is-rec');
        item.setAttribute('data-testid', 'hq-ins-rec-item');
        if (recId) item.setAttribute('data-rec-id', recId);

        var top = makeEl(doc, 'div', 'hq-ins-review-item-head');
        top.appendChild(makeEl(doc, 'div', 'hq-ins-review-item-title', rec.title || ''));
        var pills = makeEl(doc, 'div', 'hq-ins-rec-pills');
        if (rec.topic) {
          pills.appendChild(makeEl(doc, 'span', 'hq-ins-mono-chip hq-ins-rec-topic', rec.topic));
        }
        if (rec.kind) {
          pills.appendChild(makeEl(doc, 'span', 'hq-ins-rec-kind', recommendationKindLabel(rec.kind, zh)));
        }
        if (pills.children.length > 0) top.appendChild(pills);
        item.appendChild(top);

        if (rec.lesson) {
          item.appendChild(makeEl(doc, 'p', 'hq-ins-review-detail', rec.lesson));
        }
        if (rec.evidence) {
          item.appendChild(makeEl(doc, 'div', 'hq-ins-review-evidence', rec.evidence));
        }

        var btnRow = makeEl(doc, 'div', 'hq-ins-rec-actions');

        var saveBtn = makeEl(doc, 'button', 'hq-ins-rec-btn is-save' + (isSaved ? ' is-saved' : ''));
        saveBtn.type = 'button';
        saveBtn.disabled = isSaved || isSaving;
        saveBtn.setAttribute('data-ins-action', 'save-kb');
        saveBtn.setAttribute('data-testid', 'hq-ins-save-kb');
        if (recId) saveBtn.setAttribute('data-rec-id', recId);
        saveBtn.appendChild(makeBookmarkSvg(doc, isSaved));
        saveBtn.appendChild(makeEl(
          doc,
          'span',
          '',
          isSaved
            ? t(zh, 'Saved to KB', '已存入 KB')
            : (isSaving ? t(zh, 'Saving…', '保存中…') : t(zh, 'Save to KB', '存入 KB'))
        ));
        saveBtn.onclick = function () {
          if (saveBtn.disabled) return;
          if (typeof opts.onSaveKB === 'function') opts.onSaveKB(rec, review);
        };
        btnRow.appendChild(saveBtn);

        var discussBtn = makeEl(doc, 'button', 'hq-ins-rec-btn is-discuss');
        discussBtn.type = 'button';
        discussBtn.setAttribute('data-ins-action', 'discuss-hq');
        discussBtn.setAttribute('data-testid', 'hq-ins-discuss-hq');
        if (recId) discussBtn.setAttribute('data-rec-id', recId);
        discussBtn.appendChild(makeChatSvg(doc));
        discussBtn.appendChild(makeEl(doc, 'span', '', t(zh, 'Discuss with HQ', '与 HQ 讨论')));
        discussBtn.onclick = function () {
          if (typeof opts.onDiscussHQ === 'function') {
            opts.onDiscussHQ(buildDiscussPrompt(rec, review, zh), rec, review);
          }
        };
        btnRow.appendChild(discussBtn);

        item.appendChild(btnRow);
        recList.appendChild(item);
      });
    }
    colRecs.appendChild(recList);
    grid.appendChild(colRecs);

    card.appendChild(grid);
    return card;
  }

  function buildToolbar(doc, st, zh, opts) {
    var data = st.data || {};
    var bar = makeEl(doc, 'div', 'hq-ins-toolbar');
    bar.setAttribute('data-testid', 'hq-ins-toolbar');

    var left = makeEl(doc, 'div', 'hq-hub-chips hq-ins-days');
    left.setAttribute('role', 'group');
    left.setAttribute('aria-label', t(zh, 'Timeframe', '时间范围'));
    [
      {val: 7, en: '7d', zh: '7天'},
      {val: 30, en: '30d', zh: '30天'},
      {val: 90, en: '90d', zh: '90天'},
      {val: 0, en: 'All', zh: '全部'},
    ].forEach(function (item) {
      var active = st.days === item.val;
      var btn = makeEl(doc, 'button', 'hq-hub-chip hq-ins-days-btn' + (active ? ' is-active' : ''), t(zh, item.en, item.zh));
      btn.type = 'button';
      btn.setAttribute('aria-pressed', String(active));
      btn.setAttribute('data-testid', 'hq-ins-days-' + item.val);
      btn.onclick = function () {
        if (typeof opts.onDaysChange === 'function') opts.onDaysChange(item.val);
      };
      left.appendChild(btn);
    });
    bar.appendChild(left);

    var controls = makeEl(doc, 'div', 'hq-ins-controls');

    // Agent filter dropdown.
    var agentSel = makeEl(doc, 'select', 'hq-ins-select');
    agentSel.setAttribute('aria-label', t(zh, 'Filter by agent', '按 Agent 筛选'));
    agentSel.setAttribute('data-testid', 'hq-ins-agent');
    var allAgentsOpt = makeEl(doc, 'option', '', t(zh, 'All agents', '全部 Agent'));
    allAgentsOpt.value = '';
    agentSel.appendChild(allAgentsOpt);
    var availAgents = Array.isArray(data.available_agents) ? data.available_agents.slice() : [];
    if (st.agent && availAgents.indexOf(st.agent) < 0) availAgents.push(st.agent);
    availAgents.forEach(function (name) {
      var opt = makeEl(doc, 'option', '', name);
      opt.value = name;
      if (name === st.agent) opt.selected = true;
      agentSel.appendChild(opt);
    });
    agentSel.value = st.agent;
    agentSel.onchange = function () {
      if (typeof opts.onAgentChange === 'function') opts.onAgentChange(agentSel.value);
    };
    controls.appendChild(agentSel);

    // Project filter dropdown.
    var projSel = makeEl(doc, 'select', 'hq-ins-select');
    projSel.setAttribute('aria-label', t(zh, 'Filter by project', '按项目筛选'));
    projSel.setAttribute('data-testid', 'hq-ins-project');
    var allProjOpt = makeEl(doc, 'option', '', t(zh, 'All projects', '全部项目'));
    allProjOpt.value = '';
    projSel.appendChild(allProjOpt);
    var availProjs = Array.isArray(data.available_projects) ? data.available_projects.slice() : [];
    if (st.project && availProjs.indexOf(st.project) < 0) availProjs.push(st.project);
    availProjs.forEach(function (name) {
      var opt = makeEl(doc, 'option', '', name);
      opt.value = name;
      if (name === st.project) opt.selected = true;
      projSel.appendChild(opt);
    });
    projSel.value = st.project;
    projSel.onchange = function () {
      if (typeof opts.onProjectChange === 'function') opts.onProjectChange(projSel.value);
    };
    controls.appendChild(projSel);

    // Refresh action button.
    var refreshBtn = makeEl(doc, 'button', 'dialog-secondary hq-hub-refresh hq-ins-refresh');
    refreshBtn.type = 'button';
    refreshBtn.disabled = st.loading;
    refreshBtn.setAttribute('data-testid', 'hq-ins-refresh');
    refreshBtn.appendChild(makeRefreshSvg(doc));
    refreshBtn.appendChild(makeEl(doc, 'span', '', st.loading ? t(zh, 'Refreshing…', '刷新中…') : t(zh, 'Refresh', '刷新')));
    refreshBtn.onclick = function () {
      if (typeof opts.onRefresh === 'function') opts.onRefresh();
    };
    controls.appendChild(refreshBtn);

    bar.appendChild(controls);
    return bar;
  }

  function buildKPIs(doc, summary, zh) {
    var grid = makeEl(doc, 'div', 'hq-ins-kpis');
    grid.setAttribute('data-testid', 'hq-ins-kpis');

    var cards = [
      {
        id: 'prompts',
        label: t(zh, 'Prompts', '提问次数'),
        value: formatCount(summary.prompts),
        detail: zh
          ? formatCount(summary.sessions) + ' 个会话 · 均 ' + formatDecimal(summary.avg_turns) + ' 轮'
          : formatCount(summary.sessions) + ' sessions · ' + formatDecimal(summary.avg_turns) + ' avg turns',
      },
      {
        id: 'tokens',
        label: t(zh, 'Tokens', 'Token 用量'),
        value: formatTokens(summary.total_tokens),
        detail: zh
          ? '缓存命中 ' + formatPct(summary.cache_hit_rate)
          : 'Cache hit ' + formatPct(summary.cache_hit_rate),
      },
      {
        id: 'rework',
        label: t(zh, 'Rework rate', '返工率'),
        value: formatPct(summary.correction_rate),
        detail: zh
          ? formatCount(summary.correction_count) + ' 次纠正'
          : formatCount(summary.correction_count) + ' corrections',
      },
      {
        id: 'friction',
        label: t(zh, 'To review', '值得回看'),
        value: formatCount(summary.high_friction_count),
        detail: zh
          ? '占会话 ' + formatPct(summary.high_friction_rate)
          : formatPct(summary.high_friction_rate) + ' of sessions',
      },
    ];

    cards.forEach(function (card) {
      var box = makeEl(doc, 'section', 'hq-ins-kpi');
      box.setAttribute('data-testid', 'hq-ins-kpi-' + card.id);
      box.appendChild(makeEl(doc, 'div', 'hq-ins-kpi-label', card.label));
      box.appendChild(makeEl(doc, 'div', 'hq-ins-kpi-value', card.value));
      box.appendChild(makeEl(doc, 'div', 'hq-ins-kpi-detail', card.detail));
      grid.appendChild(box);
    });

    return grid;
  }

  function buildHeatmapCard(doc, data, zh) {
    var hm = data.heatmap || {};
    var gridData = Array.isArray(hm.grid) ? hm.grid : [];
    var maxCell = Number(hm.max_cell) || 0;

    var card = makeEl(doc, 'section', 'hq-ins-card');
    card.setAttribute('data-testid', 'hq-ins-heatmap-card');

    var head = makeEl(doc, 'div', 'hq-ins-card-head');
    head.appendChild(makeEl(doc, 'h4', 'hq-ins-card-title', t(zh, 'Activity rhythm (7d × 24h)', '活跃时段（7天 × 24小时）')));
    var metaBits = [];
    if (maxCell > 0) {
      metaBits.push((zh ? '高峰 ' : 'Peak ') + formatHourRange(hm.peak_hour_start || 0, hm.peak_hour_end || 0));
    }
    metaBits.push((zh ? '深夜 ' : 'Late night ') + formatPct(hm.late_night_pct));
    metaBits.push((zh ? '周末 ' : 'Weekend ') + formatPct(hm.weekend_pct));
    head.appendChild(makeEl(doc, 'span', 'hq-hub-meta', metaBits.join(' · ')));
    card.appendChild(head);

    var wrap = makeEl(doc, 'div', 'hq-ins-hm-wrap');
    var matrix = makeEl(doc, 'div', 'hq-ins-hm');
    matrix.setAttribute('data-testid', 'hq-ins-heatmap');

    // Hour axis header row.
    var axisRow = makeEl(doc, 'div', 'hq-ins-hm-row hq-ins-hm-axis');
    axisRow.appendChild(makeEl(doc, 'span', 'hq-ins-hm-day', ''));
    for (var h = 0; h < 24; h++) {
      var lbl = (h === 0 || h === 6 || h === 12 || h === 18 || h === 23) ? pad2(h) : '';
      axisRow.appendChild(makeEl(doc, 'span', 'hq-ins-hm-hour', lbl));
    }
    matrix.appendChild(axisRow);

    var dayShort = zh ? DAY_LABELS_ZH : DAY_LABELS_EN;
    var dayFull = zh ? DAY_FULL_ZH : DAY_FULL_EN;
    for (var d = 0; d < 7; d++) {
      var row = makeEl(doc, 'div', 'hq-ins-hm-row');
      row.appendChild(makeEl(doc, 'span', 'hq-ins-hm-day', dayShort[d]));
      var dayArr = Array.isArray(gridData[d]) ? gridData[d] : [];
      for (var hr = 0; hr < 24; hr++) {
        var count = Number(dayArr[hr]) || 0;
        var lv = heatmapLevel(count, maxCell);
        var cell = makeEl(doc, 'span', 'hq-ins-hm-cell lv-' + lv);
        cell.setAttribute('data-day', String(d));
        cell.setAttribute('data-hour', String(hr));
        cell.setAttribute('data-count', String(count));
        cell.title = dayFull[d] + ' ' + pad2(hr) + ':00 — ' + (zh ? count + ' 条提示' : count + ' prompts');
        row.appendChild(cell);
      }
      matrix.appendChild(row);
    }
    wrap.appendChild(matrix);

    var legend = makeEl(doc, 'div', 'hq-ins-hm-legend');
    legend.appendChild(makeEl(doc, 'span', 'hq-ins-hm-legend-lbl', t(zh, 'Less', '少')));
    for (var lvIdx = 0; lvIdx <= 4; lvIdx++) {
      legend.appendChild(makeEl(doc, 'span', 'hq-ins-hm-swatch lv-' + lvIdx));
    }
    legend.appendChild(makeEl(doc, 'span', 'hq-ins-hm-legend-lbl', t(zh, 'More', '多')));
    wrap.appendChild(legend);
    card.appendChild(wrap);

    // Agent stacked bar & legend.
    var agents = Array.isArray(data.agents) ? data.agents : [];
    if (agents.length > 0) {
      var agentSec = makeEl(doc, 'div', 'hq-ins-subsec');
      agentSec.setAttribute('data-testid', 'hq-ins-agent-bar');
      agentSec.appendChild(makeEl(doc, 'div', 'hq-ins-subsec-title', t(zh, 'Agent share', 'Agent 分布')));

      var stack = makeEl(doc, 'div', 'hq-ins-stack-bar');
      agents.forEach(function (ag, idx) {
        var pct = Math.max(0, Math.min(100, (Number(ag.share) || 0) * 100));
        if (pct <= 0) return;
        var seg = makeEl(doc, 'span', 'hq-ins-stack-seg c-' + (idx % 6));
        if (seg.style) seg.style.width = pct.toFixed(1) + '%';
        seg.setAttribute('data-agent', ag.agent || '');
        seg.title = (ag.agent || '') + ': ' + formatPct(ag.share) + ' (' + formatCount(ag.prompts) + ')';
        stack.appendChild(seg);
      });
      agentSec.appendChild(stack);

      var agLegend = makeEl(doc, 'div', 'hq-ins-agent-legend');
      agents.forEach(function (ag, idx) {
        var item = makeEl(doc, 'span', 'hq-ins-agent-item');
        item.appendChild(makeEl(doc, 'span', 'hq-ins-dot c-' + (idx % 6)));
        item.appendChild(makeEl(doc, 'span', 'hq-ins-agent-name', ag.agent || ''));
        item.appendChild(makeEl(
          doc,
          'span',
          'hq-ins-agent-meta',
          formatPct(ag.share) + ' · ' + (zh ? '返工 ' : 'rework ') + formatPct(ag.correction_rate)
        ));
        agLegend.appendChild(item);
      });
      agentSec.appendChild(agLegend);
      card.appendChild(agentSec);
    }

    // Compact project split when multiple projects are present.
    var projects = Array.isArray(data.projects) ? data.projects : [];
    if (projects.length > 0) {
      var projSec = makeEl(doc, 'div', 'hq-ins-subsec');
      projSec.setAttribute('data-testid', 'hq-ins-projects');
      projSec.appendChild(makeEl(doc, 'div', 'hq-ins-subsec-title', t(zh, 'Top projects', '主要项目')));
      var projList = makeEl(doc, 'div', 'hq-ins-proj-pills');
      projects.slice(0, 6).forEach(function (p) {
        var pill = makeEl(doc, 'span', 'hq-ins-proj-pill');
        pill.appendChild(makeEl(doc, 'span', 'hq-ins-proj-name', p.project || t(zh, 'unknown', '未知')));
        pill.appendChild(makeEl(doc, 'span', 'hq-ins-proj-share', formatPct(p.share)));
        projList.appendChild(pill);
      });
      projSec.appendChild(projList);
      card.appendChild(projSec);
    }

    return card;
  }

  function buildPromptsCard(doc, data, zh) {
    var card = makeEl(doc, 'section', 'hq-ins-card');
    card.setAttribute('data-testid', 'hq-ins-prompts-card');

    var head = makeEl(doc, 'div', 'hq-ins-card-head');
    head.appendChild(makeEl(doc, 'h4', 'hq-ins-card-title', t(zh, 'Prompt style vs rework', '提问方式与返工率')));
    head.appendChild(makeEl(doc, 'span', 'hq-hub-meta', t(zh, 'Deterministic style buckets', '确定性分类统计')));
    card.appendChild(head);

    var rawBuckets = Array.isArray(data.prompt_buckets) ? data.prompt_buckets : [];
    var byId = Object.create(null);
    rawBuckets.forEach(function (b) {
      if (b && b.id) byId[b.id] = b;
    });

    var ordered = [];
    BUCKET_ORDER.forEach(function (id) {
      if (byId[id]) ordered.push(byId[id]);
    });
    rawBuckets.forEach(function (b) {
      if (b && b.id && BUCKET_ORDER.indexOf(b.id) < 0) ordered.push(b);
    });

    if (ordered.length === 0) {
      card.appendChild(makeEl(doc, 'p', 'hq-ins-empty-inline', t(zh, 'No prompt style data available.', '暂无提问方式统计数据。')));
    } else {
      var list = makeEl(doc, 'div', 'hq-ins-buckets');
      ordered.forEach(function (b) {
        var rate = Number(b.correction_rate) || 0;
        var row = makeEl(doc, 'div', 'hq-ins-bucket');
        row.setAttribute('data-testid', 'hq-ins-bucket-' + b.id);

        var top = makeEl(doc, 'div', 'hq-ins-bucket-head');
        top.appendChild(makeEl(doc, 'span', 'hq-ins-bucket-label', bucketLabel(b.id, zh)));
        top.appendChild(makeEl(doc, 'span', 'hq-ins-bucket-rate', formatPct(rate)));
        row.appendChild(top);

        var track = makeEl(doc, 'div', 'hq-ins-bar-track');
        var fill = makeEl(doc, 'div', 'hq-ins-bar-fill');
        var pctW = rate > 0 ? Math.max(4, Math.min(100, rate * 100)) : 0;
        if (fill.style) fill.style.width = pctW.toFixed(1) + '%';
        track.appendChild(fill);
        row.appendChild(track);

        var meta = zh
          ? formatCount(b.prompts) + ' 条提示 · ' + formatCount(b.corrections) + ' 次返工 · 均 ' + formatDecimal(b.avg_turns) + ' 轮'
          : formatCount(b.prompts) + ' prompts · ' + formatCount(b.corrections) + ' rework · ' + formatDecimal(b.avg_turns) + ' avg turns';
        row.appendChild(makeEl(doc, 'div', 'hq-ins-bucket-meta', meta));
        list.appendChild(row);
      });
      card.appendChild(list);
    }

    var findingText = String(data.prompt_finding || '').trim();
    if (findingText) {
      var callout = makeEl(doc, 'div', 'hq-ins-finding');
      callout.setAttribute('data-testid', 'hq-ins-finding');
      callout.appendChild(makeFindingSvg(doc));
      callout.appendChild(makeEl(doc, 'span', 'hq-ins-finding-text', findingText));
      card.appendChild(callout);
    }

    return card;
  }

  function buildSkillsCard(doc, data, st, zh, opts) {
    var skills = Array.isArray(data.skills) ? data.skills : [];
    var dormant = Array.isArray(data.dormant_skills) ? data.dormant_skills : [];
    var installed = Math.max(0, Number(data.installed_skills_count) || 0);

    var card = makeEl(doc, 'section', 'hq-ins-card');
    card.setAttribute('data-testid', 'hq-ins-skills-card');

    var head = makeEl(doc, 'div', 'hq-ins-card-head');
    head.appendChild(makeEl(doc, 'h4', 'hq-ins-card-title', t(zh, 'Skills & commands', 'Skills 与指令')));
    var metaText = installed > 0
      ? (zh ? skills.length + ' 活跃 / ' + installed + ' 已安装' : skills.length + ' active / ' + installed + ' installed')
      : (zh ? skills.length + ' 项' : skills.length + ' used');
    head.appendChild(makeEl(doc, 'span', 'hq-hub-meta', metaText));
    card.appendChild(head);

    if (skills.length === 0) {
      card.appendChild(makeEl(doc, 'p', 'hq-ins-empty-inline', t(zh, 'No skill or slash command invocations recorded.', '当前窗口内暂无 Skill 或斜杠命令调用记录。')));
    } else {
      var tableWrap = makeEl(doc, 'div', 'hq-ins-table-wrap');
      var table = makeEl(doc, 'table', 'hq-ins-table');
      table.setAttribute('data-testid', 'hq-ins-skills-table');

      var thead = makeEl(doc, 'thead');
      var hrow = makeEl(doc, 'tr');
      hrow.appendChild(makeEl(doc, 'th', '', t(zh, 'Skill', '名称')));
      hrow.appendChild(makeEl(doc, 'th', 'is-num', t(zh, 'Calls', '调用')));
      hrow.appendChild(makeEl(doc, 'th', 'is-num', t(zh, 'Sessions', '会话')));
      hrow.appendChild(makeEl(doc, 'th', 'is-num', t(zh, 'Share', '占比')));
      thead.appendChild(hrow);
      table.appendChild(thead);

      var tbody = makeEl(doc, 'tbody');
      skills.forEach(function (sk) {
        var tr = makeEl(doc, 'tr');
        tr.setAttribute('data-testid', 'hq-ins-skill-row');

        var nameTd = makeEl(doc, 'td');
        nameTd.appendChild(makeEl(doc, 'span', 'hq-ins-mono-chip', sk.name || ''));
        tr.appendChild(nameTd);
        tr.appendChild(makeEl(doc, 'td', 'is-num', formatCount(sk.invocations)));
        tr.appendChild(makeEl(doc, 'td', 'is-num', formatCount(sk.sessions)));
        tr.appendChild(makeEl(doc, 'td', 'is-num', formatPct(sk.share)));
        tbody.appendChild(tr);
      });
      table.appendChild(tbody);
      tableWrap.appendChild(table);
      card.appendChild(tableWrap);
    }

    if (dormant.length > 0) {
      var isOpen = !!st.showDormant;
      var dormantWrap = makeEl(doc, 'div', 'hq-ins-dormant-wrap');
      dormantWrap.setAttribute('data-testid', 'hq-ins-dormant-wrap');

      var toggle = makeEl(doc, 'button', 'hq-ins-dormant-toggle');
      toggle.type = 'button';
      toggle.setAttribute('aria-expanded', String(isOpen));
      toggle.setAttribute('data-testid', 'hq-ins-dormant-toggle');

      var chev = makeChevronSvg(doc, isOpen);
      toggle.appendChild(chev);
      toggle.appendChild(makeEl(
        doc,
        'span',
        'hq-ins-dormant-title',
        zh ? '沉睡 Skills（' + dormant.length + '）' : 'Dormant skills (' + dormant.length + ')'
      ));
      toggle.appendChild(makeEl(doc, 'span', 'hq-ins-dormant-hint', t(zh, '0 uses in window', '窗口内未调用')));
      dormantWrap.appendChild(toggle);

      var list = makeEl(doc, 'div', 'hq-ins-dormant-list');
      list.setAttribute('data-testid', 'hq-ins-dormant-list');
      list.hidden = !isOpen;
      dormant.forEach(function (item) {
        var name = typeof item === 'string' ? item : (item && item.name) || '';
        if (!name) return;
        var pill = makeEl(doc, 'span', 'hq-ins-mono-chip hq-ins-dormant-pill', name);
        pill.setAttribute('data-testid', 'hq-ins-dormant-item');
        list.appendChild(pill);
      });
      dormantWrap.appendChild(list);

      toggle.onclick = function () {
        isOpen = !isOpen;
        toggle.setAttribute('aria-expanded', String(isOpen));
        chev.setAttribute('class', 'hq-ins-chevron' + (isOpen ? ' is-open' : ''));
        list.hidden = !isOpen;
        if (typeof opts.onToggleDormant === 'function') opts.onToggleDormant(isOpen);
      };

      card.appendChild(dormantWrap);
    }

    return card;
  }

  function buildToolsCard(doc, data, zh) {
    var tools = Array.isArray(data.tools) ? data.tools : [];
    var card = makeEl(doc, 'section', 'hq-ins-card');
    card.setAttribute('data-testid', 'hq-ins-tools-card');

    var head = makeEl(doc, 'div', 'hq-ins-card-head');
    head.appendChild(makeEl(doc, 'h4', 'hq-ins-card-title', t(zh, 'Tool failures and retries', '工具失败与重试')));
    head.appendChild(makeEl(doc, 'span', 'hq-hub-meta', zh ? tools.length + ' 类工具' : tools.length + ' tools'));
    card.appendChild(head);

    if (tools.length === 0) {
      card.appendChild(makeEl(doc, 'p', 'hq-ins-empty-inline', t(zh, 'No tool calls recorded in this window.', '当前窗口内暂无工具调用记录。')));
      return card;
    }

    var tableWrap = makeEl(doc, 'div', 'hq-ins-table-wrap');
    var table = makeEl(doc, 'table', 'hq-ins-table');
    table.setAttribute('data-testid', 'hq-ins-tools-table');

    var thead = makeEl(doc, 'thead');
    var hrow = makeEl(doc, 'tr');
    hrow.appendChild(makeEl(doc, 'th', '', t(zh, 'Tool', '工具')));
    hrow.appendChild(makeEl(doc, 'th', 'is-num', t(zh, 'Calls', '调用')));
    hrow.appendChild(makeEl(doc, 'th', 'is-num', t(zh, 'Fail rate', '失败率')));
    hrow.appendChild(makeEl(doc, 'th', 'is-num', t(zh, 'Loops', '循环')));
    thead.appendChild(hrow);
    table.appendChild(thead);

    var tbody = makeEl(doc, 'tbody');
    tools.forEach(function (tool) {
      var tr = makeEl(doc, 'tr');
      tr.setAttribute('data-testid', 'hq-ins-tool-row');

      var nameTd = makeEl(doc, 'td');
      nameTd.appendChild(makeEl(doc, 'span', 'hq-ins-mono-chip', tool.tool || ''));
      if (tool.top_error) {
        var errLine = makeEl(doc, 'div', 'hq-ins-tool-err', tool.top_error);
        errLine.title = tool.top_error;
        nameTd.appendChild(errLine);
      }
      tr.appendChild(nameTd);

      tr.appendChild(makeEl(doc, 'td', 'is-num', formatCount(tool.calls)));

      var failTd = makeEl(doc, 'td', 'is-num');
      failTd.textContent = formatPct(tool.failure_rate) + ' (' + formatCount(tool.errors) + ')';
      tr.appendChild(failTd);

      var loops = Math.max(0, Number(tool.loops) || 0);
      var loopTd = makeEl(doc, 'td', 'is-num');
      if (loops > 0) {
        var badge = makeEl(doc, 'span', 'hq-ins-loop-badge', '×' + loops);
        badge.setAttribute('data-testid', 'hq-ins-tool-loop');
        loopTd.appendChild(badge);
      } else {
        loopTd.textContent = '0';
      }
      tr.appendChild(loopTd);

      tbody.appendChild(tr);
    });
    table.appendChild(tbody);
    tableWrap.appendChild(table);
    card.appendChild(tableWrap);
    return card;
  }

  function buildFrictionCard(doc, data, zh) {
    var sessions = Array.isArray(data.friction_sessions) ? data.friction_sessions : [];
    var card = makeEl(doc, 'section', 'hq-ins-card hq-ins-friction-card');
    card.setAttribute('data-testid', 'hq-ins-friction-card');

    var head = makeEl(doc, 'div', 'hq-ins-card-head');
    head.appendChild(makeEl(doc, 'h4', 'hq-ins-card-title', t(zh, 'Sessions to review', '值得回看的会话')));
    head.appendChild(makeEl(
      doc,
      'span',
      'hq-hub-meta',
      zh ? '按评分排序 · 显示 ' + sessions.length + ' / ' + formatCount(data.summary.high_friction_count)
        : 'Ranked by score · Showing ' + sessions.length + ' of ' + formatCount(data.summary.high_friction_count)
    ));
    card.appendChild(head);

    if (sessions.length === 0) {
      card.appendChild(makeEl(doc, 'p', 'hq-ins-empty-inline', t(zh, 'No sessions to review.', '暂无需要回看的会话。')));
      return card;
    }

    var list = makeEl(doc, 'div', 'hq-ins-friction-list');
    sessions.forEach(function (fs) {
      var row = makeEl(doc, 'article', 'hq-ins-friction-row');
      row.setAttribute('data-testid', 'hq-ins-friction-row');

      var top = makeEl(doc, 'div', 'hq-ins-friction-top');
      var identity = makeEl(doc, 'div', 'hq-ins-friction-id');
      identity.appendChild(makeEl(doc, 'span', 'hq-ins-friction-proj', fs.project || t(zh, 'Untitled project', '未命名项目')));
      if (fs.agent) {
        identity.appendChild(makeEl(doc, 'span', 'hq-ins-agent-chip', fs.agent));
      }
      if (fs.session_id) {
        var sid = makeEl(doc, 'span', 'hq-ins-mono-chip', shortSessionId(fs.session_id));
        sid.title = fs.session_id;
        sid.setAttribute('data-session-id', fs.session_id);
        identity.appendChild(sid);
      }
      if (fs.source_deleted) {
        identity.appendChild(makeEl(doc, 'span', 'hq-ins-friction-time', t(zh, 'Original log removed', '原日志已清理')));
      }
      var ts = formatTimestamp(fs.last_at);
      if (ts) {
        identity.appendChild(makeEl(doc, 'span', 'hq-ins-friction-time', ts));
      }
      top.appendChild(identity);

      var score = Math.max(0, Math.round(Number(fs.friction_score) || 0));
      var scoreBadge = makeEl(
        doc,
        'span',
        'hq-ins-score-badge',
        zh ? '评分 ' + score : 'Score ' + score
      );
      scoreBadge.setAttribute('data-testid', 'hq-ins-friction-score');
      top.appendChild(scoreBadge);
      row.appendChild(top);

      var metricsText = zh
        ? formatCount(fs.prompts) + ' 条提示 · ' + formatCount(fs.turns) + ' 轮 · 返工 ' + formatPct(fs.correction_rate) + ' (' + formatCount(fs.corrections) + ') · 工具报错 ' + formatCount(fs.tool_errors) + (fs.tool_loops > 0 ? ' · 循环 ×' + fs.tool_loops : '')
        : formatCount(fs.prompts) + ' prompts · ' + formatCount(fs.turns) + ' turns · rework ' + formatPct(fs.correction_rate) + ' (' + formatCount(fs.corrections) + ') · ' + formatCount(fs.tool_errors) + ' tool errors' + (fs.tool_loops > 0 ? ' · ' + fs.tool_loops + ' loops' : '');
      row.appendChild(makeEl(doc, 'div', 'hq-ins-friction-metrics', metricsText));

      var reasons = Array.isArray(fs.friction_reasons) ? fs.friction_reasons : [];
      if (reasons.length > 0) {
        var reasonBox = makeEl(doc, 'div', 'hq-ins-reasons');
        reasons.forEach(function (r) {
          var label = reasonLabel(r, zh);
          if (!label) return;
          var pill = makeEl(doc, 'span', 'hq-ins-reason-pill', label);
          pill.setAttribute('data-testid', 'hq-ins-friction-reason');
          reasonBox.appendChild(pill);
        });
        row.appendChild(reasonBox);
      }

      list.appendChild(row);
    });
    card.appendChild(list);
    return card;
  }

  function renderInsightsView(container, state, opts) {
    opts = opts || {};
    var zh = !!opts.zh;
    var doc = opts.doc || (container && container.ownerDocument) || (typeof document !== 'undefined' ? document : null);
    if (!doc) throw new Error('renderInsightsView requires a document');

    var st = normalizeState(state);
    var root = makeEl(doc, 'div', 'hq-ins-view');
    root.setAttribute('data-testid', 'hq-ins-view');

    root.appendChild(buildToolbar(doc, st, zh, opts));

    if (st.data && st.data.index) {
      var idx = st.data.index;
      var syncTs = formatTimestamp(idx.last_sync_at);
      var idxBits = [
        zh ? '已索引 ' + formatCount(idx.tracked_files) + ' 个会话文件' : formatCount(idx.tracked_files) + ' files indexed',
        formatBytes(idx.index_bytes),
      ];
      if (syncTs) idxBits.push((zh ? '同步于 ' : 'Synced ') + syncTs);
      root.appendChild(makeEl(doc, 'div', 'hq-ins-index-meta', idxBits.join(' · ')));
    }

    if (st.loading && !st.data) {
      var loadingEl = makeEl(doc, 'div', 'hq-ins-state hq-ins-loading');
      loadingEl.setAttribute('data-testid', 'hq-ins-loading');
      loadingEl.appendChild(makeEl(doc, 'p', 'hq-matters-empty', t(zh, 'Loading session insights…', '正在加载会话洞察…')));
      root.appendChild(loadingEl);
    } else if (st.error) {
      var errBox = makeEl(doc, 'div', 'hq-hub-error hq-ins-state');
      errBox.setAttribute('data-testid', 'hq-ins-error');
      errBox.appendChild(makeEl(doc, 'p', 'hq-matters-empty', st.error));
      if (typeof opts.onRefresh === 'function') {
        var retry = makeEl(doc, 'button', 'dialog-secondary', t(zh, 'Retry', '重试'));
        retry.type = 'button';
        retry.setAttribute('data-testid', 'hq-ins-retry');
        retry.onclick = opts.onRefresh;
        errBox.appendChild(retry);
      }
      root.appendChild(errBox);
    } else {
      var data = st.data;
      var summary = data && data.summary ? data.summary : null;
      var empty = !summary || ((Number(summary.sessions) || 0) === 0 && (Number(summary.prompts) || 0) === 0);
      if (empty) {
        var emptyBox = makeEl(doc, 'div', 'hq-ins-state hq-ins-empty');
        emptyBox.setAttribute('data-testid', 'hq-ins-empty');
        var hasFilter = !!(st.agent || st.project || st.days > 0);
        emptyBox.appendChild(makeEl(
          doc,
          'div',
          'hq-ins-empty-title',
          hasFilter
            ? t(zh, 'No matching sessions in this window', '当前筛选条件下暂无会话记录')
            : t(zh, 'No local agent sessions indexed yet', '暂未索引到本地 Agent 会话')
        ));
        emptyBox.appendChild(makeEl(
          doc,
          'p',
          'hq-ins-empty-hint',
          hasFilter
            ? t(zh, 'Try widening the timeframe or clearing the agent and project filters.', '可以尝试扩大时间范围，或清空 Agent 与项目筛选条件。')
            : t(zh, 'New sessions will appear here automatically.', '新会话会自动显示在这里。')
        ));
        root.appendChild(emptyBox);
      } else {
        root.appendChild(buildKPIs(doc, summary, zh));
        root.appendChild(buildCoachingCard(doc, st, zh, opts));

        root.appendChild(buildFrictionCard(doc, data, zh));

        var row1 = makeEl(doc, 'div', 'hq-ins-grid-2');
        row1.appendChild(buildHeatmapCard(doc, data, zh));
        row1.appendChild(buildPromptsCard(doc, data, zh));
        root.appendChild(row1);

        var row2 = makeEl(doc, 'div', 'hq-ins-grid-2');
        row2.appendChild(buildSkillsCard(doc, data, st, zh, opts));
        row2.appendChild(buildToolsCard(doc, data, zh));
        root.appendChild(row2);

      }
    }

    if (container) {
      container.innerHTML = '';
      container.appendChild(root);
    }
    return root;
  }

  return {
    formatCount: formatCount,
    formatTokens: formatTokens,
    formatBytes: formatBytes,
    formatPct: formatPct,
    bucketLabel: bucketLabel,
    reasonLabel: reasonLabel,
    heatmapLevel: heatmapLevel,
    buildDiscussPrompt: buildDiscussPrompt,
    buildReviewDiscussPrompt: buildReviewDiscussPrompt,
    renderInsightsView: renderInsightsView,
  };
});
