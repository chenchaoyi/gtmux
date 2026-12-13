// RowSheet — the bottom sheet a long-press on a radar row opens.
//
// It exists to give back what the row clamps (the full task, the full error) and to let
// you act on the session without opening it. Three things it must not do, each learned
// the hard way:
//
//   - repeat the row. The first version titled itself with the agent name, which the
//     avatar already says and the row's own second line already places. The header is
//     the ANCHOR now (session · %pane) and the body leads with the task.
//   - re-animate. The spring restarted on every render because a prop was an inline
//     arrow and the radar re-renders every ~1.5s, so the sheet visibly popped up again
//     and again while it sat open. It springs once per opened row.
//   - describe an action without saying what it sends. "Carry on" is a label, not a
//     contract: every acting row names the literal keystroke or text underneath it.
//   - blend into the page. The card was painted pal.bg, which IS the page, and the
//     scrim behind it moves a near-black page by six levels out of 255 (measured
//     #0D0D0F → #070708), so nothing marked where the sheet began. It is a surface
//     above the page now, and the controls inside it are a surface above that.
//
// A long press only OPENS this. Acting takes a second, deliberate tap, and nothing here
// ends a session — the heaviest interrupts a turn, which the next "carry on" undoes.

import React from 'react';
import {Animated, Modal, Platform, ScrollView, StyleSheet, Text, TouchableOpacity, useWindowDimensions, View} from 'react-native';
import {Agent, ReplyOption, agentId, secondary} from '../api/types';
import {Lang} from '../i18n';
import {AgentAvatar} from './AgentAvatar';
import {ActionIcon, ActionIconName} from './ActionIcon';
import {ERRORED_COLOR, Palette, StatusColor} from './theme';
import {TestIds} from '../constants/testIds';
import {buildRowSheet, groupsOf, SheetActionKey} from './rowSheetModel';
import {MODAL_ORIENTATIONS} from './modalOrientations';
import {useModalEscape} from '../keys/useModalEscape';

