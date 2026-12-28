import type {ChildProcess} from 'child_process';
import {appiumServerUrl} from './capabilities';

export function startupBudget(env: NodeJS.ProcessEnv = process.env): number {
  return env.GTMUX_E2E_CAPTURE_CI === '1' ? 180_000 : 60_000;
}

// Jest skips globalTeardown if globalSetup throws. Cover everything from
// recording the process ID through opening the session with the same cleanup.
export async function startSession<T>(
  server: Pick<ChildProcess, 'pid' | 'exitCode' | 'signalCode' | 'once'>,
  record: (pid: number) => void,
  open: () => Promise<T>,
  timeoutMs = startupBudget(),
): Promise<T> {
  let spawnError: Error | undefined;
  server.once('error', err => { spawnError = err; });
  const pid = server.pid;
  if (!pid) throw new Error('[e2e] Appium failed to spawn (no PID)');
  const assertRunning = () => {
    if (spawnError) throw spawnError;
    if (server.exitCode != null || server.signalCode != null) {
      throw new Error(`[e2e] Appium exited before session startup (${server.exitCode ?? server.signalCode})`);
    }
  };
  try {
    record(pid);
    const deadline = Date.now() + timeoutMs;
    let last = 'no response';
    while (Date.now() < deadline) {
      assertRunning();
      const abort = new AbortController();
      const timer = setTimeout(() => abort.abort(), Math.min(3000, deadline - Date.now()));
      let ready = false;
      try {
        const res = await fetch(`${appiumServerUrl}/status`, {signal: abort.signal});
        if (res.ok) {
          const data = await res.json() as {value?: {ready?: boolean}};
          ready = data.value?.ready === true;
          last = 'not ready';
        } else {
          last = `HTTP ${res.status}`;
          await res.body?.cancel();
        }
      } catch (err) {
        last = String(err);
      } finally {
        clearTimeout(timer);
      }
      assertRunning();
      if (ready && Date.now() < deadline) return await open();
      const remaining = deadline - Date.now();
      if (remaining > 0) await new Promise(r => setTimeout(r, Math.min(250, remaining)));
    }
    throw new Error(`[e2e] Appium not ready after ${timeoutMs}ms (last: ${last})`);
  } catch (err) {
    if (server.exitCode == null && server.signalCode == null) {
      try {
        process.kill(-pid, 'SIGKILL');
      } catch {
        // The detached process group already exited.
      }
    }
    throw err;
  }
}
