// HQDisc — the chief-of-staff as a FLOATING, DRAGGABLE disc over the radar (MOBILE
// §17). HQ is the meta-layer, so on the phone it floats ABOVE the fleet rather than
// sitting as one more card at the top. Drag it anywhere (position persists); tap →
// HQScreen.
//
// State model (the disc shows the single highest-priority state — see `discState`):
//   • not-started — no HQ session yet (owner only): the disc goes grey/dimmed with a
//     "?" and tapping explains what HQ is + how to start it on the Mac (the phone can't
//     spawn it — it's a remote client).
//   • needs-your-call —HQ itself is waiting on you → RED ring + "!".
//   • worker-needs-you — a fleet session is waiting → RED ring + count badge.
//   • resource-bottleneck — a GENUINE machine bottleneck (the "red" resource tier:
//     disk critically low / memory critical / load pinned) → RED ring + "⚠". A soft
//     "amber" heads-up (e.g. 37GB free) is deliberately NOT shown here — it isn't an
//     act-now condition, and reddening the disc for it made HQ look like it needed you
//     when it didn't. Amber lives on the HQ page / usage view, not the at-a-glance disc.
//   • working —HQ is actively processing a turn → CYAN ring.
//   • normal — all quiet → GREEN ring (static — idle 静).
// Red = "attention" (a decision or a real resource bottleneck); the badge/glyph says
// which. The
// full intelligence headline (a disc can't hold a sentence) lives on the HQ page;
// VoiceOver speaks the disc's state via its accessibility label. Phone radar (real +
// Demo) uses this disc; only the iPad sidebar (RadarPanel, sidebar variant) keeps the HQCard.

import React, {useEffect, useMemo, useRef, useState} from 'react';
import {
  Animated,
  Modal,
  PanResponder,
  Pressable,
  StyleSheet,
  Text,
  TouchableOpacity,
  useWindowDimensions,
  View,
} from 'react-native';
import {useSafeAreaInsets} from 'react-native-safe-area-context';
import AsyncStorage from '@react-native-async-storage/async-storage';
import {isDesktopSession} from '../api/types';
import {Agent} from '../api/types';
import {BrandMark} from './BrandMark';
import {MONO_FONT, Palette, StatusColor} from './theme';
import {fleetHeadline} from './HQCard';
import {AnchoredMenu, MenuAnchor} from './AnchoredMenu';
import {Haptics} from '../native/haptics';
import {MODAL_ORIENTATIONS} from './modalOrientations';

const SIZE = 62;
const MARGIN = 14;
// How far a list under the disc must be able to scroll past its end to bring its last
// row out from under it: the disc, its margin, and a little air. The radar's closing
// inset reserves the same 96pt without enlarging virtualized content.
export const DISC_CLEARANCE = SIZE + 2 * MARGIN + 6;
const POS_KEY = 'hq.disc.pos';
const TAP_SLOP = 5;
const HOLD_MS = 500;
export type HQShortcut = 'usage' | 'knowledge';

export type DiscState = 'absent' | 'hqCall' | 'needsYou' | 'resource' | 'working' | 'normal';

// Pure state resolver (priority-ordered) — exported for tests. `resourceCritical` is
// the machine's "red" tier only (a genuine bottleneck); soft amber never lands here.
export function discState(hq: Agent | undefined, waiting: number, resourceCritical: boolean): DiscState {
  if (!hq) return 'absent';
  if (hq.status === 'waiting') return 'hqCall';
  if (waiting > 0) return 'needsYou';
  if (resourceCritical) return 'resource';
  if (hq.status === 'working') return 'working';
  return 'normal';
}

