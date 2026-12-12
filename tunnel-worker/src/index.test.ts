// Unit test for the reaper's decision function (the abuse-cleanup logic). Pure, no
// network: pins WHICH tunnels the daily cron deletes so a threshold edit can't silently
// start reaping live tunnels. Zero deps: node's built-in test runner with type-strip —
//   node --experimental-strip-types --test src/index.test.ts
import { test, type TestContext } from "node:test";
import assert from "node:assert/strict";
import worker, {
  shouldReap,
  reconcileActiveCount,
  reapDevice,
  normalizeClientIP,
  allowDirectIPRequest,
  parseDirectIPRPM,
  resetDirectRateLimit,
  DIRECT_RATE_WINDOW_MS,
  MAX_DIRECT_TRACKED_IPS,
  type CFTunnel,
  type Env,
} from "./index.ts";

const NOW = Date.parse("2026-08-01T00:00:00Z");
const hoursAgo = (h: number) => new Date(NOW - h * 3600_000).toISOString();
const daysAgo = (d: number) => new Date(NOW - d * 86400_000).toISOString();

const offline = (extra: Partial<CFTunnel> = {}): CFTunnel => ({
  id: "1", name: "gtmux-abc", created_at: daysAgo(200), status: "down",
  conns_active_at: null, conns_inactive_at: daysAgo(3), connections: [], ...extra,
});

test("provider null active timestamp means offline, not never connected", () => {
  assert.equal(shouldReap(offline({ conns_inactive_at: hoursAgo(17) }), NOW, 24, 90), false);
  assert.equal(shouldReap(offline({ conns_inactive_at: daysAgo(91) }), NOW, 24, 90), true);
  assert.equal(shouldReap(offline({ conns_inactive_at: daysAgo(90) }), NOW, 24, 90), false);
});
test("only explicitly never-run instances use the 24-hour grace", () => {
  assert.equal(shouldReap(offline({ status: "inactive", conns_inactive_at: null, created_at: hoursAgo(48) }), NOW, 24, 90), true);
  assert.equal(shouldReap(offline({ status: "inactive", conns_inactive_at: null, created_at: hoursAgo(24) }), NOW, 24, 90), false);
});
test("long-running healthy/degraded tunnels and live connections are never reaped", () => {
  for (const status of ["healthy", "degraded", "unknown"]) {
    assert.equal(shouldReap(offline({ status, conns_active_at: daysAgo(150) }), NOW, 24, 90), false);
    assert.equal(shouldReap(offline({ status, conns_inactive_at: daysAgo(150) }), NOW, 24, 90), false);
  }
  assert.equal(shouldReap(offline({ connections: [{}], conns_inactive_at: daysAgo(150) }), NOW, 24, 90), false);
});
test("missing, inconsistent, invalid and future fields fail closed", () => {
  for (const extra of [
    { status: undefined }, { conns_active_at: undefined }, { connections: undefined },
    { conns_inactive_at: undefined }, { conns_inactive_at: "garbage" },
    { conns_inactive_at: daysAgo(-1) }, { conns_inactive_at: daysAgo(300) },
    { created_at: "garbage" }, { created_at: daysAgo(-1) }, { name: "other" },
  ]) assert.equal(shouldReap(offline(extra), NOW, 24, 90), false, JSON.stringify(extra));
});

const DEVICE = "device-standard-0001";
const record = { tunnelId: "existing-tunnel", label: "abcdefgh", hostname: "gtmux-abcdefgh.example.dev" };

