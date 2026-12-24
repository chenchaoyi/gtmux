// Markdown — renders the markdown.ts block/inline tree as React Native views.
// Callers pass colors for the actual reading surface, including App Appearance.

import React from 'react';
import {
  Linking,
  ScrollView,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
} from 'react-native';
import { Block, Inline, parseBlocks, parseInline } from './markdown';
import { CodeBlock } from './CodeBlock';
import { darkCodeBackground } from './codeReading';
import { DisclosureChevron } from './DisclosureChevron';
import { CopyableText, CopyFeedbackContext } from './CopyableText';
import { RangeSourceContext, nativeRangeAvailable } from './RangeText';
import { documentReference } from '../documents/references';
import {
  parseLocalhostPreviewURL,
  splitTextWithLocalhostURLs,
} from '../preview/localhostUrl';
import { Lang } from '../i18n';

export interface MdColors {
  text: string; // body text
  dim: string; // blockquote / hr / muted
  code: string; // inline + block code text
  codeBg: string; // code background
  border: string; // code block / blockquote border
  link: string; // links
}

interface Props {
  lang?: Lang;
  openFile?: (reference: string) => void;
  openPreview?: (url: string) => void;
  onOpenPane?: (paneId: string) => void;
  livePaneIds?: ReadonlySet<string>;
  source: string;
  colors: MdColors;
  fontSize?: number;
  selectable?: boolean; // long-press to select + Copy (per block; chat uses this)
  // Native RN selection tint; the iOS TextKit renderer uses system selection colors.
  selectionColor?: string;
  // Optional font family for PROSE blocks (headings/paragraphs/lists/quotes/tables);
  // chat passes the terminal's font so the two surfaces match. Code stays monospace.
  fontFamily?: string;
  // foldRows — each stacked table row is a COLLAPSIBLE card, closed by default.
  //
  // For a table whose cells are paragraphs rather than values. The situation board's
  // pane table is the case: one pane's `状态` cell alone runs to several screens, so
  // thirteen panes stacked open is a document nobody scrolls to the end of, and the
  // pane you came for is somewhere inside it. Closed, the section is thirteen rows you
  // can scan.
  //
  // Opt-in, because it is wrong for the other callers: a chat reply's table is small
  // and part of a sentence, and folding it would hide the answer.
  foldRows?: boolean;
  // clampProse — a paragraph past `PROSE_CLAMP_CHARS` renders as its first few lines with
  // a tap to open it. For a surface whose author is a machine: HQ writes the situation
  // board, and one cell there was measured at ~1,180 characters — a single semicolon-joined
  // investigation log — which arrives as a wall nobody can read (user report, 2026-09-08).
  // The reader cannot fix the writing, but it must not hand the whole wall over at once.
  clampProse?: boolean;
  // calmEmphasis — for prose written with heavy emphasis. The situation board carries
  // roughly one **bold** span per line, at the same weight as a heading, which left its
  // 31 headings with no authority and the page reading as one wall. Under this flag bold
  // drops to 600 and headings gain size and air, so the hierarchy comes from the heading
  // rather than from everything else being loud. Chat does not use it — an agent's reply
  // emphasises a few words, and there 700 is right.
  calmEmphasis?: boolean;
}

// Inline code's size in calm prose, as a share of the text around it (see 'code' below).
const CODE_IN_PROSE = 0.85;

