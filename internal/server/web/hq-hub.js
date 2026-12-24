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
    pill.appendChild(makeTopicIcon(doc, name, 14));
    pill.appendChild(makeEl(doc, 'span', 'kb-topic-pill-label', knowledgeTopicLabel(name, zh)));
    return pill;
  }

  var KB_KINDS = {
    facts: ['Facts', '事实信息'],
    howto: ['How-to', '操作方法'],
    pitfalls: ['Pitfalls', '避坑提醒'],
    judgment: ['Judgment', '判断依据'],
    decisions: ['Decisions', '决策记录'],
    preference: ['User preference', '用户偏好'],
  };

  var KB_PROVENANCE = {
    correction: ['User correction', '用户纠正'],
    recurrence: ['Repeated observation', '重复出现'],
    mined: ['Conversation review', '会话整理'],
    capture: ['Agent note', 'Agent 记录'],
    self: ['HQ observation', 'HQ 观察'],
  };

  var KB_REVISION_OPS = {
    add: ['Added', '新增'],
    create: ['Created', '创建'],
    update: ['Updated', '更新'],
    revise: ['Revised', '修订'],
    edit: ['Edited', '编辑'],
    confirm: ['Confirmed', '确认'],
    promote: ['Promoted', '升格为规则'],
    carry: ['Written to rules', '写入规则'],
    land: ['Recorded', '已记录落地'],
    withdraw: ['Cancelled', '取消计划'],
    retire: ['Archived', '已归档'],
    restore: ['Restored', '已恢复'],
  };

  function knowledgeRevisionOpLabel(op, zh) {
    var key = String(op || '').toLowerCase();
    var pair = KB_REVISION_OPS[key];
    return pair ? t(zh, pair[0], pair[1]) : (op || '');
  }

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

  var KB_REF_LINK_RE = /^ {0,3}\[[^\]\r\n]+\]:/m;
  var KB_FENCE_OPEN_RE = /^ {0,3}(`{3,}|~{3,})/;
  var KB_FENCE_CLOSE_RE = /^ {0,3}(`{3,}|~{3,})[ \t]*\r?\n?$/;
  var KB_HEADING_RE = /^ {0,3}(#{1,6})[ \t]+([^\r\n]+)/;
  var KB_HISTORY_HEADING_RE = /^(?:历史记录|历史|证据与历史|证据|出处|History(?:[ \t]+(?:records?|notes?))?|Evidence(?:[ \t]+(?:&|and)[ \t]+history)?|Sources?)(?:[ \t]*(?:\([^)]*\)|（[^）]*）|[:：].*))?$/i;
  var KB_TAKEAWAY_HEADING_RE = /^(?:核心规则|核心要点|通用判据|规则|Core[ \t]+rules?|Rules?|Takeaways?|Summary|TL;DR)(?:[ \t]*(?:\([^)]*\)|（[^）]*）|[:：].*))?$/i;
  var KB_TAKEAWAY_LINE_RE = /^(?:(?:[-*•>][ \t]+)?(?:\*\*|__)?(?:新增通用判据|通用判据|核心规则|结论|规则)(?:\*\*|__)?[ \t]*：|(?:[-*•>][ \t]+)?(?:\*\*|__)?(?:Rules?|Takeaways?|Summary|TL;DR)(?:\*\*|__)?[ \t]*:)/i;
  var KB_PROVENANCE_LINE_RE = /^(?:(?:[-*•>][ \t]+)?(?:\*\*|__)?(?:出处|来源)(?:\*\*|__)?[ \t]*：|(?:[-*•>][ \t]+)?(?:\*\*|__)?(?:Evidence|Sources?)(?:\*\*|__)?[ \t]*:)/i;
  var KB_DATED_ADDENDUM_RE = /^(?:[-*•>][ \t]+)?(?:\*\*|__)?\d{4}-\d{2}-\d{2}(?:\*\*|__)?(?:[ \t]+(?:新增|补充|更新|修复|记录|复发|背景|事件|incident|update|added|note)|[，,：:])/i;

  function splitTopLevelBlocks(src) {
    if (!src) return [];
    var lines = src.match(/[^\n]*\n|[^\n]+$/g) || [];
    var blocks = [];
    var blockStart = 0;
    var blockIsFence = false;
    var fence = null;
    var hasContent = false;
    var offset = 0;
    for (var i = 0; i < lines.length; i++) {
      var line = lines[i];
      var nextOffset = offset + line.length;
      var isBlank = !line.trim();
      if (fence) {
        var close = KB_FENCE_CLOSE_RE.exec(line);
        if (close && close[1][0] === fence.char && close[1].length >= fence.length) fence = null;
        hasContent = true;
      } else {
        var open = KB_FENCE_OPEN_RE.exec(line);
        if (open) {
          if (hasContent) {
            blocks.push({start: blockStart, end: offset, text: src.slice(blockStart, offset), isFence: blockIsFence});
            blockStart = offset;
          }
          fence = {char: open[1][0], length: open[1].length};
          blockIsFence = true;
          hasContent = true;
        } else if (isBlank) {
          if (hasContent) {
            blocks.push({start: blockStart, end: nextOffset, text: src.slice(blockStart, nextOffset), isFence: blockIsFence});
            blockStart = nextOffset;
            blockIsFence = false;
            hasContent = false;
          }
        } else {
          if (hasContent && blockIsFence) {
            blocks.push({start: blockStart, end: offset, text: src.slice(blockStart, offset), isFence: true});
            blockStart = offset;
            blockIsFence = false;
          }
          hasContent = true;
        }
      }
      offset = nextOffset;
    }
    if (blockStart < src.length) {
      blocks.push({start: blockStart, end: src.length, text: src.slice(blockStart), isFence: blockIsFence});
    }
    return blocks;
  }

  function headingLevelOf(trimmed) {
    var firstLine = trimmed.split('\n')[0] || '';
    var m = KB_HEADING_RE.exec(firstLine);
    return m ? m[1].length : 0;
  }

  function takeawayHeadingLevelOf(trimmed) {
    var firstLine = trimmed.split('\n')[0] || '';
    var m = KB_HEADING_RE.exec(firstLine);
    if (!m) return 0;
    var title = m[2].replace(/[ \t]+#+[ \t]*$/, '').trim();
    return KB_TAKEAWAY_HEADING_RE.test(title) ? m[1].length : 0;
  }

  function isTakeawayParagraph(trimmed) {
    var firstLine = (trimmed.split('\n')[0] || '').trim();
    return KB_TAKEAWAY_LINE_RE.test(firstLine);
  }

  function isListOrTakeawayBlock(trimmed) {
    var firstLine = (trimmed.split('\n')[0] || '').trim();
    return /^(?:[-*•][ \t]+|\d+[.)][ \t]+)/.test(firstLine) || isTakeawayParagraph(trimmed);
  }

  function isTrailingHistoryBlock(trimmed) {
    var firstLine = (trimmed.split('\n')[0] || '').trim();
    return KB_PROVENANCE_LINE_RE.test(firstLine) || KB_DATED_ADDENDUM_RE.test(firstLine);
  }

  function countHistorySegments(history) {
    var trimmed = String(history || '').trim();
    if (!trimmed) return 0;
    var blocks = splitTopLevelBlocks(trimmed).filter(function (b) {
      var t2 = b.text.trim();
      if (!t2) return false;
      if (t2.indexOf('\n') === -1 && headingLevelOf(t2) > 0) return false;
      return true;
    });
    if (blocks.length > 1) return blocks.length;
    var lines = trimmed.split('\n').map(function (l) { return l.trim(); }).filter(function (l) {
      return l && headingLevelOf(l) === 0;
    });
    return Math.max(1, lines.length);
  }

  function splitKnowledgeReading(source) {
    var src = String(source || '');
    if (!src) return {takeaways: [], body: '', history: '', historyCount: 0};
    if (KB_REF_LINK_RE.test(src) || src.indexOf('<!--') !== -1) {
      return {takeaways: [], body: src, history: '', historyCount: 0};
    }

    var historyAt = src.length;
    var historyLevel = 0;
    var offset = 0;
    var fence = null;
    var lines = src.match(/[^\n]*\n|[^\n]+$/g) || [];
    for (var i = 0; i < lines.length; i++) {
      var line = lines[i];
      if (fence) {
        var close = KB_FENCE_CLOSE_RE.exec(line);
        if (close && close[1][0] === fence.char && close[1].length >= fence.length) fence = null;
      } else {
        var open = KB_FENCE_OPEN_RE.exec(line);
        if (open) {
          fence = {char: open[1][0], length: open[1].length};
        } else {
          var heading = KB_HEADING_RE.exec(line);
          if (heading && historyLevel && heading[1].length <= historyLevel) {
            return {takeaways: [], body: src, history: '', historyCount: 0};
          }
          var title = heading && heading[2].replace(/[ \t]+#+[ \t]*$/, '').trim();
          if (!historyLevel && heading && title && KB_HISTORY_HEADING_RE.test(title)) {
            historyAt = offset;
            historyLevel = heading[1].length;
          }
        }
      }
      offset += line.length;
    }

    var current = src.slice(0, historyAt);
    var history = src.slice(historyAt);
    if (!history) {
      var allBlocks = splitTopLevelBlocks(src);
      var tailStart = allBlocks.length;
      while (tailStart > 1) {
        var cand = allBlocks[tailStart - 1];
        var candTrim = cand.text.trim();
        if (!cand.isFence && candTrim && !isTakeawayParagraph(candTrim) && isTrailingHistoryBlock(candTrim)) {
          tailStart -= 1;
        } else {
          break;
        }
      }
      if (tailStart < allBlocks.length) {
        var cut = allBlocks[tailStart].start;
        current = src.slice(0, cut);
        history = src.slice(cut);
      } else if (allBlocks.length > 0 && !allBlocks[allBlocks.length - 1].isFence) {
        var lastB = allBlocks[allBlocks.length - 1];
        var bLines = lastB.text.match(/[^\n]*\n|[^\n]+$/g) || [];
        var cutLine = bLines.length;
        while (cutLine > 0) {
          var lt = bLines[cutLine - 1].trim();
          if (!lt) { cutLine -= 1; continue; }
          if (KB_PROVENANCE_LINE_RE.test(lt)) cutLine -= 1;
          else break;
        }
        var hasBefore = allBlocks.length > 1 || bLines.slice(0, cutLine).some(function (l) { return !!l.trim(); });
        var hasAfter = bLines.slice(cutLine).some(function (l) { return !!l.trim(); });
        if (cutLine < bLines.length && hasBefore && hasAfter) {
          var prefixLen = bLines.slice(0, cutLine).reduce(function (n, l) { return n + l.length; }, 0);
          var cutPos = lastB.start + prefixLen;
          current = src.slice(0, cutPos);
          history = src.slice(cutPos);
        }
      }
    }

    var curBlocks = splitTopLevelBlocks(current);
    var ranges = [];
    for (var bi = 0; bi < curBlocks.length; ) {
      var blk = curBlocks[bi];
      var bTrim = blk.text.trim();
      var tLvl = !blk.isFence ? takeawayHeadingLevelOf(bTrim) : 0;
      if (tLvl > 0) {
        var endPos = blk.end;
        var hasBodyAfterHeading = bTrim.indexOf('\n') !== -1;
        var bj = bi + 1;
        while (bj < curBlocks.length) {
          var nxt = curBlocks[bj];
          var nTrim = nxt.text.trim();
          var nLvl = !nxt.isFence ? headingLevelOf(nTrim) : 0;
          if (nLvl > 0 && nLvl <= tLvl) break;
          if (hasBodyAfterHeading && !nxt.isFence && !isListOrTakeawayBlock(nTrim)) break;
          endPos = nxt.end;
          if (nTrim) hasBodyAfterHeading = true;
          bj += 1;
        }
        ranges.push([blk.start, endPos]);
        bi = bj;
        continue;
      }
      if (!blk.isFence && bTrim && isTakeawayParagraph(bTrim)) {
        ranges.push([blk.start, blk.end]);
      }
      bi += 1;
    }

    var takeaways = [];
    var body = current;
    if (ranges.length) {
      var rem = [];
      var cursor = 0;
      for (var ri = 0; ri < ranges.length; ri++) {
        var rg = ranges[ri];
        if (cursor < rg[0]) rem.push(current.slice(cursor, rg[0]));
        takeaways.push(current.slice(rg[0], rg[1]).trim());
        cursor = rg[1];
      }
      if (cursor < current.length) rem.push(current.slice(cursor));
      var remainingBody = rem.join('');
      var hasOtherProse = !!remainingBody.trim();
      var hasHistory = !!history.trim();
      if ((hasOtherProse && (current.length > 240 || curBlocks.length >= 2)) || (!hasOtherProse && hasHistory)) {
        body = remainingBody;
      } else {
        takeaways = [];
        body = current;
      }
    }

    return {
      takeaways: takeaways,
      body: body,
      history: history,
      historyCount: countHistorySegments(history),
    };
  }

  function defaultKnowledgeReason(op, audience) {
    if (op === 'promote') {
      return audience === 'everyone' ? 'Prepared gtmux product feedback' : 'Applied as standing rule';
    }
    if (op === 'feedback') return 'Prepared gtmux product feedback';
    if (op === 'retire') return 'Retired as no longer applicable';
    if (op === 'withdraw') return 'Withdrawn pending rule';
    if (op === 'dismiss') return 'Dismissed captured note';
    return '';
  }

  function buildHQStructuredPrompt(header, lines, prompt) {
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

  function applyComposerPrefill(composer, text, opts) {
    if (!composer) return false;
    var ta = composer.input || (composer.el && typeof composer.el.querySelector === 'function' ? composer.el.querySelector('textarea') : null);
    if (typeof composer.focus === 'function') {
      composer.focus();
    } else if (ta && typeof ta.focus === 'function') {
      ta.focus();
    }
    if (!ta) return false;
    var hasExisting = !!(ta.value && String(ta.value).trim());
    var inserted = false;
    var preservedExisting = false;
    if (!hasExisting && text != null) {
      ta.value = String(text);
      inserted = true;
      if (typeof ta.dispatchEvent === 'function') {
        try {
          var ev = typeof Event === 'function' ? new Event('input', {bubbles: true}) : {type: 'input', bubbles: true};
          ta.dispatchEvent(ev);
        } catch (e) {}
      }
    } else if (hasExisting && text != null && String(text).trim()) {
      preservedExisting = true;
    }
    function placeCaretAtEnd() {
      if (ta.isConnected === false) return;
      if (typeof composer.focus === 'function') {
        composer.focus();
      } else if (typeof ta.focus === 'function') {
        ta.focus();
      }
      var end = (ta.value || '').length;
      if (typeof ta.setSelectionRange === 'function') {
        try { ta.setSelectionRange(end, end); } catch (e) {}
      } else {
        ta.selectionStart = end;
        ta.selectionEnd = end;
      }
      if (typeof ta.scrollHeight === 'number') {
        ta.scrollTop = ta.scrollHeight;
      }
    }
    placeCaretAtEnd();
    var raf = (opts && typeof opts.raf === 'function')
      ? opts.raf
      : (typeof requestAnimationFrame === 'function' ? requestAnimationFrame : null);
    var defer = (opts && typeof opts.defer === 'function')
      ? opts.defer
      : (typeof setTimeout === 'function' ? setTimeout : null);
    if (raf) raf(placeCaretAtEnd);
    if (defer) defer(placeCaretAtEnd, 0);
    return { inserted: inserted, preservedExisting: preservedExisting };
  }

  function boardRefreshPrompt(zh) {
    if (zh) {
      return buildHQStructuredPrompt(
        '**【态势板】**notes/board.md',
        [],
        '请根据当前实况刷新并整理态势板，补齐未入板窗格并核实待定事项。'
      );
    }
    return buildHQStructuredPrompt(
      '**[Situation Board]** notes/board.md',
      [],
      'Please reconcile and refresh the situation board against live panes and pending decisions.'
    );
  }

  function boardDecisionHeader(decision, zh) {
    var num = decision && decision.number != null ? decision.number : '';
    var headline = String((decision && decision.headline) || '').trim();
    if (zh) return '**【态势板 · 待定 #' + num + '】**' + headline;
    return '**[Situation Board · Decision #' + num + ']**' + (headline ? ' ' + headline : '');
  }

  function boardDecisionReplyPrompt(decision, zh) {
    return buildHQStructuredPrompt(boardDecisionHeader(decision, zh), [], zh ? '我的回复：' : 'My reply: ');
  }

  function boardDecisionAcceptPrompt(decision, zh) {
    return buildHQStructuredPrompt(
      boardDecisionHeader(decision, zh),
      [],
      zh ? '同意，按你的建议推进。' : 'Agreed — please proceed with your recommendation.'
    );
  }

  function knowledgeRefinePrompt(entryID, title, zh) {
    var cleanTitle = String(title || '').trim();
    if (zh) {
      return buildHQStructuredPrompt(
        '**【知识库 · ' + entryID + '】**' + cleanTitle,
        [],
        '请精炼整理该条目：顶部保留 2–3 条简明核心规则，其余历史排查经过与出处归并到「## 证据与历史」（最多 3 条）；若已过时请直接建议退休并说明原因。'
      );
    }
    return buildHQStructuredPrompt(
      '**[Knowledge · ' + entryID + ']**' + (cleanTitle ? ' ' + cleanTitle : ''),
      [],
      'Please refine this entry into two parts: top 2–3 concise core rules, with remaining logs/citations under "## Evidence & history" (at most 3). If obsolete, recommend retiring it with a brief reason.'
    );
  }

  function knowledgeWriteUpPrompt(count, zh) {
    var n = Math.max(0, Number(count) || 0);
    if (zh) {
      return buildHQStructuredPrompt(
        '**【知识库 · 待提炼线索】**共 ' + n + ' 条',
        [],
        '请整理这些待提炼线索并写入知识库。'
      );
    }
    return buildHQStructuredPrompt(
      '**[Knowledge · Pending Notes]** ' + n + ' captured notes',
      [],
      'Please review and write up the pending captured notes into the knowledge base.'
    );
  }

  function makeHubIcon(doc, kind, size) {
    var px = Math.max(14, Number(size) || 14);
    var svg = makeSvgEl(doc, 'svg');
    svg.setAttribute('class', 'hq-hub-svg-icon hq-hub-svg-' + kind);
    svg.setAttribute('viewBox', '0 0 24 24');
    svg.setAttribute('width', String(px));
    svg.setAttribute('height', String(px));
    svg.setAttribute('fill', 'none');
    svg.setAttribute('stroke', 'currentColor');
    svg.setAttribute('stroke-width', '2');
    svg.setAttribute('stroke-linecap', 'round');
    svg.setAttribute('stroke-linejoin', 'round');
    svg.setAttribute('aria-hidden', 'true');
    svg.setAttribute('focusable', 'false');
    if (kind === 'left') {
      var pl = makeSvgEl(doc, 'polyline');
      pl.setAttribute('points', '15 18 9 12 15 6');
      svg.appendChild(pl);
    } else if (kind === 'right') {
      var pr = makeSvgEl(doc, 'polyline');
      pr.setAttribute('points', '9 6 15 12 9 18');
      svg.appendChild(pr);
    } else if (kind === 'close') {
      var l1 = makeSvgEl(doc, 'line');
      l1.setAttribute('x1', '18'); l1.setAttribute('y1', '6'); l1.setAttribute('x2', '6'); l1.setAttribute('y2', '18');
      var l2 = makeSvgEl(doc, 'line');
      l2.setAttribute('x1', '6'); l2.setAttribute('y1', '6'); l2.setAttribute('x2', '18'); l2.setAttribute('y2', '18');
      svg.appendChild(l1);
      svg.appendChild(l2);
    }
    return svg;
  }

  function makeBoardChevron(doc, size) {
    var px = size || 14;
    var svg = makeSvgEl(doc, 'svg');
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
    var poly = makeSvgEl(doc, 'polyline');
    poly.setAttribute('points', '9 6 15 12 9 18');
    svg.appendChild(poly);
    return svg;
  }

  function makeBoardArrowIcon(doc, size) {
    var px = size || 14;
    var svg = makeSvgEl(doc, 'svg');
    svg.setAttribute('class', 'hq-board-arrow');
    svg.setAttribute('viewBox', '0 0 24 24');
    svg.setAttribute('width', String(px));
    svg.setAttribute('height', String(px));
    svg.setAttribute('fill', 'none');
    svg.setAttribute('stroke', 'currentColor');
    svg.setAttribute('stroke-width', '2');
    svg.setAttribute('stroke-linecap', 'round');
    svg.setAttribute('stroke-linejoin', 'round');
    svg.setAttribute('aria-hidden', 'true');
    svg.setAttribute('focusable', 'false');
    var l1 = makeSvgEl(doc, 'line');
    l1.setAttribute('x1', '7'); l1.setAttribute('y1', '17'); l1.setAttribute('x2', '17'); l1.setAttribute('y2', '7');
    var poly = makeSvgEl(doc, 'polyline');
    poly.setAttribute('points', '9 7 17 7 17 15');
    svg.appendChild(l1);
    svg.appendChild(poly);
    return svg;
  }

  function boardCategoryLabel(cat, zh) {
    switch (cat) {
      case 'attention': return t(zh, 'Needs attention', '需关注');
      case 'active': return t(zh, 'Working', '运行中');
      case 'supervisor': return t(zh, 'HQ', 'HQ');
      case 'idle': return t(zh, 'Idle / Done', '空闲 / 已结案');
      case 'gone': return t(zh, 'Not running', '已退出');
      case 'shell': return t(zh, 'Shell / Utility', 'Shell / 工具');
      case 'reaped': return t(zh, 'Reaped', '已回收');
      default: return cat || '';
    }
  }

  function boardStatusTone(p) {
    if (!p) return 'neutral';
    if (p.live_error || p.live_status === 'errored' || p.live_status === 'waiting' || p.category === 'attention') return 'danger';
    if (p.live_status === 'working' || p.category === 'active') return 'active';
    if (p.category === 'supervisor') return 'info';
    if (p.category === 'gone') return 'warn';
    return 'neutral';
  }

  function appendInlineProse(doc, el, text) {
    var rest = String(text || '');
    var re = /`([^`\n]+)`|\*\*([^*\n]+)\*\*|~~([^~\n]+)~~/;
    while (rest.length > 0) {
      var m = re.exec(rest);
      if (!m) {
        if (typeof doc.createTextNode === 'function') {
          el.appendChild(doc.createTextNode(rest));
        } else {
          el.appendChild(makeEl(doc, 'span', '', rest));
        }
        break;
      }
      if (m.index > 0) {
        var pre = rest.slice(0, m.index);
        if (typeof doc.createTextNode === 'function') {
          el.appendChild(doc.createTextNode(pre));
        } else {
          el.appendChild(makeEl(doc, 'span', '', pre));
        }
      }
      if (m[1] !== undefined) {
        el.appendChild(makeEl(doc, 'code', 'hq-board-ic', m[1]));
      } else if (m[2] !== undefined) {
        el.appendChild(makeEl(doc, 'strong', '', m[2]));
      } else if (m[3] !== undefined) {
        el.appendChild(makeEl(doc, 'del', '', m[3]));
      }
      rest = rest.slice(m.index + m[0].length);
    }
    return el;
  }

  function boardMatchesQuery(terms, hay) {
    if (!terms.length) return true;
    var low = String(hay || '').toLowerCase();
    for (var i = 0; i < terms.length; i++) {
      if (low.indexOf(terms[i]) < 0) return false;
    }
    return true;
  }

  function renderBoardView(doc, data, opts) {
    opts = opts || {};
    var zh = !!opts.zh;
    var root = makeEl(doc, 'div', 'hq-board-view');
    root.setAttribute('data-testid', 'hq-board-view');

    var text = data && data.exists ? String(data.text || '').trim() : '';
    var structured = data && data.exists && data.structured && typeof data.structured === 'object' ? data.structured : null;

    var state = {
      mode: opts.initialMode === 'raw' ? 'raw' : (structured ? 'briefing' : 'raw'),
      filter: opts.initialFilter || 'all',
      query: String(opts.initialQuery || ''),
      expandedPanes: {},
      expandedHandoffEntries: {},
      openHandoffGroups: {},
      shellDrawerOpen: false,
      reapedDrawerOpen: false,
      standingOpen: false,
    };
    if (structured && Array.isArray(structured.handoffs) && structured.handoffs.length > 0) {
      state.openHandoffGroups[structured.handoffs[0].id] = true;
    }

    var briefingModeBtn = null;
    var rawModeBtn = null;
    var briefingShell = null;
    var briefingResults = null;
    var filterButtons = {};
    var modeHost = makeEl(doc, 'div', 'hq-board-body');

    function syncFilterButtons() {
      Object.keys(filterButtons).forEach(function (fid) {
        var btn = filterButtons[fid];
        if (!btn) return;
        var active = state.filter === fid;
        btn.className = 'hq-hub-chip' + (active ? ' is-active' : '');
        btn.setAttribute('aria-pressed', active ? 'true' : 'false');
      });
    }

    function renderRaw(container) {
      var body = makeEl(doc, 'div', 'hq-board-content');
      body.setAttribute('data-testid', 'hq-board-raw');
      if (typeof opts.renderMarkdown === 'function') {
        body.appendChild(opts.renderMarkdown(text));
      } else {
        body.appendChild(makeEl(doc, 'pre', 'hq-board-plain', text));
      }
      container.appendChild(body);
    }

    function renderToolbar() {
      var toolbar = makeEl(doc, 'div', 'hq-hub-toolbar hq-board-toolbar');
      var left = makeEl(doc, 'div', 'hq-board-toolbar-left');
      var freshness = structured && structured.freshness ? structured.freshness : null;
      var meta = makeEl(doc, 'span', 'hq-board-freshness');
      if (freshness && (freshness.stale || freshness.oversize)) {
        meta.className += ' is-warn';
      }
      var dot = makeEl(doc, 'span', 'hq-board-freshness-dot');
      meta.appendChild(dot);
      var metaText = makeEl(doc, 'span', '');
      if (data && data.exists && data.updated_at) {
        var age = formatAge(data.updated_at, zh, opts.nowSec);
        var label = zh ? '更新于 ' + age : 'Updated ' + age;
        if (freshness && freshness.stale) {
          label += zh ? ' · 可能过时' : ' · Stale';
        } else if (freshness && freshness.oversize) {
          label += zh ? ' · 超预算' : ' · Oversize';
        }
        metaText.textContent = label;
      } else {
        metaText.textContent = t(zh, 'Situation board', '态势板');
      }
      meta.appendChild(metaText);
      left.appendChild(meta);

      var driftTotal = structured && structured.fleet ? ((structured.fleet.drift_untracked || 0) + (structured.fleet.drift_gone || 0)) : 0;
      if (typeof opts.onPrefillHQ === 'function' && ((freshness && (freshness.stale || freshness.oversize)) || driftTotal > 0)) {
        var recBtn = makeEl(doc, 'button', 'dialog-secondary hq-board-reconcile-btn', t(zh, 'Ask HQ to refresh', '请 HQ 刷新态势板'));
        recBtn.type = 'button';
        recBtn.setAttribute('data-testid', 'hq-board-reconcile');
        recBtn.onclick = function () {
          opts.onPrefillHQ(boardRefreshPrompt(zh));
        };
        left.appendChild(recBtn);
      }
      toolbar.appendChild(left);

      var right = makeEl(doc, 'div', 'hq-board-toolbar-right');
      if (structured && text) {
        var seg = makeEl(doc, 'div', 'hq-board-seg');
        seg.setAttribute('role', 'tablist');
        briefingModeBtn = makeEl(doc, 'button', 'hq-board-seg-btn' + (state.mode === 'briefing' ? ' is-active' : ''), t(zh, 'Briefing', '全局视图'));
        briefingModeBtn.type = 'button';
        briefingModeBtn.setAttribute('role', 'tab');
        briefingModeBtn.setAttribute('aria-selected', state.mode === 'briefing' ? 'true' : 'false');
        briefingModeBtn.setAttribute('data-testid', 'hq-board-mode-briefing');
        briefingModeBtn.onclick = function () {
          if (state.mode === 'briefing') return;
          state.mode = 'briefing';
          syncModeView();
        };
        rawModeBtn = makeEl(doc, 'button', 'hq-board-seg-btn' + (state.mode === 'raw' ? ' is-active' : ''), t(zh, 'Markdown', '原文'));
        rawModeBtn.type = 'button';
        rawModeBtn.setAttribute('role', 'tab');
        rawModeBtn.setAttribute('aria-selected', state.mode === 'raw' ? 'true' : 'false');
        rawModeBtn.setAttribute('data-testid', 'hq-board-mode-raw');
        rawModeBtn.onclick = function () {
          if (state.mode === 'raw') return;
          state.mode = 'raw';
          syncModeView();
        };
        seg.appendChild(briefingModeBtn);
        seg.appendChild(rawModeBtn);
        right.appendChild(seg);
      }

      if (typeof opts.onRefresh === 'function') {
        var refresh = makeEl(doc, 'button', 'dialog-secondary hq-hub-refresh', t(zh, 'Refresh', '刷新'));
        refresh.type = 'button';
        refresh.setAttribute('data-testid', 'hq-board-refresh');
        refresh.onclick = opts.onRefresh;
        right.appendChild(refresh);
      }
      toolbar.appendChild(right);
      return toolbar;
    }

    function renderKPICard(label, value, sub, tone, onClick, testId) {
      var card = makeEl(doc, onClick ? 'button' : 'div', 'hq-board-kpi hq-board-kpi-' + (tone || 'neutral') + (onClick ? ' is-clickable' : ''));
      if (onClick) {
        card.type = 'button';
        card.onclick = onClick;
      }
      if (testId) card.setAttribute('data-testid', testId);
      card.appendChild(makeEl(doc, 'span', 'hq-board-kpi-label', label));
      card.appendChild(makeEl(doc, 'span', 'hq-board-kpi-val', String(value)));
      if (sub) card.appendChild(makeEl(doc, 'span', 'hq-board-kpi-sub', sub));
      return card;
    }

    function renderPaneCard(p, forceExpanded) {
      var expanded = !!forceExpanded || !!state.expandedPanes[p.id];
      var tone = boardStatusTone(p);
      var card = makeEl(doc, 'article', 'hq-board-pane hq-board-tone-' + tone + (expanded ? ' is-expanded' : ''));
      card.setAttribute('data-testid', 'hq-board-pane-' + (p.pane_id || p.id));

      var head = makeEl(doc, 'div', 'hq-board-pane-head');
      var mainBtn = makeEl(doc, 'button', 'hq-board-pane-toggle');
      mainBtn.type = 'button';
      mainBtn.setAttribute('aria-expanded', expanded ? 'true' : 'false');
      mainBtn.onclick = function () {
        state.expandedPanes[p.id] = !state.expandedPanes[p.id];
        paintBriefingResults();
      };

      var chevWrap = makeEl(doc, 'span', 'hq-board-chev-wrap' + (expanded ? ' is-open' : ''));
      chevWrap.appendChild(makeBoardChevron(doc, 14));
      mainBtn.appendChild(chevWrap);

      var dot = makeEl(doc, 'span', 'hq-board-status-dot hq-board-dot-' + tone);
      mainBtn.appendChild(dot);

      if (p.pane_id) {
        mainBtn.appendChild(makeEl(doc, 'code', 'hq-board-pane-pill', p.pane_id));
      } else if (Array.isArray(p.pane_ids) && p.pane_ids.length > 1) {
        mainBtn.appendChild(makeEl(doc, 'code', 'hq-board-pane-pill', zh ? p.pane_ids.length + ' 个窗格' : p.pane_ids.length + ' panes'));
      }

      var titleBlock = makeEl(doc, 'span', 'hq-board-pane-title-wrap');
      var titleText = p.loc || p.doing || p.pane_id || t(zh, 'Pane', '窗格');
      titleBlock.appendChild(makeEl(doc, 'span', 'hq-board-pane-loc', titleText));
      if (p.live_agent) {
        titleBlock.appendChild(makeEl(doc, 'span', 'hq-board-agent-tag', p.live_agent));
      }
      if (p.category === 'gone') {
        titleBlock.appendChild(makeEl(doc, 'span', 'hq-board-badge-warn', t(zh, 'Not running', '已退出')));
      } else if (p.live_status === 'waiting') {
        titleBlock.appendChild(makeEl(doc, 'span', 'hq-board-badge-danger', t(zh, 'Waiting', '等待输入')));
      } else if (p.live_error || p.live_status === 'errored') {
        titleBlock.appendChild(makeEl(doc, 'span', 'hq-board-badge-danger', t(zh, 'Error', '异常')));
      } else if (p.live_status === 'working') {
        titleBlock.appendChild(makeEl(doc, 'span', 'hq-board-badge-active', t(zh, 'Working', '运行中')));
      } else if (p.category === 'supervisor') {
        titleBlock.appendChild(makeEl(doc, 'span', 'hq-board-badge-info', 'HQ'));
      }
      mainBtn.appendChild(titleBlock);
      head.appendChild(mainBtn);

      if (p.pane_id && p.live_present && typeof opts.onFocusPane === 'function') {
        var jump = makeEl(doc, 'button', 'hq-board-jump-btn');
        jump.type = 'button';
        jump.setAttribute('data-testid', 'hq-board-jump-' + p.pane_id);
        jump.appendChild(makeEl(doc, 'span', '', t(zh, 'Open', '直达')));
        jump.appendChild(makeBoardArrowIcon(doc, 14));
        jump.onclick = function (e) {
          if (e && e.stopPropagation) e.stopPropagation();
          opts.onFocusPane(p.pane_id);
        };
        head.appendChild(jump);
      }
      card.appendChild(head);

      var summary = makeEl(doc, 'div', 'hq-board-pane-summary');
      if (p.doing && p.doing !== p.loc) {
        summary.appendChild(appendInlineProse(doc, makeEl(doc, 'div', 'hq-board-pane-doing'), p.doing));
      }
      if (p.headline && p.headline !== p.doing) {
        summary.appendChild(appendInlineProse(doc, makeEl(doc, 'div', 'hq-board-pane-headline'), p.headline));
      }
      if (p.your_call) {
        var callRow = makeEl(doc, 'div', 'hq-board-pane-call');
        callRow.appendChild(makeEl(doc, 'span', 'hq-board-call-tag', t(zh, 'Your call', '等你定')));
        callRow.appendChild(appendInlineProse(doc, makeEl(doc, 'span', ''), p.your_call));
        summary.appendChild(callRow);
      }
      card.appendChild(summary);

      if (expanded) {
        var detail = makeEl(doc, 'div', 'hq-board-pane-detail');
        if (p.state) {
          var stBlock = makeEl(doc, 'div', 'hq-board-detail-block');
          stBlock.appendChild(makeEl(doc, 'span', 'hq-board-detail-label', t(zh, 'Full status', '完整状态')));
          if (typeof opts.renderMarkdown === 'function') {
            stBlock.appendChild(opts.renderMarkdown(p.state));
          } else {
            stBlock.appendChild(makeEl(doc, 'p', '', p.state));
          }
          detail.appendChild(stBlock);
        }
        var metaParts = [];
        if (p.dispatched_by) metaParts.push((zh ? '派发：' : 'By: ') + p.dispatched_by);
        if (p.priority) metaParts.push((zh ? '优先级：' : 'Priority: ') + p.priority);
        if (p.live_error) metaParts.push((zh ? '报错：' : 'Error: ') + p.live_error);
        if (metaParts.length) {
          detail.appendChild(makeEl(doc, 'div', 'hq-board-detail-meta', metaParts.join(' · ')));
        }
        if (p.lesson) {
          detail.appendChild(makeEl(doc, 'div', 'hq-board-detail-meta', (zh ? '教训：' : 'Lesson: ') + p.lesson));
        }
        card.appendChild(detail);
      }
      return card;
    }

    function buildBriefingShell() {
      var wrap = makeEl(doc, 'div', 'hq-board-briefing');
      var fleet = structured.fleet || {};

      // 1. Executive KPI Strip.
      var kpiGrid = makeEl(doc, 'div', 'hq-board-kpi-grid');
      kpiGrid.setAttribute('data-testid', 'hq-board-kpi-grid');
      var needsCount = (fleet.decisions || 0) + (fleet.waiting || 0) + (fleet.errored || 0);
      kpiGrid.appendChild(renderKPICard(
        t(zh, 'Needs you', '等你关注'),
        needsCount,
        needsCount > 0
          ? (zh ? (fleet.decisions || 0) + ' 待拍板 · ' + ((fleet.waiting || 0) + (fleet.errored || 0)) + ' 窗格' : (fleet.decisions || 0) + ' decisions · ' + ((fleet.waiting || 0) + (fleet.errored || 0)) + ' panes')
          : t(zh, 'All clear', '暂无阻塞'),
        needsCount > 0 ? 'danger' : 'ok',
        function () { state.filter = state.filter === 'attention' ? 'all' : 'attention'; paintBriefingResults(); },
        'hq-board-kpi-needs'
      ));

      var activeCount = (fleet.working || 0) + (fleet.waiting || 0);
      kpiGrid.appendChild(renderKPICard(
        t(zh, 'Active fleet', '运行中'),
        activeCount,
        zh ? '共 ' + (fleet.total_live || fleet.tracked_panes || 0) + ' 个在线窗格' : 'of ' + (fleet.total_live || fleet.tracked_panes || 0) + ' live panes',
        activeCount > 0 ? 'active' : 'neutral',
        function () { state.filter = state.filter === 'active' ? 'all' : 'active'; paintBriefingResults(); },
        'hq-board-kpi-active'
      ));

      kpiGrid.appendChild(renderKPICard(
        t(zh, 'Idle & tracked', '空闲 / 已结案'),
        fleet.idle || 0,
        fleet.active_matters > 0
          ? (zh ? fleet.active_matters + ' 个跟进事项' : fleet.active_matters + ' open matters')
          : (zh ? (fleet.tracked_panes || 0) + ' 个在板窗格' : (fleet.tracked_panes || 0) + ' tracked on board'),
        'neutral',
        function () { state.filter = state.filter === 'idle' ? 'all' : 'idle'; paintBriefingResults(); },
        'hq-board-kpi-idle'
      ));

      var resTier = fleet.resource_tier || 'normal';
      var resTone = resTier === 'red' ? 'danger' : (resTier === 'amber' ? 'warn' : 'ok');
      var resVal = resTier === 'red' ? t(zh, 'Critical', '告急') : (resTier === 'amber' ? t(zh, 'Watch', '偏紧') : t(zh, 'Healthy', '正常'));
      kpiGrid.appendChild(renderKPICard(
        t(zh, 'Host health', '主机状态'),
        resVal,
        fleet.resource_summary || t(zh, 'Disk, memory & load OK', '磁盘与内存正常'),
        resTone,
        null,
        'hq-board-kpi-health'
      ));
      wrap.appendChild(kpiGrid);

      // 2. Persistent Search & Quick Filter Bar (kept mounted so CJK IME composition never breaks).
      var controls = makeEl(doc, 'div', 'hq-board-controls');
      var searchInput = makeEl(doc, 'input', 'hq-kb-search hq-board-search');
      searchInput.type = 'search';
      searchInput.value = state.query;
      searchInput.placeholder = t(zh, 'Filter panes, decisions, or handoffs…', '搜索窗格、待定事项或交接记录…');
      searchInput.setAttribute('data-testid', 'hq-board-search');
      searchInput.setAttribute('aria-label', searchInput.placeholder);
      searchInput.oninput = function (e) {
        state.query = (e && e.target ? e.target.value : searchInput.value) || '';
        paintBriefingResults();
      };
      controls.appendChild(searchInput);

      var filters = [
        { id: 'all', label: t(zh, 'All', '全部') },
        { id: 'attention', label: t(zh, 'Attention', '需关注') },
        { id: 'active', label: t(zh, 'Active', '运行中') },
        { id: 'idle', label: t(zh, 'Idle', '空闲') },
        { id: 'handoffs', label: t(zh, 'Handoffs', '交接') },
      ];
      var chips = makeEl(doc, 'div', 'hq-hub-chips');
      filters.forEach(function (f) {
        var btn = makeEl(doc, 'button', 'hq-hub-chip' + (state.filter === f.id ? ' is-active' : ''), f.label);
        btn.type = 'button';
        btn.setAttribute('aria-pressed', state.filter === f.id ? 'true' : 'false');
        btn.setAttribute('data-testid', 'hq-board-filter-' + f.id);
        btn.onclick = function () { state.filter = f.id; paintBriefingResults(); };
        filterButtons[f.id] = btn;
        chips.appendChild(btn);
      });
      controls.appendChild(chips);
      wrap.appendChild(controls);

      briefingResults = makeEl(doc, 'div', 'hq-board-results');
      briefingResults.setAttribute('data-testid', 'hq-board-results');
      wrap.appendChild(briefingResults);
      return wrap;
    }

    function paintBriefingResults() {
      if (!briefingResults) return;
      syncFilterButtons();
      briefingResults.innerHTML = '';
      renderBriefingResults(briefingResults);
    }

    function renderBriefingResults(container) {
      var decisions = Array.isArray(structured.decisions) ? structured.decisions : [];
      var panes = Array.isArray(structured.panes) ? structured.panes : [];
      var reaped = Array.isArray(structured.reaped) ? structured.reaped : [];
      var untracked = Array.isArray(structured.untracked_panes) ? structured.untracked_panes : [];
      var handoffs = Array.isArray(structured.handoffs) ? structured.handoffs : [];
      var standing = Array.isArray(structured.standing) ? structured.standing : [];
      var extra = Array.isArray(structured.extra_sections) ? structured.extra_sections : [];

      var terms = state.query.trim().toLowerCase().split(/\s+/).filter(Boolean);
      var searching = terms.length > 0;
      var anyVisible = false;

      // 3. Zone A — Needs Your Decision (lifted top).
      var filteredDecisions = decisions.filter(function (d) {
        return boardMatchesQuery(terms, [d.number, d.group, d.headline, d.detail, d.matter_id].join(' '));
      });
      if ((state.filter === 'all' || state.filter === 'attention') && filteredDecisions.length > 0) {
        anyVisible = true;
        var decSec = makeEl(doc, 'section', 'hq-board-section hq-board-decisions');
        decSec.setAttribute('data-testid', 'hq-board-decisions');
        var decHead = makeEl(doc, 'div', 'hq-board-sec-head');
        decHead.appendChild(makeEl(doc, 'h3', 'hq-board-sec-title hq-board-sec-title-danger', t(zh, 'Waiting on your decision', '等你拍板')));
        decHead.appendChild(makeEl(doc, 'span', 'hq-board-count-pill is-danger', String(filteredDecisions.length)));
        decSec.appendChild(decHead);

        var lastGroup = '';
        filteredDecisions.forEach(function (d) {
          if (d.group && d.group !== lastGroup) {
            lastGroup = d.group;
            decSec.appendChild(makeEl(doc, 'div', 'hq-board-dec-group', d.group));
          }
          var card = makeEl(doc, 'div', 'hq-board-dec-card');
          card.setAttribute('data-testid', 'hq-board-decision-' + d.number);
          var row = makeEl(doc, 'div', 'hq-board-dec-row');
          row.appendChild(makeEl(doc, 'span', 'hq-board-dec-num', '#' + d.number));
          var body = makeEl(doc, 'div', 'hq-board-dec-body');
          body.appendChild(appendInlineProse(doc, makeEl(doc, 'div', 'hq-board-dec-headline'), d.headline));
          if (d.detail) {
            body.appendChild(appendInlineProse(doc, makeEl(doc, 'div', 'hq-board-dec-detail'), d.detail));
          }
          row.appendChild(body);
          card.appendChild(row);

          if (typeof opts.onPrefillHQ === 'function') {
            var actions = makeEl(doc, 'div', 'hq-board-dec-actions');
            if (d.has_suggestion) {
              var acc = makeEl(doc, 'button', 'dialog-primary hq-board-dec-btn', t(zh, 'Accept recommendation', '按建议办'));
              acc.type = 'button';
              acc.setAttribute('data-testid', 'hq-board-decision-accept-' + d.number);
              acc.onclick = function () {
                opts.onPrefillHQ(boardDecisionAcceptPrompt(d, zh));
              };
              actions.appendChild(acc);
            }
            var rep = makeEl(doc, 'button', 'dialog-secondary hq-board-dec-btn', t(zh, 'Reply to HQ', '回复 HQ'));
            rep.type = 'button';
            rep.setAttribute('data-testid', 'hq-board-decision-reply-' + d.number);
            rep.onclick = function () {
              opts.onPrefillHQ(boardDecisionReplyPrompt(d, zh));
            };
            actions.appendChild(rep);
            card.appendChild(actions);
          }
          decSec.appendChild(card);
        });
        container.appendChild(decSec);
      }

      // 4. Zone B — Live Fleet Posture.
      if (state.filter !== 'handoffs') {
        var matchingUntracked = untracked.filter(function (u) {
          return boardMatchesQuery(terms, [u.pane_id, u.loc, u.agent, u.task, u.status].join(' '));
        });
        if (matchingUntracked.length > 0 && (state.filter === 'all' || state.filter === 'active' || state.filter === 'attention')) {
          anyVisible = true;
          var driftBanner = makeEl(doc, 'div', 'hq-board-drift');
          driftBanner.setAttribute('data-testid', 'hq-board-drift');
          driftBanner.appendChild(makeEl(doc, 'span', 'hq-board-drift-label', t(zh, 'Live panes not yet on board:', '已在线但尚未入板的窗格：')));
          var driftChips = makeEl(doc, 'div', 'hq-hub-chips');
          matchingUntracked.forEach(function (u) {
            var btn = makeEl(doc, 'button', 'hq-hub-chip hq-board-drift-chip', u.pane_id + (u.loc ? ' · ' + u.loc : ''));
            btn.type = 'button';
            if (typeof opts.onFocusPane === 'function') {
              btn.onclick = function () { opts.onFocusPane(u.pane_id); };
            }
            driftChips.appendChild(btn);
          });
          driftBanner.appendChild(driftChips);
          container.appendChild(driftBanner);
        }

        var primaryPanes = [];
        var shellPanes = [];
        panes.forEach(function (p) {
          if (!boardMatchesQuery(terms, [p.pane_id, p.loc, p.doing, p.state, p.dispatched_by, p.your_call, p.live_agent].join(' '))) {
            return;
          }
          if (state.filter === 'attention' && p.category !== 'attention') return;
          if (state.filter === 'active' && p.category !== 'active' && p.category !== 'attention') return;
          if (state.filter === 'idle' && p.category !== 'idle' && p.category !== 'gone' && p.category !== 'supervisor') return;
          if (p.category === 'shell') shellPanes.push(p);
          else primaryPanes.push(p);
        });

        var matchingReaped = reaped.filter(function (p) {
          if (state.filter !== 'all' && state.filter !== 'idle') return false;
          return boardMatchesQuery(terms, [p.pane_id, p.loc, p.doing, p.state, p.dispatched_by].join(' '));
        });

        if (primaryPanes.length > 0 || shellPanes.length > 0 || matchingReaped.length > 0) {
          anyVisible = true;
          var fleetSec = makeEl(doc, 'section', 'hq-board-section hq-board-fleet');
          fleetSec.setAttribute('data-testid', 'hq-board-fleet');
          var fHead = makeEl(doc, 'div', 'hq-board-sec-head');
          fHead.appendChild(makeEl(doc, 'h3', 'hq-board-sec-title', t(zh, 'Live fleet posture', '舰队窗格态势')));
          fHead.appendChild(makeEl(doc, 'span', 'hq-board-count-pill', String(primaryPanes.length)));
          fleetSec.appendChild(fHead);

          var list = makeEl(doc, 'div', 'hq-board-pane-list');
          primaryPanes.forEach(function (p) {
            list.appendChild(renderPaneCard(p, searching));
          });
          fleetSec.appendChild(list);

          if (shellPanes.length > 0) {
            var shellOpen = searching || state.shellDrawerOpen;
            var shellBtn = makeEl(doc, 'button', 'hq-board-drawer-toggle');
            shellBtn.type = 'button';
            shellBtn.setAttribute('aria-expanded', shellOpen ? 'true' : 'false');
            shellBtn.setAttribute('data-testid', 'hq-board-shell-drawer');
            var sChev = makeEl(doc, 'span', 'hq-board-chev-wrap' + (shellOpen ? ' is-open' : ''));
            sChev.appendChild(makeBoardChevron(doc, 14));
            shellBtn.appendChild(sChev);
            shellBtn.appendChild(makeEl(doc, 'span', '', t(zh, 'Shell & utility panes', 'Shell 与工具窗格')));
            shellBtn.appendChild(makeEl(doc, 'span', 'hq-board-count-pill', String(shellPanes.length)));
            shellBtn.onclick = function () { state.shellDrawerOpen = !state.shellDrawerOpen; paintBriefingResults(); };
            fleetSec.appendChild(shellBtn);
            if (shellOpen) {
              var sList = makeEl(doc, 'div', 'hq-board-pane-list hq-board-drawer-body');
              shellPanes.forEach(function (p) { sList.appendChild(renderPaneCard(p, searching)); });
              fleetSec.appendChild(sList);
            }
          }

          if (matchingReaped.length > 0) {
            var reapOpen = searching || state.reapedDrawerOpen;
            var reapBtn = makeEl(doc, 'button', 'hq-board-drawer-toggle');
            reapBtn.type = 'button';
            reapBtn.setAttribute('aria-expanded', reapOpen ? 'true' : 'false');
            reapBtn.setAttribute('data-testid', 'hq-board-reaped-drawer');
            var rChev = makeEl(doc, 'span', 'hq-board-chev-wrap' + (reapOpen ? ' is-open' : ''));
            rChev.appendChild(makeBoardChevron(doc, 14));
            reapBtn.appendChild(rChev);
            reapBtn.appendChild(makeEl(doc, 'span', '', t(zh, 'Recently reaped panes', '近期已回收窗格')));
            reapBtn.appendChild(makeEl(doc, 'span', 'hq-board-count-pill', String(matchingReaped.length)));
            reapBtn.onclick = function () { state.reapedDrawerOpen = !state.reapedDrawerOpen; paintBriefingResults(); };
            fleetSec.appendChild(reapBtn);
            if (reapOpen) {
              var rList = makeEl(doc, 'div', 'hq-board-pane-list hq-board-drawer-body');
              matchingReaped.forEach(function (p) { rList.appendChild(renderPaneCard(p, searching)); });
              fleetSec.appendChild(rList);
            }
          }
          container.appendChild(fleetSec);
        }
      }

      // 5. Zone C — Recent Handoff Timeline.
      if (state.filter === 'all' || state.filter === 'handoffs') {
        var visibleGroups = [];
        handoffs.forEach(function (g) {
          if (!g) return;
          var rawEntries = Array.isArray(g.entries) ? g.entries : [];
          var entries = rawEntries.filter(function (e) {
            if (!e) return false;
            var ePanes = Array.isArray(e.panes) ? e.panes : [];
            return boardMatchesQuery(terms, [g.title, e.time, e.headline, e.body, ePanes.join(' ')].join(' '));
          });
          if (entries.length > 0 || (g.body && boardMatchesQuery(terms, (g.title || '') + ' ' + g.body))) {
            visibleGroups.push({ group: g, entries: entries });
          }
        });
        if (visibleGroups.length > 0) {
          anyVisible = true;
          var hoSec = makeEl(doc, 'section', 'hq-board-section hq-board-handoffs');
          hoSec.setAttribute('data-testid', 'hq-board-handoffs');
          var hoHead = makeEl(doc, 'div', 'hq-board-sec-head');
          hoHead.appendChild(makeEl(doc, 'h3', 'hq-board-sec-title', t(zh, 'Recent handoffs', '交接与推进记录')));
          hoHead.appendChild(makeEl(doc, 'span', 'hq-board-count-pill', String(visibleGroups.length)));
          hoSec.appendChild(hoHead);

          visibleGroups.forEach(function (vg) {
            var g = vg.group;
            var isOpen = searching || !!state.openHandoffGroups[g.id];
            var gWrap = makeEl(doc, 'div', 'hq-board-ho-group');
            var gBtn = makeEl(doc, 'button', 'hq-board-drawer-toggle');
            gBtn.type = 'button';
            gBtn.setAttribute('aria-expanded', isOpen ? 'true' : 'false');
            var gChev = makeEl(doc, 'span', 'hq-board-chev-wrap' + (isOpen ? ' is-open' : ''));
            gChev.appendChild(makeBoardChevron(doc, 14));
            gBtn.appendChild(gChev);
            gBtn.appendChild(makeEl(doc, 'span', 'hq-board-ho-title', g.title));
            if (vg.entries.length > 0) {
              gBtn.appendChild(makeEl(doc, 'span', 'hq-board-count-pill', String(vg.entries.length)));
            }
            gBtn.onclick = function () { state.openHandoffGroups[g.id] = !state.openHandoffGroups[g.id]; paintBriefingResults(); };
            gWrap.appendChild(gBtn);

            if (isOpen) {
              var timeline = makeEl(doc, 'div', 'hq-board-timeline');
              vg.entries.forEach(function (e) {
                var eOpen = searching || !!state.expandedHandoffEntries[e.id];
                var item = makeEl(doc, 'div', 'hq-board-tl-item' + (eOpen ? ' is-expanded' : ''));
                var eHead = makeEl(doc, 'button', 'hq-board-tl-head');
                eHead.type = 'button';
                eHead.setAttribute('aria-expanded', eOpen ? 'true' : 'false');
                if (e.time) eHead.appendChild(makeEl(doc, 'code', 'hq-board-tl-time', e.time));
                eHead.appendChild(appendInlineProse(doc, makeEl(doc, 'span', 'hq-board-tl-headline'), e.headline));
                eHead.onclick = function () { state.expandedHandoffEntries[e.id] = !state.expandedHandoffEntries[e.id]; paintBriefingResults(); };
                item.appendChild(eHead);

                if (Array.isArray(e.panes) && e.panes.length > 0) {
                  var pRow = makeEl(doc, 'div', 'hq-board-tl-panes');
                  e.panes.forEach(function (pid) {
                    var chip = makeEl(doc, 'button', 'hq-board-pane-pill is-link', pid);
                    chip.type = 'button';
                    if (typeof opts.onFocusPane === 'function') {
                      chip.onclick = function () { opts.onFocusPane(pid); };
                    }
                    pRow.appendChild(chip);
                  });
                  item.appendChild(pRow);
                }

                if (eOpen && e.body) {
                  var eBody = makeEl(doc, 'div', 'hq-board-tl-body');
                  if (typeof opts.renderMarkdown === 'function') {
                    eBody.appendChild(opts.renderMarkdown(e.body));
                  } else {
                    eBody.appendChild(makeEl(doc, 'p', '', e.body));
                  }
                  item.appendChild(eBody);
                }
                timeline.appendChild(item);
              });
              if (vg.entries.length === 0 && g.body) {
                var fb = makeEl(doc, 'div', 'hq-board-tl-body');
                fb.appendChild(typeof opts.renderMarkdown === 'function' ? opts.renderMarkdown(g.body) : makeEl(doc, 'p', '', g.body));
                timeline.appendChild(fb);
              }
              gWrap.appendChild(timeline);
            }
            hoSec.appendChild(gWrap);
          });
          container.appendChild(hoSec);
        }
      }

      // 6. Zone D — Standing Context (collapsed by default).
      if (state.filter === 'all') {
        var matchingStanding = standing.filter(function (st) {
          return boardMatchesQuery(terms, st.label + ' ' + st.body);
        });
        if (matchingStanding.length > 0) {
          anyVisible = true;
          var stSec = makeEl(doc, 'section', 'hq-board-section hq-board-standing');
          stSec.setAttribute('data-testid', 'hq-board-standing');
          var stOpen = searching || state.standingOpen;
          var stBtn = makeEl(doc, 'button', 'hq-board-drawer-toggle');
          stBtn.type = 'button';
          stBtn.setAttribute('aria-expanded', stOpen ? 'true' : 'false');
          var stChev = makeEl(doc, 'span', 'hq-board-chev-wrap' + (stOpen ? ' is-open' : ''));
          stChev.appendChild(makeBoardChevron(doc, 14));
          stBtn.appendChild(stChev);
          stBtn.appendChild(makeEl(doc, 'span', '', t(zh, 'Standing context & boundaries', '常备边界与授权')));
          stBtn.appendChild(makeEl(doc, 'span', 'hq-board-count-pill', String(matchingStanding.length)));
          stBtn.onclick = function () { state.standingOpen = !state.standingOpen; paintBriefingResults(); };
          stSec.appendChild(stBtn);
          if (stOpen) {
            var stGrid = makeEl(doc, 'div', 'hq-board-standing-list');
            matchingStanding.forEach(function (st) {
              var card = makeEl(doc, 'div', 'hq-board-standing-card');
              card.appendChild(makeEl(doc, 'div', 'hq-board-standing-label', st.label));
              var bodyEl = makeEl(doc, 'div', 'hq-board-standing-body');
              if (typeof opts.renderMarkdown === 'function') bodyEl.appendChild(opts.renderMarkdown(st.body));
              else bodyEl.textContent = st.body;
              card.appendChild(bodyEl);
              stGrid.appendChild(card);
            });
            stSec.appendChild(stGrid);
          }
          container.appendChild(stSec);
        }

        // Extra custom sections fallback.
        var matchingExtra = extra.filter(function (ex) {
          return boardMatchesQuery(terms, ex.title + ' ' + ex.body);
        });
        matchingExtra.forEach(function (ex) {
          anyVisible = true;
          var exSec = makeEl(doc, 'section', 'hq-board-section hq-board-extra');
          exSec.appendChild(makeEl(doc, 'h3', 'hq-board-sec-title', ex.title));
          var exBody = makeEl(doc, 'div', 'hq-board-content');
          exBody.appendChild(typeof opts.renderMarkdown === 'function' ? opts.renderMarkdown(ex.body) : makeEl(doc, 'pre', 'hq-board-plain', ex.body));
          exSec.appendChild(exBody);
          container.appendChild(exSec);
        });
      }

      if (!anyVisible) {
        container.appendChild(makeEl(
          doc,
          'p',
          'hq-matters-empty',
          searching
            ? t(zh, 'No matching items on the situation board.', '态势板中无匹配条目。')
            : t(zh, 'Nothing in this filter right now.', '该筛选下暂无条目。')
        ));
      }
    }

    function syncModeView() {
      if (briefingModeBtn) {
        briefingModeBtn.className = 'hq-board-seg-btn' + (state.mode === 'briefing' ? ' is-active' : '');
        briefingModeBtn.setAttribute('aria-selected', state.mode === 'briefing' ? 'true' : 'false');
      }
      if (rawModeBtn) {
        rawModeBtn.className = 'hq-board-seg-btn' + (state.mode === 'raw' ? ' is-active' : '');
        rawModeBtn.setAttribute('aria-selected', state.mode === 'raw' ? 'true' : 'false');
      }
      modeHost.innerHTML = '';
      if (!text && !structured) {
        modeHost.appendChild(makeEl(
          doc,
          'p',
          'hq-matters-empty',
          t(zh, 'No situation board recorded yet.', '暂未生成态势板。')
        ));
        return;
      }
      if (state.mode === 'raw' || !structured) {
        renderRaw(modeHost);
      } else {
        if (!briefingShell) briefingShell = buildBriefingShell();
        modeHost.appendChild(briefingShell);
        paintBriefingResults();
      }
    }

    root.appendChild(renderToolbar());
    root.appendChild(modeHost);
    syncModeView();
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
      chip.appendChild(makeTopicIcon(doc, tp.name, 14));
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
      var candSummary = makeEl(doc, 'summary', 'hq-kb-candidates-summary');
      candSummary.appendChild(makeBoardChevron(doc, 14));
      candSummary.appendChild(
        makeEl(
          doc,
          'span',
          'hq-kb-candidates-summary-label',
          zh ? '待提炼线索 (' + candidates.length + ')' : 'Pending captures (' + candidates.length + ')'
        )
      );
      details.appendChild(candSummary);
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
      var back = makeEl(doc, 'button', 'dialog-secondary hq-matter-back');
      back.type = 'button';
      back.setAttribute('data-testid', 'hq-kb-back');
      back.appendChild(makeHubIcon(doc, 'left', 14));
      back.appendChild(makeEl(doc, 'span', '', t(zh, 'All entries', '返回知识列表')));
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
    if (entry.provenance) meta.appendChild(makeEl(doc, 'span', 'hq-kb-pill', knowledgeProvenanceLabel(entry.provenance, zh)));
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
    var backBtn = makeEl(doc, 'button', 'kb-ws-btn kb-ws-back');
    backBtn.type = 'button';
    backBtn.setAttribute('data-testid', 'kb-ws-back');
    backBtn.appendChild(makeHubIcon(doc, 'left', 14));
    var backLabel = makeEl(doc, 'span', '', '');
    backBtn.appendChild(backLabel);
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
    var searchClear = makeEl(doc, 'button', 'kb-ws-search-clear');
    searchClear.type = 'button';
    searchClear.hidden = true;
    searchClear.setAttribute('data-testid', 'kb-ws-search-clear');
    searchClear.appendChild(makeHubIcon(doc, 'close', 14));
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

    var capCache = null;
    var editorCache = null;

    function removeChildNode(parent, child) {
      if (!child) return;
      if (typeof child.remove === 'function') {
        child.remove();
      } else if (parent && Array.isArray(parent.children)) {
        var idx = parent.children.indexOf(child);
        if (idx >= 0) parent.children.splice(idx, 1);
        child.parentElement = null;
      }
    }

    function renderEditErrorSlot(errSlot, ed, entryId, zh) {
      errSlot.innerHTML = '';
      if (!ed || !ed.error) {
        errSlot.hidden = true;
        return;
      }
      errSlot.hidden = false;
      var errWrap = makeEl(doc, 'div', 'kb-ws-edit-conflict');
      errWrap.setAttribute('data-testid', 'kb-ws-edit-error');
      errWrap.appendChild(makeEl(doc, 'p', 'kb-ws-act-err', ed.error));
      if (ed.conflict && typeof opts.onReloadAfterConflict === 'function') {
        var relBtn = makeEl(doc, 'button', 'kb-ws-mini-btn', t(zh, 'Reload latest version', '重新加载最新版本'));
        relBtn.type = 'button';
        relBtn.setAttribute('data-testid', 'kb-ws-edit-reload');
        relBtn.onclick = function () { opts.onReloadAfterConflict(entryId); };
        errWrap.appendChild(relBtn);
      }
      errSlot.appendChild(errWrap);
    }

    function syncNoticeSlot(noticeSlot, text) {
      noticeSlot.innerHTML = '';
      if (!text) {
        noticeSlot.hidden = true;
        return;
      }
      noticeSlot.hidden = false;
      var n = makeEl(doc, 'div', 'kb-ws-notice', text);
      n.setAttribute('role', 'status');
      n.setAttribute('data-testid', 'kb-ws-notice');
      noticeSlot.appendChild(n);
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

      backLabel.textContent = t(zh, 'Workspace', '返回工作台');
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

      // Quick Capture inline panel (preserved in place across background updates)
      captureBanner.hidden = !captureOpen;
      if (!captureOpen) {
        if (capCache || (captureBanner.children && captureBanner.children.length)) {
          captureBanner.innerHTML = '';
          capCache = null;
        }
      } else {
        var allTopicNames = topics.length
          ? topics.map(function (tp) { return tp.name; })
          : ['pitfalls', 'workflows', 'best-practices', 'corrections', 'accounts', 'environment'];
        var capTopicsKey = (zh ? 'zh' : 'en') + '|' + allTopicNames.join(',');
        var capMounted = !!(capCache && (capCache.form.parentElement === captureBanner || capCache.form.parentNode === captureBanner));
        if (!capMounted) {
          captureBanner.innerHTML = '';
          var capForm = makeEl(doc, 'form', 'kb-ws-cap-form');
          capForm.setAttribute('data-testid', 'kb-ws-capture-form');
          var topicSel = makeEl(doc, 'select', 'kb-ws-select');
          topicSel.setAttribute('data-testid', 'kb-ws-capture-topic');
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
          capCache = {
            form: capForm,
            topicSel: topicSel,
            lessonIn: lessonIn,
            submitBtn: capSub,
            cancelBtn: capCancel,
            errEl: null,
            topicsKey: capTopicsKey,
          };
        } else {
          if (capCache.topicsKey !== capTopicsKey) {
            var curTopicVal = capCache.topicSel.value || state.captureTopic || activeTopic || 'pitfalls';
            capCache.topicSel.innerHTML = '';
            allTopicNames.forEach(function (name) {
              var opt = makeEl(doc, 'option', '', knowledgeTopicLabel(name, zh));
              opt.value = name;
              if (name === curTopicVal) opt.selected = true;
              capCache.topicSel.appendChild(opt);
            });
            capCache.topicsKey = capTopicsKey;
          }
          capCache.lessonIn.placeholder = t(zh, 'Write a concise lesson or pitfall for HQ to organize…', '写一句简明经验或踩坑记录，交由 HQ 整理入库…');
          capCache.submitBtn.textContent = state.captureSubmitting ? t(zh, 'Saving…', '保存中…') : t(zh, 'Save note', '保存记录');
          capCache.submitBtn.disabled = !!state.captureSubmitting;
          capCache.cancelBtn.textContent = t(zh, 'Cancel', '取消');
        }
        if (state.captureError) {
          if (!capCache.errEl) {
            capCache.errEl = makeEl(doc, 'p', 'kb-ws-act-err', state.captureError);
            captureBanner.appendChild(capCache.errEl);
          } else {
            capCache.errEl.textContent = state.captureError;
          }
        } else if (capCache.errEl) {
          removeChildNode(captureBanner, capCache.errEl);
          capCache.errEl = null;
        }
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
        var errBox = makeEl(doc, 'div', 'chat-read-error');
        errBox.setAttribute('role', 'status');
        errBox.appendChild(makeEl(doc, 'strong', 'read-heading', t(zh, 'Knowledge base unavailable', '知识库暂不可用')));
        var listErrText = state.listError === 'forbidden'
          ? t(zh, 'Permission denied (403). This connection cannot view the knowledge base.', '没有查看权限（403），当前连接无法访问知识库。')
          : state.listError === 'not_found'
            ? t(zh, 'Knowledge base endpoint not found (404). Update gtmux on the host.', '未找到知识库接口（404），请更新宿主机上的 gtmux。')
            : (typeof state.listError === 'string' && state.listError)
              ? state.listError
              : t(zh, 'Unable to load knowledge base.', '暂时无法读取知识库。');
        errBox.appendChild(makeEl(doc, 'p', '', listErrText));
        var retry = makeEl(doc, 'button', 'conversation-reload', t(zh, 'Retry', '重试'));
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
                dIn.placeholder = t(zh, 'Note (optional, e.g. already covered)', '备注（选填，例如：已被现有条目覆盖）');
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
                    var dVal = (dIn.value || '').trim();
                    opts.onRunAction({op: 'dismiss', id: cd.key, why: dVal || defaultKnowledgeReason('dismiss')});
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

      // Col 3: Reading Canvas (preserve active Markdown editor subtree in place)
      var canReuseEditor = false;
      var editorKey = '';
      if (!state.loadingEntry && !state.entryError && entry) {
        var peekHasAlt = !!(entry.alt_title || entry.alt_body);
        var peekRawBody = resolveKnowledgeBody(entry, zh, state.langOverride || '').trim();
        var peekLocked = !!entry.vault_locked;
        var peekMasked = !peekLocked && !!(entry.sensitive || entry.encrypted) && !peekRawBody;
        var peekEditing = !!(state.editing && state.editing.id === entry.id);
        if (peekEditing && !peekMasked && !peekLocked) {
          var peekHalf = peekHasAlt && state.editing.half === 'alt' ? 'alt' : 'primary';
          var peekPrev = !!state.editing.preview;
          var peekPending = state.pendingAction && state.pendingAction.id === entry.id
            ? (state.pendingAction.op + ':' + (state.pendingAction.audience || '') + ':' + (state.pendingAction.submitting ? '1' : '0') + ':' + (state.pendingAction.error || ''))
            : '';
          editorKey = entry.id + '|' + peekHalf + '|' + (peekPrev ? '1' : '0') + '|' + (peekHasAlt ? '1' : '0') + '|' + (zh ? 'zh' : 'en') + '|' + peekPending;
          canReuseEditor = !!(editorCache && editorCache.key === editorKey && (editorCache.form.parentElement === editorCache.bodyWrap || editorCache.form.parentNode === editorCache.bodyWrap));
        }
      }
      if (canReuseEditor) {
        editorCache.entry = entry;
        editorCache.ed = state.editing;
        editorCache.infoBtn.className = 'kb-ws-mini-btn' + (inspectorOpen ? ' is-active' : '');
        editorCache.infoBtn.setAttribute('aria-pressed', String(inspectorOpen));
        syncNoticeSlot(editorCache.noticeSlot, state.actionNotice);
        editorCache.saveBtn.textContent = state.editing.submitting ? t(zh, 'Saving…', '保存中…') : t(zh, 'Save revision', '保存修订');
        editorCache.saveBtn.disabled = !!state.editing.submitting;
        renderEditErrorSlot(editorCache.errSlot, state.editing, entry.id, zh);
      } else {
      editorCache = null;
      readerPane.innerHTML = '';
      if (state.loadingEntry) {
        readerPane.appendChild(makeEl(doc, 'p', 'kb-ws-empty', t(zh, 'Loading entry…', '正在加载条目…')));
      } else if (state.entryError) {
        var eErr = makeEl(doc, 'div', 'chat-read-error');
        eErr.setAttribute('role', 'status');
        eErr.appendChild(makeEl(doc, 'strong', 'read-heading', t(zh, 'Entry unavailable', '条目暂不可用')));
        var entryErrText = state.entryError === 'forbidden'
          ? t(zh, 'Permission denied (403). You do not have access to this entry.', '没有查看权限（403），无法访问该条目。')
          : state.entryError === 'not_found'
            ? t(zh, 'This entry was not found (404). It may have been archived or removed.', '未找到该条目（404），可能已被归档或删除。')
            : (typeof state.entryError === 'string' && state.entryError)
              ? state.entryError
              : t(zh, 'Unable to load this entry.', '暂时无法读取该条目。');
        eErr.appendChild(makeEl(doc, 'p', '', entryErrText));
        if (selectedID) {
          var er = makeEl(doc, 'button', 'conversation-reload', t(zh, 'Retry', '重试'));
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
          copyBtn.onclick = function () { opts.onCopy(resolveKnowledgeBody(entry, zh, langOverride), copyBtn); };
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
          var revBtn = makeEl(doc, 'button', 'kb-ws-mini-btn', t(zh, 'Ask HQ to refine', '让 HQ 精炼整理'));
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
        var isEntryRule = !!(entry.audience || entry.promoted_at || entry.landed_at);
        if (!(entry.promoted_at && !entry.landed_at) && typeof opts.onStartAction === 'function') {
          var promBtn = makeEl(doc, 'button', 'kb-ws-mini-btn', isEntryRule ? t(zh, 'Rule scope…', '调整规则范围…') : t(zh, 'Promote to rule', '设为常驻规则'));
          promBtn.type = 'button';
          promBtn.setAttribute('data-testid', 'kb-ws-act-promote');
          promBtn.onclick = function () { opts.onStartAction('promote', entry); };
          rActs.appendChild(promBtn);
          if (!(entry.sensitive || entry.encrypted)) {
            var fbStartBtn = makeEl(doc, 'button', 'kb-ws-mini-btn', t(zh, 'Send feedback…', '提产品建议…'));
            fbStartBtn.type = 'button';
            fbStartBtn.setAttribute('data-testid', 'kb-ws-act-feedback-start');
            fbStartBtn.onclick = function () { opts.onStartAction('feedback', entry); };
            rActs.appendChild(fbStartBtn);
          }
        }
        if (typeof opts.onStartAction === 'function' && !isEditing) {
          var topRetireBtn = makeEl(doc, 'button', 'kb-ws-mini-btn kb-ws-mini-danger', t(zh, 'Retire', '标为过时'));
          topRetireBtn.type = 'button';
          topRetireBtn.setAttribute('data-testid', 'kb-ws-act-retire');
          topRetireBtn.onclick = function () { opts.onStartAction('retire', entry); };
          rActs.appendChild(topRetireBtn);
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

        var noticeSlot = makeEl(doc, 'div', 'kb-ws-notice-slot');
        syncNoticeSlot(noticeSlot, state.actionNotice);
        scroll.appendChild(noticeSlot);

        // Quiet rule banner (shown only when entry is a rule or pending promotion)
        var usage = knowledgeUsage(entry, zh, nowSec);
        if (usage.isRule) {
          var banner = makeEl(doc, 'div', 'kb-ws-rule-card' + (usage.isOverdue ? ' is-overdue' : ''));
          var bTop = makeEl(doc, 'div', 'kb-ws-rule-head');
          bTop.appendChild(makeEl(doc, 'strong', '', usage.state ? usage.title + ' · ' + usage.state : usage.title));
          var bBtns = makeEl(doc, 'div', 'kb-ws-rule-btns');
          if (usage.isPending) {
            var safeIssueURL = typeof entry.issue_url === 'string' && /^https:\/\//i.test(entry.issue_url.trim()) ? entry.issue_url.trim() : '';
            if (entry.audience === 'everyone' && safeIssueURL) {
              var fbLink = makeEl(doc, 'a', 'kb-ws-btn kb-ws-btn-primary', t(zh, 'Prepare feedback ↗', '打开反馈草稿 ↗'));
              fbLink.href = safeIssueURL;
              fbLink.target = '_blank';
              fbLink.rel = 'noopener noreferrer';
              fbLink.setAttribute('data-testid', 'kb-ws-act-feedback');
              bBtns.appendChild(fbLink);
              var landBtn = makeEl(doc, 'button', 'kb-ws-btn', t(zh, 'Record result', '记录结果'));
              landBtn.type = 'button';
              landBtn.setAttribute('data-testid', 'kb-ws-act-land');
              landBtn.onclick = function () { if (typeof opts.onStartAction === 'function') opts.onStartAction('land', entry); };
              bBtns.appendChild(landBtn);
            } else if ((entry.audience === 'hq' || entry.audience === 'machine' || entry.audience === 'repo') && !(entry.sensitive || entry.encrypted)) {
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

        // Inline action composer (promote / feedback / land / withdraw / retire)
        if (state.pendingAction && state.pendingAction.id === entry.id && state.pendingAction.op === 'promote') {
          var pp = state.pendingAction;
          var pForm = makeEl(doc, 'form', 'kb-ws-act-form');
          pForm.setAttribute('data-testid', 'kb-ws-promote-form');
          var pHead = makeEl(doc, 'div', 'kb-ws-act-head');
          pHead.appendChild(makeEl(doc, 'strong', 'kb-ws-act-label', t(zh, 'Standing rule scope', '设为常驻规则')));
          if (usage.isRule) {
            pHead.appendChild(makeEl(doc, 'span', 'kb-ws-status-pill', usage.state ? usage.title + ' · ' + usage.state : usage.title));
          }
          pForm.appendChild(pHead);
          pForm.appendChild(makeEl(doc, 'div', 'kb-ws-act-sub', resolvedTitle.text));

          var isSens = !!(entry.sensitive || entry.encrypted);
          var scopes = isSens
            ? [
                ['hq', t(zh, 'HQ only', '仅 HQ'), t(zh, 'Governs how HQ delegates, reports, and asks you first (writes to HQ LOCAL.md).', '写入 HQ 的 LOCAL.md，约束 HQ 派活、汇报与请示方式。')],
              ]
            : [
                ['hq', t(zh, 'HQ only', '仅 HQ'), t(zh, 'Governs how HQ delegates, reports, and asks you first (writes to HQ LOCAL.md).', '写入 HQ 的 LOCAL.md，约束 HQ 派活、汇报与请示方式。')],
                ['machine', t(zh, 'All local agents', '本机全部 Agent'), t(zh, 'Syncs to global agent rules (CLAUDE.md, AGENTS.md, etc.) for new sessions.', '同步到本机各 Agent 全局规则（CLAUDE.md、AGENTS.md 等），新会话自动生效。')],
                ['repo', t(zh, 'Single repository', '仅指定项目'), t(zh, "Writes to a chosen repo's AGENTS.md (no auto-commit).", '写入指定项目仓库的 AGENTS.md（不会自动提交）。')],
              ];
          var curAud = isSens ? 'hq' : (pp.audience === 'machine' || pp.audience === 'repo' ? pp.audience : 'hq');
          var selectedAud = curAud;
          var scopeCards = makeEl(doc, 'div', 'kb-ws-scope-cards');
          scopeCards.setAttribute('data-testid', 'kb-ws-promote-scopes');
          var cardNodes = [];
          scopes.forEach(function (sc) {
            var card = makeEl(doc, 'button', 'kb-ws-scope-card' + (sc[0] === selectedAud ? ' is-selected' : ''));
            card.type = 'button';
            card.setAttribute('data-kb-promote-scope', sc[0]);
            card.setAttribute('data-testid', 'kb-ws-promote-scope-' + sc[0]);
            card.setAttribute('aria-pressed', String(sc[0] === selectedAud));
            card.appendChild(makeEl(doc, 'span', 'kb-ws-scope-title', sc[1]));
            card.appendChild(makeEl(doc, 'span', 'kb-ws-scope-desc', sc[2]));
            card.onclick = function () {
              selectedAud = sc[0];
              cardNodes.forEach(function (pair) {
                var active = pair[0] === selectedAud;
                pair[1].className = 'kb-ws-scope-card' + (active ? ' is-selected' : '');
                pair[1].setAttribute('aria-pressed', String(active));
              });
              repoIn.hidden = selectedAud !== 'repo';
              if (typeof opts.onActionChange === 'function') opts.onActionChange({audience: selectedAud});
            };
            cardNodes.push([sc[0], card]);
            scopeCards.appendChild(card);
          });
          pForm.appendChild(scopeCards);

          if (isSens) {
            pForm.appendChild(makeEl(doc, 'p', 'kb-ws-act-foot', t(zh, 'Sensitive entries stay encrypted on this host and can only apply to HQ.', '敏感条目仅在本机加密保存，只能设为 HQ 固定规则。')));
          }

          var repoIn = makeEl(doc, 'input', 'kb-ws-act-input');
          repoIn.type = 'text';
          repoIn.placeholder = t(zh, 'Repository absolute path (e.g. /Users/me/project)', '仓库绝对路径（例如 /Users/me/project）');
          repoIn.value = pp.repo || '';
          repoIn.hidden = selectedAud !== 'repo' || isSens;
          repoIn.setAttribute('data-testid', 'kb-ws-promote-repo');
          repoIn.oninput = function () {
            if (typeof opts.onActionChange === 'function') opts.onActionChange({repo: repoIn.value});
          };
          pForm.appendChild(repoIn);

          pForm.appendChild(makeEl(doc, 'label', 'kb-ws-act-note-label', t(zh, 'Note (optional)', '备注（选填）')));
          var whyIn = makeEl(doc, 'input', 'kb-ws-act-input');
          whyIn.type = 'text';
          whyIn.placeholder = t(zh, 'Optional note (e.g. prevents repeating the same mistake)', '选填备注（例如：避免反复踩同一个坑）');
          whyIn.value = pp.value || '';
          whyIn.setAttribute('data-testid', 'kb-ws-promote-why');
          whyIn.oninput = function () {
            if (typeof opts.onActionChange === 'function') opts.onActionChange({value: whyIn.value});
          };
          pForm.appendChild(whyIn);

          pForm.appendChild(makeEl(doc, 'p', 'kb-ws-act-foot', isSens
            ? t(zh, 'Encrypted entries stay in the local vault and are not written in plaintext to LOCAL.md.', '加密条目保留在隐私保险库中，不会以明文写入 LOCAL.md。')
            : t(zh, 'New sessions pick up the change automatically; running sessions need a restart.', '新会话自动生效；运行中的会话重开后生效。')));

          if (pp.error) pForm.appendChild(makeEl(doc, 'p', 'kb-ws-act-err', pp.error));
          var pBtns = makeEl(doc, 'div', 'kb-ws-act-btns');
          var pSub = makeEl(doc, 'button', 'kb-ws-btn kb-ws-btn-primary', pp.submitting
            ? t(zh, 'Saving…', '处理中…')
            : (isSens ? t(zh, 'Save HQ rule', '设为 HQ 规则') : t(zh, 'Apply rule', '应用规则')));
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
              var note = (whyIn.value || '').trim();
              opts.onRunAction({
                op: 'promote',
                id: entry.id,
                audience: isSens ? 'hq' : selectedAud,
                repo: !isSens && selectedAud === 'repo' ? (repoIn.value || '').trim() : '',
                why: note || defaultKnowledgeReason('promote', isSens ? 'hq' : selectedAud),
                carry_now: !isSens,
              });
            }
          };
          scroll.appendChild(pForm);
        } else if (state.pendingAction && state.pendingAction.id === entry.id && state.pendingAction.op === 'feedback') {
          var fp = state.pendingAction;
          var fbForm = makeEl(doc, 'form', 'kb-ws-act-form');
          fbForm.setAttribute('data-testid', 'kb-ws-feedback-form');
          fbForm.appendChild(makeEl(doc, 'strong', 'kb-ws-act-label', t(zh, 'Send feedback to gtmux', '向 gtmux 提改进建议')));
          fbForm.appendChild(makeEl(doc, 'p', 'kb-ws-act-foot', t(zh, 'Prepares a prefilled GitHub Issue draft containing only this entry. Nothing is published until you review and submit it.', '生成仅含本条内容的 GitHub Issue 草稿，等你审阅确认后才会提交，不会上传其他知识。')));
          fbForm.appendChild(makeEl(doc, 'label', 'kb-ws-act-note-label', t(zh, 'Note (optional)', '备注（选填）')));
          var fbIn = makeEl(doc, 'input', 'kb-ws-act-input');
          fbIn.type = 'text';
          fbIn.placeholder = t(zh, 'Optional context for the issue draft', '选填补充说明');
          fbIn.value = fp.value || '';
          fbIn.setAttribute('data-testid', 'kb-ws-feedback-why');
          fbIn.oninput = function () {
            if (typeof opts.onActionChange === 'function') opts.onActionChange({value: fbIn.value});
          };
          fbForm.appendChild(fbIn);
          if (fp.error) fbForm.appendChild(makeEl(doc, 'p', 'kb-ws-act-err', fp.error));
          var fbBtns = makeEl(doc, 'div', 'kb-ws-act-btns');
          var fbSub = makeEl(doc, 'button', 'kb-ws-btn kb-ws-btn-primary', fp.submitting ? t(zh, 'Preparing…', '生成中…') : t(zh, 'Prepare feedback draft', '生成反馈草稿'));
          fbSub.type = 'submit';
          fbSub.disabled = !!fp.submitting;
          fbSub.setAttribute('data-testid', 'kb-ws-feedback-submit');
          var fbCan = makeEl(doc, 'button', 'kb-ws-btn', t(zh, 'Cancel', '取消'));
          fbCan.type = 'button';
          fbCan.onclick = function () { if (typeof opts.onCancelAction === 'function') opts.onCancelAction(); };
          fbBtns.appendChild(fbSub);
          fbBtns.appendChild(fbCan);
          fbForm.appendChild(fbBtns);
          fbForm.onsubmit = function (ev) {
            if (ev && ev.preventDefault) ev.preventDefault();
            if (typeof opts.onRunAction === 'function') {
              var note = (fbIn.value || '').trim();
              opts.onRunAction({
                op: 'promote',
                id: entry.id,
                audience: 'everyone',
                repo: '',
                why: note || defaultKnowledgeReason('promote', 'everyone'),
                carry_now: false,
              });
            }
          };
          scroll.appendChild(fbForm);
        } else if (state.pendingAction && state.pendingAction.id === entry.id) {
          var pa = state.pendingAction;
          var form = makeEl(doc, 'form', 'kb-ws-act-form');
          form.setAttribute('data-testid', 'kb-ws-act-form');
          var lbl = pa.op === 'land'
            ? t(zh, 'Where was this recorded (file path, PR, or issue URL)?', '记录应用位置（文件路径、PR 或 Issue 链接）')
            : pa.op === 'withdraw'
              ? t(zh, 'Cancel this rule plan (entry stays in knowledge base)', '取消待生效规则（知识条目仍保留）')
              : t(zh, 'Retire this entry (history stays in ledger)', '标为过时不再适用（历史保留在台账中）');
          form.appendChild(makeEl(doc, 'label', 'kb-ws-act-label', lbl));
          if (pa.op !== 'land') {
            form.appendChild(makeEl(doc, 'label', 'kb-ws-act-note-label', t(zh, 'Note (optional)', '备注（选填）')));
          }
          var actInput = makeEl(doc, 'input', 'kb-ws-act-input');
          actInput.type = 'text';
          actInput.placeholder = pa.op === 'land'
            ? t(zh, 'e.g. AGENTS.md / PR #888', '例如 AGENTS.md / PR #888')
            : t(zh, 'Optional note…', '选填备注…');
          actInput.value = pa.value || '';
          actInput.setAttribute('data-testid', 'kb-ws-act-input');
          actInput.oninput = function () {
            if (typeof opts.onActionChange === 'function') opts.onActionChange({value: actInput.value});
          };
          form.appendChild(actInput);
          if (pa.error) form.appendChild(makeEl(doc, 'p', 'kb-ws-act-err', pa.error));
          var fBtns = makeEl(doc, 'div', 'kb-ws-act-btns');
          var submitBtn = makeEl(doc, 'button', 'kb-ws-btn kb-ws-btn-primary', pa.submitting ? t(zh, 'Saving…', '提交中…') : (pa.op === 'retire' ? t(zh, 'Retire', '确认过时') : t(zh, 'Confirm', '确认')));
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
                why: pa.op === 'land' ? '' : (val || defaultKnowledgeReason(pa.op)),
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

          var errSlot = makeEl(doc, 'div', 'kb-ws-edit-err-slot');
          renderEditErrorSlot(errSlot, ed, entry.id, zh);
          edForm.appendChild(errSlot);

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
          var cacheRef = {
            key: editorKey,
            entry: entry,
            ed: ed,
            form: edForm,
            bodyWrap: bodyWrap,
            infoBtn: infoBtn,
            noticeSlot: noticeSlot,
            saveBtn: saveBtn,
            errSlot: errSlot,
          };
          editorCache = cacheRef;
          edForm.onsubmit = function (ev) {
            if (ev && ev.preventDefault) ev.preventDefault();
            if (typeof opts.onRevise === 'function') {
              var curEntry = cacheRef.entry;
              var curEd = cacheRef.ed;
              var activeTitleVal = (titleIn.value || '').trim();
              var activeBodyVal = isPreview ? (editHalf === 'alt' ? (curEd.altBody != null ? curEd.altBody : (curEntry.alt_body || '')) : (curEd.body != null ? curEd.body : (curEntry.body || ''))) : (bodyArea ? bodyArea.value : currentBody);
              var payload = {
                id: curEntry.id,
                base_revision: curEd.baseRevision || curEntry.revision || '',
                title: editHalf === 'alt' ? String(curEd.title != null ? curEd.title : (curEntry.title || '')).trim() : activeTitleVal,
                body: editHalf === 'alt' ? (curEd.body != null ? curEd.body : (curEntry.body || '')) : activeBodyVal,
                why: (whyEd.value || '').trim(),
              };
              if (hasAlt) {
                payload.alt_lang = curEd.altLang || altLang;
                payload.alt_title = editHalf === 'alt' ? activeTitleVal : String(curEd.altTitle != null ? curEd.altTitle : (curEntry.alt_title || '')).trim();
                payload.alt_body = editHalf === 'alt' ? activeBodyVal : (curEd.altBody != null ? curEd.altBody : (curEntry.alt_body || ''));
              }
              opts.onRevise(payload);
            }
          };
          bodyWrap.appendChild(edForm);
        } else if (isVaultLocked) {
          var lockedCard = makeEl(doc, 'div', 'kb-ws-vault-mask');
          lockedCard.setAttribute('data-testid', 'kb-ws-vault-locked');
          lockedCard.appendChild(makeEl(doc, 'div', 'kb-ws-vault-title', t(zh, '🔒 Vault key unavailable on this host', '🔒 当前主机未解锁隐私密钥')));
          lockedCard.appendChild(appendInlineProse(doc, makeEl(doc, 'p', 'kb-ws-muted'), t(zh, 'Restore or unlock the local vault key (`gtmux knowledge vault status`) to read or edit this encrypted entry.', '请在本机恢复或解锁隐私密钥（`gtmux knowledge vault status`）后再查看或编辑此加密条目。')));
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
        } else {
          var reading = splitKnowledgeReading(bodyText);
          var renderProse = function (src) {
            if (typeof opts.renderMarkdown === 'function') {
              return opts.renderMarkdown(src, {
                links: entry.links || [],
                onWikilink: function (targetID) { if (typeof opts.onSelect === 'function') opts.onSelect(targetID); },
              });
            }
            return makeEl(doc, 'pre', 'hq-board-plain', src);
          };
          if (reading.takeaways.length) {
            var tkCard = makeEl(doc, 'section', 'kb-ws-takeaways');
            tkCard.setAttribute('data-testid', 'kb-ws-takeaways');
            tkCard.appendChild(makeEl(doc, 'div', 'kb-ws-takeaways-head', t(zh, 'Takeaways', '核心要点')));
            tkCard.appendChild(renderProse(reading.takeaways.join('\n\n')));
            bodyWrap.appendChild(tkCard);
          }
          if (reading.body.trim()) {
            bodyWrap.appendChild(renderProse(reading.body));
          }
          if (reading.history.trim()) {
            var evDet = makeEl(doc, 'details', 'kb-ws-evidence');
            evDet.setAttribute('data-testid', 'kb-ws-evidence');
            var evSum = makeEl(doc, 'summary', 'kb-ws-evidence-summary');
            var evChev = makeEl(doc, 'span', 'kb-ws-evidence-chev');
            evChev.setAttribute('aria-hidden', 'true');
            evChev.appendChild(makeHubIcon(doc, 'right', 14));
            evSum.appendChild(evChev);
            evSum.appendChild(makeEl(doc, 'span', 'kb-ws-evidence-title', t(zh, 'Evidence & history', '证据与历史')));
            evSum.appendChild(makeEl(doc, 'span', 'kb-ws-evidence-hint', t(
              zh,
              'Show evidence & history (' + reading.historyCount + ')',
              '查看历史记录与出处（' + reading.historyCount + ' 段）'
            )));
            evDet.appendChild(evSum);
            var evBody = makeEl(doc, 'div', 'kb-ws-evidence-body');
            evBody.appendChild(renderProse(reading.history));
            evDet.appendChild(evBody);
            bodyWrap.appendChild(evDet);
          }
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
            var blMeta = makeEl(doc, 'span', 'kb-ws-backlink-meta');
            blMeta.appendChild(makeEl(doc, 'span', 'kb-ws-muted', knowledgeTopicLabel(bl.topic, zh)));
            blMeta.appendChild(makeHubIcon(doc, 'right', 14));
            b.appendChild(blMeta);
            b.onclick = function () { if (typeof opts.onSelect === 'function') opts.onSelect(bl.id); };
            blSec.appendChild(b);
          });
          scroll.appendChild(blSec);
        }

        readerPane.appendChild(scroll);
      }
      }

      // Col 4: Collapsible Entry Info Inspector
      inspectorPane.hidden = !inspectorOpen;
      inspectorPane.innerHTML = '';
      if (inspectorOpen && entry) {
        var iHead = makeEl(doc, 'div', 'kb-ws-ins-head');
        iHead.appendChild(makeEl(doc, 'strong', '', t(zh, 'Entry info', '条目信息')));
        var iClose = makeEl(doc, 'button', 'kb-ws-mini-btn kb-ws-icon-btn');
        iClose.type = 'button';
        var closeLabel = t(zh, 'Close entry info', '关闭条目信息');
        iClose.setAttribute('aria-label', closeLabel);
        iClose.title = closeLabel;
        iClose.setAttribute('data-testid', 'kb-ws-ins-close');
        iClose.appendChild(makeHubIcon(doc, 'close', 14));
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
          var hToggle = makeEl(doc, 'button', 'kb-ws-mini-btn kb-ws-history-toggle');
          hToggle.type = 'button';
          hToggle.setAttribute('data-testid', 'kb-ws-history-toggle');
          hToggle.setAttribute('aria-expanded', String(hOpen));
          var hChev = makeEl(doc, 'span', 'kb-ws-chev-wrap' + (hOpen ? ' is-open' : ''));
          hChev.setAttribute('aria-hidden', 'true');
          hChev.appendChild(makeHubIcon(doc, 'right', 14));
          hToggle.appendChild(hChev);
          hToggle.appendChild(makeEl(doc, 'span', '', t(zh, 'Revision history', '修订历史')));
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
                  var rHead = [(rv.revision || '').slice(0, 8), formatAge(rv.at, zh, nowSec), rv.current ? t(zh, 'Current', '当前') : knowledgeRevisionOpLabel(rv.op, zh)].filter(Boolean).join(' · ');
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
        archiveBtn.setAttribute('data-testid', 'kb-ws-ins-act-retire');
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

  var PROPOSAL_CATEGORIES = {
    neglect: ['Stalled', '待跟进'],
    momentum: ['Next step', '顺势推进'],
    hygiene: ['Hygiene', '环境清理'],
    autonomy_upgrade: ['Auto-allow', '升格授权'],
  };

  function proposalCategoryLabel(cat, zh) {
    var key = String(cat || '');
    return PROPOSAL_CATEGORIES[key] ? PROPOSAL_CATEGORIES[key][zh ? 1 : 0] : key;
  }

  function canAlwaysAllowProposal(proposal) {
    if (!proposal) return false;
    var rev = String(proposal.reversibility || '').toLowerCase();
    var lvl = String(proposal.autonomy_level || '').toUpperCase();
    return rev === 'reversible' && (lvl === 'L1' || lvl === 'L2');
  }

  function renderProposalsTray(doc, proposals, opts) {
    opts = opts || {};
    var zh = !!opts.zh;
    var list = Array.isArray(proposals)
      ? proposals.filter(function (p) { return !!(p && p.id); })
      : [];
    if (!list.length) return null;

    var root = makeEl(doc, 'section', 'hq-proposals');
    root.setAttribute('data-hq-proposals', '1');
    root.setAttribute('data-testid', 'hq-proposals');
    root.setAttribute('aria-label', t(zh, 'HQ Suggestions', 'HQ 建议'));

    var head = makeEl(doc, 'div', 'hq-proposals-head');
    var headLeft = makeEl(doc, 'div', 'hq-proposals-head-left');
    headLeft.appendChild(
      makeEl(doc, 'h4', 'hq-proposals-title', t(zh, 'HQ Suggestions', 'HQ 建议') + ' (' + list.length + ')')
    );
    headLeft.appendChild(
      makeEl(doc, 'span', 'hq-proposals-subtitle', t(zh, 'Non-blocking · optional suggestions from HQ', '不阻塞执行 · HQ 主动建议'))
    );
    head.appendChild(headLeft);
    if (typeof opts.onOpenCalibration === 'function') {
      var tuneBtn = makeEl(doc, 'button', 'hq-proposals-tune-btn', t(zh, 'Tune HQ', '调教 HQ'));
      tuneBtn.type = 'button';
      tuneBtn.setAttribute('data-testid', 'hq-proposals-tune');
      tuneBtn.onclick = opts.onOpenCalibration;
      head.appendChild(tuneBtn);
    }
    root.appendChild(head);

    if (opts.error) {
      var errEl = makeEl(doc, 'p', 'hq-proposals-error', String(opts.error));
      errEl.setAttribute('role', 'alert');
      errEl.setAttribute('data-testid', 'hq-proposals-error');
      root.appendChild(errEl);
    }

    var cards = makeEl(doc, 'div', 'hq-proposals-list');
    list.forEach(function (p) {
      var card = makeEl(doc, 'article', 'hq-proposal-card');
      card.setAttribute('data-proposal-id', p.id);
      card.setAttribute('data-testid', 'hq-proposal-card-' + p.id);

      var meta = makeEl(doc, 'div', 'hq-proposal-meta');
      if (p.category) {
        var catSlug = String(p.category).replace(/[^a-z0-9_-]/gi, '');
        var catPill = makeEl(doc, 'span', 'hq-proposal-pill is-cat-' + catSlug, proposalCategoryLabel(p.category, zh));
        catPill.setAttribute('data-proposal-category', String(p.category));
        meta.appendChild(catPill);
      }
      if (p.autonomy_level) {
        var lvlPill = makeEl(doc, 'span', 'hq-proposal-pill is-autonomy', String(p.autonomy_level));
        lvlPill.setAttribute('data-proposal-autonomy', String(p.autonomy_level));
        meta.appendChild(lvlPill);
      }
      if (String(p.harm_tier || '').toLowerCase() === 'high') {
        var harmPill = makeEl(doc, 'span', 'hq-proposal-pill is-harm-high', t(zh, 'High impact', '高影响'));
        harmPill.setAttribute('data-proposal-harm', 'high');
        meta.appendChild(harmPill);
      }
      if (p.reversibility) {
        var irrev = String(p.reversibility).toLowerCase() === 'irreversible';
        var revPill = makeEl(
          doc,
          'span',
          'hq-proposal-pill ' + (irrev ? 'is-irreversible' : 'is-reversible'),
          irrev ? t(zh, 'Irreversible', '不可逆') : t(zh, 'Reversible', '可逆')
        );
        meta.appendChild(revPill);
      }
      if (p.project) {
        meta.appendChild(makeEl(doc, 'span', 'hq-proposal-pill is-project', String(p.project)));
      }
      var age = formatAge(p.created_at, zh, opts.nowSec);
      if (age) meta.appendChild(makeEl(doc, 'span', 'hq-hub-meta', age));
      card.appendChild(meta);

      card.appendChild(makeEl(doc, 'div', 'hq-proposal-summary', p.summary || ''));
      if (p.why_now) {
        card.appendChild(makeEl(doc, 'p', 'hq-proposal-why', t(zh, 'Why now: ', '为何现在：') + p.why_now));
      }
      if (p.proposed_action) {
        card.appendChild(makeEl(doc, 'p', 'hq-proposal-action', t(zh, 'Action: ', '拟执行：') + p.proposed_action));
      }

      var isBusy = !!(opts.busyId && opts.busyId === p.id);
      var reasonRow = makeEl(doc, 'div', 'hq-proposal-reason-row');
      var reasonInput = makeEl(doc, 'input', 'hq-proposal-reason-input');
      reasonInput.type = 'text';
      reasonInput.disabled = isBusy;
      reasonInput.placeholder = t(zh, 'Optional reason (helps HQ calibrate)…', '可选原因（帮助 HQ 校准偏好）…');
      reasonInput.setAttribute('aria-label', t(zh, 'Optional reason when dismissing', '忽略时的可选原因'));
      reasonInput.setAttribute('data-testid', 'hq-proposal-reason-' + p.id);
      reasonRow.appendChild(reasonInput);
      card.appendChild(reasonRow);

      var actionsRow = makeEl(doc, 'div', 'hq-proposal-actions');
      var actions = [
        { key: 'approve', label: t(zh, 'Approve', '批准'), cls: 'hq-proposal-btn is-primary' },
        { key: 'defer', label: t(zh, 'Snooze', '稍后再说'), cls: 'hq-proposal-btn' },
        { key: 'dismiss', label: t(zh, 'Dismiss', '忽略'), cls: 'hq-proposal-btn' },
      ];
      if (canAlwaysAllowProposal(p)) {
        actions.push({ key: 'always', label: t(zh, 'Always allow', '同类自动允许'), cls: 'hq-proposal-btn is-always' });
      }
      var cardButtons = [];
      actions.forEach(function (act) {
        var btn = makeEl(doc, 'button', act.cls, act.label);
        btn.type = 'button';
        btn.disabled = isBusy;
        btn.setAttribute('data-proposal-action', act.key);
        btn.setAttribute('data-testid', 'hq-proposal-act-' + p.id + '-' + act.key);
        btn.onclick = function () {
          if (btn.disabled) return;
          cardButtons.forEach(function (b) { b.disabled = true; });
          reasonInput.disabled = true;
          if (typeof opts.onAct === 'function') {
            var reasonVal = String(reasonInput.value || '').trim();
            var res = act.key === 'dismiss'
              ? opts.onAct(p, act.key, { reason: reasonVal })
              : opts.onAct(p, act.key);
            if (res && typeof res.then === 'function') {
              res.catch(function () {
                cardButtons.forEach(function (b) { b.disabled = false; });
                reasonInput.disabled = false;
              });
            }
          }
        };
        cardButtons.push(btn);
        actionsRow.appendChild(btn);
      });
      card.appendChild(actionsRow);
      cards.appendChild(card);
    });
    root.appendChild(cards);
    return root;
  }

  var CALIBRATION_CANONICAL_CATEGORIES = ['neglect', 'momentum', 'hygiene', 'autonomy_upgrade'];

  function calibrationCategoryLabel(cat, zh) {
    var key = String(cat || '').toLowerCase();
    if (PROPOSAL_CATEGORIES[key]) return PROPOSAL_CATEGORIES[key][zh ? 1 : 0];
    if (key === 'general') return t(zh, 'General', '通用');
    var cleaned = key.replace(/[-_]+/g, ' ').trim();
    return cleaned ? cleaned.charAt(0).toUpperCase() + cleaned.slice(1) : key;
  }

  function calibrationModeMeta(mode, zh) {
    switch (String(mode || '').toLowerCase()) {
      case 'throttled':
        return { label: t(zh, 'Throttled', '已降频'), cls: 'is-mode-throttled' };
      case 'quiet':
        return { label: t(zh, 'Quiet', '静音'), cls: 'is-mode-quiet' };
      case 'l3_ready':
        return { label: t(zh, 'L3 ready', '可升 L3'), cls: 'is-mode-l3' };
      default:
        return { label: t(zh, 'Normal', '正常'), cls: 'is-mode-normal' };
    }
  }

  function calibrationOutcomeMeta(outcome, zh) {
    switch (String(outcome || '').toLowerCase()) {
      case 'omission':
        return { label: t(zh, 'Omission', '漏报'), cls: 'is-outcome-omission' };
      case 'taken':
        return { label: t(zh, 'Taken', '已采纳'), cls: 'is-outcome-taken' };
      default:
        return { label: t(zh, 'Declined', '已拒绝'), cls: 'is-outcome-declined' };
    }
  }

  function renderCalibrationPanel(doc, snapshot, opts) {
    opts = opts || {};
    var zh = !!opts.zh;
    var data = snapshot && typeof snapshot === 'object' ? snapshot : {};
    var tally = data.tally && typeof data.tally === 'object' ? data.tally : {};
    var categories = Array.isArray(data.categories) ? data.categories : [];
    var feedback = Array.isArray(data.recent_feedback) ? data.recent_feedback : [];
    var windowDays = Number(data.window_days || 30);

    var root = makeEl(doc, 'div', 'hq-cal-panel');
    root.setAttribute('data-testid', 'hq-calibration-panel');

    var head = makeEl(doc, 'section', 'hq-cal-header');
    var headTop = makeEl(doc, 'div', 'hq-cal-header-top');
    var titleWrap = makeEl(doc, 'div', 'hq-cal-title-wrap');
    titleWrap.appendChild(makeEl(doc, 'h3', 'hq-cal-title', t(zh, 'HQ Calibration', 'HQ 调教')));
    titleWrap.appendChild(
      makeEl(doc, 'span', 'hq-cal-window-pill', zh ? '近 ' + windowDays + ' 天' : 'Last ' + windowDays + 'd')
    );
    headTop.appendChild(titleWrap);
    if (typeof opts.onRefresh === 'function') {
      var refreshBtn = makeEl(doc, 'button', 'dialog-secondary hq-hub-refresh', t(zh, 'Refresh', '刷新'));
      refreshBtn.type = 'button';
      refreshBtn.setAttribute('data-testid', 'hq-cal-refresh');
      refreshBtn.onclick = opts.onRefresh;
      headTop.appendChild(refreshBtn);
    }
    head.appendChild(headTop);

    var boundary = makeEl(
      doc,
      'p',
      'hq-cal-boundary',
      t(
        zh,
        'Decisions handle what needs you now (Blocking first, HQ Suggestions below). Calibration tunes how proactive HQ is per category. Knowledge Base stores long-lived rules.',
        '「待你拍板」处理当下事项（阻塞待决优先，HQ 建议随后）；「HQ 调教」校准各类主动建议的频率；「知识库」沉淀长期复用规则。'
      )
    );
    boundary.setAttribute('data-testid', 'hq-cal-boundary');
    head.appendChild(boundary);

    var tallyGrid = makeEl(doc, 'div', 'hq-cal-tally');
    tallyGrid.setAttribute('data-testid', 'hq-cal-tally');
    [
      { key: 'given', label: t(zh, 'Given', '总建议'), value: Number(tally.given || 0), tone: 'neutral' },
      { key: 'taken', label: t(zh, 'Taken', '已采纳'), value: Number(tally.taken || 0), tone: 'good' },
      { key: 'declined', label: t(zh, 'Declined', '已拒绝'), value: Number(tally.declined || 0), tone: 'muted' },
      { key: 'omissions', label: t(zh, 'Omissions', '漏报'), value: Number(tally.omissions || 0), tone: Number(tally.omissions || 0) > 0 ? 'warn' : 'neutral' },
    ].forEach(function (kpi) {
      var card = makeEl(doc, 'div', 'hq-cal-kpi is-' + kpi.tone);
      card.setAttribute('data-testid', 'hq-cal-kpi-' + kpi.key);
      card.appendChild(makeEl(doc, 'span', 'hq-cal-kpi-value', String(kpi.value)));
      card.appendChild(makeEl(doc, 'span', 'hq-cal-kpi-label', kpi.label));
      tallyGrid.appendChild(card);
    });
    head.appendChild(tallyGrid);
    root.appendChild(head);

    if (opts.notice) {
      var noticeEl = makeEl(doc, 'p', 'hq-cal-notice', String(opts.notice));
      noticeEl.setAttribute('role', 'status');
      noticeEl.setAttribute('data-testid', 'hq-cal-notice');
      root.appendChild(noticeEl);
    }
    if (opts.error) {
      var errEl = makeEl(doc, 'p', 'hq-cal-error', String(opts.error));
      errEl.setAttribute('role', 'alert');
      errEl.setAttribute('data-testid', 'hq-cal-error');
      root.appendChild(errEl);
    }

    var catSec = makeEl(doc, 'section', 'hq-cal-section');
    catSec.setAttribute('data-testid', 'hq-cal-categories');
    catSec.appendChild(makeEl(doc, 'h4', 'hq-cal-section-title', t(zh, 'Category Proactivity', '分类主动度')));
    if (!categories.length) {
      catSec.appendChild(
        makeEl(doc, 'p', 'hq-matters-empty', t(zh, 'No calibration categories available yet.', '暂无可校准的分类数据。'))
      );
    } else {
      var catList = makeEl(doc, 'div', 'hq-cal-cat-list');
      categories.forEach(function (cat) {
        if (!cat || !cat.about) return;
        var about = String(cat.about);
        var row = makeEl(doc, 'div', 'hq-cal-cat-row');
        row.setAttribute('data-cal-about', about);
        row.setAttribute('data-testid', 'hq-cal-cat-' + about);

        var info = makeEl(doc, 'div', 'hq-cal-cat-info');
        var nameLine = makeEl(doc, 'div', 'hq-cal-cat-name-line');
        nameLine.appendChild(makeEl(doc, 'span', 'hq-cal-cat-name', calibrationCategoryLabel(about, zh)));
        nameLine.appendChild(makeEl(doc, 'code', 'hq-cal-cat-slug', about));
        var modeInfo = calibrationModeMeta(cat.effectiveMode || 'normal', zh);
        var modeBadge = makeEl(doc, 'span', 'hq-cal-mode-badge ' + modeInfo.cls, modeInfo.label);
        modeBadge.setAttribute('data-cal-effective-mode', String(cat.effectiveMode || 'normal'));
        modeBadge.setAttribute('data-testid', 'hq-cal-mode-' + about);
        nameLine.appendChild(modeBadge);
        info.appendChild(nameLine);

        var taken = Number(cat.taken || 0);
        var declined = Number(cat.declined || 0);
        var decided = taken + declined;
        var omissions = Number(cat.omissions || 0);
        var rateVal = cat.hasRate && typeof cat.takenRate === 'number'
          ? cat.takenRate
          : (decided > 0 ? taken / decided : 0);
        var acceptText = decided > 0
          ? (zh ? '采纳率 ' : 'Acceptance ') + Math.round(rateVal * 100) + '% (' + taken + '/' + decided + ')'
          : t(zh, 'No decided samples yet', '暂无已决样本');
        var omissionText = zh ? '漏报 ' + omissions : 'Omissions ' + omissions;
        info.appendChild(makeEl(doc, 'div', 'hq-cal-cat-stats', acceptText + ' · ' + omissionText));
        row.appendChild(info);

        var currentOverride = String(cat.userOverride || '').toLowerCase();
        var activeKey = currentOverride === 'normal' ? 'normal' : currentOverride === 'quiet' ? 'quiet' : 'auto';
        var isRowBusy = !!(opts.busyAbout && opts.busyAbout === about);
        var seg = makeEl(doc, 'div', 'hq-cal-seg');
        seg.setAttribute('role', 'group');
        seg.setAttribute('aria-label', t(zh, 'Proactivity override for ', '主动度覆盖：') + about);
        [
          { mode: 'auto', label: t(zh, 'Auto', '自动') },
          { mode: 'normal', label: t(zh, 'Active', '保持提醒') },
          { mode: 'quiet', label: t(zh, 'Quiet', '静音') },
        ].forEach(function (item) {
          var isOn = activeKey === item.mode;
          var btn = makeEl(doc, 'button', 'hq-cal-seg-btn' + (isOn ? ' is-active' : ''), item.label);
          btn.type = 'button';
          btn.disabled = isRowBusy;
          btn.setAttribute('aria-pressed', String(isOn));
          btn.setAttribute('data-cal-override-about', about);
          btn.setAttribute('data-cal-override-mode', item.mode);
          btn.setAttribute('data-testid', 'hq-cal-toggle-' + about + '-' + item.mode);
          btn.onclick = function () {
            if (btn.disabled || isOn) return;
            if (typeof opts.onOverride === 'function') opts.onOverride(about, item.mode);
          };
          seg.appendChild(btn);
        });
        row.appendChild(seg);
        catList.appendChild(row);
      });
      catSec.appendChild(catList);
    }
    root.appendChild(catSec);

    var omSec = makeEl(doc, 'section', 'hq-cal-section');
    var omDraft = opts.omissionDraft && typeof opts.omissionDraft === 'object' ? opts.omissionDraft : null;
    var omDetails = makeEl(doc, 'details', 'hq-cal-omission-details');
    omDetails.setAttribute('data-testid', 'hq-cal-omission-details');
    if (opts.omissionError || opts.omissionSubmitting || (omDraft && (omDraft.what || omDraft.why))) {
      omDetails.setAttribute('open', '');
    }
    var omSummary = makeEl(doc, 'summary', 'hq-cal-omission-summary');
    omSummary.setAttribute('data-testid', 'hq-cal-omission-toggle');
    omSummary.appendChild(makeBoardChevron(doc, 14));
    omSummary.appendChild(makeEl(doc, 'span', 'hq-cal-omission-summary-title', t(zh, 'Report HQ Omission', '报告 HQ 漏报')));
    omSummary.appendChild(
      makeEl(doc, 'span', 'hq-cal-omission-summary-hint', t(zh, 'Flag something HQ should have alerted you about', '反馈 HQ 本应主动提醒却未发声的情况'))
    );
    omDetails.appendChild(omSummary);

    var omForm = makeEl(doc, 'form', 'hq-cal-omission-form');
    omForm.setAttribute('data-testid', 'hq-cal-omission-form');

    var whatInput = makeEl(doc, 'input', 'hq-cal-input');
    whatInput.type = 'text';
    whatInput.placeholder = t(zh, 'What did HQ miss? (required)', 'HQ 漏报了什么？（必填）');
    whatInput.setAttribute('aria-label', t(zh, 'What did HQ miss', '漏报内容'));
    whatInput.setAttribute('data-testid', 'hq-cal-omission-what');
    whatInput.value = omDraft && omDraft.what != null ? String(omDraft.what) : '';
    whatInput.disabled = !!opts.omissionSubmitting;
    omForm.appendChild(whatInput);

    var selectRow = makeEl(doc, 'div', 'hq-cal-form-row');
    var aboutChoices = CALIBRATION_CANONICAL_CATEGORIES.slice();
    categories.forEach(function (c) {
      if (c && c.about && aboutChoices.indexOf(c.about) < 0) aboutChoices.push(c.about);
    });
    if (aboutChoices.indexOf('general') < 0) aboutChoices.push('general');
    var initialAbout = omDraft && omDraft.about ? String(omDraft.about).trim() : '';
    if (initialAbout && aboutChoices.indexOf(initialAbout) < 0) aboutChoices.push(initialAbout);
    if (!initialAbout) initialAbout = aboutChoices[0] || 'neglect';

    var aboutWrap = makeEl(doc, 'label', 'hq-cal-field');
    aboutWrap.appendChild(makeEl(doc, 'span', 'hq-cal-field-label', t(zh, 'Category', '分类')));
    var aboutSel = makeEl(doc, 'select', 'hq-cal-select');
    aboutSel.setAttribute('data-testid', 'hq-cal-omission-about');
    aboutSel.disabled = !!opts.omissionSubmitting;
    aboutChoices.forEach(function (key) {
      var opt = makeEl(doc, 'option', '', calibrationCategoryLabel(key, zh) + ' (' + key + ')');
      opt.value = key;
      if (key === initialAbout) opt.selected = true;
      aboutSel.appendChild(opt);
    });
    aboutSel.value = initialAbout;
    aboutWrap.appendChild(aboutSel);
    selectRow.appendChild(aboutWrap);

    var harmWrap = makeEl(doc, 'label', 'hq-cal-field');
    harmWrap.appendChild(makeEl(doc, 'span', 'hq-cal-field-label', t(zh, 'Impact', '影响级别')));
    var harmSel = makeEl(doc, 'select', 'hq-cal-select');
    harmSel.setAttribute('data-testid', 'hq-cal-omission-harm');
    harmSel.disabled = !!opts.omissionSubmitting;
    var initialHarm = omDraft && (omDraft.harm === 'low' || omDraft.harm === 'medium' || omDraft.harm === 'high')
      ? omDraft.harm
      : 'medium';
    [
      { value: 'low', label: t(zh, 'Low', '低') },
      { value: 'medium', label: t(zh, 'Medium', '中') },
      { value: 'high', label: t(zh, 'High', '高') },
    ].forEach(function (h) {
      var opt = makeEl(doc, 'option', '', h.label);
      opt.value = h.value;
      if (h.value === initialHarm) opt.selected = true;
      harmSel.appendChild(opt);
    });
    harmSel.value = initialHarm;
    harmWrap.appendChild(harmSel);
    selectRow.appendChild(harmWrap);
    omForm.appendChild(selectRow);

    var whyInput = makeEl(doc, 'input', 'hq-cal-input');
    whyInput.type = 'text';
    whyInput.placeholder = t(zh, 'Why it mattered or expected behavior (optional)…', '影响或期望的提醒方式（可选）…');
    whyInput.setAttribute('aria-label', t(zh, 'Why it mattered', '补充说明'));
    whyInput.setAttribute('data-testid', 'hq-cal-omission-why');
    whyInput.value = omDraft && omDraft.why != null ? String(omDraft.why) : '';
    whyInput.disabled = !!opts.omissionSubmitting;
    omForm.appendChild(whyInput);

    function syncOmissionDraft() {
      var next = {
        what: String(whatInput.value || ''),
        about: String(aboutSel.value || ''),
        harm: String(harmSel.value || 'medium'),
        why: String(whyInput.value || ''),
      };
      if (omDraft) {
        omDraft.what = next.what;
        omDraft.about = next.about;
        omDraft.harm = next.harm;
        omDraft.why = next.why;
      }
      if (typeof opts.onOmissionDraftChange === 'function') {
        opts.onOmissionDraftChange(next);
      }
    }
    whatInput.oninput = syncOmissionDraft;
    aboutSel.onchange = syncOmissionDraft;
    harmSel.onchange = syncOmissionDraft;
    whyInput.oninput = syncOmissionDraft;

    var omErr = makeEl(doc, 'p', 'hq-cal-form-error', opts.omissionError ? String(opts.omissionError) : '');
    omErr.setAttribute('role', 'alert');
    omErr.setAttribute('data-testid', 'hq-cal-omission-error');
    omErr.hidden = !opts.omissionError;
    omForm.appendChild(omErr);

    var omActions = makeEl(doc, 'div', 'hq-cal-form-actions');
    var omSubmit = makeEl(
      doc,
      'button',
      'hq-proposal-btn is-primary',
      opts.omissionSubmitting ? t(zh, 'Recording…', '提交中…') : t(zh, 'Record omission', '记录漏报')
    );
    omSubmit.type = 'submit';
    omSubmit.disabled = !!opts.omissionSubmitting;
    omSubmit.setAttribute('data-testid', 'hq-cal-omission-submit');
    omActions.appendChild(omSubmit);
    omForm.appendChild(omActions);

    omForm.onsubmit = function (e) {
      if (e && e.preventDefault) e.preventDefault();
      var whatVal = String(whatInput.value || '').trim();
      if (!whatVal) {
        omErr.textContent = t(zh, 'Please describe what HQ missed.', '请填写 HQ 漏报的内容。');
        omErr.hidden = false;
        return;
      }
      omErr.hidden = true;
      if (typeof opts.onReportOmission === 'function') {
        opts.onReportOmission({
          what: whatVal,
          about: String(aboutSel.value || 'general').trim(),
          harm: String(harmSel.value || 'medium').trim(),
          why: String(whyInput.value || '').trim(),
        });
      }
    };
    omDetails.appendChild(omForm);
    omSec.appendChild(omDetails);
    root.appendChild(omSec);

    var fbSec = makeEl(doc, 'section', 'hq-cal-section');
    fbSec.setAttribute('data-testid', 'hq-cal-feedback');
    fbSec.appendChild(
      makeEl(
        doc,
        'h4',
        'hq-cal-section-title',
        t(zh, 'Recent Feedback', '近期反馈') + (feedback.length ? ' (' + feedback.length + ')' : '')
      )
    );
    if (!feedback.length) {
      fbSec.appendChild(
        makeEl(
          doc,
          'p',
          'hq-matters-empty',
          t(zh, 'No recent feedback or omissions recorded yet.', '暂时还没有近期反馈或漏报记录。')
        )
      );
    } else {
      var fbList = makeEl(doc, 'div', 'hq-cal-fb-list');
      var savingMap = opts.savingFeedbackIds && typeof opts.savingFeedbackIds === 'object' ? opts.savingFeedbackIds : {};
      var savedMap = opts.savedFeedbackIds && typeof opts.savedFeedbackIds === 'object' ? opts.savedFeedbackIds : {};
      feedback.forEach(function (item) {
        if (!item) return;
        var itemId = String(item.id || '');
        var card = makeEl(doc, 'article', 'hq-cal-fb-row');
        if (itemId) card.setAttribute('data-testid', 'hq-cal-fb-' + itemId);

        var fbMeta = makeEl(doc, 'div', 'hq-cal-fb-meta');
        var outMeta = calibrationOutcomeMeta(item.outcome, zh);
        var outBadge = makeEl(doc, 'span', 'hq-cal-outcome-badge ' + outMeta.cls, outMeta.label);
        outBadge.setAttribute('data-cal-outcome', String(item.outcome || 'declined'));
        fbMeta.appendChild(outBadge);
        if (item.about) {
          fbMeta.appendChild(makeEl(doc, 'span', 'hq-proposal-pill', calibrationCategoryLabel(item.about, zh)));
        }
        if (String(item.harmTier || '').toLowerCase() === 'high') {
          fbMeta.appendChild(makeEl(doc, 'span', 'hq-proposal-pill is-harm-high', t(zh, 'High impact', '高影响')));
        }
        var fbAge = formatAge(item.markedAt || item.at, zh, opts.nowSec);
        if (fbAge) fbMeta.appendChild(makeEl(doc, 'span', 'hq-hub-meta', fbAge));
        card.appendChild(fbMeta);

        if (item.what) {
          card.appendChild(makeEl(doc, 'div', 'hq-cal-fb-what', String(item.what)));
        }
        var fbWords = String(item.words || item.why || '').trim();
        if (fbWords) {
          card.appendChild(makeEl(doc, 'p', 'hq-cal-fb-words', '“' + fbWords + '”'));
        }

        if (typeof opts.onSaveToKB === 'function') {
          var isSaving = !!(itemId && savingMap[itemId]);
          var isSaved = !!(itemId && savedMap[itemId]);
          var saveBtn = makeEl(
            doc,
            'button',
            'hq-proposal-btn hq-cal-save-btn' + (isSaved ? ' is-saved' : ''),
            isSaved
              ? t(zh, 'Saved to KB', '已沉淀到知识库')
              : isSaving
              ? t(zh, 'Saving…', '保存中…')
              : t(zh, 'Save to KB', '沉淀为规则')
          );
          saveBtn.type = 'button';
          saveBtn.disabled = isSaving || isSaved;
          if (itemId) {
            saveBtn.setAttribute('data-cal-save-kb', itemId);
            saveBtn.setAttribute('data-testid', 'hq-cal-save-kb-' + itemId);
          }
          saveBtn.onclick = function () {
            if (saveBtn.disabled) return;
            opts.onSaveToKB(item);
          };
          var fbActions = makeEl(doc, 'div', 'hq-cal-fb-actions');
          fbActions.appendChild(saveBtn);
          card.appendChild(fbActions);
        }
        fbList.appendChild(card);
      });
      fbSec.appendChild(fbList);
    }
    root.appendChild(fbSec);
    return root;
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
    splitKnowledgeReading: splitKnowledgeReading,
    defaultKnowledgeReason: defaultKnowledgeReason,
    buildHQStructuredPrompt: buildHQStructuredPrompt,
    applyComposerPrefill: applyComposerPrefill,
    boardRefreshPrompt: boardRefreshPrompt,
    boardDecisionReplyPrompt: boardDecisionReplyPrompt,
    boardDecisionAcceptPrompt: boardDecisionAcceptPrompt,
    knowledgeRefinePrompt: knowledgeRefinePrompt,
    knowledgeWriteUpPrompt: knowledgeWriteUpPrompt,
    sortKnowledgeEntries: sortKnowledgeEntries,
    proposalCategoryLabel: proposalCategoryLabel,
    canAlwaysAllowProposal: canAlwaysAllowProposal,
    renderProposalsTray: renderProposalsTray,
    calibrationCategoryLabel: calibrationCategoryLabel,
    renderCalibrationPanel: renderCalibrationPanel,
    renderBoardView: renderBoardView,
    renderKnowledgeIndex: renderKnowledgeIndex,
    renderKnowledgeDetail: renderKnowledgeDetail,
    createKnowledgeWorkspace: createKnowledgeWorkspace,
    renderKnowledgeWorkspace: renderKnowledgeWorkspace,
    renderEventsView: renderEventsView,
  };
});