// Exercise the actual HTTP handler with a fake Cloudflare API, not live resources.
function repairFixture(t: TestContext, options: {
  records?: unknown[]; fail?: "token" | "lookup" | "ingress" | "dns"; existing?: boolean;
  gone?: "missing" | "deleted" | "healthy" | "unavailable"; failNewToken?: boolean;
} = {}) {
  const calls: { method: string; path: string; body: any }[] = [];
  const writes: string[] = [];
  const store = new Map<string, string>(options.existing === false ? [] : [[DEVICE, JSON.stringify(record)]]);
  const env = {
    TUNNELS: {
      async get(key: string, format?: string) {
        const value = store.get(key) ?? null;
        return value && format === "json" ? JSON.parse(value) : value;
      },
      async put(key: string, value: string) { writes.push(key); store.set(key, value); },
    },
    REG_SECRET: "test-gate", CF_API_TOKEN: "test-provider-token", CF_ACCOUNT_ID: "account",
    CF_ZONE_ID: "zone", ZONE_NAME: "example.dev", LOCAL_SERVICE: "http://localhost:8765",
  } as unknown as Env;
  t.mock.method(globalThis, "fetch", async (input: string, init: RequestInit) => {
    const url = new URL(input);
    const method = init.method || "GET";
    calls.push({ method, path: url.pathname + url.search, body: init.body ? JSON.parse(String(init.body)) : undefined });
    let stage: string;
    let result: unknown;
    if (url.pathname.endsWith("/existing-tunnel") && method === "GET") {
      const missing = options.gone === "missing";
      const unavailable = options.gone === "unavailable";
      return Response.json({ success: !missing && !unavailable,
        result: { id: record.tunnelId, deleted_at: options.gone === "deleted" ? "2026-10-01T00:00:00Z" : null } },
        { status: missing ? 404 : unavailable ? 503 : 200 });
    }
    if (method === "GET" && url.pathname.endsWith("/cfd_tunnel")) { stage = "list"; result = []; }
    else if (method === "POST" && url.pathname.endsWith("/cfd_tunnel")) { stage = "create"; result = { id: "replacement-tunnel" }; }
    else if (url.pathname.endsWith("/token")) { stage = "token"; result = "connector"; }
    else if (url.pathname.endsWith("/configurations")) { stage = "ingress"; result = {}; }
    else if (method === "GET" && url.pathname.endsWith("/dns_records")) { stage = "lookup"; result = options.records || []; }
    else if (["POST", "PUT"].includes(method) && url.pathname.includes("/dns_records")) { stage = "dns"; result = {}; }
    else { throw new Error(`unexpected Cloudflare mutation: ${method} ${url.pathname}`); }
    const failed = options.fail === stage ||
      (stage === "token" && !!options.gone && url.pathname.includes("/existing-tunnel/")) ||
      (stage === "token" && options.failNewToken === true && url.pathname.includes("/replacement-tunnel/"));
    return Response.json({ success: !failed, result: failed ? undefined : result, errors: failed ? ["provider failed"] : [] }, { status: failed ? 503 : 200 });
  });
  const request = (force: boolean | string = true, recover = false) => new Request("https://control.example/provision", {
    method: "POST", headers: { "x-gtmux-reg": "test-gate", "Content-Type": "application/json" },
    body: JSON.stringify({ deviceId: DEVICE, ...(recover ? { recover: true } : { force }) }),
  });
  return { env, calls, writes, request, store, options };
}

test("force repairs missing DNS and ingress without replacing identity or hostname", async t => {
  const f = repairFixture(t);
  const response = await worker.fetch(f.request(), f.env);
  assert.equal(response.status, 200);
  assert.deepEqual(await response.json(), { hostname: record.hostname, url: `https://${record.hostname}`, token: "connector", repaired: true });
  assert.deepEqual(f.calls.map(c => c.method), ["GET", "GET", "PUT", "POST"]);
  assert.deepEqual(f.calls[2].body.config.ingress, [
    { hostname: record.hostname, service: "http://localhost:8765" }, { service: "http_status:404" },
  ]);
  assert.deepEqual(f.calls[3].body, { type: "CNAME", name: record.hostname, content: "existing-tunnel.cfargotunnel.com", proxied: true });
  assert.deepEqual(f.writes, [], "repair must not rotate the registry or count a new tunnel");
});

test("force refuses another tunnel CNAME even within Cloudflare", async t => {
  const f = repairFixture(t, { records: [{ id: "dns-id", name: record.hostname, type: "CNAME", content: "old-tunnel.cfargotunnel.com", proxied: false }] });
  assert.equal((await worker.fetch(f.request(), f.env)).status, 409);
  assert.deepEqual(f.calls.map(c => c.method), ["GET", "GET"]);
});

test("force leaves a healthy DNS record in place", async t => {
  const f = repairFixture(t, { records: [{ id: "dns-id", name: record.hostname, type: "CNAME", content: "existing-tunnel.cfargotunnel.com", proxied: true }] });
  assert.equal((await worker.fetch(f.request(), f.env)).status, 200);
  assert.deepEqual(f.calls.map(c => c.method), ["GET", "GET", "PUT"]);
});

test("force refuses unrelated DNS before changing ingress", async t => {
  const f = repairFixture(t, { records: [{ id: "foreign", name: record.hostname, type: "CNAME", content: "other.example.dev" }] });
  assert.equal((await worker.fetch(f.request(), f.env)).status, 409);
  assert.deepEqual(f.calls.map(c => c.method), ["GET", "GET"]);
});