function renderSpans(
  nodes: Inline[],
  c: MdColors,
  fs: number,
  calm = false,
  openFile?: (reference: string) => void,
  depth = 0,
  inLink = false,
  openPreview?: (url: string) => void,
): React.ReactNode[] {
  const nested = (text: string, linkLabel = inLink): React.ReactNode => {
    if (depth >= 12) return text;
    const spans = parseInline(text, { allowAutolinks: !linkLabel });
    const mayContainBareLocal = !linkLabel && Boolean(openPreview) && /http:\/\//i.test(text);
    return !mayContainBareLocal && spans.every(span => span.t === 'text')
      ? text
      : renderSpans(spans, c, fs, calm, openFile, depth + 1, linkLabel, openPreview);
  };
  return nodes.map((n, i) => {
    switch (n.t) {
      case 'b':
        return (
          <Text key={i} style={calm ? styles.boldCalm : styles.bold}>
            {nested(n.s)}
          </Text>
        );
      case 'i':
        return (
          <Text key={i} style={styles.italic}>
            {nested(n.s)}
          </Text>
        );
      case 'code': {
        const local = !inLink && openPreview ? parseLocalhostPreviewURL(n.s) : null;
        if (local && openPreview) {
          const codeStyle = calm
            ? [
                styles.codeCalm,
                {
                  color: c.link,
                  textDecorationLine: 'underline' as const,
                  fontSize: Math.round(fs * CODE_IN_PROSE * 2) / 2,
                },
              ]
            : [
                styles.codeInline,
                {
                  color: c.link,
                  backgroundColor: c.codeBg,
                  textDecorationLine: 'underline' as const,
                  fontSize: fs - 1,
                },
              ];
          return (
            <Text
              key={i}
              style={codeStyle}
              accessibilityRole="link"
              accessibilityHint={local.hostPort}
              onPress={() => openPreview(local.url)}
            >
              {calm ? '' : ' '}
              {'▸ '}
              {n.s}
              {calm ? '' : ' '}
            </Text>
          );
        }
        // The chip (background + the spaces that fake its padding, since iOS ignores
        // padding on a nested <Text>) is right on the chat's dark surface, where a code
        // span is rare and wants to stand out.
        //
        // On a page of PROSE it is wrong twice over: a board line carries several spans,
        // so a light page fills with white highlighter marks — and when a span lands at a
        // line break, its leading padding-space keeps the background and renders as an
        // empty white rectangle floating at the end of the previous line. Under calm, the
        // monospace face alone says "this is a literal token".
        //
        // At 85% of the prose: Menlo's letters are wider and taller than the system face's,
        // so at nearly the same size a token looked set in a larger, different font
        // (the user's markup of a knowledge entry, 2026-10-07). 85% is where their
        // lowercase heights meet, the ratio GitHub uses for inline code.
        if (calm) {
          return (
            <Text
              key={i}
              style={[
                styles.codeCalm,
                {
                  color: c.code,
                  fontSize: Math.round(fs * CODE_IN_PROSE * 2) / 2,
                },
              ]}
            >
              {n.s}
            </Text>
          );
        }
        return (
          <Text
            key={i}
            style={[
              styles.codeInline,
              { color: c.code, backgroundColor: c.codeBg, fontSize: fs - 1 },
            ]}
          >
            {' '}
            {n.s}{' '}
          </Text>
        );
      }
      case 'del':
        return (
          <Text key={i} style={styles.del}>
            {nested(n.s)}
          </Text>
        );
      case 'br':
        // A real newline inside the Text: what the author asked for, and never the tag.
        return <Text key={i}>{'\n'}</Text>;
      case 'link': {
        if (inLink) return <Text key={i}>{nested(n.s, true)}</Text>;
        const file = documentReference(n.href);
        if (file)
          return (
            <Text
              key={i}
              style={{ color: c.link, textDecorationLine: 'underline' }}
              accessibilityRole={openFile ? 'link' : undefined}
              accessibilityHint={file.path || undefined}
              onPress={openFile ? () => openFile(file.reference) : undefined}
            >
              {'▤ '}
              {nested(n.s, true)}
              {!openFile && file.path ? ` (${file.path})` : ''}
            </Text>
          );
        const local = parseLocalhostPreviewURL(n.href);
        if (local) {
          if (!openPreview) {
            return (
              <Text key={i} style={{ color: c.dim }}>
                {nested(n.s, true)}
              </Text>
            );
          }
          return (
            <Text
              key={i}
              style={{ color: c.link, textDecorationLine: 'underline' }}
              accessibilityRole="link"
              accessibilityHint={local.hostPort}
              onPress={() => openPreview(local.url)}
            >
              {'▸ '}
              {nested(n.s, true)}
            </Text>
          );
        }
        if (!/^(https?:\/\/|mailto:)/i.test(n.href))
          return <Text key={i}>{nested(n.s, true)}</Text>;
        return (
          <Text
            key={i}
            style={{ color: c.link, textDecorationLine: 'underline' }}
            accessibilityRole="link"
            onPress={() => Linking.openURL(n.href).catch(() => {})}
          >
            {nested(n.s, true)}
          </Text>
        );
      }
      default: {
        if (!inLink && openPreview) {
          const parts = splitTextWithLocalhostURLs(n.s);
          if (parts.some(p => p.t === 'preview')) {
            return (
              <Text key={i}>
                {parts.map((part, idx) =>
                  part.t === 'preview' ? (
                    <Text
                      key={idx}
                      style={{ color: c.link, textDecorationLine: 'underline' }}
                      accessibilityRole="link"
                      accessibilityHint={part.target.hostPort}
                      onPress={() => openPreview(part.target.url)}
                    >
                      {'▸ '}
                      {part.raw}
                    </Text>
                  ) : (
                    <Text key={idx}>{part.s}</Text>
                  ),
                )}
              </Text>
            );
          }
        }
        return <Text key={i}>{n.s}</Text>;
      }
    }
  });
}

