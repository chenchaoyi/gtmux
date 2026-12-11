// Canonical structured HQ prefill prompt builders shared across Mobile & iPad surfaces.
// Context is formatted as a Markdown blockquote (`> ...`), separated by a blank line
// (`\n\n`) from an explicit user reply cue so users immediately see where to type.

export interface HQPrefill {
  text: string;
  at: number;
}

function quoteLines(raw: string): string[] {
  return raw
    .split(/\r?\n/)
    .map(line => line.trim())
    .filter(line => line.length > 0)
    .map(line => `> ${line}`);
}

/**
 * Formats an HQ prefill prompt with blockquote context lines, a blank line separator,
 * and an explicit trailing user prompt cue (preserving trailing whitespace on `prompt`).
 */
export function buildHQStructuredPrompt(
  header: string,
  lines: string[],
  prompt: string,
): string {
  const quoted = [
    ...quoteLines(header),
    ...lines.flatMap(quoteLines),
  ];
  if (quoted.length === 0) return prompt;
  return `${quoted.join('\n')}\n\n${prompt}`;
}

export interface InsightsReviewPromptParams {
  scope?: string;
  reviewID?: string;
  headline?: string;
  friction?: string[];
  actions?: string[];
  zh: boolean;
}

export function buildInsightsReviewPrompt({
  scope,
  reviewID,
  headline,
  friction,
  actions,
  zh,
}: InsightsReviewPromptParams): string {
  const meta = [reviewID?.trim(), scope?.trim()].filter(Boolean).join(' · ');
  const cleanHeadline = headline?.trim();
  const cleanFriction = (friction ?? []).map(item => item.trim()).filter(Boolean);
  const cleanActions = (actions ?? []).map(item => item.trim()).filter(Boolean);
  const sep = zh ? '；' : '; ';

  if (zh) {
    const header = `**【会话洞察 · 深度复盘】**${meta ? `（${meta}）` : ''}`;
    const lines: string[] = [];
    if (cleanHeadline) lines.push(cleanHeadline);
    if (cleanFriction.length > 0) lines.push(`主要摩擦：${cleanFriction.join(sep)}`);
    if (cleanActions.length > 0) lines.push(`可执行建议：${cleanActions.join(sep)}`);
    return buildHQStructuredPrompt(header, lines, '我的想法 / 问题：');
  }

  const header = `**[Session Insights · Coaching Review]**${meta ? ` (${meta})` : ''}`;
  const lines: string[] = [];
  if (cleanHeadline) lines.push(cleanHeadline);
  if (cleanFriction.length > 0) lines.push(`Key friction: ${cleanFriction.join(sep)}`);
  if (cleanActions.length > 0) lines.push(`Suggested actions: ${cleanActions.join(sep)}`);
  return buildHQStructuredPrompt(header, lines, 'My thoughts / question: ');
}

export interface InsightsRecommendationPromptParams {
  scope?: string;
  topic?: string;
  title: string;
  lesson?: string;
  evidence?: string;
  zh: boolean;
}

export function buildInsightsRecommendationPrompt({
  scope,
  topic,
  title,
  lesson,
  evidence,
  zh,
}: InsightsRecommendationPromptParams): string {
  const meta = [scope?.trim(), topic?.trim()].filter(Boolean).join(' · ');
  const cleanTitle = title.trim();
  const cleanLesson = lesson?.trim();
  const cleanEvidence = evidence?.trim();

  if (zh) {
    const header = `**【会话洞察 · 建议】**${meta ? `（${meta}）` : ''}${cleanTitle}`;
    const lines: string[] = [];
    if (cleanLesson) lines.push(`建议规则：${cleanLesson}`);
    if (cleanEvidence) lines.push(`依据：${cleanEvidence}`);
    return buildHQStructuredPrompt(header, lines, '我的想法 / 问题：');
  }

  const header = `**[Session Insights · Recommendation]**${meta ? ` (${meta})` : ''}${cleanTitle ? ` ${cleanTitle}` : ''}`;
  const lines: string[] = [];
  if (cleanLesson) lines.push(`Proposed lesson: ${cleanLesson}`);
  if (cleanEvidence) lines.push(`Evidence: ${cleanEvidence}`);
  return buildHQStructuredPrompt(header, lines, 'My thoughts / question: ');
}