for (const stage of ["token", "lookup", "ingress", "dns"] as const) {
  test(`force reports ${stage} failure without creating a replacement`, async t => {
    const f = repairFixture(t, { fail: stage });
    const response = await worker.fetch(f.request(), f.env);
    assert.equal(response.status, 502);
    assert.equal((await response.json() as { repaired?: boolean }).repaired, undefined);
    assert.deepEqual(f.writes, []);
    assert.ok(!f.calls.some(c => c.method === "POST" && c.path.endsWith("/cfd_tunnel")));
  });
}

test("force on an unregistered device does not provision new resources", async t => {
  const f = repairFixture(t, { existing: false });
  assert.equal((await worker.fetch(f.request(), f.env)).status, 409);
  assert.deepEqual(f.calls, []);
});

test("ordinary provisioning keeps the existing fast path", async t => {
  const f = repairFixture(t);
  const response = await worker.fetch(f.request(false), f.env);
  assert.equal(response.status, 200);
  assert.equal((await response.json() as { repaired?: boolean }).repaired, undefined);
  assert.deepEqual(f.calls.map(c => c.method), ["GET"]);
});

test("force must be boolean", async t => {
  const f = repairFixture(t);
  assert.equal((await worker.fetch(f.request("true"), f.env)).status, 400);
  assert.deepEqual(f.calls, []);
});

test("recovery repairs in place and returns its own acknowledgement", async t => {
  const f = repairFixture(t);
  const response = await worker.fetch(f.request(false, true), f.env);
  assert.equal(response.status, 200);
  const body = await response.json() as { recovered: boolean; repaired?: boolean; url: string };
  assert.equal(body.recovered, true);
  assert.equal(body.repaired, undefined);
  assert.equal(body.url, `https://${record.hostname}`);
  assert.deepEqual(f.writes, []);
});

for (const gone of ["missing", "deleted"] as const) {
  test(`recovery replaces a confirmed ${gone} tunnel with the same device identity`, async t => {
    const f = repairFixture(t, { gone });
    const response = await worker.fetch(f.request(false, true), f.env);
    assert.equal(response.status, 200);
    const body = await response.json() as { recovered: boolean; url: string };
    assert.equal(body.recovered, true);
    assert.equal(body.url, `https://${record.hostname}`, "the original pairing address survives old-bug deletion");
    assert.equal(JSON.parse(f.store.get(DEVICE)!).tunnelId, "replacement-tunnel");
    assert.equal(JSON.parse(f.store.get(DEVICE)!).pending, undefined);
    const create = f.calls.findIndex(c => c.method === "POST" && c.path.endsWith("/cfd_tunnel"));
    assert.ok(create > f.calls.findIndex(c => c.path.endsWith("/existing-tunnel")), "confirm deletion before creating anything");
  });
}

for (const gone of ["healthy", "unavailable"] as const) {
  test(`recovery never replaces a ${gone} tunnel after a token error`, async t => {
    const f = repairFixture(t, { gone });
    assert.equal((await worker.fetch(f.request(false, true), f.env)).status, 502);
    assert.ok(!f.calls.some(c => c.method === "POST"));
    assert.deepEqual(f.writes, []);
  });
}

test("a replacement without a usable token never overwrites the device registration", async t => {
  const f = repairFixture(t, { gone: "missing", failNewToken: true });
  const response = await worker.fetch(f.request(false, true), f.env);
  assert.equal(response.status, 502);
  const pending = JSON.parse(f.store.get(DEVICE)!);
  assert.equal(pending.tunnelId, record.tunnelId);
  assert.equal(pending.hostname, record.hostname);
  assert.equal(pending.pending.id, "replacement-tunnel");
  assert.ok(!f.calls.some(c => c.method === "POST" && c.path.includes("dns_records")));
  f.options.failNewToken = false;
  assert.equal((await worker.fetch(f.request(false, true), f.env)).status, 200);
  assert.equal(f.calls.filter(c => c.method === "POST" && c.path.endsWith("cfd_tunnel")).length, 1, "retry resumes the pending instance");
});

test("ordinary provisioning also refuses to replace a tunnel during a provider outage", async t => {
  const f = repairFixture(t, { gone: "unavailable" });
  assert.equal((await worker.fetch(f.request(false), f.env)).status, 502);
  assert.ok(!f.calls.some(c => c.method === "POST"));
});