const HEADING_SIZE: Record<number, number> = {
  1: 6,
  2: 4,
  3: 2,
  4: 1,
  5: 0,
  6: 0,
};
// Calm headings get MORE size, not less weight: the hierarchy has to be restored
// from the heading's side, since the body's emphasis is what drowned it.
const HEADING_SIZE_CALM: Record<number, number> = {
  1: 8,
  2: 6,
  3: 4,
  4: 2,
  5: 1,
  6: 0,
};

function tableWidths(header: Inline[][], rows: Inline[][][], fs: number) {
  const widths = header.map(() => 92);
  const include = (row: Inline[][]) => row.forEach((cell, i) => {
    let width = 20;
    for (const span of cell) {
      for (const char of span.s) {
        width += char.charCodeAt(0) < 128 ? fs * 0.6 : fs;
        if (width >= 240) break;
      }
      if (width >= 240) break;
    }
    widths[i] = Math.max(widths[i] ?? 92, Math.min(240, Math.ceil(width)));
  });
  include(header);
  rows.forEach(include);
  return widths;
}

function TableRow({
  widths,
  cells,
  align,
  c,
  fs,
  header,
  sel,
  sc,
  ff,
  calm,
  lang,
  openFile,
  openPreview,
}: {
  widths: number[];
  cells: Inline[][];
  align: import('./markdown').Align[];
  c: MdColors;
  fs: number;
  header?: boolean;
  sel?: boolean;
  sc?: string;
  ff?: string;
  calm?: boolean;
  lang?: Lang;
  openFile?: (reference: string) => void;
  openPreview?: (url: string) => void;
}) {
  return (
    <View style={styles.tr}>
      {cells.map((cell, i) => (
        <View
          key={i}
          style={[
            styles.td,
            {
              width: widths[i],
              borderColor: c.border,
              backgroundColor: header ? c.codeBg : 'transparent',
            },
          ]}
        >
          <CopyableText
            lang={lang}
            selectable={sel}
            selectionColor={sc}
            style={{
              color: c.text,
              fontFamily: ff,
              fontSize: fs - 0.5,
              lineHeight: (fs - 0.5) * 1.4,
              fontWeight: header ? '700' : '400',
              textAlign: align[i] ?? 'left',
            }}
          >
            {renderSpans(cell, c, fs, calm, openFile, 0, false, openPreview)}
          </CopyableText>
        </View>
      ))}
    </View>
  );
}

/** One table row, re-shaped for a narrow screen. */
/**
 * How long a paragraph may run before it is folded. Roughly a phone screen of Chinese
 * text: enough that ordinary prose is never touched, short enough that a machine-written
 * ledger is.
 */
export const PROSE_CLAMP_CHARS = 220;

/** Lines shown while a long paragraph is folded. */
const PROSE_CLAMP_LINES = 4;

function Paragraph({
  b,
  c,
  fs,
  sel,
  sc,
  ff,
  calm,
  clamp,
  lang = 'en',
  openFile,
  openPreview,
}: {
  b: Extract<Block, { t: 'p' }>;
  c: MdColors;
  fs: number;
  sel?: boolean;
  sc?: string;
  ff?: string;
  calm?: boolean;
  clamp?: boolean;
  lang?: Lang;
  openFile?: (reference: string) => void;
  openPreview?: (url: string) => void;
}) {
  const long = clamp === true && plainLength(b.spans) > PROSE_CLAMP_CHARS;
  const [open, setOpen] = React.useState(false);
  const body = (
    <CopyableText
      lang={lang}
      selectable={sel}
      selectionColor={sc}
      numberOfLines={long && !open ? PROSE_CLAMP_LINES : undefined}
      style={[
        styles.block,
        { color: c.text, fontFamily: ff, fontSize: fs, lineHeight: fs * 1.45 },
      ]}
    >
      {renderSpans(b.spans, c, fs, calm, openFile, 0, false, openPreview)}
    </CopyableText>
  );
  if (!long) return body;
  return (
    <View>
      {body}
      <TouchableOpacity
        testID="md-prose-toggle"
        accessibilityRole="button"
        accessibilityState={{ expanded: open }}
        accessibilityLabel={
          lang === 'zh'
            ? open
              ? '收起全文'
              : '展开全文'
            : open
            ? 'Show less'
            : 'Show full text'
        }
        onPress={() => setOpen(o => !o)}
        activeOpacity={0.6}
        style={[styles.proseToggle, { borderColor: c.border }]}
      >
        <Text style={[styles.proseToggleText, { color: c.link }]}>
          {lang === 'zh'
            ? open
              ? '收起'
              : '展开全文'
            : open
            ? 'Show less'
            : 'Show full text'}
        </Text>
        <DisclosureChevron open={open} color={c.link} prose />
      </TouchableOpacity>
    </View>
  );
}