export interface BoardDecisionReplyPromptParams {
  number: string | number;
  headline: string;
  zh: boolean;
}

export function buildBoardDecisionReplyPrompt({
  number,
  headline,
  zh,
}: BoardDecisionReplyPromptParams): string {
  const cleanHeadline = headline.trim();
  if (zh) {
    const header = `**【态势板 · 待定 #${number}】**${cleanHeadline}`;
    return buildHQStructuredPrompt(header, [], '我的回复：');
  }
  const header = `**[Situation Board · Decision #${number}]**${cleanHeadline ? ` ${cleanHeadline}` : ''}`;
  return buildHQStructuredPrompt(header, [], 'My reply: ');
}

export function buildBoardRefreshPrompt(zh: boolean): string {
  if (zh) {
    return buildHQStructuredPrompt(
      '**【态势板 · 刷新核对】**',
      ['目标：核对当前在线窗格与态势板，更新过期或未入板的状态。'],
      '请核对并更新态势板。',
    );
  }
  return buildHQStructuredPrompt(
    '**[Situation Board · Refresh]**',
    ['Goal: Reconcile against the current live fleet and update any stale or missing panes.'],
    'Please reconcile and update the situation board. ',
  );
}

export interface KnowledgeRefinePromptParams {
  entryID: string;
  title?: string;
  zh: boolean;
}

export function buildKnowledgeRefinePrompt({
  entryID,
  title,
  zh,
}: KnowledgeRefinePromptParams): string {
  const cleanID = entryID.trim();
  const cleanTitle = title?.trim() ?? '';
  if (zh) {
    const header = `**【知识库 · 精炼整理】**${cleanID}${cleanTitle ? ` — ${cleanTitle}` : ''}`;
    return buildHQStructuredPrompt(
      header,
      [
        '目标：改为两段式结构——顶部保留 2–3 条简明核心规则，其余历史排查经过与出处归并到「## 证据与历史」（最多保留 3 条代表性记录）；若该条目已随版本修复或不再适用，请直接建议退休并说明原因。',
      ],
      '请帮我精炼整理这条知识：',
    );
  }
  const header = `**[Knowledge · Refine]** ${cleanID}${cleanTitle ? ` — ${cleanTitle}` : ''}`;
  return buildHQStructuredPrompt(
    header,
    [
      'Goal: Restructure into two parts — top 2–3 concise core rules, with remaining incident logs and citations consolidated under "## Evidence & history" (at most 3 representative entries). If it is already obsolete or fixed in a newer version, recommend retiring it with a brief reason.',
    ],
    'Please refine this knowledge entry. ',
  );
}

export interface KnowledgeWriteupPromptParams {
  pendingCount: number;
  zh: boolean;
}

export function buildKnowledgeWriteupPrompt({
  pendingCount,
  zh,
}: KnowledgeWriteupPromptParams): string {
  if (zh) {
    return buildHQStructuredPrompt(
      `**【知识库 · 待整理笔记】**共 ${pendingCount} 条候选笔记`,
      ['来源：gtmux capture --list'],
      '请整理知识库中这些待处理的候选笔记：',
    );
  }
  return buildHQStructuredPrompt(
    `**[Knowledge · Pending Notes]** ${pendingCount} pending`,
    ['Source: gtmux capture --list'],
    'Please review and write up these pending captured notes. ',
  );
}

export interface HumanInputReplyPromptParams {
  prompt: string;
  choice?: string;
  zh: boolean;
}

export function buildHumanInputReplyPrompt({
  prompt,
  choice,
  zh,
}: HumanInputReplyPromptParams): string {
  const cleanChoice = choice?.trim() ?? '';
  if (zh) {
    return buildHQStructuredPrompt(
      '**【事项 · 待你答复】**',
      [prompt],
      cleanChoice ? `我的回复：${cleanChoice}` : '我的回复：',
    );
  }
  return buildHQStructuredPrompt(
    '**[Matter · Human Input]**',
    [prompt],
    cleanChoice ? `My reply: ${cleanChoice}` : 'My reply: ',
  );
}

