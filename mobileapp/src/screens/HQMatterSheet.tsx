import React, { useEffect, useRef, useState } from 'react';
import {
  Alert,
  Modal,
  ScrollView,
  Text,
  TouchableOpacity,
  View,
} from 'react-native';
import { SafeAreaProvider, SafeAreaView } from 'react-native-safe-area-context';
import {LoadingMark} from '../ui/LoadingMark';
import { ApiError, isAuthError } from '../api/client';
import type { HQMatterDetail } from '../api/hqWorkspace';
import { useAgents } from '../state/AgentsContext';
import { useWorkspace } from '../state/WorkspaceContext';
import { createReadTask, startReadPolling } from '../state/readTask';
import { nativeDocumentPreview } from '../documents/nativePreview';
import { DocumentError, documentErrorMessage } from '../documents/references';
import { MarkdownView } from '../ui/MarkdownView';
import { buildMatterAskPrompt } from '../ui/hqPrompt';
import { BRAND, ERRORED_COLOR, StatusColor, Palette } from '../ui/theme';
import { MODAL_ORIENTATIONS } from '../ui/modalOrientations';
import { useModalEscape } from '../keys/useModalEscape';
import { HQHumanInputCard } from './HQHumanInputCard';
import {
  decisionBadgeLabel,
  guidancePrompt,
  lifecyclePrompt,
  liveParticipant,
  resolveDecisionStatus,
  statusCheckPrompt,
  summarizeMatterBriefing,
} from './hqWorkspaceModel';
import { HQWorkspaceStyles as s } from './hqWorkspaceStyles';

