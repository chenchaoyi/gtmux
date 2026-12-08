// Owner-only read-only HQ Hub renderers (Board, Knowledge Base, and Events)
// shared between the Web UI and Node unit tests.
(function (root, factory) {
  if (typeof module === 'object' && module.exports) {
    module.exports = factory();
  } else {
    root.GtmuxHQHub = factory();
  }
})(typeof globalThis !== 'undefined' ? globalThis : this, function () {
  'use strict';

  function t(zh, en, cn) {
    return zh ? cn : en;
  }

  function makeEl(doc, tag, cls, text) {
    var node = doc.createElement(tag);
    if (cls) node.className = cls;
    if (text != null) node.textContent = String(text);
    return node;
  }

  function formatAge(unixSec, zh, nowSec) {
    var ts = Number(unixSec || 0);
    if (!ts || ts <= 0) return '';
    var now = typeof nowSec === 'number' ? nowSec : Math.floor(Date.now() / 1000);
    var delta = Math.max(0, Math.floor(now - ts));
    if (delta < 60) return t(zh, 'just now', '刚刚');
    if (delta < 3600) {
      var mins = Math.floor(delta / 60);
      return zh ? mins + ' 分钟前' : mins + 'm ago';
    }
    if (delta < 86400) {
      var hours = Math.floor(delta / 3600);
      return zh ? hours + ' 小时前' : hours + 'h ago';
    }
    var days = Math.floor(delta / 86400);
    return zh ? days + ' 天前' : days + 'd ago';
  }

  var KB_TOPICS = {
    accounts: ['Accounts & services', '账号与服务'],
    workflows: ['Workflows', '操作流程'],
    'best-practices': ['Working principles', '做事原则'],
    pitfalls: ['Common pitfalls', '避坑提醒'],
    corrections: ['Corrections', '纠正记录'],
    environment: ['Computer environment', '本机环境'],
  };

  var KB_TOPIC_META = {
    corrections: {
      tone: 'corrections',
      icon: 'corrections',
      shapes: [
        ['circle', {cx: '12', cy: '12', r: '9'}],
        ['path', {d: 'M9.5 8.5 7 11l2.5 2.5'}],
        ['path', {d: 'M7.5 11H14a2.5 2.5 0 0 1 0 5h-2.5'}],
      ],
    },
    pitfalls: {
      tone: 'pitfalls',
      icon: 'pitfalls',
      shapes: [
        ['path', {d: 'M10.4 4.2 2.9 17.5A1.8 1.8 0 0 0 4.5 20.2h15a1.8 1.8 0 0 0 1.6-2.7L13.6 4.2a1.8 1.8 0 0 0-3.2 0Z'}],
        ['path', {d: 'M12 9.2v4.3'}],
        ['path', {d: 'M12 16.5h.01'}],
      ],
    },
    workflows: {
      tone: 'workflows',
      icon: 'workflows',
      shapes: [
        ['rect', {x: '3', y: '4.5', width: '18', height: '15', rx: '2.2'}],
        ['path', {d: 'M7.5 9h.01M10.5 9h6M7.5 12h.01M10.5 12h6M7.5 15h.01M10.5 15h4.5'}],
      ],
    },
    'best-practices': {
      tone: 'best-practices',
      icon: 'best-practices',
      shapes: [
        ['path', {d: 'M12 2.8l2.2 1.7 2.8-.2.9 2.6 2.3 1.6-.9 2.6.9 2.6-2.3 1.6-.9 2.6-2.8-.2L12 21.2l-2.2-1.7-2.8.2-.9-2.6-2.3-1.6.9-2.6-.9-2.6 2.3-1.6.9-2.6 2.8.2Z'}],
        ['path', {d: 'M8.8 12.2l2.1 2.1 4.4-4.5'}],
      ],
    },
    environment: {
      tone: 'environment',
      icon: 'environment',
      shapes: [
        ['rect', {x: '3', y: '4', width: '18', height: '12.5', rx: '2'}],
        ['path', {d: 'M8.5 20h7M12 16.5V20'}],
      ],
    },
    accounts: {
      tone: 'accounts',
      icon: 'accounts',
      shapes: [
        ['circle', {cx: '8.2', cy: '14.5', r: '3.7'}],
        ['path', {d: 'M11 11.7 19.5 3.5M16.5 6.5l2.5 2.5M14 9l2 2'}],
      ],
    },
  };

  var KB_TOPIC_CUSTOM_META = {
    tone: 'custom',
    icon: 'custom',
    shapes: [
      ['path', {d: 'M4 11.2V5.8A1.8 1.8 0 0 1 5.8 4h5.4a1.8 1.8 0 0 1 1.3.5l7 7a1.8 1.8 0 0 1 0 2.5l-5.5 5.5a1.8 1.8 0 0 1-2.5 0l-7-7a1.8 1.8 0 0 1-.5-1.3Z'}],
      ['circle', {cx: '8.5', cy: '8.5', r: '1.1'}],
    ],
  };

  function knowledgeTopicMeta(name) {
    var key = String(name || '');
    return KB_TOPIC_META[key] || KB_TOPIC_CUSTOM_META;
  }

  function standingRulesExplanation(zh) {
    return t(
      zh,
      'Promoted into HQ or local agent instruction files and loaded automatically in every new session. All other knowledge stays in the library for HQ to look up on demand.',
      '已提升并写入 HQ 或本机 Agent 指令文件，每次新会话自动生效；其余知识保留在库中，由 HQ 按需检索参考。'
    );
  }

  function makeSvgEl(doc, tag) {
    return typeof doc.createElementNS === 'function'
      ? doc.createElementNS('http://www.w3.org/2000/svg', tag)
      : doc.createElement(tag);
  }

  function makeTopicIcon(doc, name, size) {
    var meta = knowledgeTopicMeta(name);
    var px = String(size || 14);
    var svg = makeSvgEl(doc, 'svg');
    svg.setAttribute('class', 'kb-topic-icon kb-topic-tone-' + meta.tone);
    svg.setAttribute('viewBox', '0 0 24 24');
    svg.setAttribute('width', px);
    svg.setAttribute('height', px);
    svg.setAttribute('fill', 'none');
    svg.setAttribute('stroke', 'currentColor');
    svg.setAttribute('stroke-width', '1.9');
    svg.setAttribute('stroke-linecap', 'round');
    svg.setAttribute('stroke-linejoin', 'round');
    svg.setAttribute('aria-hidden', 'true');
    svg.setAttribute('focusable', 'false');
    svg.setAttribute('data-topic-icon', meta.icon);
    meta.shapes.forEach(function (spec) {
      var child = makeSvgEl(doc, spec[0]);
      var attrs = spec[1];
      Object.keys(attrs).forEach(function (k) {
        child.setAttribute(k, attrs[k]);
      });
      svg.appendChild(child);
    });
    return svg;
  }

  function makeTopicPill(doc, name, zh) {
    var meta = knowledgeTopicMeta(name);
    var pill = makeEl(doc, 'span', 'kb-topic-pill kb-topic-tone-' + meta.tone);
    pill.setAttribute('data-kb-topic-pill', String(name || ''));
    pill.appendChild(makeTopicIcon(doc, name, 12));
    pill.appendChild(makeEl(doc, 'span', 'kb-topic-pill-label', knowledgeTopicLabel(name, zh)));
    return pill;
  }

  var KB_KINDS = {
    facts: ['Facts', '事实信息'],
    howto: ['How-to', '操作方法'],
    pitfalls: ['Pitfalls', '避坑提醒'],
    judgment: ['Judgment', '判断依据'],
    decisions: ['Decisions', '决策记录'],
  };

  var KB_PROVENANCE = {
    correction: ['User correction', '用户纠正'],
    recurrence: ['Repeated observation', '重复出现'],
    mined: ['Conversation review', '会话整理'],
    capture: ['Agent note', 'Agent 记录'],
    self: ['HQ observation', 'HQ 观察'],
  };

  var KB_AUDIENCE = {
    hq: ['HQ standing rules', 'HQ 固定规则'],
    machine: ['All local agents', '本机全部 Agent'],
    repo: ['Project repo', '指定项目'],
    everyone: ['Product feedback', '产品改进建议'],
  };

  function knowledgeTopicLabel(name, zh) {
    var key = String(name || '');
    if (KB_TOPICS[key]) return KB_TOPICS[key][zh ? 1 : 0];
    var cleaned = key.replace(/[-_]+/g, ' ').trim();
    if (!cleaned) return key;
    return cleaned.charAt(0).toUpperCase() + cleaned.slice(1);
  }

  function knowledgeKindLabel(kind, zh) {
    var key = String(kind || '');
    return KB_KINDS[key] ? KB_KINDS[key][zh ? 1 : 0] : key;
  }

  function knowledgeProvenanceLabel(prov, zh) {
    var key = String(prov || '');
    return KB_PROVENANCE[key] ? KB_PROVENANCE[key][zh ? 1 : 0] : key;
  }

  function stripTitleKey(title, id) {
    var text = String(title || '');
    var full = String(id || '');
    var slug = full.indexOf('/') >= 0 ? full.slice(full.indexOf('/') + 1) : full;
    if (!slug || text.toLowerCase().indexOf(slug.toLowerCase()) !== 0) return text;
    var after = text.slice(slug.length);
    // Only strip when the prefix is followed by an explicit key delimiter (: · — -) or
    // is a multi-word hyphenated slug (never strip a normal prose word like "Cleanup flow").
    if (!/^\s*[:·—\-]\s*/.test(after) && !(slug.indexOf('-') >= 0 && /^\s+/.test(after))) return text;
    var rest = after.replace(/^[\s:·—\-]+/, '').trim();
    return rest || text;
  }

  function knowledgeUsage(entry, zh, nowSec) {
    if (!entry) return {title: '', state: '', explanation: '', isRule: false, isPending: false, isOverdue: false};
    var pending = !!(entry.promoted_at && !entry.landed_at);
    var isRule = !!(entry.audience || entry.promoted_at || entry.landed_at);
    var now = typeof nowSec === 'number' ? nowSec : Math.floor(Date.now() / 1000);
    var isOverdue = !!(pending && entry.audience !== 'everyone' && entry.promoted_at && (now - Number(entry.promoted_at)) >= 14 * 86400);
    var aud = String(entry.audience || '');
    if (!aud || !KB_AUDIENCE[aud]) {
      var unknown = pending || !!entry.landed_at || !!aud;
      return {
        title: unknown ? t(zh, 'Use not recorded', '用途待确认') : t(zh, 'HQ reference', 'HQ 按需参考'),
        state: '',
        explanation: unknown
          ? t(zh, 'This older record has no recognized use. Review its destination before choosing a new plan.', '这条旧记录未注明可识别的用途，请先核对应用记录。')
          : t(zh, 'Stored in the knowledge base for HQ to look up on demand; not written to a standing rule file.', '仅存在知识库里，HQ 按需读取，未写入固定规则文件。'),
        isRule: isRule,
        isPending: pending,
        isOverdue: isOverdue,
      };
    }
    var title = KB_AUDIENCE[aud][zh ? 1 : 0];
    var state = pending
      ? (aud === 'everyone' ? t(zh, 'Feedback pending', '待完成反馈') : t(zh, 'Ready to apply', '待写入规则'))
      : (entry.landed_at ? t(zh, 'Applied to rules', '已写入规则') : t(zh, 'Rule planned', '已指定用途'));
    var explanation = pending
      ? aud === 'everyone'
        ? t(zh, 'Prepares a prefilled GitHub Issue draft for gtmux (only this entry); does not publish until you submit it.', '生成一条发给 gtmux GitHub 的 Issue 草稿，等你确认后才会提交；仅含本条内容。')
        : aud === 'hq'
          ? t(zh, 'Writes to HQ’s LOCAL.md so HQ reads it on every start.', '写入 HQ 的 LOCAL.md，HQ 每次启动都会读取。')
          : aud === 'repo'
            ? t(zh, 'Writes into the chosen repository’s AGENTS.md (without committing).', '写入指定代码仓库的 AGENTS.md（不会自动 git commit）。')
            : t(zh, 'Syncs into this computer’s global agent instruction files (such as ~/.claude/CLAUDE.md and ~/.codex/AGENTS.md) for new sessions.', '同步到本机各 Agent 全局规则文件（如 ~/.claude/CLAUDE.md、~/.codex/AGENTS.md），新开会话即生效。')
      : t(zh, 'Destination recorded. New sessions load updated files; running sessions may need a restart.', '已记录写入位置。新开会话自动加载，运行中的会话需重开才会读取更新后的文件。');
    return {title: title, state: state, explanation: explanation, isRule: true, isPending: pending, isOverdue: isOverdue};
  }

  function formatKiB(bytes) {
    var n = Number(bytes || 0);
    if (n <= 0) return '0 KiB';
    return (n / 1024).toFixed(1) + ' KiB';
  }

  function resolveKnowledgeTitle(entry, zh, langOverride) {
    if (!entry) return {text: '', langTag: ''};
    var want = langOverride || (zh ? 'zh' : 'en');
    var lang = String(entry.lang || '').toLowerCase();
    var altLang = String(entry.alt_lang || '').toLowerCase();
    if (lang === want && entry.title) return {text: stripTitleKey(entry.title, entry.id), langTag: ''};
    if (altLang === want && entry.alt_title) return {text: stripTitleKey(entry.alt_title, entry.id), langTag: ''};
    var fallback = stripTitleKey(entry.title || entry.alt_title || entry.id || '', entry.id);
    var langTag = lang && lang !== want ? lang.toUpperCase() : '';
    return {text: fallback, langTag: langTag};
  }

  function resolveKnowledgeSnippet(entry, zh) {
    if (!entry || entry.sensitive || entry.encrypted) return '';
    var want = zh ? 'zh' : 'en';
    var altLang = String(entry.alt_lang || '').toLowerCase();
    if (altLang === want && entry.alt_snippet) return String(entry.alt_snippet);
    return String(entry.snippet || entry.alt_snippet || '');
  }

  function resolveKnowledgeBody(entry, zh, langOverride) {
    if (!entry) return '';
    var want = langOverride || (zh ? 'zh' : 'en');
    var lang = String(entry.lang || '').toLowerCase();
    var altLang = String(entry.alt_lang || '').toLowerCase();
    if (lang === want && entry.body) return String(entry.body);
    if (altLang === want && entry.alt_body) return String(entry.alt_body);
    return String(entry.body || entry.alt_body || '');
  }

  function renderBoardView(doc, data, opts) {
    opts = opts || {};
    var zh = !!opts.zh;
    var root = makeEl(doc, 'div', 'hq-board-view');
    root.setAttribute('data-testid', 'hq-board-view');

    var toolbar = makeEl(doc, 'div', 'hq-hub-toolbar');
    var meta = makeEl(doc, 'span', 'hq-hub-meta');
    if (data && data.exists && data.updated_at) {
      var age = formatAge(data.updated_at, zh, opts.nowSec);
      meta.textContent = zh ? '更新于 ' + age : 'Updated ' + age;
    } else {
      meta.textContent = t(zh, 'Situation board', '态势板');
    }
    toolbar.appendChild(meta);

    if (typeof opts.onRefresh === 'function') {
      var refresh = makeEl(doc, 'button', 'dialog-secondary hq-hub-refresh', t(zh, 'Refresh', '刷新'));
      refresh.type = 'button';
      refresh.setAttribute('data-testid', 'hq-board-refresh');
      refresh.onclick = opts.onRefresh;
      toolbar.appendChild(refresh);
    }
    root.appendChild(toolbar);

    var text = data && data.exists ? String(data.text || '').trim() : '';
    if (!text) {
      root.appendChild(
        makeEl(
          doc,
          'p',
          'hq-matters-empty',
          t(zh, 'No situation board recorded yet.', '暂未生成态势板。')
        )
      );
      return root;
    }

    var body = makeEl(doc, 'div', 'hq-board-content');
    if (typeof opts.renderMarkdown === 'function') {
      body.appendChild(opts.renderMarkdown(text));
    } else {
      body.appendChild(makeEl(doc, 'pre', 'hq-board-plain', text));
    }
    root.appendChild(body);
    return root;
  }

  function sortKnowledgeEntries(entries, sortMode) {
    var list = Array.isArray(entries) ? entries.slice() : [];
    if (sortMode === 'hits') {
      list.sort(function (a, b) {
        var diff = (Number(b && b.hits) || 0) - (Number(a && a.hits) || 0);
        if (diff !== 0) return diff;
        return (Number(b && b.at) || 0) - (Number(a && a.at) || 0);
      });
    } else {
      list.sort(function (a, b) {
        return (Number(b && b.at) || 0) - (Number(a && a.at) || 0);
      });
    }
    return list;
  }

  function renderKnowledgeIndex(doc, data, opts) {
    opts = opts || {};
    var zh = !!opts.zh;
    var query = String(opts.query || '');
    var activeTopic = String(opts.topic || '');
    var sortMode = opts.sort === 'hits' ? 'hits' : 'recent';
    var root = makeEl(doc, 'div', 'hq-kb-view');
    root.setAttribute('data-testid', 'hq-kb-view');

    var searchForm = makeEl(doc, 'form', 'hq-kb-search-row');
    var input = makeEl(doc, 'input', 'hq-kb-search');
    input.type = 'search';
    input.value = query;
    input.placeholder = t(zh, 'Search titles, tags, or body…', '搜索标题、标签或正文…');
    input.setAttribute('aria-label', t(zh, 'Search knowledge base', '搜索知识库'));
    input.setAttribute('data-testid', 'hq-kb-search');
    searchForm.appendChild(input);

    var searchBtn = makeEl(doc, 'button', 'dialog-secondary hq-kb-search-btn', t(zh, 'Search', '搜索'));
    searchBtn.type = 'submit';
    searchForm.appendChild(searchBtn);

    if (query.trim()) {
      var clearBtn = makeEl(doc, 'button', 'dialog-secondary hq-kb-clear-btn', t(zh, 'Clear', '清除'));
      clearBtn.type = 'button';
      clearBtn.onclick = function () {
        if (typeof opts.onQueryChange === 'function') opts.onQueryChange('');
      };
      searchForm.appendChild(clearBtn);
    }

    if (typeof opts.onRefresh === 'function') {
      var refresh = makeEl(doc, 'button', 'dialog-secondary hq-hub-refresh', t(zh, 'Refresh', '刷新'));
      refresh.type = 'button';
      refresh.setAttribute('data-testid', 'hq-kb-refresh');
      refresh.onclick = opts.onRefresh;
      searchForm.appendChild(refresh);
    }

    if (typeof opts.onOpenWorkspace === 'function') {
      var fullBtn = makeEl(doc, 'button', 'dialog-secondary hq-kb-open-ws', t(zh, 'Open full view ↗', '展开全屏工作区 ↗'));
      fullBtn.type = 'button';
      fullBtn.setAttribute('data-testid', 'hq-kb-open-workspace');
      fullBtn.onclick = opts.onOpenWorkspace;
      searchForm.appendChild(fullBtn);
    }

    searchForm.onsubmit = function (e) {
      if (e && e.preventDefault) e.preventDefault();
      if (typeof opts.onQueryChange === 'function') opts.onQueryChange((input.value || '').trim());
    };
    root.appendChild(searchForm);

    var controls = makeEl(doc, 'div', 'hq-kb-controls');
    var topicsWrap = makeEl(doc, 'div', 'hq-hub-chips');
    topicsWrap.setAttribute('role', 'group');
    topicsWrap.setAttribute('aria-label', t(zh, 'Topics', '主题筛选'));

    var allChip = makeEl(doc, 'button', 'hq-hub-chip' + (!activeTopic ? ' is-active' : ''), t(zh, 'All', '全部'));
    allChip.type = 'button';
    allChip.setAttribute('aria-pressed', String(!activeTopic));
    allChip.onclick = function () {
      if (typeof opts.onTopicChange === 'function') opts.onTopicChange('');
    };
    topicsWrap.appendChild(allChip);

    var topics = Array.isArray(data && data.topics) ? data.topics : [];
    topics.forEach(function (tp) {
      if (!tp || !tp.name) return;
      if (!tp.count && tp.name !== activeTopic) return;
      var active = tp.name === activeTopic;
      var chip = makeEl(doc, 'button', 'hq-hub-chip kb-topic-chip' + (active ? ' is-active' : ''));
      chip.type = 'button';
      chip.setAttribute('aria-pressed', String(active));
      chip.setAttribute('data-kb-topic', tp.name);
      chip.appendChild(makeTopicIcon(doc, tp.name, 13));
      chip.appendChild(makeEl(doc, 'span', '', knowledgeTopicLabel(tp.name, zh) + (tp.count ? ' (' + tp.count + ')' : '')));
      chip.onclick = function () {
        if (typeof opts.onTopicChange === 'function') opts.onTopicChange(active ? '' : tp.name);
      };
      topicsWrap.appendChild(chip);
    });
    controls.appendChild(topicsWrap);

    var sortWrap = makeEl(doc, 'div', 'hq-hub-chips hq-kb-sort');
    [
      ['recent', t(zh, 'Recent', '最新')],
      ['hits', t(zh, 'Most used', '最常用')],
    ].forEach(function (pair) {
      var active = sortMode === pair[0];
      var btn = makeEl(doc, 'button', 'hq-hub-chip' + (active ? ' is-active' : ''), pair[1]);
      btn.type = 'button';
      btn.setAttribute('aria-pressed', String(active));
      btn.setAttribute('data-kb-sort', pair[0]);
      btn.onclick = function () {
        if (typeof opts.onSortChange === 'function') opts.onSortChange(pair[0]);
      };
      sortWrap.appendChild(btn);
    });
    controls.appendChild(sortWrap);
    root.appendChild(controls);

    var candidates = Array.isArray(data && data.candidate_items) ? data.candidate_items : [];
    if (candidates.length > 0) {
      var details = makeEl(doc, 'details', 'hq-kb-candidates');
      details.setAttribute('data-testid', 'hq-kb-candidates');
      details.appendChild(
        makeEl(
          doc,
          'summary',
          'hq-kb-candidates-summary',
          zh ? '待提炼线索 (' + candidates.length + ')' : 'Pending captures (' + candidates.length + ')'
        )
      );
      var candList = makeEl(doc, 'div', 'hq-kb-candidates-list');
      candidates.forEach(function (c) {
        if (!c) return;
        var row = makeEl(doc, 'div', 'hq-kb-candidate-row');
        var head = makeEl(doc, 'div', 'hq-kb-candidate-meta');
        if (c.topic) head.appendChild(makeEl(doc, 'span', 'hq-kb-pill', c.topic));
        if (c.source) head.appendChild(makeEl(doc, 'span', 'hq-kb-pill', c.source));
        if (c.pane) head.appendChild(makeEl(doc, 'span', 'hq-kb-pill', c.pane));
        var cAge = formatAge(c.at, zh, opts.nowSec);
        if (cAge) head.appendChild(makeEl(doc, 'span', 'hq-hub-meta', cAge));
        row.appendChild(head);
        row.appendChild(makeEl(doc, 'div', 'hq-kb-candidate-lesson', c.lesson || c.key || ''));
        candList.appendChild(row);
      });
      details.appendChild(candList);
      root.appendChild(details);
    }

    var entries = sortKnowledgeEntries(data && data.entries, sortMode);
    if (!entries.length) {
      root.appendChild(
        makeEl(
          doc,
          'p',
          'hq-matters-empty',
          query.trim() || activeTopic
            ? t(zh, 'No knowledge entries match this filter.', '没有匹配当前筛选条件的知识条目。')
            : t(zh, 'No knowledge entries recorded yet.', '暂时还没有记录知识条目。')
        )
      );
      return root;
    }

    var list = makeEl(doc, 'div', 'hq-kb-list');
    entries.forEach(function (entry) {
      if (!entry || !entry.id) return;
      var btn = makeEl(doc, 'button', 'hq-kb-row');
      btn.type = 'button';
      btn.setAttribute('data-kb-id', entry.id);

      var titleRow = makeEl(doc, 'div', 'hq-kb-row-head');
      var resolved = resolveKnowledgeTitle(entry, zh);
      titleRow.appendChild(makeEl(doc, 'span', 'hq-kb-row-title', resolved.text));
      if (resolved.langTag) titleRow.appendChild(makeEl(doc, 'span', 'hq-kb-pill', resolved.langTag));
      if (entry.sensitive) titleRow.appendChild(makeEl(doc, 'span', 'hq-kb-pill', t(zh, 'Local', '仅本机')));
      btn.appendChild(titleRow);

      var metaRow = makeEl(doc, 'div', 'hq-kb-row-meta');
      if (!activeTopic && entry.topic) metaRow.appendChild(makeTopicPill(doc, entry.topic, zh));
      if (entry.kind) metaRow.appendChild(makeEl(doc, 'span', 'hq-kb-pill', knowledgeKindLabel(entry.kind, zh)));
      if (entry.landed_at) {
        metaRow.appendChild(makeEl(doc, 'span', 'hq-kb-pill is-landed', t(zh, 'Landed', '已落地')));
      } else if (entry.promoted_at) {
        metaRow.appendChild(makeEl(doc, 'span', 'hq-kb-pill is-promoted', t(zh, 'Promotion pending', '待晋升')));
      }
      if (entry.hits) {
        metaRow.appendChild(
          makeEl(doc, 'span', 'hq-hub-meta', zh ? '引用 ' + entry.hits + ' 次' : entry.hits + ' hits')
        );
      }
      var age = formatAge(entry.at, zh, opts.nowSec);
      if (age) metaRow.appendChild(makeEl(doc, 'span', 'hq-hub-meta', age));
      btn.appendChild(metaRow);

      btn.onclick = function () {
        if (typeof opts.onSelect === 'function') opts.onSelect(entry.id);
      };
      list.appendChild(btn);
    });
    root.appendChild(list);
    return root;
  }

  function renderKnowledgeDetail(doc, entry, opts) {
    opts = opts || {};
    var zh = !!opts.zh;
    var root = makeEl(doc, 'div', 'hq-kb-detail');
    root.setAttribute('data-testid', 'hq-kb-detail');

    if (typeof opts.onBack === 'function') {
      var back = makeEl(doc, 'button', 'dialog-secondary hq-matter-back', t(zh, '‹ All entries', '‹ 返回知识列表'));
      back.type = 'button';
      back.setAttribute('data-testid', 'hq-kb-back');
      back.onclick = opts.onBack;
      root.appendChild(back);
    }

    if (!entry) {
      root.appendChild(makeEl(doc, 'p', 'hq-matters-empty', t(zh, 'Entry unavailable.', '该知识条目暂不可读。')));
      return root;
    }

    var resolved = resolveKnowledgeTitle(entry, zh);
    root.appendChild(makeEl(doc, 'h3', 'hq-matter-title', resolved.text));

    var meta = makeEl(doc, 'div', 'hq-kb-row-meta hq-kb-detail-meta');
    if (entry.topic) meta.appendChild(makeTopicPill(doc, entry.topic, zh));
    if (entry.kind) meta.appendChild(makeEl(doc, 'span', 'hq-kb-pill', knowledgeKindLabel(entry.kind, zh)));
    if (entry.provenance) meta.appendChild(makeEl(doc, 'span', 'hq-kb-pill', entry.provenance));
    if (entry.landed_ref) meta.appendChild(makeEl(doc, 'span', 'hq-kb-pill is-landed', entry.landed_ref));
    if (entry.hits) {
      meta.appendChild(makeEl(doc, 'span', 'hq-hub-meta', zh ? '引用 ' + entry.hits + ' 次' : entry.hits + ' hits'));
    }
    var age = formatAge(entry.at, zh, opts.nowSec);
    if (age) meta.appendChild(makeEl(doc, 'span', 'hq-hub-meta', age));
    root.appendChild(meta);

    var bodyText = resolveKnowledgeBody(entry, zh).trim();
    var bodyWrap = makeEl(doc, 'div', 'hq-kb-detail-body');
    if (!bodyText) {
      bodyWrap.appendChild(makeEl(doc, 'p', 'hq-matters-empty', t(zh, 'No content recorded.', '暂无正文内容。')));
    } else if (typeof opts.renderMarkdown === 'function') {
      bodyWrap.appendChild(opts.renderMarkdown(bodyText));
    } else {
      bodyWrap.appendChild(makeEl(doc, 'pre', 'hq-board-plain', bodyText));
    }
    root.appendChild(bodyWrap);

    if (Array.isArray(entry.sources) && entry.sources.length) {
      var srcSec = makeEl(doc, 'section', 'hq-matters-group');
      srcSec.appendChild(makeEl(doc, 'h4', 'hq-matters-group-title', t(zh, 'Sources', '关联来源')));
      entry.sources.forEach(function (src) {
        if (!src) return;
        var line = [src.pane, src.lesson || src.key].filter(Boolean).join(' · ');
        if (line) srcSec.appendChild(makeEl(doc, 'p', 'hq-kb-source-line', line));
      });
      root.appendChild(srcSec);
    }

    return root;
  }

  function severityLabel(sev, zh) {
    if (sev === 'important') return t(zh, 'Important', '关键');
    if (sev === 'notable') return t(zh, 'Notable', '重要');
    return t(zh, 'Routine', '常规');
  }

  function renderEventsView(doc, rows, opts) {
    opts = opts || {};
    var zh = !!opts.zh;
    var severity = String(opts.severity || '');
    var acts = !!opts.acts;
    var root = makeEl(doc, 'div', 'hq-events-view');
    root.setAttribute('data-testid', 'hq-events-view');

    var toolbar = makeEl(doc, 'div', 'hq-hub-toolbar hq-events-toolbar');
    var filters = makeEl(doc, 'div', 'hq-hub-chips');
    [
      ['', t(zh, 'All', '全部')],
      ['notable', t(zh, 'Notable+', '重要及以上')],
      ['important', t(zh, 'Important', '仅关键')],
    ].forEach(function (pair) {
      var active = severity === pair[0];
      var btn = makeEl(doc, 'button', 'hq-hub-chip' + (active ? ' is-active' : ''), pair[1]);
      btn.type = 'button';
      btn.setAttribute('aria-pressed', String(active));
      btn.setAttribute('data-event-severity', pair[0] || 'all');
      btn.onclick = function () {
        if (typeof opts.onSeverityChange === 'function') opts.onSeverityChange(pair[0]);
      };
      filters.appendChild(btn);
    });

    var actsBtn = makeEl(
      doc,
      'button',
      'hq-hub-chip' + (acts ? ' is-active' : ''),
      t(zh, 'HQ actions', 'HQ 操作')
    );
    actsBtn.type = 'button';
    actsBtn.setAttribute('aria-pressed', String(acts));
    actsBtn.setAttribute('data-testid', 'hq-events-acts');
    actsBtn.onclick = function () {
      if (typeof opts.onActsChange === 'function') opts.onActsChange(!acts);
    };
    filters.appendChild(actsBtn);
    toolbar.appendChild(filters);

    if (typeof opts.onRefresh === 'function') {
      var refresh = makeEl(doc, 'button', 'dialog-secondary hq-hub-refresh', t(zh, 'Refresh', '刷新'));
      refresh.type = 'button';
      refresh.setAttribute('data-testid', 'hq-events-refresh');
      refresh.onclick = opts.onRefresh;
      toolbar.appendChild(refresh);
    }
    root.appendChild(toolbar);

    var list = Array.isArray(rows) ? rows : [];
    if (!list.length) {
      root.appendChild(makeEl(doc, 'p', 'hq-matters-empty', t(zh, 'No matching events.', '暂无匹配事件。')));
      return root;
    }

    var feed = makeEl(doc, 'div', 'hq-events-list');
    list.forEach(function (ev) {
      if (!ev) return;
      var sev = ev.severity || 'routine';
      var item = makeEl(doc, 'div', 'hq-event-row is-' + sev);
      var head = makeEl(doc, 'div', 'hq-event-head');
      head.appendChild(makeEl(doc, 'span', 'hq-event-sev is-' + sev, severityLabel(sev, zh)));
      head.appendChild(makeEl(doc, 'span', 'hq-event-name', ev.event || ev.state || 'event'));
      var who = [ev.agent, ev.pane, ev.session].filter(Boolean).join(' · ');
      if (who) head.appendChild(makeEl(doc, 'span', 'hq-event-who', who));
      var age = formatAge(ev.ts, zh, opts.nowSec);
      if (age) head.appendChild(makeEl(doc, 'span', 'hq-hub-meta hq-event-age', age));
      item.appendChild(head);

      var detailText = [ev.summary, ev.outcome, ev.kind].filter(Boolean).join(' · ').trim();
      if (detailText) {
        item.appendChild(makeEl(doc, 'p', 'hq-event-summary', detailText));
      }
      feed.appendChild(item);
    });
    root.appendChild(feed);
    return root;
  }

  // createKnowledgeWorkspace builds a persistent standalone calm 3-pane KMS workspace
  // whose search input survives incremental updates so typing never loses keyboard focus.
  function createKnowledgeWorkspace(doc, opts) {
    opts = opts || {};
    var root = makeEl(doc, 'div', 'kb-ws');
    root.setAttribute('data-testid', 'kb-workspace');

    var topbar = makeEl(doc, 'header', 'kb-ws-bar');
    var backBtn = makeEl(doc, 'button', 'kb-ws-btn kb-ws-back', '');
    backBtn.type = 'button';
    backBtn.setAttribute('data-testid', 'kb-ws-back');
    backBtn.onclick = function () { if (typeof opts.onClose === 'function') opts.onClose(); };
    var titleWrap = makeEl(doc, 'div', 'kb-ws-title-wrap');
    var titleEl = makeEl(doc, 'h1', 'kb-ws-title', '');
    var countEl = makeEl(doc, 'span', 'kb-ws-count', '');
    titleWrap.appendChild(titleEl);
    titleWrap.appendChild(countEl);
    var topActions = makeEl(doc, 'div', 'kb-ws-bar-actions');
    var healthBtn = makeEl(doc, 'button', 'kb-ws-btn', '');
    healthBtn.type = 'button';
    healthBtn.setAttribute('data-testid', 'kb-ws-health-toggle');
    var refreshBtn = makeEl(doc, 'button', 'kb-ws-btn', '');
    refreshBtn.type = 'button';
    refreshBtn.setAttribute('data-testid', 'kb-ws-refresh');
    refreshBtn.onclick = function () { if (typeof opts.onRefresh === 'function') opts.onRefresh(); };
    var captureBtn = makeEl(doc, 'button', 'kb-ws-btn kb-ws-btn-primary');
    captureBtn.type = 'button';
    captureBtn.setAttribute('data-testid', 'kb-ws-capture-toggle');
    topActions.appendChild(captureBtn);
    topActions.appendChild(healthBtn);
    topActions.appendChild(refreshBtn);
    topbar.appendChild(backBtn);
    topbar.appendChild(titleWrap);
    topbar.appendChild(topActions);
    root.appendChild(topbar);

    var captureBanner = makeEl(doc, 'section', 'kb-ws-capture-panel');
    captureBanner.setAttribute('data-testid', 'kb-ws-capture-panel');
    captureBanner.hidden = true;
    root.appendChild(captureBanner);

    var healthBanner = makeEl(doc, 'section', 'kb-ws-health-panel');
    healthBanner.setAttribute('data-testid', 'kb-ws-health-panel');
    healthBanner.hidden = true;
    root.appendChild(healthBanner);

    var bodyGrid = makeEl(doc, 'div', 'kb-ws-grid');

    // Col 1: Navigation Rail (Views + Topics + Quiet Budget Summary)
    var navRail = makeEl(doc, 'aside', 'kb-ws-nav');
    navRail.setAttribute('data-testid', 'kb-ws-nav');
    bodyGrid.appendChild(navRail);

    // Col 2: List Rail (Persistent Search Input + Dynamic Results)
    var listPane = makeEl(doc, 'section', 'kb-ws-list-pane');
    var searchWrap = makeEl(doc, 'div', 'kb-ws-search-wrap');
    var searchInput = makeEl(doc, 'input', 'kb-ws-search');
    searchInput.type = 'text';
    searchInput.autocomplete = 'off';
    searchInput.spellcheck = false;
    searchInput.setAttribute('data-testid', 'kb-ws-search');
    var searchClear = makeEl(doc, 'button', 'kb-ws-search-clear', '×');
    searchClear.type = 'button';
    searchClear.hidden = true;
    searchClear.setAttribute('data-testid', 'kb-ws-search-clear');
    searchWrap.appendChild(searchInput);
    searchWrap.appendChild(searchClear);

    var listControls = makeEl(doc, 'div', 'kb-ws-list-controls');
    var listResults = makeEl(doc, 'div', 'kb-ws-list-results');
    listResults.setAttribute('data-testid', 'kb-ws-list-results');
    listPane.appendChild(searchWrap);
    listPane.appendChild(listControls);
    listPane.appendChild(listResults);
    bodyGrid.appendChild(listPane);

    // Col 3: Reading Canvas + Optional Inspector
    var readerPane = makeEl(doc, 'section', 'kb-ws-reader-pane');
    readerPane.setAttribute('data-testid', 'kb-ws-reader');
    bodyGrid.appendChild(readerPane);

    var inspectorPane = makeEl(doc, 'aside', 'kb-ws-inspector');
    inspectorPane.setAttribute('data-testid', 'kb-ws-inspector');
    inspectorPane.hidden = true;
    bodyGrid.appendChild(inspectorPane);

    root.appendChild(bodyGrid);

    searchInput.oninput = function () {
      var val = searchInput.value || '';
      searchClear.hidden = !val.trim();
      if (typeof opts.onQueryInput === 'function') opts.onQueryInput(val);
    };
    searchClear.onclick = function () {
      searchInput.value = '';
      searchClear.hidden = true;
      if (typeof opts.onQueryInput === 'function') opts.onQueryInput('');
      if (typeof searchInput.focus === 'function') searchInput.focus();
    };
    healthBtn.onclick = function () {
      if (typeof opts.onToggleHealth === 'function') opts.onToggleHealth();
    };
    captureBtn.onclick = function () {
      if (typeof opts.onToggleCapture === 'function') opts.onToggleCapture();
    };

    function filterEntriesByView(entries, view, topic, kind) {
      var list = Array.isArray(entries) ? entries.slice() : [];
      if (view === 'inbox') {
        list = list.filter(function (e) { return !!(e && e.promoted_at && !e.landed_at); });
        list.sort(function (a, b) { return (Number(a.promoted_at) || 0) - (Number(b.promoted_at) || 0); });
        return list;
      }
      if (view === 'rules') {
        list = list.filter(function (e) { return !!(e && (e.audience || e.promoted_at || e.landed_at)); });
      } else if (view === 'vault') {
        list = list.filter(function (e) { return !!(e && (e.sensitive || e.encrypted)); });
      } else if (view === 'tools') {
        list = list.filter(function (e) { return !!(e && e.has_tool); });
      }
      if (topic) {
        list = list.filter(function (e) { return e && e.topic === topic; });
      }
      if (kind) {
        list = list.filter(function (e) { return e && e.kind === kind; });
      }
      return list;
    }

    function update(state) {
      state = state || {};
      var zh = !!state.zh;
      var nowSec = state.nowSec;
      var data = state.data || {entries: [], topics: [], promotions: {pending: 0}, candidates: {pending: 0}};
      var allEntries = Array.isArray(data.entries) ? data.entries : [];
      var topics = Array.isArray(data.topics) ? data.topics : [];
      var health = state.health || null;
      var view = state.view || 'all';
      var activeTopic = String(state.topic || '');
      var activeKind = String(state.kind || '');
      var sortMode = state.sort === 'hits' ? 'hits' : 'recent';
      var query = String(state.query || '');
      var selectedID = String(state.selectedID || '');
      var entry = state.entry || null;
      var inspectorOpen = !!state.inspectorOpen && !!entry;
      var healthOpen = !!state.healthOpen;
      var captureOpen = !!state.captureOpen;

      backBtn.textContent = t(zh, '‹ Workspace', '‹ 返回工作台');
      titleEl.textContent = t(zh, 'Knowledge Base', '知识库');
      var nonEmptyTopics = topics.filter(function (tp) { return tp && (tp.count > 0 || tp.name === activeTopic); });
      countEl.textContent = zh
        ? allEntries.length + ' 条 · ' + nonEmptyTopics.length + ' 主题'
        : allEntries.length + (allEntries.length === 1 ? ' entry' : ' entries') + ' · ' + nonEmptyTopics.length + ' topics';
      captureBtn.textContent = t(zh, '+ Capture', '+ 随手记录');
      captureBtn.setAttribute('aria-pressed', String(captureOpen));
      healthBtn.textContent = t(zh, 'Health & Sync', '规则健康');
      healthBtn.setAttribute('aria-pressed', String(healthOpen));
      refreshBtn.textContent = t(zh, 'Refresh', '刷新');

      // Quick Capture inline panel
      captureBanner.hidden = !captureOpen;
      captureBanner.innerHTML = '';
      if (captureOpen) {
        var capForm = makeEl(doc, 'form', 'kb-ws-cap-form');
        capForm.setAttribute('data-testid', 'kb-ws-capture-form');
        var topicSel = makeEl(doc, 'select', 'kb-ws-select');
        topicSel.setAttribute('data-testid', 'kb-ws-capture-topic');
        var allTopicNames = topics.length
          ? topics.map(function (tp) { return tp.name; })
          : ['pitfalls', 'workflows', 'best-practices', 'corrections', 'accounts', 'environment'];
        allTopicNames.forEach(function (name) {
          var opt = makeEl(doc, 'option', '', knowledgeTopicLabel(name, zh));
          opt.value = name;
          if (name === (state.captureTopic || activeTopic || 'pitfalls')) opt.selected = true;
          topicSel.appendChild(opt);
        });
        topicSel.onchange = function () {
          if (typeof opts.onCaptureChange === 'function') opts.onCaptureChange({topic: topicSel.value});
        };
        var lessonIn = makeEl(doc, 'input', 'kb-ws-act-input kb-ws-cap-input');
        lessonIn.type = 'text';
        lessonIn.placeholder = t(zh, 'Write a concise lesson or pitfall for HQ to organize…', '写一句简明经验或踩坑记录，交由 HQ 整理入库…');
        lessonIn.value = state.captureLesson || '';
        lessonIn.setAttribute('data-testid', 'kb-ws-capture-lesson');
        lessonIn.oninput = function () {
          if (typeof opts.onCaptureChange === 'function') opts.onCaptureChange({lesson: lessonIn.value});
        };
        var capSub = makeEl(doc, 'button', 'kb-ws-btn kb-ws-btn-primary', state.captureSubmitting ? t(zh, 'Saving…', '保存中…') : t(zh, 'Save note', '保存记录'));
        capSub.type = 'submit';
        capSub.disabled = !!state.captureSubmitting;
        capSub.setAttribute('data-testid', 'kb-ws-capture-submit');
        var capCancel = makeEl(doc, 'button', 'kb-ws-btn', t(zh, 'Cancel', '取消'));
        capCancel.type = 'button';
        capCancel.onclick = function () { if (typeof opts.onToggleCapture === 'function') opts.onToggleCapture(); };
        capForm.appendChild(topicSel);
        capForm.appendChild(lessonIn);
        capForm.appendChild(capSub);
        capForm.appendChild(capCancel);
        capForm.onsubmit = function (ev) {
          if (ev && ev.preventDefault) ev.preventDefault();
          if (typeof opts.onCapture === 'function') {
            opts.onCapture({topic: topicSel.value || 'pitfalls', lesson: (lessonIn.value || '').trim()});
          }
        };
        captureBanner.appendChild(capForm);
        if (state.captureError) captureBanner.appendChild(makeEl(doc, 'p', 'kb-ws-act-err', state.captureError));
      }

      searchInput.placeholder = t(zh, 'Search title, tags, or body…', '搜索标题、标签或正文…');
      searchInput.setAttribute('aria-label', t(zh, 'Search knowledge base', '搜索知识库'));
      if (searchInput.value !== query) searchInput.value = query;
      searchClear.hidden = !query.trim();
      searchClear.setAttribute('aria-label', t(zh, 'Clear search', '清除搜索'));

      // Health panel (carrier sync, 24 KiB budget, lint suggestions, vault custody)
      healthBanner.hidden = !healthOpen;
      healthBanner.innerHTML = '';
      if (healthOpen) {
        var hGrid = makeEl(doc, 'div', 'kb-ws-health-grid');
        var budgets = health && health.budgets ? health.budgets : {local_md_bytes: 0, machine_md_bytes: 0, limit_bytes: 24576};
        var limit = budgets.limit_bytes || 24576;
        var bCard = makeEl(doc, 'div', 'kb-ws-health-card');
        bCard.appendChild(makeEl(doc, 'div', 'kb-ws-health-k', t(zh, 'Always-loaded rule budget', '常驻规则预算')));
        bCard.appendChild(makeEl(doc, 'div', 'kb-ws-health-v', 'LOCAL.md ' + formatKiB(budgets.local_md_bytes) + ' / ' + formatKiB(limit) + ' · machine.md ' + formatKiB(budgets.machine_md_bytes)));
        hGrid.appendChild(bCard);

        var carriers = health && Array.isArray(health.carriers) ? health.carriers : [];
        var inSync = carriers.filter(function (c) { return c && c.state === 'in-sync'; }).length;
        var cCard = makeEl(doc, 'div', 'kb-ws-health-card');
        cCard.appendChild(makeEl(doc, 'div', 'kb-ws-health-k', t(zh, 'Local agent sync', '本机 Agent 同步')));
        cCard.appendChild(makeEl(doc, 'div', 'kb-ws-health-v', carriers.length ? (zh ? inSync + '/' + carriers.length + ' 已同步' : inSync + '/' + carriers.length + ' in sync') : t(zh, 'No carriers detected', '未检测到载体')));
        if (typeof opts.onRunAction === 'function') {
          var syncBtn = makeEl(doc, 'button', 'kb-ws-mini-btn', t(zh, 'Sync local agents', '同步本机 Agent'));
          syncBtn.type = 'button';
          syncBtn.setAttribute('data-testid', 'kb-ws-act-sync');
          syncBtn.onclick = function () { opts.onRunAction({op: 'sync'}); };
          cCard.appendChild(syncBtn);
        }
        hGrid.appendChild(cCard);

        var vault = health && health.vault ? health.vault : null;
        var vCard = makeEl(doc, 'div', 'kb-ws-health-card');
        vCard.appendChild(makeEl(doc, 'div', 'kb-ws-health-k', t(zh, 'Sensitive vault', '隐私加密库')));
        vCard.appendChild(makeEl(doc, 'div', 'kb-ws-health-v', vault && vault.initialized
          ? (vault.backend || 'keyfile') + ' · ' + (zh ? (vault.sensitive_encrypted || 0) + ' 条已加密' : (vault.sensitive_encrypted || 0) + ' encrypted')
          : t(zh, 'Not initialized', '未启用')));
        hGrid.appendChild(vCard);

        var esc = health && health.lint && Array.isArray(health.lint.escalation_due) ? health.lint.escalation_due : [];
        var lCard = makeEl(doc, 'div', 'kb-ws-health-card');
        lCard.appendChild(makeEl(doc, 'div', 'kb-ws-health-k', t(zh, 'Rule graduation suggestions', '建议升格高频经验')));
        lCard.appendChild(makeEl(doc, 'div', 'kb-ws-health-v', zh ? esc.length + ' 条复发 ≥3 次' : esc.length + ' recurring (≥3 hits)'));
        hGrid.appendChild(lCard);
        healthBanner.appendChild(hGrid);
      }

      // Col 1: Navigation Rail
      navRail.innerHTML = '';
      var pendingProm = (data.promotions && Number(data.promotions.pending)) || allEntries.filter(function (e) { return e && e.promoted_at && !e.landed_at; }).length;
      var pendingCand = (data.candidates && Number(data.candidates.pending)) || (Array.isArray(data.candidate_items) ? data.candidate_items.length : 0);
      var escCount = health && health.lint && Array.isArray(health.lint.escalation_due) ? health.lint.escalation_due.length : 0;
      var inboxCount = pendingProm + pendingCand;
      var rulesCount = allEntries.filter(function (e) { return e && (e.audience || e.promoted_at || e.landed_at); }).length;
      var vaultCount = allEntries.filter(function (e) { return e && (e.sensitive || e.encrypted); }).length;
      var toolsCount = allEntries.filter(function (e) { return e && e.has_tool; }).length;

      var viewsGroup = makeEl(doc, 'div', 'kb-ws-nav-group');
      viewsGroup.appendChild(makeEl(doc, 'div', 'kb-ws-nav-label', t(zh, 'Views', '视图')));
      [
        ['all', t(zh, 'All knowledge', '全部知识'), allEntries.length],
        ['inbox', t(zh, 'Inbox', '待处理'), inboxCount],
        ['rules', t(zh, 'Standing rules', '常驻规则'), rulesCount],
        ['vault', t(zh, 'Vault', '隐私保险库'), vaultCount],
        ['tools', t(zh, 'Tools & scripts', '自建工具'), toolsCount],
      ].forEach(function (item) {
        var active = view === item[0] && !activeTopic;
        var btn = makeEl(doc, 'button', 'kb-ws-nav-item' + (active ? ' is-active' : ''));
        btn.type = 'button';
        btn.setAttribute('data-kb-view', item[0]);
        btn.setAttribute('aria-pressed', String(active));
        btn.appendChild(makeEl(doc, 'span', 'kb-ws-nav-text', item[1]));
        btn.appendChild(makeEl(doc, 'span', 'kb-ws-nav-cnt' + (item[0] === 'inbox' && item[2] > 0 ? ' is-attention' : ''), String(item[2])));
        btn.onclick = function () { if (typeof opts.onViewChange === 'function') opts.onViewChange(item[0]); };
        viewsGroup.appendChild(btn);
      });
      navRail.appendChild(viewsGroup);

      if (nonEmptyTopics.length) {
        var topicsGroup = makeEl(doc, 'div', 'kb-ws-nav-group');
        topicsGroup.appendChild(makeEl(doc, 'div', 'kb-ws-nav-label', t(zh, 'Topics', '主题')));
        nonEmptyTopics.slice().sort(function (a, b) { return (b.count || 0) - (a.count || 0) || String(a.name).localeCompare(String(b.name)); }).forEach(function (tp) {
          var active = activeTopic === tp.name;
          var btn = makeEl(doc, 'button', 'kb-ws-nav-item' + (active ? ' is-active' : ''));
          btn.type = 'button';
          btn.setAttribute('data-kb-topic', tp.name);
          btn.setAttribute('aria-pressed', String(active));
          if (tp.desc) btn.title = tp.desc;
          btn.appendChild(makeTopicIcon(doc, tp.name, 14));
          btn.appendChild(makeEl(doc, 'span', 'kb-ws-nav-text', knowledgeTopicLabel(tp.name, zh)));
          btn.appendChild(makeEl(doc, 'span', 'kb-ws-nav-cnt', String(tp.count || 0)));
          btn.onclick = function () { if (typeof opts.onTopicChange === 'function') opts.onTopicChange(active ? '' : tp.name); };
          topicsGroup.appendChild(btn);
        });
        navRail.appendChild(topicsGroup);
      }

      if (health && health.budgets) {
        var foot = makeEl(doc, 'div', 'kb-ws-nav-foot');
        var carriersList = Array.isArray(health.carriers) ? health.carriers : [];
        var syncedN = carriersList.filter(function (c) { return c && c.state === 'in-sync'; }).length;
        foot.appendChild(makeEl(doc, 'div', 'kb-ws-foot-line', 'LOCAL.md ' + formatKiB(health.budgets.local_md_bytes) + ' / ' + formatKiB(health.budgets.limit_bytes || 24576)));
        if (carriersList.length) {
          foot.appendChild(makeEl(doc, 'div', 'kb-ws-foot-sub', zh ? syncedN + '/' + carriersList.length + ' Agent 规则已同步' : syncedN + '/' + carriersList.length + ' agents synced'));
        }
        navRail.appendChild(foot);
      }

      // Col 2: List Controls + Cards
      listControls.innerHTML = '';
      var visibleEntries = sortKnowledgeEntries(filterEntriesByView(allEntries, view, activeTopic, activeKind), sortMode);
      listControls.appendChild(makeEl(doc, 'span', 'kb-ws-list-summary', zh ? visibleEntries.length + ' 条' : visibleEntries.length + (visibleEntries.length === 1 ? ' item' : ' items')));
      var sortGroup = makeEl(doc, 'div', 'kb-ws-sort-group');
      [
        ['recent', t(zh, 'Recent', '最新')],
        ['hits', t(zh, 'Most used', '高频')],
      ].forEach(function (pair) {
        var active = sortMode === pair[0];
        var b = makeEl(doc, 'button', 'kb-ws-mini-btn' + (active ? ' is-active' : ''), pair[1]);
        b.type = 'button';
        b.setAttribute('data-kb-sort', pair[0]);
        b.setAttribute('aria-pressed', String(active));
        b.onclick = function () { if (typeof opts.onSortChange === 'function') opts.onSortChange(pair[0]); };
        sortGroup.appendChild(b);
      });
      listControls.appendChild(sortGroup);

      listResults.innerHTML = '';
      if (view === 'rules' && !activeTopic) {
        var rulesBanner = makeEl(doc, 'div', 'kb-ws-rules-banner', standingRulesExplanation(zh));
        rulesBanner.setAttribute('data-testid', 'kb-ws-rules-banner');
        listResults.appendChild(rulesBanner);
      }
      if (state.loadingList) {
        listResults.appendChild(makeEl(doc, 'p', 'kb-ws-empty', t(zh, 'Loading…', '正在加载…')));
      } else if (state.listError) {
        var errBox = makeEl(doc, 'div', 'kb-ws-empty');
        errBox.appendChild(makeEl(doc, 'p', '', t(zh, 'Unable to load knowledge base.', '暂时无法读取知识库。')));
        var retry = makeEl(doc, 'button', 'kb-ws-btn', t(zh, 'Retry', '重试'));
        retry.type = 'button';
        retry.onclick = function () { if (typeof opts.onRefresh === 'function') opts.onRefresh(); };
        errBox.appendChild(retry);
        listResults.appendChild(errBox);
      } else {
        if (view === 'inbox') {
          var cands = Array.isArray(data.candidate_items) ? data.candidate_items : [];
          if (cands.length) {
            var cSec = makeEl(doc, 'div', 'kb-ws-section');
            var cHead = makeEl(doc, 'div', 'kb-ws-section-head');
            cHead.appendChild(makeEl(doc, 'span', '', zh ? '待整理线索 (' + (pendingCand || cands.length) + ')' : 'Captured notes (' + (pendingCand || cands.length) + ')'));
            if (typeof opts.onAskHQWriteUp === 'function') {
              var writeBtn = makeEl(doc, 'button', 'kb-ws-link-btn', t(zh, 'Ask HQ to write up', '让 HQ 整理入库'));
              writeBtn.type = 'button';
              writeBtn.setAttribute('data-testid', 'kb-ws-ask-writeup');
              writeBtn.onclick = function () { opts.onAskHQWriteUp(cands); };
              cHead.appendChild(writeBtn);
            }
            cSec.appendChild(cHead);
            cands.slice(0, 8).forEach(function (cd) {
              var row = makeEl(doc, 'div', 'kb-ws-cand-card');
              row.appendChild(makeEl(doc, 'div', 'kb-ws-cand-text', cd.lesson || cd.key || ''));
              var cFoot = makeEl(doc, 'div', 'kb-ws-cand-foot');
              var cMetaWrap = makeEl(doc, 'div', 'kb-ws-card-meta');
              if (cd.topic) cMetaWrap.appendChild(makeTopicPill(doc, cd.topic, zh));
              var cRest = [cd.pane || '', formatAge(cd.at, zh, nowSec)].filter(Boolean).join(' · ');
              if (cRest) cMetaWrap.appendChild(makeEl(doc, 'span', 'kb-ws-card-meta-rest', cRest));
              cFoot.appendChild(cMetaWrap);
              if (cd.key && typeof opts.onStartAction === 'function') {
                var disBtn = makeEl(doc, 'button', 'kb-ws-link-btn', t(zh, 'Dismiss', '忽略'));
                disBtn.type = 'button';
                disBtn.setAttribute('data-kb-dismiss-cand', cd.key);
                disBtn.onclick = function () { opts.onStartAction('dismiss', {id: cd.key}); };
                cFoot.appendChild(disBtn);
              }
              row.appendChild(cFoot);
              if (state.pendingAction && state.pendingAction.op === 'dismiss' && state.pendingAction.id === cd.key) {
                var dForm = makeEl(doc, 'form', 'kb-ws-act-form');
                dForm.setAttribute('data-testid', 'kb-ws-dismiss-form');
                var dIn = makeEl(doc, 'input', 'kb-ws-act-input');
                dIn.type = 'text';
                dIn.placeholder = t(zh, 'Why dismiss this note?', '忽略原因…');
                dIn.value = state.pendingAction.value || '';
                dIn.setAttribute('data-testid', 'kb-ws-dismiss-input');
                dIn.oninput = function () {
                  if (typeof opts.onActionChange === 'function') opts.onActionChange({value: dIn.value});
                };
                dForm.appendChild(dIn);
                if (state.pendingAction.error) dForm.appendChild(makeEl(doc, 'p', 'kb-ws-act-err', state.pendingAction.error));
                var dBtns = makeEl(doc, 'div', 'kb-ws-act-btns');
                var dSub = makeEl(doc, 'button', 'kb-ws-btn kb-ws-btn-primary', t(zh, 'Dismiss', '确认忽略'));
                dSub.type = 'submit';
                dSub.setAttribute('data-testid', 'kb-ws-dismiss-submit');
                var dCan = makeEl(doc, 'button', 'kb-ws-btn', t(zh, 'Cancel', '取消'));
                dCan.type = 'button';
                dCan.onclick = function () { if (typeof opts.onCancelAction === 'function') opts.onCancelAction(); };
                dBtns.appendChild(dSub);
                dBtns.appendChild(dCan);
                dForm.appendChild(dBtns);
                dForm.onsubmit = function (ev) {
                  if (ev && ev.preventDefault) ev.preventDefault();
                  if (typeof opts.onRunAction === 'function') {
                    opts.onRunAction({op: 'dismiss', id: cd.key, why: (dIn.value || '').trim()});
                  }
                };
                row.appendChild(dForm);
              }
              cSec.appendChild(row);
            });
            listResults.appendChild(cSec);
          }
          var escList = health && health.lint && Array.isArray(health.lint.escalation_due) ? health.lint.escalation_due : [];
          if (escList.length) {
            var eSec = makeEl(doc, 'div', 'kb-ws-section');
            eSec.appendChild(makeEl(doc, 'div', 'kb-ws-section-head', zh ? '高频经验建议升格 (' + escCount + ')' : 'Recurring lessons to promote (' + escCount + ')'));
            escList.slice(0, 6).forEach(function (item) {
              var b = makeEl(doc, 'button', 'kb-ws-card' + (item.id === selectedID ? ' is-selected' : ''));
              b.type = 'button';
              b.setAttribute('data-kb-id', item.id);
              b.appendChild(makeEl(doc, 'div', 'kb-ws-card-title', resolveKnowledgeTitle(item, zh).text));
              var eMeta = makeEl(doc, 'div', 'kb-ws-card-meta');
              if (item.topic) eMeta.appendChild(makeTopicPill(doc, item.topic, zh));
              eMeta.appendChild(makeEl(doc, 'span', 'kb-ws-card-meta-rest', '×' + item.hits));
              b.appendChild(eMeta);
              b.onclick = function () { if (typeof opts.onSelect === 'function') opts.onSelect(item.id); };
              eSec.appendChild(b);
            });
            listResults.appendChild(eSec);
          }
        }

        if (!visibleEntries.length && view !== 'inbox') {
          listResults.appendChild(makeEl(doc, 'p', 'kb-ws-empty', query.trim() || activeTopic
            ? t(zh, 'No matching entries.', '没有匹配的知识条目。')
            : t(zh, 'Nothing here yet.', '这里还没有内容。')));
        } else if (view === 'inbox' && !visibleEntries.length && !(Array.isArray(data.candidate_items) && data.candidate_items.length) && !(health && health.lint && Array.isArray(health.lint.escalation_due) && health.lint.escalation_due.length)) {
          listResults.appendChild(makeEl(doc, 'p', 'kb-ws-empty', t(zh, 'Inbox is clear.', '待处理已清空。')));
        } else if (visibleEntries.length) {
          if (view === 'inbox') {
            listResults.appendChild(makeEl(doc, 'div', 'kb-ws-section-head', t(zh, 'Pending rule actions', '待处理规则') + ' (' + visibleEntries.length + ')'));
          }
          visibleEntries.forEach(function (item) {
            if (!item || !item.id) return;
            var card = makeEl(doc, 'button', 'kb-ws-card' + (item.id === selectedID ? ' is-selected' : ''));
            card.type = 'button';
            card.setAttribute('data-kb-id', item.id);

            var titleRes = resolveKnowledgeTitle(item, zh);
            var titleLine = makeEl(doc, 'div', 'kb-ws-card-title', (item.sensitive || item.encrypted ? '🔒 ' : '') + titleRes.text);
            card.appendChild(titleLine);

            var snip = (item.sensitive || item.encrypted)
              ? t(zh, 'Encrypted locally · click to open', '本机加密条目 · 点击查看')
              : resolveKnowledgeSnippet(item, zh);
            if (snip) card.appendChild(makeEl(doc, 'div', 'kb-ws-card-snip', snip));

            var usage = knowledgeUsage(item, zh, nowSec);
            var metaParts = [];
            if (usage.isRule) metaParts.push(usage.state ? usage.title + ' · ' + usage.state : usage.title);
            if (Number(item.hits) >= 2) metaParts.push('×' + item.hits);
            if (Number(item.backlink_count) > 0) metaParts.push('↩' + item.backlink_count);
            if (titleRes.langTag) metaParts.push(titleRes.langTag);
            var ageStr = formatAge(item.at, zh, nowSec);
            if (ageStr) metaParts.push(ageStr);
            var metaEl = makeEl(doc, 'div', 'kb-ws-card-meta' + (usage.isOverdue ? ' is-overdue' : ''));
            if (!activeTopic && item.topic) {
              metaEl.appendChild(makeTopicPill(doc, item.topic, zh));
            }
            if (metaParts.length) {
              metaEl.appendChild(makeEl(doc, 'span', 'kb-ws-card-meta-rest', metaParts.join(' · ')));
            }
            card.appendChild(metaEl);

            card.onclick = function () { if (typeof opts.onSelect === 'function') opts.onSelect(item.id); };
            listResults.appendChild(card);
          });
        }
      }

      // Col 3: Reading Canvas
      readerPane.innerHTML = '';
      if (state.loadingEntry) {
        readerPane.appendChild(makeEl(doc, 'p', 'kb-ws-empty', t(zh, 'Loading entry…', '正在加载条目…')));
      } else if (state.entryError) {
        var eErr = makeEl(doc, 'div', 'kb-ws-empty');
        eErr.appendChild(makeEl(doc, 'p', '', t(zh, 'Unable to load this entry.', '暂时无法读取该条目。')));
        if (selectedID) {
          var er = makeEl(doc, 'button', 'kb-ws-btn', t(zh, 'Retry', '重试'));
          er.type = 'button';
          er.onclick = function () { if (typeof opts.onSelect === 'function') opts.onSelect(selectedID); };
          eErr.appendChild(er);
        }
        readerPane.appendChild(eErr);
      } else if (!entry) {
        var guide = makeEl(doc, 'div', 'kb-ws-reader-empty');
        if (state.actionNotice) {
          var topNotice = makeEl(doc, 'div', 'kb-ws-notice', state.actionNotice);
          topNotice.setAttribute('data-testid', 'kb-ws-notice');
          guide.appendChild(topNotice);
        }
        guide.appendChild(makeEl(doc, 'h2', 'kb-ws-doc-title', t(zh, 'Select an entry to read', '选择左侧条目开始阅读')));
        guide.appendChild(makeEl(doc, 'p', 'kb-ws-muted', t(zh, 'Ordinary entries stay searchable on demand for HQ. Promoted rules write into LOCAL.md, local agent instruction files, or repository AGENTS.md.', '普通条目平时保存在知识库供 HQ 按需检索；设为规则后可写入 LOCAL.md、本机各 Agent 全局规则或指定仓库 AGENTS.md。')));
        readerPane.appendChild(guide);
      } else {
        var hasAlt = !!(entry.alt_title || entry.alt_body);
        var langOverride = state.langOverride || '';
        var primaryLang = String(entry.lang || '').toLowerCase() || (String(entry.alt_lang || '').toLowerCase() === 'zh' ? 'en' : 'zh');
        var altLang = String(entry.alt_lang || '').toLowerCase() || (primaryLang === 'zh' ? 'en' : 'zh');
        var desiredLang = langOverride || (zh ? 'zh' : 'en');
        var showingAlt = hasAlt && desiredLang === altLang && primaryLang !== altLang;
        var rawBodyText = resolveKnowledgeBody(entry, zh, langOverride).trim();
        var isVaultLocked = !!entry.vault_locked;
        var isMasked = !isVaultLocked && !!(entry.sensitive || entry.encrypted) && !rawBodyText;
        var isEditing = !!(state.editing && state.editing.id === entry.id);
        var rToolbar = makeEl(doc, 'div', 'kb-ws-reader-bar');
        var crumbWrap = makeEl(doc, 'div', 'kb-ws-crumb');
        if (entry.topic) crumbWrap.appendChild(makeTopicPill(doc, entry.topic, zh));
        if (entry.kind) crumbWrap.appendChild(makeEl(doc, 'span', 'kb-ws-crumb-kind', knowledgeKindLabel(entry.kind, zh)));
        rToolbar.appendChild(crumbWrap);

        var rActs = makeEl(doc, 'div', 'kb-ws-reader-acts');
        if (hasAlt && !isEditing) {
          var nextLang = showingAlt ? primaryLang : altLang;
          var langBtn = makeEl(doc, 'button', 'kb-ws-mini-btn', nextLang === 'en' ? 'EN' : nextLang === 'zh' ? '中文' : nextLang.toUpperCase());
          langBtn.type = 'button';
          langBtn.setAttribute('data-testid', 'kb-ws-lang-toggle');
          langBtn.onclick = function () { if (typeof opts.onToggleLang === 'function') opts.onToggleLang(nextLang); };
          rActs.appendChild(langBtn);
        }
        if (typeof opts.onCopy === 'function' && rawBodyText && !isMasked && !isVaultLocked && !isEditing) {
          var copyBtn = makeEl(doc, 'button', 'kb-ws-mini-btn', state.copied ? t(zh, 'Copied', '已复制') : t(zh, 'Copy', '复制'));
          copyBtn.type = 'button';
          copyBtn.setAttribute('data-testid', 'kb-ws-copy');
          copyBtn.onclick = function () { opts.onCopy(resolveKnowledgeBody(entry, zh, langOverride)); };
          rActs.appendChild(copyBtn);
        }
        if (typeof opts.onStartEdit === 'function' && !isMasked && !isVaultLocked && !isEditing) {
          var editBtn = makeEl(doc, 'button', 'kb-ws-mini-btn', t(zh, 'Edit', '编辑'));
          editBtn.type = 'button';
          editBtn.setAttribute('data-testid', 'kb-ws-edit-toggle');
          editBtn.onclick = function () { opts.onStartEdit(entry, {showingAlt: showingAlt, primaryLang: primaryLang, altLang: altLang}); };
          rActs.appendChild(editBtn);
        }
        if (typeof opts.onAskHQRevise === 'function' && !isEditing) {
          var revBtn = makeEl(doc, 'button', 'kb-ws-mini-btn', t(zh, 'Ask HQ to revise', '让 HQ 修订'));
          revBtn.type = 'button';
          revBtn.setAttribute('data-testid', 'kb-ws-ask-revise');
          revBtn.onclick = function () { opts.onAskHQRevise(entry); };
          rActs.appendChild(revBtn);
        }
        if (entry.status === 'hypothesis' && typeof opts.onRunAction === 'function') {
          var confBtn = makeEl(doc, 'button', 'kb-ws-mini-btn', t(zh, 'Confirm', '确认'));
          confBtn.type = 'button';
          confBtn.setAttribute('data-testid', 'kb-ws-act-confirm');
          confBtn.onclick = function () { opts.onRunAction({op: 'confirm', id: entry.id}); };
          rActs.appendChild(confBtn);
        }
        if (!(entry.promoted_at && !entry.landed_at) && typeof opts.onStartAction === 'function') {
          var promBtn = makeEl(doc, 'button', 'kb-ws-mini-btn', t(zh, 'Promote to rule', '设为常驻规则'));
          promBtn.type = 'button';
          promBtn.setAttribute('data-testid', 'kb-ws-act-promote');
          promBtn.onclick = function () { opts.onStartAction('promote', entry); };
          rActs.appendChild(promBtn);
        }
        var infoBtn = makeEl(doc, 'button', 'kb-ws-mini-btn' + (inspectorOpen ? ' is-active' : ''), t(zh, 'Info ⓘ', '信息 ⓘ'));
        infoBtn.type = 'button';
        infoBtn.setAttribute('data-testid', 'kb-ws-info-toggle');
        infoBtn.setAttribute('aria-pressed', String(inspectorOpen));
        infoBtn.onclick = function () { if (typeof opts.onToggleInspector === 'function') opts.onToggleInspector(); };
        rActs.appendChild(infoBtn);
        rToolbar.appendChild(rActs);
        readerPane.appendChild(rToolbar);

        var scroll = makeEl(doc, 'article', 'kb-ws-article');
        var resolvedTitle = resolveKnowledgeTitle(entry, zh, langOverride);
        scroll.appendChild(makeEl(doc, 'h2', 'kb-ws-doc-title', resolvedTitle.text));

        var subParts = [];
        var eAge = formatAge(entry.at, zh, nowSec);
        if (eAge) subParts.push(zh ? '更新于 ' + eAge : 'Updated ' + eAge);
        if (Number(entry.hits) >= 2) subParts.push(zh ? '复发 ' + entry.hits + ' 次' : entry.hits + ' hits');
        if (entry.provenance) subParts.push(knowledgeProvenanceLabel(entry.provenance, zh));
        if (resolvedTitle.langTag) subParts.push(resolvedTitle.langTag);
        var subRow = makeEl(doc, 'div', 'kb-ws-doc-sub');
        if (subParts.length) subRow.appendChild(makeEl(doc, 'span', '', subParts.join(' · ')));
        if (Array.isArray(entry.tags)) {
          entry.tags.forEach(function (tg) {
            if (tg) subRow.appendChild(makeEl(doc, 'span', 'kb-ws-tag', '#' + tg));
          });
        }
        scroll.appendChild(subRow);

        if (state.actionNotice) {
          scroll.appendChild(makeEl(doc, 'div', 'kb-ws-notice', state.actionNotice));
        }

        // Quiet rule banner (shown only when entry is a rule or pending promotion)
        var usage = knowledgeUsage(entry, zh, nowSec);
        if (usage.isRule) {
          var banner = makeEl(doc, 'div', 'kb-ws-rule-card' + (usage.isOverdue ? ' is-overdue' : ''));
          var bTop = makeEl(doc, 'div', 'kb-ws-rule-head');
          bTop.appendChild(makeEl(doc, 'strong', '', usage.state ? usage.title + ' · ' + usage.state : usage.title));
          var bBtns = makeEl(doc, 'div', 'kb-ws-rule-btns');
          if (usage.isPending) {
            if (entry.audience === 'everyone' && entry.issue_url) {
              var fbLink = makeEl(doc, 'a', 'kb-ws-btn kb-ws-btn-primary', t(zh, 'Prepare feedback ↗', '打开反馈草稿 ↗'));
              fbLink.href = entry.issue_url;
              fbLink.target = '_blank';
              fbLink.rel = 'noopener noreferrer';
              fbLink.setAttribute('data-testid', 'kb-ws-act-feedback');
              bBtns.appendChild(fbLink);
              var landBtn = makeEl(doc, 'button', 'kb-ws-btn', t(zh, 'Record result', '记录结果'));
              landBtn.type = 'button';
              landBtn.setAttribute('data-testid', 'kb-ws-act-land');
              landBtn.onclick = function () { if (typeof opts.onStartAction === 'function') opts.onStartAction('land', entry); };
              bBtns.appendChild(landBtn);
            } else if (entry.audience === 'hq' || entry.audience === 'machine' || entry.audience === 'repo') {
              var carryBtn = makeEl(doc, 'button', 'kb-ws-btn kb-ws-btn-primary', t(zh, 'Write instructions', '写入规则文件'));
              carryBtn.type = 'button';
              carryBtn.setAttribute('data-testid', 'kb-ws-act-carry');
              carryBtn.onclick = function () { if (typeof opts.onRunAction === 'function') opts.onRunAction({op: 'carry', id: entry.id, revision: entry.revision || ''}); };
              bBtns.appendChild(carryBtn);
            } else {
              var landBtn2 = makeEl(doc, 'button', 'kb-ws-btn kb-ws-btn-primary', t(zh, 'Record result', '记录结果'));
              landBtn2.type = 'button';
              landBtn2.setAttribute('data-testid', 'kb-ws-act-land');
              landBtn2.onclick = function () { if (typeof opts.onStartAction === 'function') opts.onStartAction('land', entry); };
              bBtns.appendChild(landBtn2);
            }
            var wdBtn = makeEl(doc, 'button', 'kb-ws-btn', t(zh, 'Cancel plan', '取消计划'));
            wdBtn.type = 'button';
            wdBtn.setAttribute('data-testid', 'kb-ws-act-withdraw');
            wdBtn.onclick = function () { if (typeof opts.onStartAction === 'function') opts.onStartAction('withdraw', entry); };
            bBtns.appendChild(wdBtn);
          }
          bTop.appendChild(bBtns);
          banner.appendChild(bTop);
          banner.appendChild(makeEl(doc, 'p', 'kb-ws-rule-desc', usage.explanation));
          if (entry.audience_repo) banner.appendChild(makeEl(doc, 'div', 'kb-ws-mono-line', entry.audience_repo));
          if (entry.landed_ref) banner.appendChild(makeEl(doc, 'div', 'kb-ws-mono-line', entry.landed_ref));
          scroll.appendChild(banner);
        }

        // Inline action composer (land / withdraw / retire / promote)
        if (state.pendingAction && state.pendingAction.id === entry.id && state.pendingAction.op === 'promote') {
          var pp = state.pendingAction;
          var pForm = makeEl(doc, 'form', 'kb-ws-act-form');
          pForm.setAttribute('data-testid', 'kb-ws-promote-form');
          pForm.appendChild(makeEl(doc, 'label', 'kb-ws-act-label', t(zh, 'Promote to standing rule — choose scope', '设为常驻规则 — 选择作用范围')));
          var audSel = makeEl(doc, 'select', 'kb-ws-select');
          audSel.setAttribute('data-testid', 'kb-ws-promote-audience');
          var isSens = !!(entry.sensitive || entry.encrypted);
          var scopes = isSens
            ? [['hq', t(zh, 'HQ standing rules (LOCAL.md)', 'HQ 固定规则（LOCAL.md）')]]
            : [
                ['hq', t(zh, 'HQ standing rules (LOCAL.md)', 'HQ 固定规则（LOCAL.md）')],
                ['machine', t(zh, 'All local agents (machine.md)', '本机全部 Agent（machine.md）')],
                ['repo', t(zh, 'Project repository (AGENTS.md)', '指定项目仓库（AGENTS.md）')],
                ['everyone', t(zh, 'Product feedback (GitHub issue)', '产品建议（GitHub Issue）')],
              ];
          var curAud = pp.audience || 'hq';
          scopes.forEach(function (sc) {
            var opt = makeEl(doc, 'option', '', sc[1]);
            opt.value = sc[0];
            if (sc[0] === curAud) opt.selected = true;
            audSel.appendChild(opt);
          });
          pForm.appendChild(audSel);
          var repoIn = makeEl(doc, 'input', 'kb-ws-act-input');
          repoIn.type = 'text';
          repoIn.placeholder = t(zh, 'Repository absolute path (e.g. /Users/me/project)', '仓库绝对路径（例如 /Users/me/project）');
          repoIn.value = pp.repo || '';
          repoIn.hidden = curAud !== 'repo';
          repoIn.setAttribute('data-testid', 'kb-ws-promote-repo');
          repoIn.oninput = function () {
            if (typeof opts.onActionChange === 'function') opts.onActionChange({repo: repoIn.value});
          };
          pForm.appendChild(repoIn);
          var whyIn = makeEl(doc, 'input', 'kb-ws-act-input');
          whyIn.type = 'text';
          whyIn.placeholder = t(zh, 'Why should this become a standing rule?', '为什么需要固化为长期规则？');
          whyIn.value = pp.value || '';
          whyIn.setAttribute('data-testid', 'kb-ws-promote-why');
          whyIn.oninput = function () {
            if (typeof opts.onActionChange === 'function') opts.onActionChange({value: whyIn.value});
          };
          pForm.appendChild(whyIn);
          var carryRow = makeEl(doc, 'label', 'kb-ws-check-row');
          var carryChk = makeEl(doc, 'input', '');
          carryChk.type = 'checkbox';
          carryChk.checked = isSens ? false : (pp.carryNow !== false);
          carryChk.setAttribute('data-testid', 'kb-ws-promote-carry');
          carryChk.onchange = function () {
            if (typeof opts.onActionChange === 'function') opts.onActionChange({carryNow: !!carryChk.checked});
          };
          carryRow.appendChild(carryChk);
          carryRow.appendChild(makeEl(doc, 'span', '', t(zh, 'Write into target rule file immediately (running sessions may need restart)', '立即写入目标规则文件（运行中的会话需重开才会读到）')));
          carryRow.hidden = curAud === 'everyone' || isSens;
          pForm.appendChild(carryRow);
          audSel.onchange = function () {
            repoIn.hidden = audSel.value !== 'repo';
            carryRow.hidden = audSel.value === 'everyone' || isSens;
            if (typeof opts.onActionChange === 'function') opts.onActionChange({audience: audSel.value});
          };
          if (pp.error) pForm.appendChild(makeEl(doc, 'p', 'kb-ws-act-err', pp.error));
          var pBtns = makeEl(doc, 'div', 'kb-ws-act-btns');
          var pSub = makeEl(doc, 'button', 'kb-ws-btn kb-ws-btn-primary', pp.submitting ? t(zh, 'Saving…', '提交中…') : t(zh, 'Save rule', '保存规则'));
          pSub.type = 'submit';
          pSub.disabled = !!pp.submitting;
          pSub.setAttribute('data-testid', 'kb-ws-promote-submit');
          var pCan = makeEl(doc, 'button', 'kb-ws-btn', t(zh, 'Cancel', '取消'));
          pCan.type = 'button';
          pCan.onclick = function () { if (typeof opts.onCancelAction === 'function') opts.onCancelAction(); };
          pBtns.appendChild(pSub);
          pBtns.appendChild(pCan);
          pForm.appendChild(pBtns);
          pForm.onsubmit = function (ev) {
            if (ev && ev.preventDefault) ev.preventDefault();
            if (typeof opts.onRunAction === 'function') {
              opts.onRunAction({
                op: 'promote',
                id: entry.id,
                audience: audSel.value || 'hq',
                repo: audSel.value === 'repo' ? (repoIn.value || '').trim() : '',
                why: (whyIn.value || '').trim(),
                carry_now: audSel.value !== 'everyone' && !!carryChk.checked,
              });
            }
          };
          scroll.appendChild(pForm);
        } else if (state.pendingAction && state.pendingAction.id === entry.id) {
          var pa = state.pendingAction;
          var form = makeEl(doc, 'form', 'kb-ws-act-form');
          form.setAttribute('data-testid', 'kb-ws-act-form');
          var lbl = pa.op === 'land'
            ? t(zh, 'Where was this recorded (file path, PR, or issue URL)?', '记录应用位置（文件路径、PR 或 Issue 链接）')
            : pa.op === 'withdraw'
              ? t(zh, 'Why cancel this rule plan? (entry stays in knowledge base)', '取消计划的原因（知识条目仍保留）')
              : t(zh, 'Why archive this entry? (preserved in ledger history)', '归档不再适用的原因（历史保留在台账）');
          form.appendChild(makeEl(doc, 'label', 'kb-ws-act-label', lbl));
          var actInput = makeEl(doc, 'input', 'kb-ws-act-input');
          actInput.type = 'text';
          actInput.value = pa.value || '';
          actInput.setAttribute('data-testid', 'kb-ws-act-input');
          actInput.oninput = function () {
            if (typeof opts.onActionChange === 'function') opts.onActionChange({value: actInput.value});
          };
          form.appendChild(actInput);
          if (pa.error) form.appendChild(makeEl(doc, 'p', 'kb-ws-act-err', pa.error));
          var fBtns = makeEl(doc, 'div', 'kb-ws-act-btns');
          var submitBtn = makeEl(doc, 'button', 'kb-ws-btn kb-ws-btn-primary', pa.submitting ? t(zh, 'Saving…', '提交中…') : t(zh, 'Confirm', '确认'));
          submitBtn.type = 'submit';
          submitBtn.disabled = !!pa.submitting;
          submitBtn.setAttribute('data-testid', 'kb-ws-act-submit');
          var cancelBtn = makeEl(doc, 'button', 'kb-ws-btn', t(zh, 'Cancel', '取消'));
          cancelBtn.type = 'button';
          cancelBtn.onclick = function () { if (typeof opts.onCancelAction === 'function') opts.onCancelAction(); };
          fBtns.appendChild(submitBtn);
          fBtns.appendChild(cancelBtn);
          form.appendChild(fBtns);
          form.onsubmit = function (ev) {
            if (ev && ev.preventDefault) ev.preventDefault();
            var val = (actInput.value || '').trim();
            if (typeof opts.onRunAction === 'function') {
              opts.onRunAction({
                op: pa.op,
                id: entry.id,
                revision: entry.revision || '',
                ref: pa.op === 'land' ? val : '',
                why: pa.op === 'land' ? '' : val,
              });
            }
          };
          scroll.appendChild(form);
        }

        // Body, In-Place CAS Markdown Editor, Locked Vault Notice, or Masked Vault Card
        var bodyText = rawBodyText;
        var bodyWrap = makeEl(doc, 'div', 'kb-ws-doc-body');
        if (isEditing && !isMasked && !isVaultLocked) {
          var ed = state.editing;
          var editHalf = hasAlt && ed.half === 'alt' ? 'alt' : 'primary';
          var edForm = makeEl(doc, 'form', 'kb-ws-editor');
          edForm.setAttribute('data-testid', 'kb-ws-editor-form');

          if (hasAlt) {
            var halfRow = makeEl(doc, 'div', 'kb-ws-editor-tabs');
            var priBtn = makeEl(doc, 'button', 'kb-ws-mini-btn' + (editHalf === 'primary' ? ' is-active' : ''),
              t(zh, 'Primary', '主语言') + ' (' + primaryLang.toUpperCase() + ')');
            priBtn.type = 'button';
            priBtn.setAttribute('data-testid', 'kb-ws-edit-half-primary');
            priBtn.onclick = function () { if (typeof opts.onEditChange === 'function') opts.onEditChange({half: 'primary'}); };
            var altBtn = makeEl(doc, 'button', 'kb-ws-mini-btn' + (editHalf === 'alt' ? ' is-active' : ''),
              t(zh, 'Alternate', '译文') + ' (' + altLang.toUpperCase() + ')');
            altBtn.type = 'button';
            altBtn.setAttribute('data-testid', 'kb-ws-edit-half-alt');
            altBtn.onclick = function () { if (typeof opts.onEditChange === 'function') opts.onEditChange({half: 'alt'}); };
            halfRow.appendChild(priBtn);
            halfRow.appendChild(altBtn);
            edForm.appendChild(halfRow);
          }

          var currentTitle = editHalf === 'alt'
            ? (ed.altTitle != null ? ed.altTitle : (entry.alt_title || ''))
            : (ed.title != null ? ed.title : (entry.title || ''));
          var titleIn = makeEl(doc, 'input', 'kb-ws-act-input kb-ws-editor-title');
          titleIn.type = 'text';
          titleIn.value = currentTitle;
          titleIn.placeholder = t(zh, 'Entry title', '条目标题');
          titleIn.setAttribute('data-testid', 'kb-ws-edit-title');
          titleIn.oninput = function () {
            if (typeof opts.onEditChange === 'function') {
              opts.onEditChange(editHalf === 'alt' ? {altTitle: titleIn.value} : {title: titleIn.value});
            }
          };
          edForm.appendChild(titleIn);

          var edTabs = makeEl(doc, 'div', 'kb-ws-editor-tabs');
          var isPreview = !!ed.preview;
          var writeTab = makeEl(doc, 'button', 'kb-ws-mini-btn' + (!isPreview ? ' is-active' : ''), t(zh, 'Write', '编辑'));
          writeTab.type = 'button';
          writeTab.setAttribute('data-testid', 'kb-ws-edit-write-tab');
          writeTab.onclick = function () { if (typeof opts.onEditChange === 'function') opts.onEditChange({preview: false}); };
          var prevTab = makeEl(doc, 'button', 'kb-ws-mini-btn' + (isPreview ? ' is-active' : ''), t(zh, 'Preview', '预览'));
          prevTab.type = 'button';
          prevTab.setAttribute('data-testid', 'kb-ws-edit-preview-tab');
          prevTab.onclick = function () { if (typeof opts.onEditChange === 'function') opts.onEditChange({preview: true}); };
          edTabs.appendChild(writeTab);
          edTabs.appendChild(prevTab);
          edForm.appendChild(edTabs);

          var currentBody = editHalf === 'alt'
            ? (ed.altBody != null ? ed.altBody : (entry.alt_body || ''))
            : (ed.body != null ? ed.body : (entry.body || ''));
          var bodyArea = null;
          if (isPreview) {
            var prevBox = makeEl(doc, 'div', 'kb-ws-editor-preview');
            prevBox.setAttribute('data-testid', 'kb-ws-edit-preview');
            if (!currentBody.trim()) {
              prevBox.appendChild(makeEl(doc, 'p', 'kb-ws-muted', t(zh, 'Nothing to preview.', '暂无可预览内容。')));
            } else if (typeof opts.renderMarkdown === 'function') {
              prevBox.appendChild(opts.renderMarkdown(currentBody, {links: entry.links || []}));
            } else {
              prevBox.appendChild(makeEl(doc, 'pre', 'hq-board-plain', currentBody));
            }
            edForm.appendChild(prevBox);
          } else {
            bodyArea = makeEl(doc, 'textarea', 'kb-ws-editor-body');
            bodyArea.rows = 12;
            bodyArea.value = currentBody;
            bodyArea.placeholder = t(zh, 'Markdown content…', '支持 Markdown 正文…');
            bodyArea.setAttribute('data-testid', 'kb-ws-edit-body');
            bodyArea.oninput = function () {
              if (typeof opts.onEditChange === 'function') {
                opts.onEditChange(editHalf === 'alt' ? {altBody: bodyArea.value} : {body: bodyArea.value});
              }
            };
            edForm.appendChild(bodyArea);
          }

          var whyEd = makeEl(doc, 'input', 'kb-ws-act-input');
          whyEd.type = 'text';
          whyEd.value = ed.why || '';
          whyEd.placeholder = t(zh, 'Revision note (optional, e.g. fix typo or clarify command)', '修订说明（可选，例如修正拼写或补充细节）');
          whyEd.setAttribute('data-testid', 'kb-ws-edit-why');
          whyEd.oninput = function () { if (typeof opts.onEditChange === 'function') opts.onEditChange({why: whyEd.value}); };
          edForm.appendChild(whyEd);

          if (ed.error) {
            var errWrap = makeEl(doc, 'div', 'kb-ws-edit-conflict');
            errWrap.setAttribute('data-testid', 'kb-ws-edit-error');
            errWrap.appendChild(makeEl(doc, 'p', 'kb-ws-act-err', ed.error));
            if (ed.conflict && typeof opts.onReloadAfterConflict === 'function') {
              var relBtn = makeEl(doc, 'button', 'kb-ws-mini-btn', t(zh, 'Reload latest version', '重新加载最新版本'));
              relBtn.type = 'button';
              relBtn.setAttribute('data-testid', 'kb-ws-edit-reload');
              relBtn.onclick = function () { opts.onReloadAfterConflict(entry.id); };
              errWrap.appendChild(relBtn);
            }
            edForm.appendChild(errWrap);
          }

          var edBtns = makeEl(doc, 'div', 'kb-ws-act-btns');
          var saveBtn = makeEl(doc, 'button', 'kb-ws-btn kb-ws-btn-primary', ed.submitting ? t(zh, 'Saving…', '保存中…') : t(zh, 'Save revision', '保存修订'));
          saveBtn.type = 'submit';
          saveBtn.disabled = !!ed.submitting;
          saveBtn.setAttribute('data-testid', 'kb-ws-edit-save');
          var canEd = makeEl(doc, 'button', 'kb-ws-btn', t(zh, 'Cancel', '取消'));
          canEd.type = 'button';
          canEd.setAttribute('data-testid', 'kb-ws-edit-cancel');
          canEd.onclick = function () { if (typeof opts.onCancelEdit === 'function') opts.onCancelEdit(); };
          edBtns.appendChild(saveBtn);
          edBtns.appendChild(canEd);
          edForm.appendChild(edBtns);
          edForm.onsubmit = function (ev) {
            if (ev && ev.preventDefault) ev.preventDefault();
            if (typeof opts.onRevise === 'function') {
              var activeTitleVal = (titleIn.value || '').trim();
              var activeBodyVal = isPreview ? currentBody : (bodyArea ? bodyArea.value : currentBody);
              var payload = {
                id: entry.id,
                base_revision: ed.baseRevision || entry.revision || '',
                title: editHalf === 'alt' ? String(ed.title != null ? ed.title : (entry.title || '')).trim() : activeTitleVal,
                body: editHalf === 'alt' ? (ed.body != null ? ed.body : (entry.body || '')) : activeBodyVal,
                why: (whyEd.value || '').trim(),
              };
              if (hasAlt) {
                payload.alt_lang = ed.altLang || altLang;
                payload.alt_title = editHalf === 'alt' ? activeTitleVal : String(ed.altTitle != null ? ed.altTitle : (entry.alt_title || '')).trim();
                payload.alt_body = editHalf === 'alt' ? activeBodyVal : (ed.altBody != null ? ed.altBody : (entry.alt_body || ''));
              }
              opts.onRevise(payload);
            }
          };
          bodyWrap.appendChild(edForm);
        } else if (isVaultLocked) {
          var lockedCard = makeEl(doc, 'div', 'kb-ws-vault-mask');
          lockedCard.setAttribute('data-testid', 'kb-ws-vault-locked');
          lockedCard.appendChild(makeEl(doc, 'div', 'kb-ws-vault-title', t(zh, '🔒 Vault key unavailable on this host', '🔒 当前主机未解锁隐私密钥')));
          lockedCard.appendChild(makeEl(doc, 'p', 'kb-ws-muted', t(zh, 'Restore or unlock the local vault key (`gtmux knowledge vault status`) to read or edit this encrypted entry.', '请在本机恢复或解锁隐私密钥（`gtmux knowledge vault status`）后再查看或编辑此加密条目。')));
          bodyWrap.appendChild(lockedCard);
        } else if (isMasked) {
          var mask = makeEl(doc, 'div', 'kb-ws-vault-mask');
          mask.setAttribute('data-testid', 'kb-ws-vault-mask');
          mask.appendChild(makeEl(doc, 'div', 'kb-ws-vault-title', t(zh, '🔒 Sensitive entry hidden by default', '🔒 隐私内容默认已隐藏')));
          mask.appendChild(makeEl(doc, 'p', 'kb-ws-muted', t(zh, 'Encrypted on this host and never synced to shared agent files or repositories.', '内容已在本机静态加密，不会同步到全局或项目规则文件。')));
          var revBtn2 = makeEl(doc, 'button', 'kb-ws-btn kb-ws-btn-primary', t(zh, 'Reveal content', '显示明文内容'));
          revBtn2.type = 'button';
          revBtn2.setAttribute('data-testid', 'kb-ws-reveal');
          revBtn2.onclick = function () { if (typeof opts.onReveal === 'function') opts.onReveal(entry.id); };
          mask.appendChild(revBtn2);
          bodyWrap.appendChild(mask);
        } else if (!bodyText) {
          bodyWrap.appendChild(makeEl(doc, 'p', 'kb-ws-muted', t(zh, 'No content recorded.', '暂无正文内容。')));
        } else if (typeof opts.renderMarkdown === 'function') {
          bodyWrap.appendChild(opts.renderMarkdown(bodyText, {
            links: entry.links || [],
            onWikilink: function (targetID) { if (typeof opts.onSelect === 'function') opts.onSelect(targetID); },
          }));
        } else {
          bodyWrap.appendChild(makeEl(doc, 'pre', 'hq-board-plain', bodyText));
        }
        scroll.appendChild(bodyWrap);

        // Backlinks section
        if (Array.isArray(entry.backlinks) && entry.backlinks.length) {
          var blSec = makeEl(doc, 'section', 'kb-ws-backlinks');
          blSec.setAttribute('data-testid', 'kb-ws-backlinks');
          blSec.appendChild(makeEl(doc, 'div', 'kb-ws-section-head', zh ? '被以下 ' + entry.backlinks.length + ' 条知识引用' : 'Referenced by (' + entry.backlinks.length + ')'));
          entry.backlinks.forEach(function (bl) {
            var b = makeEl(doc, 'button', 'kb-ws-backlink-row');
            b.type = 'button';
            b.setAttribute('data-kb-backlink', bl.id);
            b.appendChild(makeEl(doc, 'span', '', resolveKnowledgeTitle(bl, zh).text));
            b.appendChild(makeEl(doc, 'span', 'kb-ws-muted', knowledgeTopicLabel(bl.topic, zh) + ' ›'));
            b.onclick = function () { if (typeof opts.onSelect === 'function') opts.onSelect(bl.id); };
            blSec.appendChild(b);
          });
          scroll.appendChild(blSec);
        }

        readerPane.appendChild(scroll);
      }

      // Col 4: Collapsible Entry Info Inspector
      inspectorPane.hidden = !inspectorOpen;
      inspectorPane.innerHTML = '';
      if (inspectorOpen && entry) {
        var iHead = makeEl(doc, 'div', 'kb-ws-ins-head');
        iHead.appendChild(makeEl(doc, 'strong', '', t(zh, 'Entry info', '条目信息')));
        var iClose = makeEl(doc, 'button', 'kb-ws-mini-btn', '✕');
        iClose.type = 'button';
        iClose.onclick = function () { if (typeof opts.onToggleInspector === 'function') opts.onToggleInspector(); };
        iHead.appendChild(iClose);
        inspectorPane.appendChild(iHead);

        var addKV = function (k, v, mono) {
          if (!v) return;
          var row = makeEl(doc, 'div', 'kb-ws-kv');
          row.appendChild(makeEl(doc, 'div', 'kb-ws-kv-k', k));
          row.appendChild(makeEl(doc, 'div', 'kb-ws-kv-v' + (mono ? ' is-mono' : ''), v));
          inspectorPane.appendChild(row);
        };
        addKV(t(zh, 'Entry ID', '条目 ID'), entry.id, true);
        addKV(t(zh, 'Revision', '版本校验'), entry.revision ? entry.revision.slice(0, 12) : '', true);
        addKV(t(zh, 'Category', '分类'), entry.kind ? knowledgeKindLabel(entry.kind, zh) : '');
        addKV(t(zh, 'Source', '来源'), entry.provenance ? knowledgeProvenanceLabel(entry.provenance, zh) : '');
        if (entry.promote_why) addKV(t(zh, 'Promotion reason', '升格原因'), entry.promote_why);
        if (entry.audience_repo) addKV(t(zh, 'Repository', '目标仓库'), entry.audience_repo, true);
        if (entry.landed_ref) addKV(t(zh, 'Recorded destination', '写入位置'), entry.landed_ref, true);
        if (entry.memory && (entry.memory.scope || (entry.memory.actions && entry.memory.actions.length))) {
          var memLine = [entry.memory.scope, (entry.memory.actions || []).join(', ')].filter(Boolean).join(' · ');
          addKV(t(zh, 'Consult rule', '触发规则'), memLine);
        }
        if (Array.isArray(entry.sources) && entry.sources.length) {
          var sBox = makeEl(doc, 'div', 'kb-ws-kv');
          sBox.appendChild(makeEl(doc, 'div', 'kb-ws-kv-k', t(zh, 'Evidence sources', '原始来源') + ' (' + entry.sources.length + ')'));
          entry.sources.forEach(function (src) {
            var line = [src.pane, src.lesson || src.key].filter(Boolean).join(' · ');
            if (line) sBox.appendChild(makeEl(doc, 'div', 'kb-ws-kv-v', line));
          });
          inspectorPane.appendChild(sBox);
        }

        if (typeof opts.onToggleHistory === 'function') {
          var hBox = makeEl(doc, 'div', 'kb-ws-kv');
          var hOpen = !!state.historyOpen;
          var hToggle = makeEl(doc, 'button', 'kb-ws-mini-btn', (hOpen ? '⌄ ' : '› ') + t(zh, 'Revision history', '修订历史'));
          hToggle.type = 'button';
          hToggle.setAttribute('data-testid', 'kb-ws-history-toggle');
          hToggle.setAttribute('aria-expanded', String(hOpen));
          hToggle.onclick = function () { opts.onToggleHistory(entry.id); };
          hBox.appendChild(hToggle);
          if (hOpen) {
            var hList = makeEl(doc, 'div', 'kb-ws-history-list');
            hList.setAttribute('data-testid', 'kb-ws-history-list');
            if (state.historyLoading) {
              hList.appendChild(makeEl(doc, 'div', 'kb-ws-kv-k', t(zh, 'Loading history…', '正在加载历史…')));
            } else {
              var revs = Array.isArray(state.historyRows) ? state.historyRows : [];
              if (!revs.length) {
                hList.appendChild(makeEl(doc, 'div', 'kb-ws-kv-k', t(zh, 'No revision history recorded.', '暂无修订记录。')));
              } else {
                revs.forEach(function (rv) {
                  var rRow = makeEl(doc, 'div', 'kb-ws-history-row');
                  var rHead = [(rv.revision || '').slice(0, 8), formatAge(rv.at, zh, nowSec), rv.current ? t(zh, 'Current', '当前') : rv.op].filter(Boolean).join(' · ');
                  rRow.appendChild(makeEl(doc, 'div', 'kb-ws-kv-v is-mono', rHead));
                  if (rv.title) rRow.appendChild(makeEl(doc, 'div', 'kb-ws-kv-v', rv.title));
                  if (rv.why) rRow.appendChild(makeEl(doc, 'div', 'kb-ws-kv-k', rv.why));
                  hList.appendChild(rRow);
                });
              }
            }
            hBox.appendChild(hList);
          }
          inspectorPane.appendChild(hBox);
        }

        var archiveBtn = makeEl(doc, 'button', 'kb-ws-btn kb-ws-btn-danger', t(zh, 'Archive (no longer applies)', '归档（不再适用）'));
        archiveBtn.type = 'button';
        archiveBtn.setAttribute('data-testid', 'kb-ws-act-retire');
        archiveBtn.onclick = function () { if (typeof opts.onStartAction === 'function') opts.onStartAction('retire', entry); };
        inspectorPane.appendChild(archiveBtn);
      }
    }

    return {el: root, searchInput: searchInput, update: update};
  }

  function renderKnowledgeWorkspace(doc, state, opts) {
    var ws = createKnowledgeWorkspace(doc, opts);
    ws.update(state);
    return ws.el;
  }

  return {
    formatAge: formatAge,
    knowledgeTopicLabel: knowledgeTopicLabel,
    knowledgeTopicMeta: knowledgeTopicMeta,
    standingRulesExplanation: standingRulesExplanation,
    knowledgeKindLabel: knowledgeKindLabel,
    knowledgeProvenanceLabel: knowledgeProvenanceLabel,
    knowledgeUsage: knowledgeUsage,
    stripTitleKey: stripTitleKey,
    resolveKnowledgeTitle: resolveKnowledgeTitle,
    resolveKnowledgeSnippet: resolveKnowledgeSnippet,
    resolveKnowledgeBody: resolveKnowledgeBody,
    sortKnowledgeEntries: sortKnowledgeEntries,
    renderBoardView: renderBoardView,
    renderKnowledgeIndex: renderKnowledgeIndex,
    renderKnowledgeDetail: renderKnowledgeDetail,
    createKnowledgeWorkspace: createKnowledgeWorkspace,
    renderKnowledgeWorkspace: renderKnowledgeWorkspace,
    renderEventsView: renderEventsView,
  };
});
