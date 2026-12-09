export interface KnowledgeReadingSections {lead: string; body: string; history: string}

export interface KnowledgeStructuredReading {
  takeaways: string[];
  lead: string;
  body: string;
  history: string;
  historyCount: number;
}

const REF_LINK_RE = /^ {0,3}\[[^\]\r\n]+\]:/m;
const FENCE_OPEN_RE = /^ {0,3}(`{3,}|~{3,})/;
const FENCE_CLOSE_RE = /^ {0,3}(`{3,}|~{3,})[ \t]*\r?\n?$/;
const HEADING_RE = /^ {0,3}(#{1,6})[ \t]+([^\r\n]+)/;
const HISTORY_HEADING_RE = /^(?:历史记录|历史|证据与历史|证据|出处|History(?:[ \t]+(?:records?|notes?))?|Evidence(?:[ \t]+(?:&|and)[ \t]+history)?|Sources?)(?:[ \t]*(?:\([^)]*\)|（[^）]*）|[:：].*))?$/i;
const TAKEAWAY_HEADING_RE = /^(?:核心规则|核心要点|通用判据|规则|Core[ \t]+rules?|Rules?|Takeaways?|Summary|TL;DR)(?:[ \t]*(?:\([^)]*\)|（[^）]*）|[:：].*))?$/i;
const TAKEAWAY_LINE_RE = /^(?:(?:[-*•>][ \t]+)?(?:\*\*|__)?(?:新增通用判据|通用判据|核心规则|结论|规则)(?:\*\*|__)?[ \t]*：|(?:[-*•>][ \t]+)?(?:\*\*|__)?(?:Rules?|Takeaways?|Summary|TL;DR)(?:\*\*|__)?[ \t]*:)/i;
const PROVENANCE_LINE_RE = /^(?:(?:[-*•>][ \t]+)?(?:\*\*|__)?(?:出处|来源)(?:\*\*|__)?[ \t]*：|(?:[-*•>][ \t]+)?(?:\*\*|__)?(?:Evidence|Sources?)(?:\*\*|__)?[ \t]*:)/i;
const DATED_ADDENDUM_RE = /^(?:[-*•>][ \t]+)?(?:\*\*|__)?\d{4}-\d{2}-\d{2}(?:\*\*|__)?(?:[ \t]+(?:新增|补充|更新|修复|记录|复发|背景|事件|incident|update|added|note)|[，,：:])/i;

interface TopBlock {
  start: number;
  end: number;
  text: string;
  isFence: boolean;
}