/** The visible length of a run of spans — what a reader actually faces. */
export function plainLength(spans: Inline[]): number {
  return spans.reduce((n, x) => n + x.s.length, 0);
}

export interface StackedRow {
  /** The row's first cell — what the row IS (the board puts the pane id here). */
  head: Inline[];
  /** The remaining cells, each paired with its column heading. Empty cells are dropped. */
  fields: { label: string; value: Inline[] }[];
}

/**
 * stackRows turns a wide table into one block per row.
 *
 * A phone is ~390pt wide. The situation board's table has seven columns, so horizontally
 * it renders about three and a half of them and cuts the fourth mid-word — which does not
 * read as "scroll me", it reads as broken. Stacked, every value is visible and labelled,
 * and nothing has to be dragged.
 *
 * Empty cells are dropped rather than rendered as blank rows: half the board's cells are
 * `—` or empty, and a label with nothing after it is noise.
 */
export function stackRows(
  header: Inline[][],
  rows: Inline[][][],
): StackedRow[] {
  const labels = header.map(cells =>
    cells
      .map(n => n.s)
      .join('')
      .trim(),
  );
  return rows.map(row => ({
    head: row[0] ?? [],
    fields: row
      .slice(1)
      .map((value, i) => ({ label: labels[i + 1] ?? '', value }))
      .filter(f => {
        const text = f.value
          .map(n => n.s)
          .join('')
          .trim();
        return text !== '' && text !== '—' && text !== '-';
      }),
  }));
}

/**
 * Generic first-field context for a closed row. The board reader prefers an explicit
 * location column when present, regardless of column order; unknown tables use this
 * fallback instead of inferring a location from free text.
 */
export function rowSubtitle(r: StackedRow): string {
  const f = r.fields[0];
  if (!f) return '';
  return f.value
    .map(n => n.s)
    .join('')
    .trim();
}

/** Known board columns only; unknown headings retain the author's words. */
function fieldKind(label: string): string {
  const aliases: Record<string, string> = {
    loc: 'location',
    location: 'location',
    位置: 'location',
    doing: 'task',
    task: 'task',
    在做什么: 'task',
    任务: 'task',
    谁派的: 'origin',
    'dispatched by': 'origin',
    来源: 'origin',
    priority: 'priority',
    优先级: 'priority',
    status: 'status',
    状态: 'status',
    等你定: 'decision',
    'your call': 'decision',
    教训: 'lessons',
    lessons: 'lessons',
  };
  return aliases[label.trim().toLowerCase()] ?? '';
}

function fieldLabel(label: string, lang: Lang): string {
  const labels: Record<string, [string, string]> = {
    location: ['Location', '位置'],
    task: ['Task', '任务'],
    origin: ['Requested by', '来源'],
    priority: ['Priority', '优先级'],
    status: ['Status', '状态'],
    decision: ['Your decision', '待你确认'],
    lessons: ['Lessons', '经验'],
  };
  const pair = labels[fieldKind(label)];
  return pair ? pair[lang === 'zh' ? 1 : 0] : label;
}

