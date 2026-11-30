import type {PaneReadProblem} from '../api/client';
import {useReadingPalette, readingColors} from './ReadingPalette';
import type {Palette} from './theme';
import React from 'react';
import {PanResponder, ScrollView, StyleSheet, Text, TouchableOpacity, View} from 'react-native';
import type {AnsiLine, Span} from './ansi';
import {MOBILE_SCROLLBACK_LINES, charCells, wrapLine} from './term';
import type {NativeScrollEvent, NativeSyntheticEvent} from 'react-native';
import {BrandLoader} from './BrandLoader';
import {Chevron} from './Icons';
import {TestIds} from '../constants/testIds';
import {ChromeText} from './ChromeText';
import {Lang} from '../i18n';
import {serverNowSec} from '../api/clock';

export const COLLAPSED_LIVE_ROW_HEIGHT = 48;
export const LIVE_CHUNK_MAX_ROWS = 32;
export const LIVE_CHUNK_MAX_COLS = 320;
// Render only the trailing tail on initial expand so the preview opens in one frame
// even when the pane carries 1,000 lines of scrollback; older lines load on demand.
export const LIVE_INITIAL_TAIL_LINES = 64;
export const LIVE_LOAD_MORE_STEP = 160;
const LIVE_LOAD_TOP_THRESHOLD = 120;
const DEFAULT_LIVE_PREVIEW_HEIGHT = 220;
const MIN_LIVE_PREVIEW_HEIGHT = 132;
const LIVE_RESIZE_STEP = 56;
const HEADER_HEIGHT = 44;
const PANEL_PADDING = 6;

function rowExceedsCols(row: AnsiLine, maxCols: number): boolean {
  let codeUnits = 0;
  for (const span of row) codeUnits += span.text.length;
  // Every code point occupies at most 2 cells, so <= maxCols / 2 UTF-16 units cannot exceed maxCols.
  if (codeUnits * 2 <= maxCols) return false;
  let cells = 0;
  for (const span of row) {
    for (const ch of span.text) {
      cells += charCells(ch);
      if (cells > maxCols) return true;
    }
  }
  return false;
}

export function partitionLiveRows(lines: AnsiLine[]): AnsiLine[][] {
  const rows: AnsiLine[] = [];
  for (const line of lines) {
    if (rowExceedsCols(line, LIVE_CHUNK_MAX_COLS)) rows.push(...wrapLine(line, LIVE_CHUNK_MAX_COLS));
    else rows.push(line);
  }
  const chunks: AnsiLine[][] = [];
  for (let i = 0; i < rows.length; i += LIVE_CHUNK_MAX_ROWS) {
    chunks.push(rows.slice(i, i + LIVE_CHUNK_MAX_ROWS));
  }
  return chunks;
}

function sameChunkRows(a: AnsiLine[], b: AnsiLine[]): boolean {
  if (a === b) return true;
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) {
    const ra = a[i], rb = b[i];
    if (ra === rb) continue;
    if (ra.length !== rb.length) return false;
    for (let j = 0; j < ra.length; j++) {
      if (ra[j].text !== rb[j].text || ra[j].color !== rb[j].color || ra[j].bold !== rb[j].bold) return false;
    }
  }
  return true;
}

function liveElapsedText(since: number | undefined, nowSec: number): string | undefined {
  if (!since || since <= 0 || nowSec < since) return undefined;
  const s = nowSec - since;
  return s < 60 ? `${s}s` : s < 3600 ? `${Math.floor(s / 60)}m${s % 60}s` : `${Math.floor(s / 3600)}h${Math.floor((s % 3600) / 60)}m`;
}

function workingStatusLabel(since: number | undefined, nowSec: number, hasOutput: boolean, lang: Lang): string {
  const el = liveElapsedText(since, nowSec);
  if (hasOutput) {
    const base = lang === 'zh' ? '正在工作' : 'Working';
    return el ? `${base} · ${el}` : base;
  }
  const base = lang === 'zh' ? '正在思考' : 'Thinking';
  return el ? `${base}… ${el}` : `${base}…`;
}