function splitTopLevelBlocks(src: string): TopBlock[] {
  if (!src) return [];
  const lines = src.match(/[^\n]*\n|[^\n]+$/g) ?? [];
  const blocks: TopBlock[] = [];
  let blockStart = 0;
  let blockIsFence = false;
  let fence: {char: string; length: number} | null = null;
  let hasContent = false;
  let offset = 0;
  for (const line of lines) {
    const nextOffset = offset + line.length;
    const isBlank = !line.trim();
    if (fence) {
      const close = FENCE_CLOSE_RE.exec(line);
      if (close && close[1][0] === fence.char && close[1].length >= fence.length) fence = null;
      hasContent = true;
    } else {
      const open = FENCE_OPEN_RE.exec(line);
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

function headingLevelOf(trimmed: string): number {
  const firstLine = trimmed.split('\n')[0] ?? '';
  const m = HEADING_RE.exec(firstLine);
  return m ? m[1].length : 0;
}

function takeawayHeadingLevelOf(trimmed: string): number {
  const firstLine = trimmed.split('\n')[0] ?? '';
  const m = HEADING_RE.exec(firstLine);
  if (!m) return 0;
  const title = m[2].replace(/[ \t]+#+[ \t]*$/, '').trim();
  return TAKEAWAY_HEADING_RE.test(title) ? m[1].length : 0;
}

function isTakeawayParagraph(trimmed: string): boolean {
  const firstLine = (trimmed.split('\n')[0] ?? '').trim();
  return TAKEAWAY_LINE_RE.test(firstLine);
}

function isListOrTakeawayBlock(trimmed: string): boolean {
  const firstLine = (trimmed.split('\n')[0] ?? '').trim();
  return /^(?:[-*•][ \t]+|\d+[.)][ \t]+)/.test(firstLine) || isTakeawayParagraph(trimmed);
}

function isTrailingHistoryBlock(trimmed: string): boolean {
  const firstLine = (trimmed.split('\n')[0] ?? '').trim();
  return PROVENANCE_LINE_RE.test(firstLine) || DATED_ADDENDUM_RE.test(firstLine);
}

function countHistorySegments(history: string): number {
  const trimmed = history.trim();
  if (!trimmed) return 0;
  const blocks = splitTopLevelBlocks(trimmed).filter(b => {
    const t = b.text.trim();
    if (!t) return false;
    if (!t.includes('\n') && headingLevelOf(t) > 0) return false;
    return true;
  });
  if (blocks.length > 1) return blocks.length;
  const lines = trimmed.split('\n').map(l => l.trim()).filter(l => l && headingLevelOf(l) === 0);
  return Math.max(1, lines.length);
}

function splitHistorySection(source: string): {aborted: boolean; current: string; history: string} {
  let historyAt = source.length;
  let historyLevel = 0;
  let offset = 0;
  let fence: {char: string; length: number} | null = null;
  for (const line of source.match(/[^\n]*\n|[^\n]+$/g) ?? []) {
    if (fence) {
      const close = FENCE_CLOSE_RE.exec(line);
      if (close && close[1][0] === fence.char && close[1].length >= fence.length) fence = null;
    } else {
      const open = FENCE_OPEN_RE.exec(line);
      if (open) fence = {char: open[1][0], length: open[1].length};
      else {
        const heading = HEADING_RE.exec(line);
        if (heading && historyLevel && heading[1].length <= historyLevel) {
          // Three ordered slices cannot fold a middle section while leaving later
          // peer/current sections open. Keep the whole body readable in that case.
          return {aborted: true, current: source, history: ''};
        }
        const title = heading?.[2].replace(/[ \t]+#+[ \t]*$/, '').trim();
        if (!historyLevel && heading && title && HISTORY_HEADING_RE.test(title)) {
          historyAt = offset;
          historyLevel = heading[1].length;
        }
      }
    }
    offset += line.length;
  }
  return {aborted: false, current: source.slice(0, historyAt), history: source.slice(historyAt)};
}

function splitLeadAndBody(current: string): {lead: string; body: string} {
  const first = /\S/.exec(current);
  if (!first) return {lead: '', body: current};
  const lineStart = current.lastIndexOf('\n', first.index - 1) + 1;
  const indent = current.slice(lineStart, first.index);
  const content = current.slice(first.index);
  if (indent.includes('\t') || indent.length >= 4 || /^(?:#{1,6}\s|>|[-*+]\s|\d+[.)]\s|`{3,}|~{3,}|<|\||!\[|([-*_=])\1{2,})/.test(content)) {
    return {lead: '', body: current};
  }
  const blank = /\r?\n[ \t]*\r?\n/.exec(content);
  const end = blank ? first.index + blank.index + blank[0].length : current.length;
  return {lead: current.slice(0, end), body: current.slice(end)};
}

/** Ordered, exact source slices for presentation, never a generated summary. */
export function knowledgeReading(source = ''): KnowledgeReadingSections {
  // References and comments can span presentation boundaries. Preserve the original
  // Markdown scope instead of exposing a comment fragment or breaking a link.
  if (REF_LINK_RE.test(source) || source.includes('<!--')) return {lead: '', body: source, history: ''};
  const h = splitHistorySection(source);
  if (h.aborted) return {lead: '', body: source, history: ''};
  const {lead, body} = splitLeadAndBody(h.current);
  return {lead, body, history: h.history};
}

/**
 * Structured, exact-slice reading splitter for human-friendly KB display.
 * Extracts explicit takeaway/rule sections and folds trailing provenance or dated
 * incident logs without rewriting or dropping any source characters.
 */
export function knowledgeReadingStructured(source = ''): KnowledgeStructuredReading {
  if (!source) return {takeaways: [], lead: '', body: '', history: '', historyCount: 0};
  if (REF_LINK_RE.test(source) || source.includes('<!--')) {
    return {takeaways: [], lead: '', body: source, history: '', historyCount: 0};
  }
  const h = splitHistorySection(source);
  if (h.aborted) {
    return {takeaways: [], lead: '', body: source, history: '', historyCount: 0};
  }
  let current = h.current;
  let history = h.history;
  if (!history) {
    const allBlocks = splitTopLevelBlocks(source);
    let tailStart = allBlocks.length;
    while (tailStart > 1) {
      const cand = allBlocks[tailStart - 1];
      const candTrim = cand.text.trim();
      if (!cand.isFence && candTrim && !isTakeawayParagraph(candTrim) && isTrailingHistoryBlock(candTrim)) {
        tailStart -= 1;
      } else {
        break;
      }
    }
    if (tailStart < allBlocks.length) {
      const cut = allBlocks[tailStart].start;
      current = source.slice(0, cut);
      history = source.slice(cut);
    } else if (allBlocks.length > 0 && !allBlocks[allBlocks.length - 1].isFence) {
      const lastB = allBlocks[allBlocks.length - 1];
      const bLines = lastB.text.match(/[^\n]*\n|[^\n]+$/g) ?? [];
      let cutLine = bLines.length;
      while (cutLine > 0) {
        const lt = bLines[cutLine - 1].trim();
        if (!lt) { cutLine -= 1; continue; }
        if (PROVENANCE_LINE_RE.test(lt)) cutLine -= 1;
        else break;
      }
      const hasBefore = allBlocks.length > 1 || bLines.slice(0, cutLine).some(l => !!l.trim());
      const hasAfter = bLines.slice(cutLine).some(l => !!l.trim());
      if (cutLine < bLines.length && hasBefore && hasAfter) {
        const prefixLen = bLines.slice(0, cutLine).reduce((n, l) => n + l.length, 0);
        const cutPos = lastB.start + prefixLen;
        current = source.slice(0, cutPos);
        history = source.slice(cutPos);
      }
    }
  }

  const curBlocks = splitTopLevelBlocks(current);
  const ranges: Array<[number, number]> = [];
  for (let bi = 0; bi < curBlocks.length; ) {
    const blk = curBlocks[bi];
    const bTrim = blk.text.trim();
    const tLvl = !blk.isFence ? takeawayHeadingLevelOf(bTrim) : 0;
    if (tLvl > 0) {
      let endPos = blk.end;
      let hasBodyAfterHeading = bTrim.includes('\n');
      let bj = bi + 1;
      while (bj < curBlocks.length) {
        const nxt = curBlocks[bj];
        const nTrim = nxt.text.trim();
        const nLvl = !nxt.isFence ? headingLevelOf(nTrim) : 0;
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

  if (ranges.length > 0) {
    const rem: string[] = [];
    const takeaways: string[] = [];
    let cursor = 0;
    for (const [start, end] of ranges) {
      if (cursor < start) rem.push(current.slice(cursor, start));
      takeaways.push(current.slice(start, end).trim());
      cursor = end;
    }
    if (cursor < current.length) rem.push(current.slice(cursor));
    const remainingBody = rem.join('');
    const hasOtherProse = !!remainingBody.trim();
    const hasHistory = !!history.trim();
    if ((hasOtherProse && (current.length > 240 || curBlocks.length >= 2)) || (!hasOtherProse && hasHistory)) {
      return {
        takeaways,
        lead: '',
        body: remainingBody,
        history,
        historyCount: countHistorySegments(history),
      };
    }
  }

  const {lead, body} = splitLeadAndBody(current);
  return {
    takeaways: [],
    lead,
    body,
    history,
    historyCount: countHistorySegments(history),
  };
}