function StackedTable({
  b,
  c,
  fs,
  sel,
  sc,
  ff,
  calm,
  fold,
  lang = 'en',
  openFile,
  openPreview,
  onOpenPane,
  livePaneIds,
}: {
  b: Extract<Block, { t: 'table' }>;
  c: MdColors;
  fs: number;
  sel?: boolean;
  sc?: string;
  ff?: string;
  calm?: boolean;
  fold?: boolean;
  lang?: Lang;
  openFile?: (reference: string) => void;
  openPreview?: (url: string) => void;
  onOpenPane?: (paneId: string) => void;
  livePaneIds?: ReadonlySet<string>;
}) {
  const rows = stackRows(b.header, b.rows);
  // Keys identify rows, not positions: inserting a new pane during a poll must not
  // move the reader's open state onto a different pane.
  const seen = new Map<string, number>();
  const keys = rows.map(r => {
    const id = r.head.map(n => n.s).join('');
    const occurrence = seen.get(id) ?? 0;
    seen.set(id, occurrence + 1);
    return JSON.stringify([id, occurrence]);
  });
  const [open, setOpen] = React.useState<Set<string>>(new Set());
  const toggle = (key: string) =>
    setOpen(prev => {
      const next = new Set(prev);
      next.has(key) ? next.delete(key) : next.add(key);
      return next;
    });

  return (
    <View style={styles.block}>
      {rows.map((r, i) => {
        const shut = fold && !open.has(keys[i]);
        const identity = r.head
          .map(n => n.s)
          .join('')
          .trim();
        const task = r.fields.find(f => fieldKind(f.label) === 'task');
        const summary = task?.value
          .map(n => n.s)
          .join('')
          .trim();
        const location = r.fields.find(f => fieldKind(f.label) === 'location');
        const subtitle = location
          ? location.value
              .map(n => n.s)
              .join('')
              .trim()
          : rowSubtitle(r);
        return (
          <View
            key={keys[i]}
            style={
              shut
                ? [styles.stackShut, { borderBottomColor: c.border }]
                : [
                    styles.stackRow,
                    { borderColor: c.border, backgroundColor: c.codeBg },
                  ]
            }
          >
            {fold ? (
              <TouchableOpacity
                testID={`md-stack-row-${i}`}
                accessibilityRole="button"
                accessibilityState={{ expanded: !shut }}
                accessibilityLabel={[summary, identity, subtitle]
                  .filter(Boolean)
                  .join(', ')}
                activeOpacity={0.6}
                onPress={() => toggle(keys[i])}
                style={styles.stackHead}
              >
                <View style={styles.stackIdentity}>
                  <Text
                    numberOfLines={2}
                    style={{
                      color: c.text,
                      fontSize: fs,
                      fontWeight: '600',
                      lineHeight: fs * 1.4,
                    }}
                  >
                    {summary || renderSpans(r.head, c, fs, calm, openFile, 0, false, openPreview)}
                  </Text>
                  {(summary || subtitle) && (
                    <Text
                      numberOfLines={2}
                      style={[
                        styles.stackSub,
                        {
                          color: c.dim,
                          fontSize: fs - 1,
                          lineHeight: fs * 1.4,
                        },
                      ]}
                    >
                      {[
                        summary ? identity : '',
                        subtitle !== summary ? subtitle : '',
                      ]
                        .filter(Boolean)
                        .join(' · ')}
                    </Text>
                  )}
                </View>
                <DisclosureChevron open={!shut} color={c.dim} />
              </TouchableOpacity>
            ) : (
              <CopyableText
                lang={lang}
                selectable={sel}
                selectionColor={sc}
                style={{
                  color: c.text,
                  fontFamily: ff,
                  fontSize: fs,
                  fontWeight: '600',
                  lineHeight: fs * 1.4,
                  marginBottom: 3,
                }}
              >
                {renderSpans(r.head, c, fs, calm, openFile, 0, false, openPreview)}
              </CopyableText>
            )}
            {!shut &&
              r.fields.map((f, j) => (
                <View
                  key={j}
                  style={fold ? styles.stackFieldVertical : styles.stackField}
                >
                  <Text
                    style={[
                      fold ? styles.stackLabelVertical : styles.stackLabel,
                      { color: c.dim, fontSize: fs - 1, lineHeight: fs * 1.4 },
                    ]}
                  >
                    {fold ? fieldLabel(f.label, lang) : f.label}
                  </Text>
                  {fold ? (
                    <Paragraph
                      b={{ t: 'p', spans: f.value }}
                      c={c}
                      fs={fs}
                      sel={sel}
                      sc={sc}
                      ff={ff}
                      calm={calm}
                      clamp
                      lang={lang}
                      openFile={openFile}
                      openPreview={openPreview}
                    />
                  ) : (
                    <CopyableText
                      lang={lang}
                      selectable={sel}
                      selectionColor={sc}
                      style={{
                        flex: 1,
                        color: c.text,
                        fontFamily: ff,
                        fontSize: fs - 1,
                        lineHeight: (fs - 1) * 1.4,
                      }}
                    >
                      {renderSpans(f.value, c, fs - 1, calm, openFile, 0, false, openPreview)}
                    </CopyableText>
                  )}
                </View>
              ))}
            {!shut && onOpenPane && livePaneIds && (() => {
              if (r.head.some(n => n.t === 'del')) return null;
              const m = /^`?(%\d+)`?$/.exec(identity);
              const pid = m ? m[1] : null;
              if (!pid || !livePaneIds.has(pid)) return null;
              return (
                <TouchableOpacity
                  testID={`md-stack-open-${pid}`}
                  accessibilityRole="button"
                  accessibilityLabel={lang === 'zh' ? `打开窗格 ${pid}` : `Open pane ${pid}`}
                  activeOpacity={0.6}
                  hitSlop={{ top: 4, bottom: 4, left: 4, right: 4 }}
                  onPress={() => onOpenPane(pid)}
                  style={[styles.stackOpenPane, { borderColor: c.border }]}
                >
                  <Text style={[styles.stackOpenPaneText, { color: c.link }]}>
                    {lang === 'zh' ? `打开 ${pid} ›` : `Open ${pid} ›`}
                  </Text>
                </TouchableOpacity>
              );
            })()}
          </View>
        );
      })}
    </View>
  );
}