// The authfile endpoint marks a complete answer, and only that (see AUTHFILE_HEADER).
test("the authfile endpoint vouches for its answer only when the registry exists", async () => {
  const store = new Map<string, string>();
  const kv = { get: async (k: string) => store.get(k) ?? null, put: async (k: string, v: string) => { store.set(k, v); } };
  const env = { DIRECT_CODES: kv, DIRECT_SYNC_TOKEN: "sync-secret", DIRECT_URL: "https://direct.example.dev" } as unknown as Env;
  const get = () => worker.fetch(new Request("https://api.example.dev/direct/authfile", { headers: { Authorization: "Bearer sync-secret" } }), env);

  let res = await get();
  assert.equal(res.status, 200);
  assert.deepEqual(await res.json(), {});
  assert.equal(res.headers.get("X-Gtmux-Authfile"), null, "no registry: an empty answer is not vouched for");

  store.set("registry:v1", JSON.stringify({ accounts: {} }));
  res = await get();
  assert.deepEqual(await res.json(), {});
  assert.equal(res.headers.get("X-Gtmux-Authfile"), "complete; server=default; accounts=0");

  store.set("registry:v1", JSON.stringify({ accounts: { "device-000000000001": { user: "u1", pass: "ab", port: 20001, code: "c", at: 1 } } }));
  res = await get();
  assert.equal(Object.keys(await res.json()).length, 1);
  assert.equal(res.headers.get("X-Gtmux-Authfile"), "complete; server=default; accounts=1");

  const denied = await worker.fetch(new Request("https://api.example.dev/direct/authfile", { headers: { Authorization: "Bearer wrong" } }), env);
  assert.equal(denied.status, 401);
  assert.equal(denied.headers.get("X-Gtmux-Authfile"), null);
});


for (const deletionSucceeds of [false, true]) {
  test(`reaper preserves identity and never drains connections; delete succeeds=${deletionSucceeds}`, async t => {
    const store = new Map([[DEVICE, JSON.stringify(record)], ["cap:active", "2"]]);
    const calls: string[] = [];
    const env = { ...repairFixture(t).env, TUNNELS: {
      get: async (key: string, format?: string) => { const v = store.get(key); return v ? format === "json" ? JSON.parse(v) : v : null; },
      put: async (key: string, value: string) => { store.set(key, value); },
    } } as unknown as Env;
    t.mock.method(globalThis, "fetch", async (input: string, init: RequestInit) => {
      const u = new URL(input); const method = init.method || "GET";
      calls.push(`${method} ${u.pathname}`);
      if (u.pathname.endsWith("existing-tunnel")) {
        if (method === "GET") return Response.json({ success: true, result: offline({ id: record.tunnelId, conns_inactive_at: daysAgo(100) }) });
        return Response.json({ success: deletionSucceeds }, { status: deletionSucceeds ? 200 : 409 });
      }
      if (u.pathname.endsWith("dns_records")) return Response.json({ success: true, result: [
        { id: "owned", type: "CNAME", name: record.hostname, content: `${record.tunnelId}.cfargotunnel.com` },
        { id: "foreign", type: "CNAME", name: record.hostname, content: "new-instance.cfargotunnel.com" },
      ] });
      if (u.pathname.endsWith("/owned")) return Response.json({ success: true });
      throw new Error("unexpected mutation");
    });
    assert.equal(await reapDevice(env, DEVICE), !deletionSucceeds);
    const saved = JSON.parse(store.get(DEVICE)!);
    assert.equal(saved.hostname, record.hostname);
    assert.equal(saved.tunnelId, record.tunnelId);
    assert.ok(!calls.some(c => c.includes("connections") || c.endsWith("foreign")));
    assert.equal(calls.some(c => c.startsWith("DELETE") && c.endsWith("owned")), deletionSucceeds);
    if (deletionSucceeds) assert.ok(calls.indexOf("DELETE /client/v4/accounts/account/cfd_tunnel/existing-tunnel") < calls.indexOf("DELETE /client/v4/zones/zone/dns_records/owned"));
  });
}

test("force never creates a replacement for a registered reclaimed instance", async t => {
  const f = repairFixture(t);
  f.store.set(DEVICE, JSON.stringify({ ...record, reaped: true }));
  assert.equal((await worker.fetch(f.request(), f.env)).status, 409);
  assert.deepEqual(f.calls, []);
});

for (const status of [401, 403, 429, 500]) {
  test(`provider HTTP ${status} is not proof of deletion`, async t => {
    const f = repairFixture(t);
    t.mock.method(globalThis, "fetch", async () => Response.json({ success: false }, { status }));
    assert.equal((await worker.fetch(f.request(false, true), f.env)).status, 502);
    assert.deepEqual(f.writes, []);
  });
}

test("an invalid deletion timestamp cannot authorize replacement", async t => {
  const f = repairFixture(t);
  t.mock.method(globalThis, "fetch", async () => Response.json({ success: true, result: { deleted_at: "not-a-date" } }));
  assert.equal((await worker.fetch(f.request(false, true), f.env)).status, 502);
  assert.deepEqual(f.writes, []);
});