export function RowSheet({
  agent,
  pal,
  lang,
  onClose,
  onJump,
  onDiff,
  onAct,
  loadOptions,
  onFollow,
  onToggleReview,
}: {
  agent: Agent | null;
  pal: Palette;
  lang: Lang;
  onClose: () => void;
  onJump?: (a: Agent) => void;
  onDiff: (a: Agent) => void;
  onAct: (a: Agent, act: {kind: 'option' | 'continue' | 'stop' | 'ask-hq'; n?: number}) => void;
  onFollow?: (a: Agent) => void;
  onToggleReview?: (a: Agent) => void;
  loadOptions?: (a: Agent) => Promise<ReplyOption[]>;
}) {
  const [leavingForFollow, setLeavingForFollow] = React.useState(false);
  const pendingFollow = React.useRef<Agent | null>(null);
  const [options, setOptions] = React.useState<ReplyOption[]>([]);
  const rise = React.useRef(new Animated.Value(0)).current;
  // The cap has to be in POINTS. As `maxHeight: '82%'` it resolved against the card's own
  // auto-height wrapper rather than the screen, so the card came out at 82% of its own
  // content and hung ~18% of its height above the bottom edge — a card floating in the
  // middle of the list, which is the other half of why it was hard to tell from the page
  // behind it (measured on an iPhone 17 Pro, 2026-09-20).
  const {height: screenH} = useWindowDimensions();
  useModalEscape(!!agent && !leavingForFollow, onClose);

  // Native sessions have no tmux pane_id. Using that as the entrance key left the
  // animation at translateY=280, which puts their short sheet entirely below the
  // screen: only the grey scrim appeared. Use the same identity as the radar row.
  const rowID = agent ? agentId(agent) : '';
  const blocked = !!agent && agent.status === 'waiting' && agent.source !== 'native';

  // Props are read through a ref for the same reason: a caller writing
  // `loadOptions={a => client.options(a.pane_id)}` — which is the natural way to write it
  // — changes identity on every render of the screen above.
  const latest = React.useRef({agent, loadOptions});
  latest.current = {agent, loadOptions};

  React.useEffect(() => {
    pendingFollow.current = null; setLeavingForFollow(false);
    setOptions([]);
    if (!rowID) return;
    rise.setValue(0);
    Animated.spring(rise, {toValue: 1, useNativeDriver: true, damping: 18, stiffness: 220, mass: 0.7}).start();
    if (!blocked) return;
    const {agent: a, loadOptions: load} = latest.current;
    if (!a || !load) return;
    let alive = true;
    load(a)
      .then(o => alive && setOptions(o))
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [rowID, blocked, rise]);

  if (!agent) return null;

  const m = buildRowSheet(agent, lang, Math.floor(Date.now() / 1000), {allowReview: !!onToggleReview});
  if (!onJump) m.actions = m.actions.filter(a => a.key !== 'jump');
  if (!onFollow) m.actions = m.actions.filter(a => a.key !== 'follow');
  const accent = agent.error ? ERRORED_COLOR : StatusColor[agent.status] ?? pal.fg3;
  const icons: Record<SheetActionKey, ActionIconName> = {
    follow: 'ask-hq', reply: 'reply', continue: 'continue', stop: 'stop', 'ask-hq': 'ask-hq', diff: 'diff', jump: 'jump', review: 'review',
  };

  const run = (key: SheetActionKey) => {
    if (key === 'follow') {
      if (Platform.OS === 'ios') {
        // Wait for the native dismissal before presenting the next Modal.
        pendingFollow.current = agent; setLeavingForFollow(true);
      } else { onClose(); onFollow?.(agent); }
      return;
    }
    onClose();
    if (key === 'jump') onJump?.(agent);
    else if (key === 'diff') onDiff(agent);
    else if (key === 'review') onToggleReview?.(agent);
    else if (key === 'reply') onAct(agent, {kind: 'option'});
    else if (key === 'continue') onAct(agent, {kind: 'continue'});
    else if (key === 'stop') onAct(agent, {kind: 'stop'});
    else if (key === 'ask-hq') onAct(agent, {kind: 'ask-hq'});
  };

  return (
    <Modal supportedOrientations={MODAL_ORIENTATIONS} visible={!leavingForFollow} transparent animationType="fade" onRequestClose={onClose}
      onDismiss={() => {
        const target = pendingFollow.current;
        pendingFollow.current = null;
        if (target && agentId(target) === rowID) { onClose(); onFollow?.(target); }
      }}>
      {/* The dimmed area behind the card: tap it to close. `accessible={false}` for the
          same reason as the card below — a Touchable is an accessibility element and iOS
          collapses its whole subtree into it, which put the entire sheet behind ONE
          element for VoiceOver and for automation. */}
      <TouchableOpacity style={styles.backdrop} accessible={false} activeOpacity={1} onPress={onClose}>
        <Animated.View
          style={[styles.sheetWrap, {transform: [{translateY: rise.interpolate({inputRange: [0, 1], outputRange: [280, 0]})}]}]}>
          {/* The card. Its only job as a Touchable was to SWALLOW the tap so the backdrop
              behind it does not close the sheet — and that cost every action inside it:
              a Touchable is an accessibility element, iOS collapses an element's whole
              subtree into it, so VoiceOver (and any automation) reached the card and
              nothing within it. Found 2026-09-10, when a driven long press could not see
              a single action row.
              A responder claims the touch just as well and is not an element, so the rows
              below are reachable one by one. */}
          <View
            testID={TestIds.agent.sheet}
            onStartShouldSetResponder={() => true}
            style={[
              styles.sheet,
              {backgroundColor: pal.surface, borderColor: pal.divLoud, maxHeight: Math.round(screenH * 0.82)},
            ]}>
            <View style={[styles.grabber, {backgroundColor: pal.divider}]} />

            {/* The anchor: where this is and what state it is in. NOT the agent's name —
                the avatar carries that, and repeating it spends the largest type on the
                page saying what the reader already knows. */}
            <View style={styles.head}>
              <AgentAvatar agent={agent} size={38} radius={11} bg={pal.raised} fg={pal.fg2} border={pal.divider} />
              <View style={styles.headText}>
                <Text style={[styles.where, {color: pal.fg}]} numberOfLines={1}>
                  {m.anchor || secondary(agent, lang)}
                </Text>
                <View style={styles.metaRow}>
                  {!!m.status && (
                    <Text style={[styles.status, {color: accent}]} numberOfLines={1}>
                      {m.status}
                    </Text>
                  )}
                  {!!m.where && (
                    <Text style={[styles.meta, {color: pal.fg3}]} numberOfLines={1}>
                      {m.where}
                    </Text>
                  )}
                </View>
              </View>
            </View>

            <ScrollView style={styles.body} contentContainerStyle={styles.bodyInner}>
              {/* The task, unclamped. This is the reason the sheet exists. */}
              {!!m.task && (
                <Text style={[styles.task, {color: pal.fg}]} selectable>
                  {m.task}
                </Text>
              )}
              {!!m.error && (
                <Text style={[styles.note, {color: ERRORED_COLOR}]} selectable>
                  {m.error}
                </Text>
              )}
              {!!m.background && (
                <Text style={[styles.note, {color: pal.fg3}]} selectable>
                  {m.background}
                </Text>
              )}

              {/* The question, as buttons. A blocked session is the one case where the
                  phone finishes the job instead of routing you to the server, so its own
                  words come before every generic action. */}
              {blocked && options.length > 0 && (
                <View style={styles.options}>
                  {options.map(o => (
                    <TouchableOpacity
                      key={o.n}
                      testID={`${TestIds.agent.sheetAction}-option-${o.n}`}
                      accessibilityLabel={`${o.n}. ${o.label}`}
                      activeOpacity={0.6}
                      onPress={() => {
                        onClose();
                        onAct(agent, {kind: 'option', n: o.n});
                      }}
                      style={[styles.option, {borderColor: accent, backgroundColor: pal.raised}]}>
                      <Text style={[styles.optionN, {color: accent}]}>{o.n}</Text>
                      <Text style={[styles.optionText, {color: pal.fg}]} numberOfLines={3}>
                        {o.label}
                      </Text>
                    </TouchableOpacity>
                  ))}
                </View>
              )}

              {/* The groups the MODEL already declares (answer / go / drive / look),
                  drawn as separated blocks instead of one wall. They were there the whole
                  time — `SheetAction.group` — and flattening them made "Interrupt it"
                  (sends Esc, stopping a turn in progress) look exactly like "See the
                  changes" (2026-09-10). The ORDER is untouched: jump stays second, which
                  was decided on 2026-09-03 and is the reason it is not at the bottom. */}
              {groupsOf(m.actions).map(group => (
                <View
                  key={group[0].group}
                  style={[styles.actions, {borderColor: pal.divider, backgroundColor: pal.raised}]}>
                  {group.map((act, i) => {
                    // The one action that interrupts work in progress wears the attention
                    // colour. NOT red: red means "waiting on you" in this product, and a
                    // red button would collide with the state language (DESIGN §1).
                    const loud = act.key === 'stop' && !act.disabled;
                    return (
                      <TouchableOpacity
                        key={act.key}
                        testID={`${TestIds.agent.sheetAction}-${act.key}`}
                        accessibilityLabel={act.title}
                        activeOpacity={act.disabled ? 1 : 0.55}
                        disabled={act.disabled}
                        onPress={() => run(act.key)}
                        style={[
                          styles.action,
                          i > 0 && {borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: pal.divider},
                          act.disabled && styles.actionOff,
                        ]}>
                        <ActionIcon
                          name={icons[act.key]}
                          color={act.disabled ? pal.fg3 : loud ? ERRORED_COLOR : pal.fg2}
                        />
                        <View style={styles.actionText}>
                          <Text
                            style={[
                              styles.actionTitle,
                              {color: act.disabled ? pal.fg3 : loud ? (pal.bg.toLowerCase() === '#ffffff' || pal.bg.toLowerCase() === '#f2f2f7' ? LOUD_TEXT : ERRORED_COLOR) : pal.fg},
                            ]}>
                            {act.title}
                          </Text>
                          <Text style={[styles.actionSub, {color: pal.fg3}]} numberOfLines={2}>
                            {act.sub}
                          </Text>
                        </View>
                      </TouchableOpacity>
                    );
                  })}
                </View>
              ))}
            </ScrollView>
          </View>
        </Animated.View>
      </TouchableOpacity>
    </Modal>
  );
}

// The interrupting action's text. Darker than ERRORED_COLOR so it reads as a label on a
// white row rather than as a warning badge; the icon carries the amber.
const LOUD_TEXT = '#B45309';

const styles = StyleSheet.create({
  backdrop: {flex: 1, backgroundColor: 'rgba(0,0,0,0.55)', justifyContent: 'flex-end', alignItems: 'center'},
  sheetWrap: {width: '100%', maxWidth: 560},
  // maxHeight is set per render, in points — see useWindowDimensions above.
  sheet: {
    width: '100%',
    borderTopLeftRadius: 18, borderTopRightRadius: 18, borderWidth: StyleSheet.hairlineWidth,
    paddingHorizontal: 14, paddingTop: 8, paddingBottom: 30,
  },
  grabber: {width: 38, height: 5, borderRadius: 3, alignSelf: 'center', marginBottom: 14, opacity: 0.9},

  head: {flexDirection: 'row', alignItems: 'center', marginBottom: 12, gap: 11},
  headText: {flex: 1},
  where: {fontSize: 16, fontWeight: '700'},
  metaRow: {flexDirection: 'row', alignItems: 'center', gap: 8, marginTop: 2},
  status: {fontSize: 12.5, fontWeight: '600'},
  meta: {flex: 1, fontSize: 12.5},

  body: {flexGrow: 0},
  bodyInner: {paddingBottom: 4},
  task: {fontSize: 15, lineHeight: 21, marginBottom: 12},
  note: {fontSize: 13.5, lineHeight: 19, marginBottom: 12},

  options: {marginBottom: 14, gap: 8},
  option: {flexDirection: 'row', alignItems: 'flex-start', gap: 10, padding: 12, borderRadius: 14, borderWidth: 1},
  optionN: {fontSize: 15, fontWeight: '800', minWidth: 14, fontVariant: ['tabular-nums']},
  optionText: {flex: 1, fontSize: 15, lineHeight: 21},

  actions: {borderRadius: 14, borderWidth: StyleSheet.hairlineWidth, overflow: 'hidden', marginBottom: 8},
  action: {flexDirection: 'row', alignItems: 'center', gap: 12, paddingHorizontal: 13, paddingVertical: 11},
  actionOff: {opacity: 0.5},
  actionText: {flex: 1},
  actionTitle: {fontSize: 15, fontWeight: '600'},
  actionSub: {fontSize: 12.5, marginTop: 1, lineHeight: 17},
});