export function HQMatterSheet({
  id,
  pal,
  zh,
  onClose,
  onTalk,
}: {
  id: string;
  pal: Palette;
  zh: boolean;
  onClose: () => void;
  onTalk: (title: string) => void;
}) {
  const { client, agents } = useAgents(),
    { select } = useWorkspace();
  useModalEscape(true, onClose);
  const [record, setRecord] = useState<{
    client: typeof client;
    detail: HQMatterDetail;
  } | null>(null);
  const [expandedReports, setExpandedReports] = useState<Set<string>>(
    new Set(),
  );
  const [expandedDecisions, setExpandedDecisions] = useState<Set<string>>(
    new Set(),
  );
  const [expandBriefing, setExpandBriefing] = useState(false);
  const [failed, setFailed] = useState(false),
    [before, setBefore] = useState(0);
  const retry = useRef<() => void>(() => {});
  const detail = record?.client === client ? record.detail : null;
  const t = (en: string, cn: string) => (zh ? cn : en);
  useEffect(() => {
    const task = createReadTask(
      signal => client.hqMatter(id, before, signal),
      value => {
        setRecord({ client, detail: value });
        setFailed(false);
      },
      {
        onError: error => {
          setFailed(true);
          if (
            isAuthError(error) ||
            (error instanceof ApiError && error.status === 404)
          )
            setRecord(null);
        },
      },
    );
    retry.current = task.run;
    return startReadPolling(task, 10000);
  }, [client, id, before]);
  const colors = {
    text: pal.fg,
    dim: pal.fg2,
    code: pal.fg,
    codeBg: pal.raised,
    border: pal.divider,
    link: BRAND,
  };
  const openFile = (
    reference: string,
    source?: { session_id: string; home_id?: string },
  ) => {
    const showError = (error: unknown) =>
      Alert.alert(
        t('File preview', '文件预览'),
        documentErrorMessage(
          error instanceof DocumentError ? error.reason : 'failed',
          zh,
        ),
      );
    const session = source ?? agents.find(a => a.role === 'supervisor');
    if (!session?.session_id) {
      showError(new DocumentError('unsupported'));
      return;
    }
    try {
      nativeDocumentPreview
        .open(
          client.documentRequest(
            reference,
            session.session_id,
            session.home_id ?? '',
            zh ? 'zh' : 'en',
          ),
        )
        .catch(showError);
    } catch (error) {
      showError(error);
    }
  };

  return (
    <Modal
      visible
      animationType="slide"
      presentationStyle="pageSheet"
      supportedOrientations={MODAL_ORIENTATIONS}
      onRequestClose={onClose}
    >
      <SafeAreaProvider>
        <SafeAreaView
          testID="hq-matter-sheet-safe-area"
          edges={['top', 'bottom', 'left', 'right']}
          style={[s.root, { backgroundColor: pal.bg }]}
        >
          <View style={[s.header, { borderBottomColor: pal.divider }]}>
          <Text
            accessibilityRole="header"
            style={[s.matterTitle, { color: pal.fg }]}
          >
            {t('Matter', '事项')}
          </Text>
          <TouchableOpacity
            accessibilityRole="button"
            accessibilityLabel={t('Close matter', '关闭事项')}
            onPress={onClose}
            style={s.icon}
          >
            <Text style={[s.buttonText, { color: pal.fg2 }]}>
              {t('Close', '关闭')}
            </Text>
          </TouchableOpacity>
        </View>
        <ScrollView key={before} contentContainerStyle={[s.content, s.reading]}>
          {failed && (
            <TouchableOpacity
              accessibilityRole="button"
              onPress={() => retry.current()}
              style={s.notice}
            >
              <Text style={{ color: pal.fg2 }}>
                {t(
                  'Couldn’t refresh this matter. Tap to retry.',
                  '事项暂时无法刷新，轻点重试。',
                )}
              </Text>
            </TouchableOpacity>
          )}
          {before > 0 && (
            <TouchableOpacity
              accessibilityRole="button"
              onPress={() => {
                setRecord(null);
                setBefore(0);
              }}
              style={s.more}
            >
              <Text style={{ color: pal.fg2 }}>
                {t('Back to latest updates', '返回最新进展')}
              </Text>
            </TouchableOpacity>
          )}
          {!detail && !failed && (
            <LoadingMark color={pal.fg2} style={s.loading} />
          )}
          {detail && (() => {
            const briefing = summarizeMatterBriefing(
              detail.matter,
              detail.projection?.briefing,
              agents,
              zh,
            );
            const accent = briefing.isNeedsInput
              ? StatusColor.waiting
              : briefing.isStale
              ? ERRORED_COLOR
              : briefing.isActive
              ? BRAND
              : briefing.health === 'terminal'
              ? StatusColor.idle
              : pal.fg2;
            const actionBadge = briefing.isNeedsInput
              ? t('Decision needed', '请你拍板')
              : briefing.humanActionNeeded
              ? t('Review suggested', '建议你介入')
              : briefing.health === 'terminal'
              ? t('Ended', '已收口')
              : t('No action needed', '暂无需介入');
            const isActiveMatter =
              detail.matter.state === 'open' ||
              detail.matter.state === 'needs-input';
            const confirmLifecycle = (target: 'completed' | 'closed') => {
              const title =
                target === 'completed'
                  ? t(
                      `Mark “${detail.matter.title}” as completed?`,
                      `确认将「${detail.matter.title}」标记为已完成？`,
                    )
                  : t(
                      `Close “${detail.matter.title}”?`,
                      `确认结束事项「${detail.matter.title}」？`,
                    );
              const body =
                target === 'completed'
                  ? t(
                      'This prepares a completion instruction in HQ chat for you to review and send.',
                      '这会在 HQ 对话输入框填入标记完成指令，由你确认后发送。',
                    )
                  : t(
                      'This prepares a close instruction in HQ chat for you to review and send.',
                      '这会在 HQ 对话输入框填入结束事项指令，由你确认后发送。',
                    );
              Alert.alert(title, body, [
                { text: t('Cancel', '取消'), style: 'cancel' },
                {
                  text:
                    target === 'completed'
                      ? t('Mark completed', '标记完成')
                      : t('Close matter', '结束事项'),
                  style: target === 'closed' ? 'destructive' : 'default',
                  onPress: () =>
                    onTalk(lifecyclePrompt(detail.matter.title, target, zh)),
                },
              ]);
            };
            const briefingBody = briefing.summaryText;
            const longBriefing = !!briefingBody && briefingBody.length > 240;
            return (
            <>
              <Text style={[s.heroTitle, { color: pal.fg }]}>
                {detail.matter.title}
              </Text>
              <HQHumanInputCard
                matter={detail.matter}
                pal={pal}
                zh={zh}
                onReply={text => onTalk(text)}
              />
              <View
                testID="hq-matter-briefing-card"
                style={[
                  s.briefingCard,
                  {
                    backgroundColor: pal.surface,
                    borderColor:
                      briefing.isStale || briefing.isNeedsInput
                        ? accent
                        : pal.divider,
                  },
                ]}
              >
                <View style={s.briefingHead}>
                  <Text
                    testID="hq-briefing-status-line"
                    style={[
                      s.briefingStatus,
                      {
                        color:
                          briefing.isStale || briefing.isNeedsInput
                            ? accent
                            : pal.fg,
                      },
                    ]}
                  >
                    {briefing.statusLine}
                  </Text>
                  <View
                    style={[
                      s.badge,
                      { borderColor: briefing.humanActionNeeded ? accent : pal.divider },
                    ]}
                  >
                    <Text
                      testID="hq-briefing-action-badge"
                      style={[
                        s.badgeText,
                        { color: briefing.humanActionNeeded ? accent : pal.fg2 },
                      ]}
                    >
                      {actionBadge}
                    </Text>
                  </View>
                </View>
                {briefingBody ? (
                  <>
                    <MarkdownView
                      source={
                        longBriefing && !expandBriefing
                          ? clipMarkdownPreview(briefingBody, 240)
                          : briefingBody
                      }
                      openFile={ref => openFile(ref)}
                      colors={colors}
                      fontSize={15}
                      calmEmphasis
                    />
                    {longBriefing && (
                      <TouchableOpacity
                        accessibilityRole="button"
                        accessibilityState={{ expanded: expandBriefing }}
                        onPress={() => setExpandBriefing(!expandBriefing)}
                        style={s.more}
                      >
                        <Text style={{ color: pal.fg2 }}>
                          {expandBriefing
                            ? t('Show less', '收起简报')
                            : t('Show full briefing', '展开完整简报')}
                        </Text>
                      </TouchableOpacity>
                    )}
                  </>
                ) : (
                  <Text style={[s.meta, { color: pal.fg2 }]}>
                    {t(
                      'No summary recorded yet. Tap Check latest status to ask HQ for a briefing.',
                      '尚无当前评估，可点击「核查最新进度」向 HQ 获取最新进展简报。',
                    )}
                  </Text>
                )}
                {!!briefing.nextStep && (
                  <Text style={[s.meta, { color: pal.fg2 }]}>
                    {t('Next: ', '下一步：')}
                    {briefing.nextStep}
                  </Text>
                )}
              </View>
              <View testID="hq-matter-action-bar" style={s.actionBar}>
                {isActiveMatter ? (
                  <>
                    <TouchableOpacity
                      testID="hq-action-check-status"
                      accessibilityRole="button"
                      onPress={() =>
                        onTalk(statusCheckPrompt(detail.matter.title, zh))
                      }
                      style={[
                        s.actionButton,
                        { backgroundColor: pal.surface, borderColor: pal.divider },
                      ]}
                    >
                      <Text style={[s.actionText, { color: pal.fg }]}>
                        {t('Check latest status', '核查最新进度')}
                      </Text>
                    </TouchableOpacity>
                    <TouchableOpacity
                      testID="hq-action-add-guidance"
                      accessibilityRole="button"
                      onPress={() =>
                        onTalk(guidancePrompt(detail.matter.title, zh))
                      }
                      style={[
                        s.actionButton,
                        { backgroundColor: pal.surface, borderColor: pal.divider },
                      ]}
                    >
                      <Text style={[s.actionText, { color: pal.fg }]}>
                        {t('Add guidance', '补充指示')}
                      </Text>
                    </TouchableOpacity>
                    <TouchableOpacity
                      testID="hq-action-mark-completed"
                      accessibilityRole="button"
                      onPress={() => confirmLifecycle('completed')}
                      style={[
                        s.actionButton,
                        { backgroundColor: pal.surface, borderColor: pal.divider },
                      ]}
                    >
                      <Text style={[s.actionText, { color: pal.fg }]}>
                        {t('Mark completed', '标记完成')}
                      </Text>
                    </TouchableOpacity>
                    <TouchableOpacity
                      testID="hq-action-close-matter"
                      accessibilityRole="button"
                      onPress={() => confirmLifecycle('closed')}
                      style={[
                        s.actionButton,
                        { backgroundColor: pal.surface, borderColor: pal.divider },
                      ]}
                    >
                      <Text style={[s.actionText, { color: pal.fg2 }]}>
                        {t('Close matter', '结束事项')}
                      </Text>
                    </TouchableOpacity>
                  </>
                ) : (
                  <TouchableOpacity
                    testID="hq-action-reopen-matter"
                    accessibilityRole="button"
                    onPress={() =>
                      onTalk(lifecyclePrompt(detail.matter.title, 'open', zh))
                    }
                    style={[
                      s.actionButton,
                      { backgroundColor: pal.surface, borderColor: pal.divider },
                    ]}
                  >
                    <Text style={[s.actionText, { color: pal.fg }]}>
                      {t('Continue following', '继续跟进')}
                    </Text>
                  </TouchableOpacity>
                )}
              </View>
              <Text
                accessibilityRole="header"
                style={[s.sectionTitle, { color: pal.fg }]}
              >
                {t('Participants', '参与者')}
              </Text>
              <View
                style={[
                  s.card,
                  { backgroundColor: pal.surface, borderColor: pal.divider },
                ]}
              >
                {detail.matter.participants.length === 0 && (
                  <Text style={[s.empty, { color: pal.fg2 }]}>
                    {t('No linked sessions.', '尚未关联会话。')}
                  </Text>
                )}
                {detail.matter.participants.map(a => {
                  const agent = liveParticipant(a, agents);
                  return (
                    <TouchableOpacity
                      key={a.id}
                      accessibilityRole="button"
                      disabled={!agent}
                      accessibilityState={{ disabled: !agent }}
                      onPress={() => {
                        if (agent) {
                          onClose();
                          select({
                            kind: agent.role === 'supervisor' ? 'hq' : 'pane',
                            agent,
                          });
                        }
                      }}
                      style={s.matter}
                    >
                      <Text style={[s.matterTitle, { color: pal.fg }]}>
                        {a.conversation.name}
                      </Text>
                      <Text style={[s.meta, { color: pal.fg2 }]}>
                        {a.conversation.agent} ·{' '}
                        {a.role === 'execution'
                          ? t('Executor', '执行')
                          : t('Reference', '参考')}
                        {a.until || a.removed_at
                          ? ` · ${t('Ended', '已结束')}`
                          : ''}
                      </Text>
                    </TouchableOpacity>
                  );
                })}
              </View>
              <View style={s.sectionHead}>
                <Text
                  accessibilityRole="header"
                  style={[s.sectionTitle, { color: pal.fg }]}
                >
                  {t('Updates', '进展与对话')}
                </Text>
                <TouchableOpacity
                  accessibilityRole="button"
                  onPress={() =>
                    onTalk(
                      buildMatterAskPrompt({
                        title: detail.matter.title,
                        zh,
                      }),
                    )
                  }
                  style={s.more}
                >
                  <Text style={[s.buttonText, { color: pal.fg2 }]}>
                    {t('Ask HQ', '询问 HQ')}
                  </Text>
                </TouchableOpacity>
              </View>
              {detail.message_earlier_available && detail.earlier_before && (
                <TouchableOpacity
                  accessibilityRole="button"
                  onPress={() => {
                    setRecord(null);
                    setBefore(detail.earlier_before!);
                  }}
                  style={s.more}
                >
                  <Text style={{ color: pal.fg2 }}>
                    {t('Earlier updates', '查看更早记录')}
                  </Text>
                </TouchableOpacity>
              )}
              {detail.messages.length === 0 && (
                <Text style={[s.empty, { color: pal.fg2 }]}>
                  {t('No updates recorded yet.', '暂无进展记录。')}
                </Text>
              )}
              {detail.messages.map(message => {
                const decStatus = resolveDecisionStatus(
                  message,
                  detail.matter,
                  detail.messages,
                );
                const decBadge = decisionBadgeLabel(decStatus, zh);
                if (decBadge) {
                  const isExpanded = expandedDecisions.has(message.id);
                  const firstLine =
                    message.body
                      .split('\n')
                      .map(line => line.trim())
                      .find(Boolean) ?? message.body;
                  return (
                    <View
                      key={message.id}
                      testID={`hq-historical-decision-${message.id}`}
                      style={[
                        s.historicalDecision,
                        {
                          backgroundColor: pal.surface,
                          borderColor: pal.divider,
                        },
                      ]}
                    >
                      <View style={s.briefingHead}>
                        <View style={[s.badge, { borderColor: pal.divider }]}>
                          <Text style={[s.badgeText, { color: pal.fg2 }]}>
                            {decBadge}
                          </Text>
                        </View>
                        <Text
                          numberOfLines={1}
                          style={[s.meta, s.flex, s.noTopMargin, { color: pal.fg2 }]}
                        >
                          {firstLine}
                        </Text>
                      </View>
                      <TouchableOpacity
                        accessibilityRole="button"
                        accessibilityState={{ expanded: isExpanded }}
                        onPress={() =>
                          setExpandedDecisions(prev => {
                            const next = new Set(prev);
                            next.has(message.id)
                              ? next.delete(message.id)
                              : next.add(message.id);
                            return next;
                          })
                        }
                        style={s.more}
                      >
                        <Text style={{ color: pal.fg2 }}>
                          {isExpanded
                            ? t('Hide old decision', '收起旧选择')
                            : t('Show old decision', '展开旧选择')}
                        </Text>
                      </TouchableOpacity>
                      {isExpanded && (
                        <View style={s.mutedDecisionBody}>
                          <MarkdownView
                            source={message.body}
                            openFile={ref =>
                              openFile(
                                ref,
                                message.target?.session_id
                                  ? message.target
                                  : undefined,
                              )
                            }
                            colors={colors}
                            fontSize={15}
                            selectable
                            clampProse
                            calmEmphasis
                          />
                        </View>
                      )}
                      <Text style={[s.meta, { color: pal.fg2 }]}>
                        {new Date(message.at * 1000).toLocaleString(
                          zh ? 'zh-CN' : 'en-US',
                        )}
                      </Text>
                    </View>
                  );
                }
                return (
                <View
                  key={message.id}
                  style={[s.update, { borderBottomColor: pal.divider }]}
                >
                  <Text style={[s.meta, { color: pal.fg2 }]}>
                    {message.speaker === 'hq' ? 'HQ' : t('You', '你')}
                    {message.delivery
                      ? ` · ${deliveryLabel(message.delivery, zh)}`
                      : ''}
                  </Text>
                  <MarkdownView
                    source={
                      message.speaker === 'hq' &&
                      message.body.length > 360 &&
                      !expandedReports.has(message.id)
                        ? clipMarkdownPreview(message.body, 360)
                        : message.body
                    }
                    openFile={ref =>
                      openFile(
                        ref,
                        message.target?.session_id ? message.target : undefined,
                      )
                    }
                    colors={colors}
                    fontSize={16}
                    selectable
                    clampProse
                    calmEmphasis
                  />
                  {message.speaker === 'hq' && message.body.length > 360 && (
                    <TouchableOpacity
                      accessibilityRole="button"
                      accessibilityState={{
                        expanded: expandedReports.has(message.id),
                      }}
                      onPress={() =>
                        setExpandedReports(prev => {
                          const next = new Set(prev);
                          next.has(message.id)
                            ? next.delete(message.id)
                            : next.add(message.id);
                          return next;
                        })
                      }
                      style={s.more}
                    >
                      <Text style={{ color: pal.fg2 }}>
                        {expandedReports.has(message.id)
                          ? t('Collapse record', '收起记录')
                          : t('Read full record', '展开完整记录')}
                      </Text>
                    </TouchableOpacity>
                  )}
                  {!!message.reply?.response && (
                    <View style={s.reply}>
                      <Text style={[s.meta, { color: pal.fg2 }]}>HQ</Text>
                      <MarkdownView
                        source={message.reply.response}
                        openFile={ref => openFile(ref, message.target)}
                        colors={colors}
                        fontSize={16}
                        selectable
                        clampProse
                        calmEmphasis
                      />
                    </View>
                  )}
                  <Text style={[s.meta, { color: pal.fg2 }]}>
                    {new Date(message.at * 1000).toLocaleString(
                      zh ? 'zh-CN' : 'en-US',
                    )}
                  </Text>
                </View>
                );
              })}
              {detail.warnings.length > 0 && (
                <Text style={[s.footnote, { color: pal.fg2 }]}>
                  {t(
                    'Some source records are unavailable. Saved updates remain visible.',
                    '部分来源暂时无法读取，已保存的进展仍可查看。',
                  )}
                </Text>
              )}
            </>
            );
          })()}
        </ScrollView>
        </SafeAreaView>
      </SafeAreaProvider>
    </Modal>
  );
}
export function clipMarkdownPreview(body: string, limit = 360): string {
  if (body.length <= limit) return body;
  let cut = limit;
  const paragraphBreak = body.lastIndexOf('\n\n', limit);
  const lineBreak = body.lastIndexOf('\n', limit);
  if (paragraphBreak >= Math.floor(limit * 0.5)) {
    cut = paragraphBreak;
  } else if (lineBreak >= Math.floor(limit * 0.5)) {
    cut = lineBreak;
  } else {
    const spaceBreak = body.lastIndexOf(' ', limit);
    if (spaceBreak >= Math.floor(limit * 0.7)) cut = spaceBreak;
  }
  let head = body.slice(0, cut).replace(/\s+$/, '');
  // Count triple-backtick fence lines so we never leave an unclosed code block.
  const lines = head.split('\n');
  let openFence = false;
  let lastFenceOffset = -1;
  let offset = 0;
  for (const line of lines) {
    if (/^\s*```/.test(line)) {
      if (!openFence) lastFenceOffset = offset;
      openFence = !openFence;
    }
    offset += line.length + 1;
  }
  if (openFence) {
    const beforeFence = lastFenceOffset > 0 ? head.slice(0, lastFenceOffset).replace(/\s+$/, '') : '';
    if (beforeFence.length >= Math.floor(limit * 0.35)) {
      return beforeFence + '\n\n…';
    }
    return head + '\n```\n…';
  }
  return head + '…';
}

function deliveryLabel(value: string, zh: boolean) {
  const labels: Record<string, string[]> = {
    pending: ['Queued', '待发送'],
    submitting: ['Sending', '正在发送'],
    delivered: ['Delivered', '已送达'],
    'accepted-queue': ['Queued by agent', '已进入会话队列'],
    uncertain: ['Delivery unconfirmed', '送达未确认'],
    cancelled: ['Cancelled', '已取消'],
  };
  return labels[value]?.[zh ? 1 : 0] ?? value;
}