test("affected existing Macs behind one NAT are not blocked by first-enrollment IP caps", async t => {
  const f = repairFixture(t, { gone: "deleted" });
  f.store.set("cap:ip:unknown", "5");
  assert.equal((await worker.fetch(f.request(false, true), f.env)).status, 200);
  assert.equal(f.store.get("cap:ip:unknown"), "5");
});

for (const complete of [true, false]) {
  test(`quota reconciliation never treats an interrupted list as an empty account; complete=${complete}`, async t => {
    const f = repairFixture(t);
    f.store.set("cap:active", "500");
    t.mock.method(globalThis, "fetch", async () => complete ?
      Response.json({ success: true, result: [{ name: "gtmux-owned" }, { name: "gtmux-unattributed" }, { name: "another-app" }] }) :
      Response.json({ success: false }, { status: 503 }));
    await reconcileActiveCount(f.env);
    assert.equal(f.store.get("cap:active"), complete ? "2" : "500");
    assert.deepEqual(f.writes, complete ? ["cap:active"] : []);
  });
}

test("a contended soft-counter write does not strand an already journaled replacement", async t => {
  const f = repairFixture(t, { gone: "deleted" });
  const put = f.env.TUNNELS.put.bind(f.env.TUNNELS);
  t.mock.method(f.env.TUNNELS, "put", async (key: string, value: string) => {
    if (key.startsWith("cap:")) throw new Error("KV write rate limit");
    await put(key, value);
  });
  assert.equal((await worker.fetch(f.request(false, true), f.env)).status, 200);
  assert.equal(JSON.parse(f.store.get(DEVICE)!).tunnelId, "replacement-tunnel");
});


test("abandoned pending replacements are reclaimed without removing the original route or identity", async t => {
  const f = repairFixture(t);
  f.store.set(DEVICE, JSON.stringify({ ...record, reaped: true,
    pending: { id: "pending-id", name: "gtmux-abcdefgh-operation", counted: true } }));
  f.store.set("cap:active", "1");
  const calls: string[] = [];
  t.mock.method(globalThis, "fetch", async (input: string, init: RequestInit) => {
    const url = new URL(input); const method = init.method || "GET";
    calls.push(`${method} ${url.pathname}`);
    if (url.pathname.endsWith("pending-id")) return Response.json({ success: true, result: offline({
      id: "pending-id", status: "inactive", conns_inactive_at: null, created_at: daysAgo(100),
    }) });
    if (url.pathname.endsWith("dns_records")) return Response.json({ success: true, result: [
      { id: "old-route", name: record.hostname, type: "CNAME", content: `${record.tunnelId}.cfargotunnel.com` },
    ] });
    throw new Error("unexpected route mutation");
  });
  assert.equal(await reapDevice(f.env, DEVICE), false);
  const saved = JSON.parse(f.store.get(DEVICE)!);
  assert.equal(saved.hostname, record.hostname);
  assert.equal(saved.tunnelId, record.tunnelId);
  assert.equal(saved.pending.id, undefined);
  assert.equal(f.store.get("cap:active"), "0");
  assert.deepEqual(calls.filter(c => c.startsWith("DELETE")), ["DELETE /client/v4/accounts/account/cfd_tunnel/pending-id"]);
});


test("a deletion response for a different instance cannot authorize replacing this device", async t => {
  const f = repairFixture(t);
  t.mock.method(globalThis, "fetch", async () => Response.json({ success: true,
    result: { id: "another-device-instance", deleted_at: "2026-01-01T00:00:00Z" } }));
  assert.equal((await worker.fetch(f.request(false, true), f.env)).status, 502);
  assert.deepEqual(f.writes, []);
});

test('incoming handlers reject oversized objects before KV or provider work', async () => {
  const oldFetch=globalThis.fetch;let io=0;
  globalThis.fetch=async()=>{io++;throw new Error('unexpected provider call');};
  const kv={get:async()=>{io++;throw new Error('unexpected KV read');},put:async()=>{io++;throw new Error('unexpected KV write');},list:async()=>{io++;throw new Error('unexpected KV list');}};
  const env={REG_SECRET:'fixture-gate',TUNNELS:kv,DIRECT_CODES:kv,DIRECT_URL:'https://fixture.invalid',CF_API_TOKEN:'fixture',CF_ACCOUNT_ID:'fixture',CF_ZONE_ID:'fixture',ZONE_NAME:'example.invalid'} as any;
  try {
    for(const route of ['/provision','/direct/redeem','/direct/servers','/direct/move']) {
      for(const headers of [{'Content-Length':'65537'},{'Content-Length':'1'},{}]) {
        const body=headers['Content-Length']==='65537'?'{}':'{"padding":"'+'a'.repeat(65536)+'"}';
        const response=await worker.fetch(new Request('https://fixture.invalid'+route,{method:'POST',headers:{'x-gtmux-reg':'fixture-gate',...headers},body}),env,{} as any);
        assert.equal(response.status,413,route);
      }
      for(const body of ['null','[]','{"code":42,"deviceId":42,"secret":42}']) {
        const response=await worker.fetch(new Request('https://fixture.invalid'+route,{method:'POST',headers:{'x-gtmux-reg':'fixture-gate'},body}),env,{} as any);
        assert.equal(response.status,400,route);
      }
    }
    assert.equal(io,0);
  }finally{globalThis.fetch=oldFetch;}
});