function BlockView({
  b,
  c,
  fs,
  sel,
  sc,
  ff,
  calm,
  fold,
  clampProse,
  lang,
  openFile,
  openPreview,
  onOpenPane,
  livePaneIds,
}: {
  b: Block;
  c: MdColors;
  fs: number;
  sel?: boolean;
  sc?: string;
  ff?: string;
  calm?: boolean;
  fold?: boolean;
  clampProse?: boolean;
  lang?: Lang;
  openFile?: (reference: string) => void;
  openPreview?: (url: string) => void;
  onOpenPane?: (paneId: string) => void;
  livePaneIds?: ReadonlySet<string>;
}) {
  switch (b.t) {
    case 'h':
      return (
        <CopyableText
          lang={lang}
          selectable={sel}
          selectionColor={sc}
          style={[
            styles.block,
            {
              color: c.text,
              fontFamily: ff,
              fontSize:
                fs + ((calm ? HEADING_SIZE_CALM : HEADING_SIZE)[b.level] ?? 0),
              fontWeight: '700',
              lineHeight: (fs + 6) * 1.3,
              marginTop: calm ? 10 : 0,
            },
          ]}
        >
          {renderSpans(b.spans, c, fs, calm, openFile, 0, false, openPreview)}
        </CopyableText>
      );
    case 'p':
      return (
        <Paragraph
          b={b}
          c={c}
          fs={fs}
          sel={sel}
          sc={sc}
          ff={ff}
          calm={calm}
          clamp={clampProse}
          lang={lang}
          openFile={openFile}
          openPreview={openPreview}
        />
      );
    case 'code':
      return (
        <View style={styles.block}>
          <CodeBlock
            source={b.text}
            hint={b.lang}
            dark={darkCodeBackground(c.codeBg, c.text)}
            fontSize={Math.max(12, fs - 1)}
            lang={lang}
            selectable={sel}
            selectionColor={sc}
            initialFormatted={false}
          />
        </View>
      );
    case 'ul':
    case 'ol':
      return (
        <View style={styles.block}>
          {b.items.map((item, i) => (
            <View key={i} style={styles.li}>
              <Text
                style={[
                  styles.bullet,
                  {
                    color: c.dim,
                    fontFamily: ff,
                    fontSize: fs,
                    lineHeight: fs * 1.45,
                  },
                ]}
              >
                {b.t === 'ol' ? `${b.start + i}. ` : '• '}
              </Text>
              <CopyableText
                lang={lang}
                selectable={sel}
                selectionColor={sc}
                style={[
                  styles.liText,
                  {
                    color: c.text,
                    fontFamily: ff,
                    fontSize: fs,
                    lineHeight: fs * 1.45,
                  },
                ]}
              >
                {renderSpans(item, c, fs, calm, openFile, 0, false, openPreview)}
              </CopyableText>
            </View>
          ))}
        </View>
      );
    case 'quote':
      return (
        <View style={[styles.quote, { borderLeftColor: c.border }]}>
          <CopyableText
            lang={lang}
            selectable={sel}
            selectionColor={sc}
            style={{
              color: c.dim,
              fontFamily: ff,
              fontSize: fs,
              lineHeight: fs * 1.45,
              fontStyle: 'italic',
            }}
          >
            {renderSpans(b.spans, c, fs, calm, openFile, 0, false, openPreview)}
          </CopyableText>
        </View>
      );
    case 'table': {
      // Wide tables stack on a phone (see stackRows). A table narrow enough to fit still
      // renders as a table — a two-column key/value grid reads better as one.
      if (calm && b.header.length > 3) {
        return (
          <StackedTable
            b={b}
            c={c}
            fs={fs}
            sel={sel}
            sc={sc}
            ff={ff}
            calm={calm}
            fold={fold}
            lang={lang}
            openFile={openFile}
            openPreview={openPreview}
            onOpenPane={onOpenPane}
            livePaneIds={livePaneIds}
          />
        );
      }
      const widths = tableWidths(b.header, b.rows, fs);
      return (
        <ScrollView
          horizontal
          showsHorizontalScrollIndicator
          style={styles.block}
        >
          <View>
            <TableRow
              widths={widths}
              cells={b.header}
              align={b.align}
              c={c}
              fs={fs}
              header
              sel={sel}
              sc={sc}
              ff={ff}
              calm={calm}
              lang={lang}
              openFile={openFile}
              openPreview={openPreview}
            />
            {b.rows.map((row, i) => (
              <TableRow
                key={i}
                widths={widths}
                cells={row}
                align={b.align}
                c={c}
                fs={fs}
                sel={sel}
                sc={sc}
                ff={ff}
                calm={calm}
                lang={lang}
                openFile={openFile}
                openPreview={openPreview}
              />
            ))}
          </View>
        </ScrollView>
      );
    }
    case 'hr':
      return <View style={[styles.hr, { backgroundColor: c.border }]} />;
    default:
      return null;
  }
}

