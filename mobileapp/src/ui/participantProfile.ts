import type {Agent} from '../api/types';
import type {TranscriptTurn, TranscriptSender} from '../api/client';

import type {ParticipantProfile, ProfileFact} from '../api/types';
export type {ParticipantProfile, ProfileFact} from '../api/types';
export interface ProfileTarget {kind: 'human' | 'agent' | 'sender'; agent: Agent; turn?: TranscriptTurn; sender?: TranscriptSender}

import presentation from './participantPresentation.json';
const labels: Record<string, string[]> = presentation.labels;
export function factLabel(key: string, zh: boolean): string {return labels[key]?.[zh ? 1 : 0] ?? key;}
// These are display aliases, not provider identity normalization. Custom IDs stay literal.
const providerBrands = new Map([['openai', 'OpenAI'], ['anthropic', 'Anthropic'], ['deepseek', 'DeepSeek'], ['deepseek-official', 'DeepSeek'], ['deepseek-account', 'DeepSeek Account'], ['google', 'Google']]);
export function factValue(fact: ProfileFact, zh = false): string {
  if (fact.key === 'provider') {
    const k = fact.value.toLowerCase();
    if (k === 'deepseek-account') return zh ? 'DeepSeek 账户' : 'DeepSeek Account';
    return providerBrands.get(k) ?? fact.value;
  }
  return fact.value;
}
export function factSourceLabel(source: string, zh: boolean): string {
  const sources: Record<string, [string, string]> = {
    session_log: ['Session log', '本会话日志'], verified_binding: ['Verified client binding', '已核验的客户端绑定'],
    session_rate_limits: ['Rate limits recorded in this session', '本会话当时的额度记录'],
    runtime_package: ['Runtime package', '运行实例加载包'], native_hook: ['Native hook', '原生 hook'],
  };
  return sources[source]?.[zh ? 1 : 0] ?? (zh ? '已记录来源' : 'Recorded source');
}
export function displayFacts(profile?: ParticipantProfile): ProfileFact[] {
  return (profile?.facts ?? []).filter(f => labels[f.key] && f.value).sort((a, b) => Object.keys(labels).indexOf(a.key) - Object.keys(labels).indexOf(b.key));
}
// Source session and time, rather than an array index, survive prepended history.
export function turnIdentity(turn: TranscriptTurn, index: number): string {
  if (turn.record_id) return `${turn.session_id ?? turn.agent ?? ''}:${turn.record_id}`;
  return `${turn.session_id ?? turn.agent ?? ''}:${turn.time ?? `index-${index}`}:${turn.prompt.slice(0, 64)}`;
}
