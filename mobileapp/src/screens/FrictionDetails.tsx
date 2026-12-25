import React, {useState} from 'react';
import {StyleSheet, Text, TouchableOpacity, View} from 'react-native';
import Clipboard from '@react-native-clipboard/clipboard';
import type {InsightsFrictionSession, InsightsToolStat} from '../api/client';
import {DisclosureChevron} from '../ui/DisclosureChevron';
import {Palette} from '../ui/theme';

export type FrictionScope = {
  days: number;
  agent?: string;
  draft?: (prompt: string) => void;
};

// Only identifiers and counts enter a draft. Error excerpts may contain arbitrary instructions.
function identifier(value?: string) {
  return value && /^[a-zA-Z0-9_.:-]{1,128}$/.test(value) ? value : '';
}

export function FrictionDetails({children, scope, item, pal, zh}: {
  children: React.ReactNode;
  scope: FrictionScope;
  item: InsightsFrictionSession | InsightsToolStat;
  pal: Palette;
  zh: boolean;
}) {
  const [expanded, setExpanded] = useState(false);
  const [copied, setCopied] = useState('');
  const t = (en: string, cn: string) => zh ? cn : en;
  const session = 'session_id' in item ? item : undefined;
  const tools = 'tool' in item ? [item] : item.failing_tools || [];
  const tool = tools[0];
  const errors = 'tool' in item ? item.errors : item.tool_errors;
  const loops = 'tool' in item ? item.loops : item.tool_loops;
  const canAct = !!(errors || loops || session);
  const scopeLabel = scope.days ? t(`Last ${scope.days} days`, `近 ${scope.days} 天`) : t('All time', '全部时间');
  const context = [scopeLabel, identifier(session?.agent || scope.agent) || t('All agents', '全部 Agent'), identifier(session?.session_id)].filter(Boolean).join(' · ');
  const sample = tool?.top_error || '';
  const action = /unexpected eof|stream reading|timeout|timed out/i.test(sample)
    ? t('Check connectivity and timeouts. Verify a read-only request completes without interruption.', '检查连接和超时设置，用只读请求验证响应能完整返回。')
    : /string to replace|has been modified|not unique/i.test(sample)
    ? t('Read the latest file, confirm a unique match and verify the diff only changes the intended block.', '重新读取文件，确认匹配唯一，核对差异只涉及目标段落。')
    : errors || loops
    ? t('Inspect the first failure and its inputs. Verify a minimal safe case succeeds before retrying.', '核对首次失败的输入和前置条件，用最小安全用例验证通过后再重试。')
    : t('Compare the request and corrections. Agree on one acceptance check and verify the result against it.', '对照原始要求和纠偏记录，提炼一条验收条件并核对结果。');
  const evidence = session
    ? t(`${errors} errors, ${loops} loops, ${session.corrections} corrections in ${session.prompts} prompts`, `${session.prompts} 条指令，${session.corrections} 次纠偏，${errors} 次失败，${loops} 次循环`)
    : t(`${errors}/${tool.calls} calls failed, ${loops} loops`, `${tool.calls} 次调用中 ${errors} 次失败，${loops} 次循环`);
  const focus = identifier(tool?.tool);
  const todo = `- [ ] ${t('Review', '排查')} ${focus || t('session', '会话')} · ${context}\n  ${evidence}\n  ${action}`;
  const body = [styles.body, {color: pal.fg2}];
  const label = [styles.label, {color: pal.fg}];
  return <View>
    <TouchableOpacity accessibilityRole="button" accessibilityState={{expanded}}
      testID={session ? 'friction-session-toggle' : 'friction-tool-toggle'}
      onPress={() => setExpanded(v => !v)} style={styles.row}>
      <View style={styles.content}>{children}</View>
      <DisclosureChevron open={expanded} color={pal.fg2} />
    </TouchableOpacity>
    {expanded && <View style={[styles.panel, {borderTopColor: pal.divider}]}>
      <Text selectable style={body}>{context}</Text>
      {session && <>
        <Text selectable style={body}>{[session.project, !identifier(session.session_id) && session.session_id, session.last_at && new Date(session.last_at * 1000).toLocaleString()].filter(Boolean).join(' · ')}</Text>
        <Text style={body}>{t(`Score ${session.friction_score}/100 · ${session.turns} turns · ${session.corrections} corrections`, `评分 ${session.friction_score}/100 · ${session.turns} 轮 · ${session.corrections} 次纠偏`)}</Text>
      </>}
      {tools.map(row => <View key={row.tool} style={styles.group}>
        <Text selectable style={label}>{row.tool} · {t(`${row.errors}/${row.calls} failed`, `失败 ${row.errors}/${row.calls}`)}</Text>
        {!!row.affected_sessions && <Text style={body}>{t(`${row.affected_sessions} sessions affected`, `影响 ${row.affected_sessions} 个会话`)}</Text>}
        {!!row.max_streak && <Text style={body}>{t(`Longest failure streak: ${row.max_streak}`, `最多连续失败 ${row.max_streak} 次`)}</Text>}
        {!!row.top_error && <Text selectable style={body}>{t('Error excerpt', '错误摘录')} · {row.top_error}</Text>}
      </View>)}
      {!!errors && !tool?.top_error && <Text style={body}>{t('No error excerpt in this index.', '索引中没有对应的错误摘录。')}</Text>}
      {!!loops && <Text style={body}>{t('Three or more consecutive failures of one tool count as one loop.', '同一工具连续失败至少三次计为一次循环。')}</Text>}
      {canAct && <>
        <Text style={label}>{t('Suggested task', '建议待办')}</Text>
        <Text selectable style={body}>{action}</Text>
        <View style={styles.actions}>
          <TouchableOpacity accessibilityRole="button" style={styles.button} onPress={() => {Clipboard.setString(todo); setCopied(todo);}}>
            <Text style={label}>{copied === todo ? t('Copied', '已复制') : t('Copy task', '复制待办')}</Text>
          </TouchableOpacity>
          {scope.draft && <TouchableOpacity accessibilityRole="button" testID="friction-draft" style={styles.button} onPress={() => scope.draft?.(todo)}>
            <Text style={label}>{t('Draft in HQ', '在 HQ 起草')}</Text>
          </TouchableOpacity>}
        </View>
      </>}
    </View>}
  </View>;
}

const styles = StyleSheet.create({
  row: {flexDirection: 'row', gap: 4, alignItems: 'center', minHeight: 44},
  content: {flex: 1, gap: 4},
  panel: {marginTop: 8, borderTopWidth: StyleSheet.hairlineWidth, paddingTop: 8, gap: 8},
  group: {gap: 4},
  body: {fontSize: 13, lineHeight: 19},
  label: {fontSize: 13, fontWeight: '600'},
  actions: {flexDirection: 'row', flexWrap: 'wrap', columnGap: 20},
  button: {minHeight: 44, justifyContent: 'center'},
});
