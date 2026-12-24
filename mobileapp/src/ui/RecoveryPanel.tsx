import React, {useState} from 'react';
import {StyleSheet, Text, TouchableOpacity, View} from 'react-native';
import Svg, {Path} from 'react-native-svg';
import {DisclosureChevron} from './DisclosureChevron';
import {ReloadIcon} from './Icons';
import {LoadingMark} from './LoadingMark';
import {MONO_FONT, type Palette} from './theme';

const symbols = {
  connection: 'M9 3H5a2 2 0 0 0-2 2v10a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-4M12 17v4M8 21h8M15 3l6 6m0-6-6 6',
  access: 'M6 10h12a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2v-7a2 2 0 0 1 2-2zM7 10V7a5 5 0 0 1 10 0v3M12 14v3',
  time: 'M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0M12 7v5l3 2',
  report: 'M4 4v16h16M9 15v-4m5 4V5m5 10V9',
  sessions: 'M3 5h18v14H3zM9 5v14M12 10l2 2-2 2m4 0h2',
  document: 'M5 3h9l5 5v13H5zM14 3v5h5M9 12h6m-6 4h4',
};
type Action = {label: string; onPress: () => void; id?: string; accessibleName?: string; retry?: boolean};
type Props = {
  pal: Palette; icon: keyof typeof symbols; title: string; body: string;
  inline?: boolean; primary?: Action; secondary?: Action; busy?: boolean; note?: string; alert?: boolean;
  diagnostics?: {id: string; label: string; text: string}; id?: string;
};

/** Callers own request state and authorization. Only disclosure is local. */
export function RecoveryPanel({pal, icon, title, body, primary, secondary, note, diagnostics, busy, id, inline, alert = true}: Props) {
  const [expanded, setExpanded] = useState(false);
  return <View testID={id} style={[styles.panel, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
    <View style={styles.head}>
      <View accessible={false} style={[styles.symbol, {backgroundColor: pal.raised}]}>
        <Svg width={22} height={22} viewBox="0 0 24 24" fill="none">
          <Path d={symbols[icon]} stroke={pal.accentInk} strokeWidth={1.7} strokeLinecap="round" strokeLinejoin="round" />
        </Svg>
      </View>
      <Text accessibilityRole={alert ? 'alert' : 'header'} style={[styles.title, {color: pal.fg}]}>{title}</Text>
    </View>
    <Text style={[styles.body, {color: pal.fg2}]}>{body}</Text>
    {!!note && <Text style={[styles.note, {color: pal.fg2}]}>{note}</Text>}
    {(primary || secondary || diagnostics) && <View style={styles.actions}>
      {primary && <TouchableOpacity testID={primary.id} accessibilityRole="button" accessibilityLabel={primary.accessibleName ?? primary.label}
        disabled={!!busy} accessibilityState={{busy: !!busy, disabled: !!busy}} onPress={busy ? undefined : primary.onPress}
        style={[styles.control, {backgroundColor: busy || inline ? pal.raised : pal.accentFill}]}>
        {busy ? <LoadingMark size={16} color={pal.fg2} accessible={false} /> : primary.retry && <ReloadIcon size={16} color={inline ? pal.accentInk : '#fff'} />}
        <Text style={[styles.action, {color: busy ? pal.fg2 : inline ? pal.fg : '#fff'}]}>{primary.label}</Text>
      </TouchableOpacity>}
      {secondary && <TouchableOpacity testID={secondary.id} accessibilityRole="button" onPress={secondary.onPress} style={styles.link}>
        <Text style={[styles.action, {color: pal.accentInk}]}>{secondary.label}</Text>
      </TouchableOpacity>}
      {diagnostics && <TouchableOpacity testID={diagnostics.id} accessibilityRole="button" accessibilityState={{expanded}}
        onPress={() => setExpanded(open => !open)} style={styles.link}>
        <Text style={[styles.action, {color: pal.fg2}]}>{diagnostics.label}</Text>
        <DisclosureChevron open={expanded} color={pal.fg2} />
      </TouchableOpacity>}
    </View>}
    {expanded && diagnostics && <Text selectable style={[styles.detail, {color: pal.fg2, backgroundColor: pal.raised}]}>{diagnostics.text}</Text>}
  </View>;
}

const styles = StyleSheet.create({
  panel: {width: '100%', maxWidth: 520, alignSelf: 'center', borderRadius: 16, borderWidth: StyleSheet.hairlineWidth, padding: 16, gap: 12},
  head: {flexDirection: 'row', alignItems: 'center', gap: 12},
  symbol: {width: 40, height: 40, borderRadius: 12, alignItems: 'center', justifyContent: 'center'},
  title: {flex: 1, fontSize: 17, lineHeight: 23, fontWeight: '700'},
  body: {fontSize: 14, lineHeight: 21},
  note: {fontSize: 13, lineHeight: 18, fontWeight: '500'},
  actions: {flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', gap: 8},
  control: {flexDirection: 'row', alignItems: 'center', justifyContent: 'center', minHeight: 44, maxWidth: '100%', gap: 8, paddingHorizontal: 16, paddingVertical: 8, borderRadius: 10},
  link: {flexDirection: 'row', alignItems: 'center', justifyContent: 'center', minHeight: 44, maxWidth: '100%', paddingHorizontal: 8, gap: 4},
  action: {fontSize: 14, fontWeight: '600', flexShrink: 1, lineHeight: 20},
  detail: {fontFamily: MONO_FONT, padding: 12, borderRadius: 8, fontSize: 12, lineHeight: 18},
});
