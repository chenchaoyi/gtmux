import type {PaneCommand, PaneCommandCatalog, PaneSkill} from '../api/client';

export interface InlineSlashTrigger {
  mode: 'slash' | 'skills';
  query: string;
  raw: string;
}

export type InlineSlashItem =
  | {type: 'command'; cmd: PaneCommand}
  | {type: 'skill'; skill: PaneSkill; prefix: string};

export interface InlineSlashFilterResult {
  items: InlineSlashItem[];
  totalMatches: number;
}

const SLASH_TOKEN_RE = /^\/([A-Za-z0-9._:-]*)$/;
const SKILL_TOKEN_RE = /^\$([A-Za-z0-9._:-]*)$/;

export function parseInlineSlashTrigger(
  raw: string,
  hasStagedCommand = false,
): InlineSlashTrigger | null {
  if (hasStagedCommand || !raw || /[\r\n]/.test(raw)) return null;
  const trimmed = raw.trim();
  const slashMatch = SLASH_TOKEN_RE.exec(trimmed);
  if (slashMatch) {
    return {mode: 'slash', query: slashMatch[1].toLowerCase(), raw: trimmed};
  }
  const skillMatch = SKILL_TOKEN_RE.exec(trimmed);
  if (skillMatch) {
    return {mode: 'skills', query: skillMatch[1].toLowerCase(), raw: trimmed};
  }
  return null;
}

export function filterInlineSlashItems(
  catalog: PaneCommandCatalog | null,
  trigger: InlineSlashTrigger,
  limit = 8,
): InlineSlashFilterResult {
  const effective = catalog ?? {commands: [], skills: [], skill_prefix: '/'};
  const prefix = effective.skill_prefix || '/';
  const q = trigger.query;
  const matched: InlineSlashItem[] = [];

  if (trigger.mode === 'slash') {
    const cmdPrefix: InlineSlashItem[] = [];
    const cmdSub: InlineSlashItem[] = [];
    for (const cmd of effective.commands ?? []) {
      const slug = cmd.slash.replace(/^\//, '').toLowerCase();
      const hay = `${cmd.slash} ${cmd.title} ${cmd.title_zh ?? ''} ${cmd.description} ${cmd.description_zh ?? ''}`.toLowerCase();
      if (!q || slug.startsWith(q)) cmdPrefix.push({type: 'command', cmd});
      else if (hay.includes(q)) cmdSub.push({type: 'command', cmd});
    }
    matched.push(...cmdPrefix, ...cmdSub);
  }

  const skillPrefix: InlineSlashItem[] = [];
  const skillSub: InlineSlashItem[] = [];
  for (const skill of effective.skills ?? []) {
    const slug = skill.slug.toLowerCase();
    const hay = `${slug} ${skill.name} ${skill.description}`.toLowerCase();
    if (!q || slug.startsWith(q)) skillPrefix.push({type: 'skill', skill, prefix});
    else if (hay.includes(q)) skillSub.push({type: 'skill', skill, prefix});
  }
  matched.push(...skillPrefix, ...skillSub);

  return {
    items: matched.slice(0, limit),
    totalMatches: matched.length,
  };
}
