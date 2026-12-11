import React, { useEffect, useState } from 'react';
import { Text, TouchableOpacity, View, StyleSheet } from 'react-native';
import type { HQMatter } from '../api/hqWorkspace';
import { buildHumanInputReplyPrompt } from '../ui/hqPrompt';
import { DisclosureChevron } from '../ui/DisclosureChevron';
import type { Palette } from '../ui/theme';

// A choice prepares a message in the existing composer. It never executes work.
export function HQHumanInputCard({
  matter,
  pal,
  zh,
  onReply,
}: {
  matter: HQMatter;
  pal: Palette;
  zh: boolean;
  onReply: (body: string) => void;
}) {
  const [impact, setImpact] = useState(false);
  useEffect(() => {
    setImpact(false);
  }, [matter.id]);
  if (matter.state !== 'needs-input') return null;
  const q = matter.user_input;
  const label = q?.answer_id
    ? zh
      ? '答复已保存'
      : 'Reply saved'
    : !q
    ? zh
      ? '待 HQ 明确问题'
      : 'HQ needs to clarify'
    : q.kind === 'manual'
    ? zh
      ? '请你操作'
      : 'Your action needed'
    : q.kind === 'information'
    ? zh
      ? '请你补充'
      : 'A detail is missing'
    : zh
    ? '请你选择'
    : 'Your decision needed';
  return (
    <View
      testID="hq-current-human-request"
      style={[
        s.card,
        { backgroundColor: pal.surface, borderColor: pal.divider },
      ]}
    >
      <Text style={[s.label, { color: pal.fg2 }]}>{label}</Text>
      <Text style={[s.prompt, { color: pal.fg }]}>
        {q?.prompt ||
          (zh
            ? '这条旧记录没有具体问题和选项，需要 HQ 先核对是否仍需你处理。'
            : 'This older record has no specific question. HQ needs to check whether it still needs your input.')}
      </Text>
      {q && !q.answer_id && (
        <>
          {!!q.why && <Text style={[s.body, { color: pal.fg }]}>{q.why}</Text>}
          {!!q.impact && (
            <>
              <TouchableOpacity
                accessibilityRole="button"
                accessibilityState={{ expanded: impact }}
                onPress={() => setImpact(!impact)}
                style={[s.button, s.toggleRow]}
              >
                <Text style={{ color: pal.fg2 }}>
                  {zh ? '范围与影响' : 'Scope and impact'}
                </Text>
                <DisclosureChevron open={impact} prose color={pal.fg2} />
              </TouchableOpacity>
              {impact && (
                <Text style={[s.body, { color: pal.fg2 }]}>{q.impact}</Text>
              )}
            </>
          )}
          <View style={s.choices}>
            {[...(q.choices || []), zh ? '自行答复' : 'Write a reply'].map(
              (choice, i) => (
                <TouchableOpacity
                  key={i}
                  accessibilityRole="button"
                  onPress={() =>
                    onReply(
                      buildHumanInputReplyPrompt({
                        prompt: q.prompt,
                        choice:
                          i === (q.choices || []).length ? undefined : choice,
                        zh,
                      }),
                    )
                  }
                  style={[
                    s.button,
                    s.choice,
                    {
                      borderWidth: StyleSheet.hairlineWidth,
                      borderColor: pal.divider,
                    },
                  ]}
                >
                  <Text style={{ color: pal.fg }}>{choice}</Text>
                </TouchableOpacity>
              ),
            )}
          </View>
          <Text style={[s.label, { color: pal.fg2 }]}>
            {zh
              ? '选择后会填入输入框，由你确认发送。'
              : 'Choose to prepare a reply, then send it.'}
          </Text>
        </>
      )}
      {!!q?.answer_id && (
        <Text style={[s.body, { color: pal.fg2 }]}>
          {zh
            ? '回复已保存，等待 HQ 处理。'
            : 'Reply saved. Waiting for HQ.'}
        </Text>
      )}
    </View>
  );
}
const s = StyleSheet.create({
  card: {
    padding: 14,
    gap: 8,
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 12,
  },
  label: { fontSize: 12, lineHeight: 18 },
  prompt: { fontSize: 17, lineHeight: 24, fontWeight: '600' },
  body: { fontSize: 15, lineHeight: 22 },
  choices: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  choice: { borderRadius: 8 },
  button: {
    minHeight: 44,
    paddingHorizontal: 12,
    paddingVertical: 10,
    justifyContent: 'center',
  },
  toggleRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'flex-start',
    gap: 6,
  },
});
