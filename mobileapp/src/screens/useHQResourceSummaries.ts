import { useEffect, useRef, useState } from 'react';
import {
  ApiError,
  GtmuxClient,
  HQBoard,
  InsightsReport,
  KnowledgeIndex,
  UsageReport,
  isAuthError,
} from '../api/client';
import { createReadTask, startReadPolling } from '../state/readTask';
import { USAGE_READ_TIMEOUT_MS } from './usageFailure';

export type ResourceReading<T> = { value?: T; failed?: boolean };
export type HQResourceReadings = {
  board: ResourceReading<HQBoard>;
  knowledge: ResourceReading<KnowledgeIndex>;
  usage: ResourceReading<UsageReport | null>;
  insights?: ResourceReading<InsightsReport | null>;
};
const empty = (): HQResourceReadings => ({
  board: {},
  knowledge: {},
  usage: {},
  insights: {},
});

// Independent, owner-only read lanes: a slow usage request never holds up the
// other summaries. Never poll behind the console or publish a retired identity.
export function useHQResourceSummaries(
  client: GtmuxClient,
  active: boolean,
  onUnauthorized: () => void,
) {
  const [record, setRecord] = useState<{
    client: GtmuxClient;
    value: HQResourceReadings;
  } | null>(null);
  const refresh = useRef(() => {});
  useEffect(() => {
    refresh.current = () => {};
    if (!active) {
      setRecord(null);
      return;
    }
    let retired = false;
    const update = <K extends keyof HQResourceReadings>(
      key: K,
      value: HQResourceReadings[K],
    ) => {
      if (!retired)
        setRecord(old => ({
          client,
          value: {
            ...(old?.client === client ? old.value : empty()),
            [key]: value,
          },
        }));
    };
    const failed = (key: keyof HQResourceReadings, error: unknown) => {
      if (retired) return;
      if (isAuthError(error)) {
        retired = true;
        tasks.forEach(task => task.dispose());
        setRecord(null);
        onUnauthorized();
      } else
        setRecord(old => {
          const value = old?.client === client ? old.value : empty();
          return {
            client,
            value: { ...value, [key]: { ...(value[key] ?? {}), failed: true } },
          };
        });
    };
    const tasks = [
      createReadTask(
        signal => client.hqBoard(signal),
        value => update('board', { value }),
        { onError: error => failed('board', error) },
      ),
      createReadTask(
        signal => client.hqKnowledge(signal),
        value => update('knowledge', { value }),
        { onError: error => failed('knowledge', error) },
      ),
      createReadTask(
        signal => client.usage(signal),
        value => update('usage', { value }),
        { timeoutMs: USAGE_READ_TIMEOUT_MS, onError: error => failed('usage', error) },
      ),
    ];
    if (typeof client.insights === 'function') {
      tasks.push(
        createReadTask(
          async signal => {
            try {
              return await client.insights({ days: 30 }, signal);
            } catch (error) {
              if (
                error instanceof ApiError &&
                (error.status === 404 || error.status === 501 || error.status === 503)
              ) {
                return null;
              }
              throw error;
            }
          },
          value => update('insights', { value }),
          { onError: error => failed('insights', error) },
        ),
      );
    }
    refresh.current = () => tasks.forEach(task => task.run());
    const stops = tasks.map(task => startReadPolling(task, 30_000));
    return () => {
      retired = true;
      refresh.current = () => {};
      stops.forEach(stop => stop());
    };
  }, [client, active, onUnauthorized]);
  return {
    readings: active && record?.client === client ? record.value : empty(),
    refresh,
  };
}