/** The conversation owns disclosure state; this row can disappear between observations. */
export function LiveProgress({avatar, label, workingSince, hasLiveOutput, lines, problem, fontSize, fontFamily, lang, open, onToggle, working = true, inspectAvailable = true, sourceLabel, heightLimit, savedHeight, onResize}: {
  avatar: React.ReactNode;
  label?: string;
  workingSince?: number;
  hasLiveOutput?: boolean;
  lines: AnsiLine[];
  problem?: PaneReadProblem;
  fontSize: number;
  fontFamily: string | undefined;
  lang: Lang;
  open: boolean;
  working?: boolean;
  onToggle: () => void;
  inspectAvailable?: boolean;
  sourceLabel?: string;
  heightLimit?: number;
  savedHeight?: number;
  onResize: (height: number) => void;
}) {
  const pal = useReadingPalette();
  const styles = React.useMemo(() => makeStyles(pal), [pal]);
  const [nowSec, setNowSec] = React.useState(() => serverNowSec());
  React.useEffect(() => {
    if (!working || label !== undefined) return;
    setNowSec(serverNowSec());
    const id = setInterval(() => setNowSec(serverNowSec()), 1000);
    return () => clearInterval(id);
  }, [working, label]);
  const resolvedLabel = label ?? workingStatusLabel(workingSince, nowSec, hasLiveOutput ?? lines.length > 0, lang);
  const [desiredHeight, setDesiredHeight] = React.useState(savedHeight ?? DEFAULT_LIVE_PREVIEW_HEIGHT);
  const [headerHeight, setHeaderHeight] = React.useState(HEADER_HEIGHT + (sourceLabel ? 22 : 0));
  const previewLimit = heightLimit === undefined ? DEFAULT_LIVE_PREVIEW_HEIGHT
    : Math.max(0, Math.floor(heightLimit - headerHeight - 2 * (PANEL_PADDING + StyleSheet.hairlineWidth)));
  const minHeight = Math.min(MIN_LIVE_PREVIEW_HEIGHT, previewLimit);
  const height = Math.max(minHeight, Math.min(desiredHeight, previewLimit));
  const lineHeight = Math.round(fontSize * 1.4);
  const rowLimit = Math.max(1, Math.floor((height - 8) / lineHeight));
  const canResize = lines.length > 0 && previewLimit > minHeight;
  const current = React.useRef({height, minHeight, previewLimit, onResize});
  current.current = {height, minHeight, previewLimit, onResize};
  const dragStart = React.useRef<number | undefined>(undefined);
  const resize = React.useCallback((target: number) => {
    const limits = current.current;
    const next = Math.round(Math.max(limits.minHeight, Math.min(limits.previewLimit, target)));
    setDesiredHeight(next);
    limits.onResize(next);
  }, []);
  const finish = React.useCallback(() => {
    dragStart.current = undefined;
  }, []);
  const grip = React.useMemo(() => PanResponder.create({
    onStartShouldSetPanResponder: () => current.current.previewLimit > current.current.minHeight,
    onPanResponderGrant: () => {
      dragStart.current = current.current.height;
    },
    onPanResponderMove: (_event, {dy}) => {
      if (dragStart.current !== undefined) resize(dragStart.current - dy);
    },
    onPanResponderRelease: finish,
    onPanResponderTerminate: finish,
    onPanResponderTerminationRequest: () => false,
  }), [finish, resize]);
  React.useEffect(() => {
    if (!open || !inspectAvailable || !canResize) finish();
  }, [open, inspectAvailable, canResize, finish]);
  React.useEffect(() => finish, [finish]);
  const action = lang === 'zh' ? (open ? '收起实时画面' : '展开实时画面') : (open ? 'Hide live view' : 'Show live view');
  const marker = <>
    {working && <BrandLoader size={14} neutral={pal.fg3} />}
    <ChromeText style={styles.label} numberOfLines={1}>{resolvedLabel}</ChromeText>
  </>;
  const actionContent = (title: string) => <View style={[styles.action, !open && styles.disclosureAction]}>
    <ChromeText style={styles.actionText} numberOfLines={open ? 1 : undefined}>{title}</ChromeText>
    <Chevron open={open} size={13} color={readingColors(pal).link} />
  </View>;
  const toggleProps = {
    testID: TestIds.detail.chatLiveToggle,
    accessibilityRole: 'button' as const,
    accessibilityLabel: `${resolvedLabel}, ${action}`,
    accessibilityState: {expanded: open},
    onPress: onToggle,
    activeOpacity: 0.7,
  };
  if (!open || !inspectAvailable) {
    return <View testID={TestIds.detail.chatThinking} style={styles.row}>
      {avatar}
      {inspectAvailable ? <TouchableOpacity {...toggleProps} style={[styles.disclosure, styles.closedDisclosure]}>
        {marker}
        {actionContent(action)}
      </TouchableOpacity> : <View style={styles.disclosure}>{marker}</View>}
    </View>;
  }
  return <View testID={TestIds.detail.chatThinking} style={[styles.expanded, {maxHeight: heightLimit}]}>
    <View onLayout={event => setHeaderHeight(event.nativeEvent.layout.height)}>
      <View testID="chat-live-header" style={styles.row}>
        <View style={styles.headerStatus}>{avatar}{marker}</View>
        {canResize && <View testID="chat-live-resize-grip" accessible
          {...grip.panHandlers} style={styles.grip} accessibilityRole="adjustable"
          accessibilityLabel={lang === 'zh' ? '实时终端高度' : 'Live terminal height'}
          accessibilityHint={lang === 'zh' ? '向上拉高，向下缩小' : 'Drag up to expand or down to shrink'}
          accessibilityValue={{min: minHeight, max: previewLimit, now: height, text: lang === 'zh' ? `${rowLimit} 行` : `${rowLimit} lines`}}
          accessibilityActions={[
            {name: 'increment', label: lang === 'zh' ? '拉高实时终端' : 'Expand live terminal'},
            {name: 'decrement', label: lang === 'zh' ? '缩小实时终端' : 'Shrink live terminal'},
          ]}
          onAccessibilityAction={({nativeEvent: {actionName}}) => {
            if (actionName === 'increment') resize(height + LIVE_RESIZE_STEP);
            if (actionName === 'decrement') resize(height - LIVE_RESIZE_STEP);
          }}>
          <View style={styles.gripMark} />
        </View>}
        <View style={styles.headerEnd}>
          <TouchableOpacity {...toggleProps} style={styles.close}>
            {actionContent(lang === 'zh' ? '收起' : 'Hide')}
          </TouchableOpacity>
        </View>
      </View>
      {sourceLabel && <ChromeText testID="live-pane-source" style={styles.source}>{sourceLabel}</ChromeText>}
    </View>
    {height > 0 && <View testID={TestIds.detail.chatLivePreview} style={styles.preview}>
      {lines.length ? <LiveScrollback lines={lines} height={height} fontSize={fontSize} lineHeight={lineHeight}
        fontFamily={fontFamily} lang={lang} /> : <Text style={historyStyles.empty}>{problem === 'denied' ? (lang === 'zh' ? '无权查看此窗格' : 'Access to this pane was denied')
          : problem === 'missing' ? (lang === 'zh' ? '此窗格已不存在' : 'This pane no longer exists')
          : (lang === 'zh' ? '尚无实时输出' : 'No terminal output yet')}</Text>}
    </View>}
  </View>;
}

