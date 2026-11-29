import AsyncStorage from '@react-native-async-storage/async-storage';

export const USAGE_HIDDEN_AGENTS_KEY = 'gtmux.usage.hiddenAgents.v1';

export async function loadHiddenUsageAgents(): Promise<string[] | null> {
  try {
    const raw = await AsyncStorage.getItem(USAGE_HIDDEN_AGENTS_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) return null;
    return parsed.filter((x): x is string => typeof x === 'string' && x.length > 0);
  } catch {
    return null;
  }
}

export async function saveHiddenUsageAgents(keys: string[]): Promise<void> {
  try {
    const uniq = Array.from(new Set(keys.filter(Boolean))).sort();
    if (uniq.length === 0) {
      await AsyncStorage.removeItem(USAGE_HIDDEN_AGENTS_KEY);
      return;
    }
    await AsyncStorage.setItem(USAGE_HIDDEN_AGENTS_KEY, JSON.stringify(uniq));
  } catch {
    // Best-effort local preference; never block rendering.
  }
}