function sameColors(a: MdColors, b: MdColors): boolean {
  return (
    a === b ||
    (a.text === b.text &&
      a.dim === b.dim &&
      a.code === b.code &&
      a.codeBg === b.codeBg &&
      a.border === b.border &&
      a.link === b.link)
  );
}

function sameStringSet(a?: ReadonlySet<string>, b?: ReadonlySet<string>): boolean {
  if (a === b) return true;
  if (!a || !b || a.size !== b.size) return false;
  for (const item of a) {
    if (!b.has(item)) return false;
  }
  return true;
}

// Keep merged continuous-selection paragraph groups well below Metal's 16,384px
// max GPU texture dimension (~5,461pt at @3x) so a single non-scrollable UITextView
// never exhausts iOS backing-store memory.
export const MAX_MERGED_PARAGRAPH_CHARS = 2400;
const MAX_MERGED_PARAGRAPHS = 12;

function inlineTextLength(nodes: Inline[]): number {
  let len = 0;
  for (const n of nodes) {
    if ('s' in n && typeof n.s === 'string') len += n.s.length;
    else if ('label' in n && typeof n.label === 'string') len += n.label.length;
  }
  return len;
}

export function groupMarkdownBlocks(blocks: Block[], continuous: boolean): Block[][] {
  const groups: Block[][] = [];
  let currentGroupChars = 0;
  for (const block of blocks) {
    const blockChars = block.t === 'p' ? inlineTextLength(block.spans) : 0;
    const prev = groups.length ? groups[groups.length - 1] : null;
    if (
      continuous &&
      block.t === 'p' &&
      prev &&
      prev.every(b => b.t === 'p') &&
      prev.length < MAX_MERGED_PARAGRAPHS &&
      currentGroupChars + blockChars <= MAX_MERGED_PARAGRAPH_CHARS
    ) {
      prev.push(block);
      currentGroupChars += blockChars;
    } else {
      groups.push([block]);
      currentGroupChars = blockChars;
    }
  }
  return groups;
}

const MemoMarkdownBody = React.memo(
  function MarkdownBody({
    source,
    colors,
    fontSize = 14,
    selectable,
    selectionColor,
    fontFamily,
    calmEmphasis,
    foldRows,
    clampProse,
    lang,
    openFile,
    openPreview,
    onOpenPane,
    livePaneIds,
  }: Props) {
    const blocks = React.useMemo(() => parseBlocks(source), [source]);
    const feedback = React.useContext(CopyFeedbackContext);
    const continuous = Boolean(
      feedback && selectable && nativeRangeAvailable && !clampProse,
    );
    const groups = groupMarkdownBlocks(blocks, continuous);
    return (
      <RangeSourceContext.Provider value={source}>
        <View>
          {groups.map((group, i) =>
            continuous && group[0].t === 'p' ? (
              <CopyableText
                key={i}
                lang={lang}
                selectable={selectable}
                selectionColor={selectionColor}
                style={[
                  styles.block,
                  {
                    color: colors.text,
                    fontFamily,
                    fontSize,
                    lineHeight: fontSize * 1.45,
                  },
                ]}
              >
                {group.map((b, n) =>
                  b.t === 'p' ? (
                    <Text key={n}>
                      {n ? '\n\n' : ''}
                      {renderSpans(
                        b.spans,
                        colors,
                        fontSize,
                        calmEmphasis,
                        openFile,
                        0,
                        false,
                        openPreview,
                      )}
                    </Text>
                  ) : null,
                )}
              </CopyableText>
            ) : (
              <BlockView
                key={i}
                b={group[0]}
                c={colors}
                fs={fontSize}
                sel={selectable}
                sc={selectionColor}
                ff={fontFamily}
                calm={calmEmphasis}
                fold={foldRows}
                clampProse={clampProse}
                lang={lang}
                openFile={openFile}
                openPreview={openPreview}
                onOpenPane={onOpenPane}
                livePaneIds={livePaneIds}
              />
            ),
          )}
        </View>
      </RangeSourceContext.Provider>
    );
  },
  (prev, next) =>
    prev.source === next.source &&
    sameColors(prev.colors, next.colors) &&
    (prev.fontSize ?? 14) === (next.fontSize ?? 14) &&
    prev.selectable === next.selectable &&
    prev.selectionColor === next.selectionColor &&
    prev.fontFamily === next.fontFamily &&
    prev.calmEmphasis === next.calmEmphasis &&
    prev.foldRows === next.foldRows &&
    prev.clampProse === next.clampProse &&
    prev.lang === next.lang &&
    Boolean(prev.openFile) === Boolean(next.openFile) &&
    Boolean(prev.openPreview) === Boolean(next.openPreview) &&
    Boolean(prev.onOpenPane) === Boolean(next.onOpenPane) &&
    sameStringSet(prev.livePaneIds, next.livePaneIds),
);