// Native paragraph views draw into a single non-tiled CALayer backing store, which fails
// GPU 2D texture allocation past 16,384px (~303 lines at 13pt on @3x iPhones). Partition
// the scrollback into small vertical chunks so every layer stays well below texture limits.
const LiveChunk = React.memo(function LiveChunk({rows, fontSize, lineHeight, fontFamily}: {
  rows: AnsiLine[]; fontSize: number; lineHeight: number; fontFamily?: string;
}) {
  const runs = React.useMemo(() => {
    const merged: Span[] = [];
    function append(value: string, color: string, bold?: boolean) {
      const last = merged[merged.length - 1];
      if (last && last.color === color && last.bold === bold) last.text += value;
      else merged.push({text: value, color, bold});
    }
    rows.forEach((row, i) => {
      if (i > 0) merged[merged.length - 1].text += '\n';
      if (!row.length) append(' ', '#D6D6DA');
      for (const span of row) append(span.text, span.color, span.bold);
    });
    return merged.map((run, i) => <Text key={i} style={{color: run.color, fontWeight: run.bold ? '700' : '400'}}>{run.text}</Text>);
  }, [rows]);
  return <Text testID="chat-live-chunk" selectable style={[historyStyles.mono, {fontFamily, fontSize, lineHeight}]}>{runs}</Text>;
}, (prev, next) => prev.fontSize === next.fontSize && prev.lineHeight === next.lineHeight &&
  prev.fontFamily === next.fontFamily && sameChunkRows(prev.rows, next.rows));