test("POST /direct/servers requires matching device secret to disclose current and code-reserved servers", async () => {
  const code = "gtd-0123456789abcdef01234567";
  const deviceId = "device-direct-0001";
  const store = new Map<string, string>([
    [code, JSON.stringify({ label: "paid" })],
    ["servers:v1", JSON.stringify({
      servers: [
        { id: "la", url: "https://la.example.dev", accepting: true, sync: "s-la" },
        { id: "vip", url: "https://vip.example.dev", codes: [code], sync: "s-vip" },
      ],
    })],
  ]);
  const kv = {
    get: async (k: string) => store.get(k) ?? null,
    put: async (k: string, v: string) => { store.set(k, v); },
    delete: async (k: string) => { store.delete(k); },
  };
  const env = { DIRECT_CODES: kv, DIRECT_URL: "https://la.example.dev" } as unknown as Env;

  const redeemed = await worker.fetch(new Request("https://api.example.dev/direct/redeem", {
    method: "POST",
    body: JSON.stringify({ code, deviceId, server: "vip" }),
  }), env);
  assert.equal(redeemed.status, 200);
  const { secret } = await redeemed.json() as { secret: string };

  // DeviceId alone must not reveal current server or vip server reserved for acct.code.
  const withoutSecret = await (await worker.fetch(new Request("https://api.example.dev/direct/servers", {
    method: "POST",
    body: JSON.stringify({ deviceId }),
  }), env)).json() as { servers: { id: string }[]; current?: string };
  assert.deepEqual(withoutSecret.servers.map(s => s.id), ["la"]);
  assert.equal(withoutSecret.current, undefined);

  // Wrong secret also returns only public servers with no existence oracle.
  const wrongSecret = await (await worker.fetch(new Request("https://api.example.dev/direct/servers", {
    method: "POST",
    body: JSON.stringify({ deviceId, secret: "dwrong:0000" }),
  }), env)).json() as { servers: { id: string }[]; current?: string };
  assert.deepEqual(wrongSecret.servers.map(s => s.id), ["la"]);
  assert.equal(wrongSecret.current, undefined);

  // Valid matching secret discloses both current and code-reserved servers.
  const withSecret = await (await worker.fetch(new Request("https://api.example.dev/direct/servers", {
    method: "POST",
    body: JSON.stringify({ deviceId, secret }),
  }), env)).json() as { servers: { id: string }[]; current?: string };
  assert.deepEqual(withSecret.servers.map(s => s.id), ["la", "vip"]);
  assert.equal(withSecret.current, "vip");
});