export interface MatterTitlePromptParams {
  title: string;
  zh: boolean;
}

export function buildMatterGuidancePrompt({
  title,
  zh,
}: MatterTitlePromptParams): string {
  const cleanTitle = title.trim();
  if (zh) {
    return buildHQStructuredPrompt(
      `**【事项 · 补充指示】**${cleanTitle}`,
      [],
      '补充指示：',
    );
  }
  return buildHQStructuredPrompt(
    `**[Matter · Guidance]** ${cleanTitle}`,
    [],
    'My guidance: ',
  );
}

export function buildMatterAskPrompt({
  title,
  zh,
}: MatterTitlePromptParams): string {
  const cleanTitle = title.trim();
  if (zh) {
    return buildHQStructuredPrompt(
      `**【事项 · 询问 HQ】**${cleanTitle}`,
      [],
      '我的问题：',
    );
  }
  return buildHQStructuredPrompt(
    `**[Matter · Ask HQ]** ${cleanTitle}`,
    [],
    'My question: ',
  );
}

export function buildMatterStatusCheckPrompt({
  title,
  zh,
}: MatterTitlePromptParams): string {
  const cleanTitle = title.trim();
  if (zh) {
    return buildHQStructuredPrompt(
      `**【事项 · 进度核查】**${cleanTitle}`,
      ['格式：目标与结论 → 当前进展与卡点 → 是否需要我介入。'],
      '请核查最新进展并给我一份简洁简报。',
    );
  }
  return buildHQStructuredPrompt(
    `**[Matter · Status Check]** ${cleanTitle}`,
    ['Format: Goal & verdict → current progress & blockers → whether my input is needed.'],
    'Please check the latest status and reply with a concise briefing. ',
  );
}

export interface MatterLifecyclePromptParams {
  title: string;
  action: 'completed' | 'closed' | 'open';
  zh: boolean;
}

export function buildMatterLifecyclePrompt({
  title,
  action,
  zh,
}: MatterLifecyclePromptParams): string {
  const cleanTitle = title.trim();
  if (action === 'completed') {
    if (zh) {
      return buildHQStructuredPrompt(
        `**【事项 · 标记完成】**${cleanTitle}`,
        ['操作：核验结果并将该事项标记为已完成。'],
        '请核验并将此事项标记为已完成。',
      );
    }
    return buildHQStructuredPrompt(
      `**[Matter · Complete]** ${cleanTitle}`,
      ['Action: Verify deliverables and mark this matter as completed.'],
      'Please verify and mark this matter as completed. ',
    );
  }
  if (action === 'closed') {
    if (zh) {
      return buildHQStructuredPrompt(
        `**【事项 · 结束事项】**${cleanTitle}`,
        ['操作：结束事项，不再继续跟进。'],
        '请结束事项，不再继续跟进。',
      );
    }
    return buildHQStructuredPrompt(
      `**[Matter · Close]** ${cleanTitle}`,
      ['Action: Close this matter and stop following up.'],
      'Please close this matter and stop following up. ',
    );
  }
  if (zh) {
    return buildHQStructuredPrompt(
      `**【事项 · 继续跟进】**${cleanTitle}`,
      ['操作：重新开启并继续跟进该事项。'],
      '请重新开启并继续跟进此事项。',
    );
  }
  return buildHQStructuredPrompt(
    `**[Matter · Reopen]** ${cleanTitle}`,
    ['Action: Reopen this matter and continue following up.'],
    'Please reopen and continue following this matter. ',
  );
}

export interface PaneAskPromptParams {
  paneID: string;
  zh: boolean;
}

export function buildPaneAskPrompt({
  paneID,
  zh,
}: PaneAskPromptParams): string {
  const cleanPane = paneID.trim();
  if (zh) {
    return buildHQStructuredPrompt(
      `**【窗格 · ${cleanPane}】**`,
      [],
      '我的问题：',
    );
  }
  return buildHQStructuredPrompt(
    `**[Pane · ${cleanPane}]**`,
    [],
    'My question: ',
  );
}