// The viewport can resize independently of the bounded capture. Keep the displayed
// frame while browsing: a rotating buffer can otherwise replace the row under a finger.
// Mount only the trailing tail window initially so opening Live View never blocks on
// laying out 1,000 lines of selectable native text; older scrollback hydrates on demand
// when scrolling upward or tapping the earlier-output header.
const LiveScrollback = React.memo(function LiveScrollback({lines, height, fontSize, lineHeight, fontFamily, lang}: {
  lines: AnsiLine[]; height: number; fontSize: number; lineHeight: number; fontFamily?: string; lang: Lang;
}) {
  const live = React.useMemo(() => lines.length > MOBILE_SCROLLBACK_LINES ? lines.slice(-MOBILE_SCROLLBACK_LINES) : lines, [lines]);
  const [held, setHeld] = React.useState<AnsiLine[] | null>(null);
  const [visibleLimit, setVisibleLimit] = React.useState(LIVE_INITIAL_TAIL_LINES);
  const viewport = React.useRef<ScrollView>(null);
  const following = React.useRef(true);
  const measured = React.useRef({viewport: 0, content: 0, offsetY: 0});
  const prependAnchor = React.useRef<{content: number; y: number} | null>(null);
  const displayed = held ?? live;
  // Align the tail window start to a chunk boundary so streaming new lines only updates
  // the last chunk while earlier visible chunks remain memoized.
  const windowed = React.useMemo(() => {
    if (displayed.length <= visibleLimit) return displayed;
    const rawStart = displayed.length - visibleLimit;
    const alignedStart = Math.floor(rawStart / LIVE_CHUNK_MAX_ROWS) * LIVE_CHUNK_MAX_ROWS;
    return alignedStart > 0 ? displayed.slice(alignedStart) : displayed;
  }, [displayed, visibleLimit]);
  const hiddenEarlier = Math.max(0, displayed.length - windowed.length);
  const chunks = React.useMemo(() => partitionLiveRows(windowed), [windowed]);
  const loadEarlier = React.useCallback((currentOffsetY?: number) => {
    if (displayed.length <= visibleLimit) return;
    following.current = false;
    setHeld(prev => prev ?? displayed);
    prependAnchor.current = {
      content: measured.current.content,
      y: currentOffsetY ?? measured.current.offsetY,
    };
    setVisibleLimit(prev => Math.min(displayed.length, prev + LIVE_LOAD_MORE_STEP));
  }, [displayed, visibleLimit]);
  const resume = () => {
    following.current = true;
    prependAnchor.current = null;
    setHeld(null);
    setVisibleLimit(LIVE_INITIAL_TAIL_LINES);
  };
  const reconcileSize = () => {
    const anchor = prependAnchor.current;
    if (anchor && measured.current.content > anchor.content) {
      prependAnchor.current = null;
      const nextY = Math.max(0, anchor.y + (measured.current.content - anchor.content));
      measured.current.offsetY = nextY;
      viewport.current?.scrollTo({y: nextY, animated: false});
      return;
    }
    if (!following.current) {
      // A resize can remove the last scrollable row without a scroll-end event.
      const {viewport: visible, content} = measured.current;
      if (!(visible > 0 && content > 0 && content <= visible)) return;
      resume();
    }
    viewport.current?.scrollToEnd({animated: false});
  };
  const settle = ({nativeEvent: {contentSize, layoutMeasurement, contentOffset}}: NativeSyntheticEvent<NativeScrollEvent>) => {
    const content = contentSize.height, visible = layoutMeasurement.height;
    measured.current = {content, viewport: visible, offsetY: contentOffset.y};
    if (content > 0 && visible > 0 && content - visible - contentOffset.y <= 1) {
      resume();
      return;
    }
    if (hiddenEarlier > 0 && contentOffset.y <= LIVE_LOAD_TOP_THRESHOLD) {
      loadEarlier(contentOffset.y);
    }
  };
  return <ScrollView ref={viewport} style={{...historyStyles.viewport, height, maxHeight: height}} nestedScrollEnabled
    onContentSizeChange={(_width, content) => {measured.current.content = content; reconcileSize();}}
    onLayout={({nativeEvent: {layout}}) => {measured.current.viewport = layout.height; reconcileSize();}}
    onScrollBeginDrag={() => {following.current = false; setHeld(prev => prev ?? displayed);}}
    onScrollEndDrag={settle} onMomentumScrollEnd={settle}>
    {hiddenEarlier > 0 && (
      <TouchableOpacity testID="chat-live-load-earlier" accessibilityRole="button"
        onPress={() => loadEarlier(measured.current.offsetY)} activeOpacity={0.7} style={historyStyles.earlierBar}>
        <ChromeText style={historyStyles.earlierText}>
          {lang === 'zh' ? `↑ 加载更早输出（还有 ${hiddenEarlier} 行）` : `↑ Load earlier output (${hiddenEarlier} more lines)`}
        </ChromeText>
      </TouchableOpacity>
    )}
    <ScrollView horizontal nestedScrollEnabled contentContainerStyle={historyStyles.screen}>
      <View testID="chat-live-column" style={historyStyles.column}>
        {chunks.map((rows, i) => <LiveChunk key={i} rows={rows} fontSize={fontSize} lineHeight={lineHeight} fontFamily={fontFamily} />)}
      </View>
    </ScrollView>
  </ScrollView>;
});