export function HQDisc({
  hq,
  agents,
  pal,
  lang,
  resourceCritical,
  onOpen,
  onShortcut,
}: {
  hq?: Agent; // undefined = HQ not started yet
  agents: Agent[];
  pal: Palette;
  lang: string;
  resourceCritical?: boolean; // machine at the "red" tier (genuine bottleneck), not a soft amber
  onShortcut?: (page: HQShortcut) => void;
  onOpen: () => void; // navigate to HQScreen (only meaningful when hq exists)
}) {
  const {width, height} = useWindowDimensions();
  const insets = useSafeAreaInsets();
  const zh = lang === 'zh';
  const [explain, setExplain] = useState(false);
  const [menu, setMenu] = useState(false);
  const holdTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const dragged = useRef(false);
  const held = useRef(false);
  const shortcutRef = useRef(onShortcut);
  shortcutRef.current = onShortcut;
  const control = useRef<View | null>(null);
  const [anchor, setAnchor] = useState<MenuAnchor | null>(null);
  const measurement = useRef(0);
  const alive = useRef(true);
  const context = `${hq?.pane_id ?? ''}:${hq?.session_id ?? ''}`;
  const contextRef = useRef(context);
  contextRef.current = context;
  const clearHold = React.useCallback(() => { if (holdTimer.current !== null) clearTimeout(holdTimer.current); holdTimer.current = null; }, []);
  const dismissMenu = React.useCallback(() => { measurement.current++; setMenu(false); }, []);
  const openMenu = () => {
    setAnchor(null); setMenu(true);
    const request = ++measurement.current;
    control.current?.measureInWindow?.((x, y, w, h) => {
      if (alive.current && request === measurement.current) setAnchor({x, y, width: w, height: h});
    });
  };
  const chooseShortcut = (page: HQShortcut) => {
    if (alive.current && context === contextRef.current) shortcutRef.current?.(page);
  };
  useEffect(() => { alive.current = true; return () => { alive.current = false; clearHold(); }; }, [clearHold]);
  const canShortcut = !!hq && !!onShortcut;
  useEffect(() => { clearHold(); dismissMenu(); }, [canShortcut, context, clearHold, dismissMenu]);
  const holdRef = useRef(() => {});
  holdRef.current = () => {
    held.current = true;
    Haptics.hit();
    if (canShortcut) openMenu(); else if (!hq) setExplain(true); else onOpen();
  };

  const workers = agents.filter(a => a.role !== 'supervisor' && (a.source !== 'native' || (isDesktopSession(a) && a.follow?.hq)));
  const waiting = workers.filter(a => a.status === 'waiting').length;
  const state = discState(hq, waiting, !!resourceCritical);

  const ring =
    state === 'absent'
      ? pal.fg3
      : state === 'working'
        ? StatusColor.working
        : state === 'normal'
          ? StatusColor.idle
          : StatusColor.waiting; // hqCall / needsYou / resource → red
  // U+FE0E forces the monochrome TEXT glyph (not the multicolor emoji triangle), so the
  // white ⚠ sits cleanly on the red badge circle instead of fighting the emoji's colors.
  const badge =
    state === 'absent' ? '?' : state === 'hqCall' ? '!' : state === 'needsYou' ? String(waiting) : state === 'resource' ? '⚠︎' : '';
  // The "?" (not-started) badge is quiet grey; every live attention badge is red.
  const badgeColor = state === 'absent' ? pal.fg3 : StatusColor.waiting;

  const a11y =
    state === 'absent'
      ? zh
        ? 'gtmux HQ · 未启动 · 点按了解如何启动'
        : 'gtmux HQ · not started · tap to learn how'
      : state === 'resource'
        ? zh
          ? 'gtmux HQ · 资源瓶颈 · 点按查看'
          : 'gtmux HQ · resource bottleneck · tap to view'
        : `gtmux HQ · ${hq ? fleetHeadline(hq, workers, zh) : ''}`;

  // ---- drag (position persisted) ----------------------------------------
  const bounds = useRef({minX: 0, maxX: 0, minY: 0, maxY: 0});
  bounds.current = useMemo(() => {
    const usableH = height - insets.top;
    return {
      minX: MARGIN / 2,
      maxX: Math.max(MARGIN / 2, width - SIZE - MARGIN / 2),
      minY: 8,
      maxY: Math.max(8, usableH - SIZE - insets.bottom - 8),
    };
  }, [width, height, insets.top, insets.bottom]);
  const clamp = (x: number, y: number) => {
    const b = bounds.current;
    return {x: Math.max(b.minX, Math.min(b.maxX, x)), y: Math.max(b.minY, Math.min(b.maxY, y))};
  };

  const pan = useRef(new Animated.ValueXY({x: bounds.current.maxX, y: bounds.current.maxY})).current;
  const posRef = useRef({x: bounds.current.maxX, y: bounds.current.maxY});
  const dragStart = useRef({x: 0, y: 0});

  // A tap opens HQ (or the explainer when not started); a real drag repositions.
  const onTap = () => (state === 'absent' ? setExplain(true) : onOpen());

  // Load the saved position once and slide the disc to it. This drives the Animated
  // value directly (setValue → the native transform, NO React state / re-render), so
  // there's no async render gate to race — the disc renders immediately at the default
  // and snaps to the saved spot when it loads. (An earlier `ready` gate returned null
  // until this resolved, which raced in jest — flaky "import after teardown".)
  useEffect(() => {
    let alive = true;
    AsyncStorage.getItem(POS_KEY)
      .then(raw => {
        if (!alive || !raw) return;
        try {
          const p = JSON.parse(raw);
          const c = clamp(p.x, p.y);
          pan.setValue(c);
          posRef.current = c;
        } catch {}
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Re-clamp the floating disc inside visible bounds on screen rotation or inset changes.
  useEffect(() => {
    const c = clamp(posRef.current.x, posRef.current.y);
    if (c.x !== posRef.current.x || c.y !== posRef.current.y) {
      posRef.current = c;
      pan.setValue(c);
    }
  }, [width, height, insets.top, insets.bottom, pan]);

  const responder = useRef(
    PanResponder.create({
      onStartShouldSetPanResponder: () => true,
      onMoveShouldSetPanResponder: (_, g) => Math.abs(g.dx) > 2 || Math.abs(g.dy) > 2,
      onPanResponderGrant: () => {
        dragStart.current = {...posRef.current};
        clearHold(); dragged.current = false; held.current = false;
        Haptics.arm();
        holdTimer.current = setTimeout(() => { holdTimer.current = null; holdRef.current(); }, HOLD_MS);
      },
      onPanResponderMove: (_, g) => {
        if (held.current) return;
        if (Math.abs(g.dx) >= TAP_SLOP || Math.abs(g.dy) >= TAP_SLOP) { dragged.current = true; clearHold(); }
        pan.setValue(clamp(dragStart.current.x + g.dx, dragStart.current.y + g.dy));
      },
      onPanResponderRelease: (_, g) => {
        clearHold();
        if (held.current) { pan.setValue(posRef.current); return; }
        if (!dragged.current && Math.abs(g.dx) < TAP_SLOP && Math.abs(g.dy) < TAP_SLOP) {
          pan.setValue(posRef.current);
          onTapRef.current();
          return;
        }
        const c = clamp(dragStart.current.x + g.dx, dragStart.current.y + g.dy);
        pan.setValue(c);
        posRef.current = c;
        AsyncStorage.setItem(POS_KEY, JSON.stringify(c)).catch(() => {});
      },
      onPanResponderTerminate: () => { clearHold(); pan.setValue(posRef.current); },
    }),
  ).current;
  // Keep the release handler reading the CURRENT onTap (state changes between renders)
  // without re-creating the PanResponder.
  const onTapRef = useRef(onTap);
  onTapRef.current = onTap;

  return (
    <>
      <Animated.View
        testID="radar-hq-disc"
        ref={control}
        accessible
        accessibilityRole="button"
        accessibilityLabel={a11y}
        onAccessibilityTap={onTap}
        accessibilityHint={canShortcut ? (zh ? '长按打开用量或知识库' : 'Hold to open Usage or Knowledge base') : undefined}
        accessibilityActions={canShortcut ? [{name: 'usage', label: zh ? '用量' : 'Usage'}, {name: 'knowledge', label: zh ? '知识库' : 'Knowledge base'}] : undefined}
        onAccessibilityAction={e => { const action = e.nativeEvent.actionName; if (canShortcut && (action === 'usage' || action === 'knowledge')) shortcutRef.current?.(action); }}
        style={[styles.wrap, pan.getLayout()]}
        {...responder.panHandlers}>
        <View
          testID="radar-hq-disc-ring"
          style={[styles.disc, {backgroundColor: pal.surface, borderColor: ring, opacity: state === 'absent' ? 0.62 : 1}]}>
          <BrandMark size={26} neutral={pal.fg2} />
          <Text style={[styles.hq, {color: pal.fg}]} allowFontScaling={false}>
            HQ
          </Text>
        </View>
        {badge ? (
          <View style={[styles.badge, {backgroundColor: badgeColor, borderColor: pal.bg}]}>
            <Text style={styles.badgeText} allowFontScaling={false} numberOfLines={1}>
              {badge}
            </Text>
          </View>
        ) : null}
      </Animated.View>

      <AnchoredMenu visible={menu} anchor={anchor} title="gtmux HQ" pal={pal}
        testID="hq-shortcut-menu" closeLabel={zh ? '关闭 HQ 菜单' : 'Close HQ menu'} onClose={dismissMenu}
        lift={<BrandMark size={22} neutral={pal.fg2} />}
        sections={[[
          {key: 'usage', label: zh ? '用量' : 'Usage', icon: 'usage', onPress: () => chooseShortcut('usage')},
          {key: 'knowledge', label: zh ? '知识库' : 'Knowledge base', icon: 'knowledge', onPress: () => chooseShortcut('knowledge')},
        ]]} />

      {/* Not-started explainer — what HQ is + how to start it (on the Mac; the phone is
          a remote client and can't spawn it). A light centered card, tap-out to close. */}
      <Modal supportedOrientations={MODAL_ORIENTATIONS} visible={explain} transparent animationType="fade" onRequestClose={() => setExplain(false)}>
        <Pressable accessible={false} style={styles.backdrop} onPress={() => setExplain(false)}>
          <View onStartShouldSetResponder={() => true} style={[styles.sheet, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
            <View style={styles.sheetHead}>
              <BrandMark size={22} neutral={pal.fg2} />
              <Text style={[styles.sheetTitle, {color: pal.fg}]}>{'gtmux HQ'}</Text>
            </View>
            <Text style={[styles.sheetBody, {color: pal.fg2}]}>
              {zh
                ? 'HQ 尚未启动。启动后可统一查看进度、安排任务。'
                : 'HQ is not running. Start it to track progress and coordinate tasks.'}
            </Text>
            <Text style={[styles.sheetHow, {color: pal.fg3}]}>
              {zh ? '启动方式：服务器菜单栏 gtmux → 启动 HQ，或在终端运行 ' : 'Start it on your server: menu bar → Start HQ, or run '}
              <Text style={[styles.mono, {color: pal.fg2}]}>gtmux hq</Text>
              {zh ? '。' : '.'}
            </Text>
            <TouchableOpacity
              testID="radar-hq-disc-explain-close"
              accessibilityRole="button"
              onPress={() => setExplain(false)}
              style={[styles.sheetClose, {borderColor: pal.divider}]}>
              <Text style={[styles.sheetCloseText, {color: pal.fg}]}>{zh ? '知道了' : 'Got it'}</Text>
            </TouchableOpacity>
          </View>
        </Pressable>
      </Modal>
    </>
  );
}

const styles = StyleSheet.create({
  wrap: {position: 'absolute', left: 0, top: 0, alignItems: 'center', justifyContent: 'center'},
  disc: {
    width: SIZE,
    height: SIZE,
    borderRadius: SIZE / 2,
    borderWidth: 2.5,
    alignItems: 'center',
    justifyContent: 'center',
    gap: 1,
    shadowColor: '#000',
    shadowOpacity: 0.24,
    shadowRadius: 9,
    shadowOffset: {width: 0, height: 3},
    elevation: 6,
  },
  hq: {fontSize: 12, fontWeight: '800', letterSpacing: 0.8, marginTop: 1},
  badge: {
    position: 'absolute',
    top: -3,
    right: -3,
    minWidth: 21,
    height: 21,
    borderRadius: 10.5,
    borderWidth: 2,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: 4,
  },
  badgeText: {color: '#fff', fontSize: 11, fontWeight: '800'},
  // explainer
  backdrop: {flex: 1, backgroundColor: 'rgba(0,0,0,0.45)', alignItems: 'center', justifyContent: 'center', padding: 32},
  sheet: {width: '100%', maxWidth: 360, borderRadius: 16, borderWidth: StyleSheet.hairlineWidth, padding: 18},
  sheetHead: {flexDirection: 'row', alignItems: 'center', gap: 9, marginBottom: 10},
  sheetTitle: {fontSize: 15, fontWeight: '800'},
  sheetBody: {fontSize: 13.5, lineHeight: 20},
  sheetHow: {fontSize: 12.5, lineHeight: 19, marginTop: 12},
  mono: {fontFamily: MONO_FONT, fontSize: 12},
  sheetClose: {alignSelf: 'flex-end', marginTop: 16, paddingHorizontal: 14, paddingVertical: 7, borderRadius: 9, borderWidth: StyleSheet.hairlineWidth},
  sheetCloseText: {fontSize: 13, fontWeight: '700'},
});