export function MarkdownView(props: Props) {
  // Keep callback refs outside React.memo so client route switches (e.g. LAN <-> Tunnel)
  // always dispatch to the latest handler without re-parsing or re-rendering Markdown blocks.
  const openFileRef = React.useRef(props.openFile);
  openFileRef.current = props.openFile;
  const stableOpenFile = React.useCallback(
    (reference: string) => openFileRef.current?.(reference),
    [],
  );
  const openPreviewRef = React.useRef(props.openPreview);
  openPreviewRef.current = props.openPreview;
  const stableOpenPreview = React.useCallback(
    (url: string) => openPreviewRef.current?.(url),
    [],
  );
  const openPaneRef = React.useRef(props.onOpenPane);
  openPaneRef.current = props.onOpenPane;
  const stableOpenPane = React.useCallback(
    (paneId: string) => openPaneRef.current?.(paneId),
    [],
  );
  return (
    <MemoMarkdownBody
      {...props}
      openFile={props.openFile ? stableOpenFile : undefined}
      openPreview={props.openPreview ? stableOpenPreview : undefined}
      onOpenPane={props.onOpenPane ? stableOpenPane : undefined}
    />
  );
}

const styles = StyleSheet.create({
  proseToggle: {
    alignSelf: 'flex-start',
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    minHeight: 44,
    paddingHorizontal: 10,
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 7,
    marginBottom: 8,
  },
  proseToggleText: { fontSize: 12.5, fontWeight: '600' },
  block: { marginBottom: 8 },
  bold: { fontWeight: '700' },
  // Emphasis at the SAME weight as a heading erases the hierarchy. The situation
  // board carries ~1 bold span per line (634 across 654 lines when measured), so
  // there it is 600: still emphasis, no longer a shout.
  boldCalm: { fontWeight: '600' },
  italic: { fontStyle: 'italic' },
  del: { textDecorationLine: 'line-through' },
  codeInline: { fontFamily: 'Menlo', borderRadius: 3 },
  codeCalm: { fontFamily: 'Menlo' },
  li: { flexDirection: 'row', alignItems: 'flex-start' },
  bullet: { fontVariant: ['tabular-nums'] },
  liText: { flex: 1 },
  quote: { borderLeftWidth: 3, paddingLeft: 10, marginBottom: 8 },
  hr: { height: StyleSheet.hairlineWidth, marginVertical: 10 },
  // A CARD per row, not a rule beside it. One row of the situation board's table can run
  // a dozen lines, and a 2pt left rule with a 9pt gap gave the eye nothing to find the end
  // of a ship by: two entries read as one continuous wall. Same treatment the radar's rows
  // and the long-press sheet use, so a list looks like a list wherever it appears.
  stackRow: {
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 10,
    paddingHorizontal: 11,
    paddingVertical: 9,
    marginBottom: 10,
  },
  stackShut: {
    borderBottomWidth: StyleSheet.hairlineWidth,
    paddingVertical: 2,
  },
  stackHead: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    minHeight: 48,
    paddingVertical: 8,
  },
  stackIdentity: { flex: 1, minWidth: 0 },
  stackSub: { marginTop: 3 },
  stackFieldVertical: { marginTop: 10 },
  stackLabelVertical: { fontWeight: '500', marginBottom: 3 },
  stackField: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: 9,
    marginTop: 3,
  },
  stackLabel: { minWidth: 58, fontVariant: ['tabular-nums'] },
  stackOpenPane: {
    alignSelf: 'flex-start',
    marginTop: 10,
    minHeight: 36,
    paddingHorizontal: 10,
    paddingVertical: 6,
    borderRadius: 7,
    borderWidth: StyleSheet.hairlineWidth,
    justifyContent: 'center',
  },
  stackOpenPaneText: { fontSize: 12.5, fontWeight: '600' },
  tr: { flexDirection: 'row' },
  td: {
    borderWidth: StyleSheet.hairlineWidth,
    paddingHorizontal: 8,
    paddingVertical: 5,
    minWidth: 92,
    justifyContent: 'center',
  },
});