test("POST /direct/revoke enforces constant-time admin/sync bearer auth and removes minted accounts", async () => {
  const code = "gtd-abcdef0123456789abcdef01";
  const other = "gtd-999999998888888877777777";
  const store = new Map<string, string>([
    [code, JSON.stringify({ label: "revoke-me" })],
    [other, JSON.stringify({ label: "keep-me" })],
    ["servers:v1", JSON.stringify({
      servers: [{ id: "la", url: "https://la.example.dev", accepting: true, sync: "per-server-sync" }],
    })],
  ]);
  const kv = {
    get: async (k: string) => store.get(k) ?? null,
    put: async (k: string, v: string) => { store.set(k, v); },
    delete: async (k: string) => { store.delete(k); },
  };
  const baseEnv = { DIRECT_CODES: kv, DIRECT_URL: "https://la.example.dev" } as unknown as Env;

  // Unconfigured revoke returns 503.
  assert.equal((await worker.fetch(new Request("https://api.example.dev/direct/revoke", {
    method: "POST", headers: { Authorization: "Bearer anything" }, body: JSON.stringify({ code }),
  }), baseEnv)).status, 503);

  const env = { ...baseEnv, DIRECT_ADMIN_TOKEN: "admin-secret", DIRECT_SYNC_TOKEN: "legacy-sync" } as Env;
  await worker.fetch(new Request("https://api.example.dev/direct/redeem", {
    method: "POST", body: JSON.stringify({ code, deviceId: "device-revoke-0001" }),
  }), env);
  await worker.fetch(new Request("https://api.example.dev/direct/redeem", {
    method: "POST", body: JSON.stringify({ code: other, deviceId: "device-revoke-0002" }),
  }), env);

  // Per-server sync tokens and legacy sync token must not authorize revoke when DIRECT_ADMIN_TOKEN is set.
  for (const bad of ["", "per-server-sync", "legacy-sync", "admin-secret-extra"]) {
    const res = await worker.fetch(new Request("https://api.example.dev/direct/revoke", {
      method: "POST",
      headers: bad ? { Authorization: `Bearer ${bad}` } : {},
      body: JSON.stringify({ code }),
    }), env);
    assert.equal(res.status, 401);
  }

  const ok = await worker.fetch(new Request("https://api.example.dev/direct/revoke", {
    method: "POST",
    headers: { Authorization: "Bearer admin-secret" },
    body: JSON.stringify({ code }),
  }), env);
  assert.equal(ok.status, 200);
  assert.deepEqual(await ok.json(), { ok: true, code, removed: 1 });
  assert.equal(store.has(code), false);
  const reg = JSON.parse(store.get("registry:v1")!);
  assert.equal(Object.keys(reg.accounts).length, 1);
  assert.ok(reg.accounts["device-revoke-0002"]);
});

test("Standard provision caps normalize IPv6 /64 prefixes while unwrapping IPv4-mapped addresses", async t => {
  assert.equal(normalizeClientIP("2001:db8:abcd:12:1111:2222:3333:4444"), "2001:0db8:abcd:0012::/64");
  assert.equal(normalizeClientIP("2001:0DB8:ABCD:0012::1"), "2001:0db8:abcd:0012::/64");
  assert.equal(normalizeClientIP("2001:db8:abcd:12:ffff:ffff:ffff:ffff%eth0"), "2001:0db8:abcd:0012::/64");
  assert.equal(normalizeClientIP("::ffff:203.0.113.7"), "203.0.113.7");
  assert.equal(normalizeClientIP("203.0.113.7"), "203.0.113.7");
  assert.equal(normalizeClientIP("unknown"), "unknown");

  const f = repairFixture(t, { existing: false });
  f.env.PROVISION_IP_CAP = "2";
  const provisionFrom = (deviceId: string, ip: string) => worker.fetch(new Request("https://control.example/provision", {
    method: "POST",
    headers: { "x-gtmux-reg": "test-gate", "CF-Connecting-IP": ip, "Content-Type": "application/json" },
    body: JSON.stringify({ deviceId }),
  }), f.env);

  assert.equal((await provisionFrom("ipv6-device-000001", "2001:db8:cafe:42::1")).status, 200);
  assert.equal((await provisionFrom("ipv6-device-000002", "2001:db8:cafe:42:aaaa:bbbb:cccc:dddd")).status, 200);
  // Third new device from a different interface ID in the same /64 hits the 24h IP cap.
  const third = await provisionFrom("ipv6-device-000003", "2001:0DB8:CAFE:0042:9999:8888:7777:6666");
  assert.equal(third.status, 429);
  assert.equal(f.store.get("cap:ip:2001:0db8:cafe:0042::/64"), "2");
});

test("reapDevice fast-skips already-reaped non-pending tombstones with zero Cloudflare API calls", async t => {
  const f = repairFixture(t);
  f.store.set(DEVICE, JSON.stringify({ ...record, reaped: true }));
  t.mock.method(globalThis, "fetch", async () => {
    throw new Error("tombstone must not trigger Cloudflare API subrequests");
  });
  assert.equal(await reapDevice(f.env, DEVICE), false);
  assert.deepEqual(f.writes, []);
});

test("POST /provision fails closed with 503 when REG_SECRET is unset or empty and enforces constant-time x-gtmux-reg", async t => {
  const f = repairFixture(t);
  for (const regSecret of ["", undefined]) {
    const env = { ...f.env, REG_SECRET: regSecret as unknown as string };
    for (const header of [undefined, "", "test-gate"]) {
      const res = await worker.fetch(new Request("https://control.example/provision", {
        method: "POST",
        headers: { ...(header !== undefined ? { "x-gtmux-reg": header } : {}), "Content-Type": "application/json" },
        body: JSON.stringify({ deviceId: DEVICE }),
      }), env);
      assert.equal(res.status, 503);
    }
  }
  for (const bad of [undefined, "", "test-gat", "test-gate-extra"]) {
    const res = await worker.fetch(new Request("https://control.example/provision", {
      method: "POST",
      headers: { ...(bad !== undefined ? { "x-gtmux-reg": bad } : {}), "Content-Type": "application/json" },
      body: JSON.stringify({ deviceId: DEVICE }),
    }), f.env);
    assert.equal(res.status, 401);
  }
  assert.deepEqual(f.calls, []);
  const ok = await worker.fetch(f.request(false), f.env);
  assert.equal(ok.status, 200);
});

