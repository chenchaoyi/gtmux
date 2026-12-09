import React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import type { HQMatter, HQWorkspace } from '../api/hqWorkspace';
import { DisclosureChevron } from '../ui/DisclosureChevron';
import { SIcon } from '../ui/SettingsIcons';
import { Palette, StatusColor } from '../ui/theme';
import { distinctQuestionPrompt, matterPreview, matterStatus } from './hqWorkspaceModel';

// A matter's current state and a saved change are different facts. The stamp
// always names the former; the byline dates the actual update, never a receipt.
export function HQBriefCard({
  matter,
  preview,
  byline,
  zh,
  pal,
  onPress,
  testID,
  wide,
  solo,
  compactStamp,
  conversations,
}: {
  matter: HQMatter;
  preview?: string;
  byline?: string;
  zh: boolean;
  pal: Palette;
  onPress: () => void;
  testID?: string;
  wide?: boolean;
  /** Single card in a wide grid spans the full row instead of capping at half width. */
  solo?: boolean;
  /** Omit the redundant status stamp row when the parent section already states it. */
  compactStamp?: boolean;
  conversations?: HQWorkspace['conversations'];
}) {
  const assessment = matterPreview(matter.assessment ?? '');
  const question =
    matter.state === 'needs-input' ? matter.user_input : undefined;
  const body = question
    ? distinctQuestionPrompt(matter.title, question.prompt)
    : matter.state === 'needs-input'
    ? zh
      ? 'HQ 尚未写清当前问题，需要先核对这条旧记录。'
      : 'HQ needs to clarify whether this older record still needs your input.'
    : assessment || matterPreview(preview ?? '');
  const needsInput =
    matter.state === 'needs-input' && !!question && !question.answer_id;
  return (
    <TouchableOpacity
      testID={testID}
      accessibilityRole="button"
      onPress={onPress}
      style={[
        s.card,
        wide && !solo && s.wide,
        wide && solo && s.wideSolo,
        {
          backgroundColor: pal.surface,
          borderColor: pal.divider,
          borderLeftColor: needsInput ? StatusColor.waiting : pal.divider,
        },
      ]}
    >
      {compactStamp ? (
        <View style={s.compactTitleRow}>
          <Text numberOfLines={2} style={[s.title, s.compactTitle, { color: pal.fg }]}>
            {matter.title}
          </Text>
          <DisclosureChevron open={false} color={pal.fg2} />
        </View>
      ) : (
        <>
          <View style={s.head}>
            <SIcon
              name={
                needsInput
                  ? 'info'
                  : matter.state === 'completed'
                  ? 'check'
                  : 'history'
              }
              size={16}
              color={needsInput ? StatusColor.waiting : pal.fg2}
            />
            <Text
              style={[
                s.stamp,
                { color: needsInput ? StatusColor.waiting : pal.fg2 },
              ]}
            >
              {matterStatus(matter, zh, conversations)}
            </Text>
            <DisclosureChevron open={false} color={pal.fg2} />
          </View>
          <Text numberOfLines={2} style={[s.title, { color: pal.fg }]}>
            {matter.title}
          </Text>
        </>
      )}
      {!!body && (
        <View style={s.brief}>
          {matter.state !== 'needs-input' && !!assessment && (
            <Text style={[s.caption, { color: pal.fg2 }]}>
              {zh ? '当前判断' : 'Current assessment'}
            </Text>
          )}
          <Text numberOfLines={3} style={[s.body, { color: pal.fg }]}>
            {body}
          </Text>
        </View>
      )}
      {!!question && !question.answer_id && (
        <Text numberOfLines={2} style={[s.body, { color: pal.fg2 }]}>
          {question.why}
        </Text>
      )}
      {!!byline && <Text style={[s.byline, { color: pal.fg2 }]}>{byline}</Text>}
    </TouchableOpacity>
  );
}
const s = StyleSheet.create({
  card: {
    padding: 15,
    gap: 9,
    borderWidth: StyleSheet.hairlineWidth,
    borderLeftWidth: 3,
    borderRadius: 12,
    minWidth: 0,
  },
  wide: { flexGrow: 1, flexBasis: '30%', minWidth: 240, maxWidth: '49%' },
  wideSolo: { width: '100%' },
  head: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  compactTitleRow: { flexDirection: 'row', alignItems: 'flex-start', gap: 8 },
  compactTitle: { flex: 1 },
  stamp: { flex: 1, fontSize: 12, lineHeight: 18, fontWeight: '600' },
  title: { fontSize: 16, lineHeight: 23, fontWeight: '600' },
  brief: { gap: 3 },
  caption: { fontSize: 12, lineHeight: 18 },
  body: { fontSize: 14, lineHeight: 21 },
  byline: { fontSize: 12, lineHeight: 18, fontVariant: ['tabular-nums'] },
});