const makeStyles = (pal: Palette) => StyleSheet.create({
  expanded: {backgroundColor: pal.surface, borderWidth: StyleSheet.hairlineWidth, borderColor: readingColors(pal).dark ? '#24606B' : '#88C3CD', borderRadius: 12, padding: PANEL_PADDING, overflow: 'hidden'},
  grip: {width: 44, minHeight: HEADER_HEIGHT, alignItems: 'center', justifyContent: 'center'},
  gripMark: {width: 28, height: 3, borderRadius: 2, backgroundColor: pal.fg2},
  row: {flexDirection: 'row', alignItems: 'center'},
  headerStatus: {flex: 1, minWidth: 0, flexDirection: 'row', alignItems: 'center', gap: 4},
  headerEnd: {flex: 1, minWidth: 0, alignItems: 'flex-end'},
  close: {minHeight: HEADER_HEIGHT, minWidth: 44, maxWidth: '100%', justifyContent: 'center'},
  disclosure: {flex: 1, flexDirection: 'row', alignItems: 'center', gap: 8, minHeight: 44, paddingHorizontal: 10, paddingVertical: 6, borderRadius: 12, backgroundColor: pal.surface},
  closedDisclosure: {minHeight: COLLAPSED_LIVE_ROW_HEIGHT, borderWidth: 1, borderColor: readingColors(pal).dark ? '#24606B' : '#88C3CD'},
  label: {flex: 1, fontSize: 13, fontWeight: '500', color: pal.fg2, fontVariant: ['tabular-nums']},
  action: {flexDirection: 'row', alignItems: 'center', gap: 5, flexShrink: 1, minHeight: 32, paddingHorizontal: 8, paddingVertical: 4, borderRadius: 8, backgroundColor: pal.raised},
  disclosureAction: {maxWidth: '62%'},
  actionText: {fontSize: 13, fontWeight: '600', color: readingColors(pal).link, flexShrink: 1},
  preview: {flexShrink: 1, overflow: 'hidden', borderRadius: 6},
  source: {color: pal.fg2, fontSize: 12, lineHeight: 18, marginBottom: 4, paddingHorizontal: 6},
});

const historyStyles = StyleSheet.create({
  viewport: {backgroundColor: '#17171A'},
  screen: {paddingVertical: 4},
  column: {flexDirection: 'column'},
  mono: {color: '#D6D6DA'},
  empty: {padding: 12, backgroundColor: '#17171A', color: 'rgba(235,235,245,0.6)', fontSize: 12},
  earlierBar: {alignItems: 'center', justifyContent: 'center', minHeight: 36, paddingHorizontal: 10, paddingVertical: 6, borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: 'rgba(255,255,255,0.12)'},
  earlierText: {color: '#88C3CD', fontSize: 12, fontWeight: '500'},
});