test("GET /direct/authfile and /direct/users require strict Bearer prefix", async () => {
  const store = new Map<string, string>([
    ["registry:v1", JSON.stringify({ accounts: {} })],
  ]);
  const kv = {
    get: async (k: string) => store.get(k) ?? null,
    put: async (k: string, v: string) => { store.set(k, v); },
    delete: async (k: string) => { store.delete(k); },
  };
  const env = {
    DIRECT_CODES: kv,
    DIRECT_URL: "https://la.example.dev",
    DIRECT_SYNC_TOKEN: "sync-secret-123",
  } as unknown as Env;

  for (const path of ["/direct/authfile", "/direct/users"]) {
    // Raw token without "Bearer " prefix must be rejected with 401.
    const raw = await worker.fetch(new Request(`https://api.example.dev${path}`, {
      headers: { Authorization: "sync-secret-123" },
    }), env);
    assert.equal(raw.status, 401, `${path} accepted raw non-Bearer token`);

    // Lowercase "bearer " prefix or missing header must also be rejected with 401.
    const lower = await worker.fetch(new Request(`https://api.example.dev${path}`, {
      headers: { Authorization: "bearer sync-secret-123" },
    }), env);
    assert.equal(lower.status, 401, `${path} accepted lowercase bearer prefix`);

    const missing = await worker.fetch(new Request(`https://api.example.dev${path}`), env);
    assert.equal(missing.status, 401, `${path} accepted missing Authorization header`);

    // Exact "Bearer <token>" succeeds.
    const ok = await worker.fetch(new Request(`https://api.example.dev${path}`, {
      headers: { Authorization: "Bearer sync-secret-123" },
    }), env);
    assert.equal(ok.status, 200, `${path} rejected valid Bearer token`);
  }
});

test("allowDirectIPRequest enforces /64 IPv6 sliding-window rate limits with MRU eviction and window recovery", () => {
  resetDirectRateLimit();
  try {
    assert.equal(parseDirectIPRPM(undefined), 30);
    assert.equal(parseDirectIPRPM("0"), 30);
    assert.equal(parseDirectIPRPM("12"), 12);
    assert.equal(parseDirectIPRPM("99999"), 10_000);

    const t0 = 1_700_000_000_000;
    const prefixA1 = normalizeClientIP("2001:db8:abcd:0001::1");
    const prefixA2 = normalizeClientIP("2001:db8:abcd:0001:ffff::99");
    const prefixB = normalizeClientIP("2001:db8:abcd:0002::1");
    assert.equal(prefixA1, prefixA2);
    assert.notEqual(prefixA1, prefixB);

    // Same /64 prefix shares one budget; distinct /64 prefix stays independent.
    assert.equal(allowDirectIPRequest(prefixA1, 2, t0), true);
    assert.equal(allowDirectIPRequest(prefixA2, 2, t0 + 1_000), true);
    assert.equal(allowDirectIPRequest(prefixA1, 2, t0 + 2_000), false);
    assert.equal(allowDirectIPRequest(prefixB, 2, t0 + 2_000), true);

    // After the 60s window elapses, the throttled /64 can proceed again.
    assert.equal(allowDirectIPRequest(prefixA1, 2, t0 + DIRECT_RATE_WINDOW_MS + 1), true);

    // Map saturation refreshes MRU order so an actively throttled IP cannot evade the cap.
    resetDirectRateLimit();
    const attacker = normalizeClientIP("198.51.100.77");
    assert.equal(allowDirectIPRequest(attacker, 1, t0), true);
    assert.equal(allowDirectIPRequest(attacker, 1, t0 + 100), false);
    for (let i = 0; i < MAX_DIRECT_TRACKED_IPS; i++) {
      // Refresh attacker mid-way so it stays newer than idle entries.
      if (i === MAX_DIRECT_TRACKED_IPS - 10) {
        assert.equal(allowDirectIPRequest(attacker, 1, t0 + 200), false);
      }
      allowDirectIPRequest(`10.0.${Math.floor(i / 256)}.${i % 256}`, 1, t0 + 150);
    }
    assert.equal(allowDirectIPRequest(attacker, 1, t0 + 300), false);
  } finally {
    resetDirectRateLimit();
  }
});
