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

  function resolveKnowledgeTitle(entry, zh) {
    if (!entry) return {text: '', langTag: ''};
    var want = zh ? 'zh' : 'en';
    var lang = String(entry.lang || '').toLowerCase();
    var altLang = String(entry.alt_lang || '').toLowerCase();
    if (lang === want && entry.title) return {text: String(entry.title), langTag: ''};
    if (altLang === want && entry.alt_title) return {text: String(entry.alt_title), langTag: ''};
    var fallback = String(entry.title || entry.alt_title || entry.id || '');
    var langTag = lang && lang !== want ? lang.toUpperCase() : '';
    return {text: fallback, langTag: langTag};
  }

  function resolveKnowledgeBody(entry, zh) {
    if (!entry) return '';
    var want = zh ? 'zh' : 'en';
    var altLang = String(entry.alt_lang || '').toLowerCase();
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
      var chip = makeEl(
        doc,
        'button',
        'hq-hub-chip' + (active ? ' is-active' : ''),
        tp.name + (tp.count ? ' (' + tp.count + ')' : '')
      );
      chip.type = 'button';
      chip.setAttribute('aria-pressed', String(active));
      chip.setAttribute('data-kb-topic', tp.name);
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
      if (entry.topic) metaRow.appendChild(makeEl(doc, 'span', 'hq-kb-pill', entry.topic));
      if (entry.kind) metaRow.appendChild(makeEl(doc, 'span', 'hq-kb-pill', entry.kind));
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
    if (entry.topic) meta.appendChild(makeEl(doc, 'span', 'hq-kb-pill', entry.topic));
    if (entry.kind) meta.appendChild(makeEl(doc, 'span', 'hq-kb-pill', entry.kind));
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

  return {
    formatAge: formatAge,
    resolveKnowledgeTitle: resolveKnowledgeTitle,
    resolveKnowledgeBody: resolveKnowledgeBody,
    sortKnowledgeEntries: sortKnowledgeEntries,
    renderBoardView: renderBoardView,
    renderKnowledgeIndex: renderKnowledgeIndex,
    renderKnowledgeDetail: renderKnowledgeDetail,
    renderEventsView: renderEventsView,
  };
});
