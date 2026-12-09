// Property-based tests for tunnel-worker Direct registry invariants and IPv6
// normalization (PBT-024). Pure Workers-compatible Vitest suite (no node:* imports).
import { describe, expect, it } from "vitest";
import {
  PORT_BASE,
  PORT_SPAN,
  REGISTRY_KEY,
  SERVERS_KEY,
  authfile,
  loadRegistry,
  mayUse,
  move,
  offered,
  pickServer,
  redeem,
  revokeDirectCode,
  serverOf,
  type KV,
  type Server,
} from "../src/direct.ts";
import { normalizeClientIP } from "../src/index.ts";

class Rng {
  private state: number;
  constructor(seed: number) {
    this.state = seed >>> 0;
  }
  next(): number {
    let t = (this.state += 0x6d2b79f5);
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  }
  int(min: number, max: number): number {
    return min + Math.floor(this.next() * (max - min + 1));
  }
  bool(p = 0.5): boolean {
    return this.next() < p;
  }
  pick<T>(items: readonly T[]): T {
    return items[this.int(0, items.length - 1)];
  }
}

class MemKV implements KV {
  m = new Map<string, string>();
  async get(k: string): Promise<string | null> {
    return this.m.has(k) ? this.m.get(k)! : null;
  }
  async put(k: string, v: string): Promise<void> {
    this.m.set(k, v);
  }
  async delete(k: string): Promise<void> {
    this.m.delete(k);
  }
}

function formatIPv6Full(groups: number[], uppercase: boolean): string {
  const s = groups.map((g) => g.toString(16).padStart(4, "0")).join(":");
  return uppercase ? s.toUpperCase() : s;
}

function formatIPv6Compressed(groups: number[], uppercase: boolean): string {
  let bestStart = -1;
  let bestLen = 0;
  let curStart = -1;
  let curLen = 0;
  for (let i = 0; i < 8; i++) {
    if (groups[i] === 0) {
      if (curStart === -1) curStart = i;
      curLen++;
      if (curLen > bestLen) {
        bestStart = curStart;
        bestLen = curLen;
      }
    } else {
      curStart = -1;
      curLen = 0;
    }
  }
  const hex = (g: number) => (uppercase ? g.toString(16).toUpperCase() : g.toString(16));
  if (bestLen < 2) return groups.map(hex).join(":");
  const left = groups.slice(0, bestStart).map(hex).join(":");
  const right = groups.slice(bestStart + bestLen).map(hex).join(":");
  return `${left}::${right}`;
}

async function assertRegistryInvariants(
  kv: MemKV,
  servers: Server[],
  context: string,
): Promise<void> {
  const reg = await loadRegistry(kv);
  const serverById = new Map(servers.map((s) => [s.id, s]));
  const globalPorts = new Set<number>();
  const deviceToServers = new Map<string, string[]>();

  for (const [dev, acct] of Object.entries(reg.accounts)) {
    expect(Number.isInteger(acct.port), `${context}: integer port for ${dev}`).toBe(true);
    expect(acct.port, `${context}: port >= PORT_BASE`).toBeGreaterThanOrEqual(PORT_BASE);
    expect(acct.port, `${context}: port < PORT_BASE + PORT_SPAN`).toBeLessThan(PORT_BASE + PORT_SPAN);
    expect(globalPorts.has(acct.port), `${context}: unique port ${acct.port}`).toBe(false);
    globalPorts.add(acct.port);

    const assigned = serverById.get(serverOf(acct));
    expect(assigned, `${context}: assigned server exists for ${dev}`).toBeDefined();
    expect(mayUse(assigned!, acct.code), `${context}: ACL mayUse(${assigned!.id}, ${acct.code}) for ${dev}`).toBe(true);
  }

  for (const srv of servers) {
    const file = authfile(reg, srv.id);
    const serverPorts = new Set<number>();
    for (const [cred, rules] of Object.entries(file)) {
      const seen = deviceToServers.get(cred) ?? [];
      seen.push(srv.id);
      deviceToServers.set(cred, seen);
      expect(rules).toHaveLength(1);
      const match = /^\^R:127\\\.0\\\.0\\\.1:(\d+)\$$/.exec(rules[0]);
      expect(match, `${context}: rule shape ${rules[0]}`).not.toBeNull();
      const p = Number(match![1]);
      expect(p).toBeGreaterThanOrEqual(PORT_BASE);
      expect(p).toBeLessThan(PORT_BASE + PORT_SPAN);
      expect(serverPorts.has(p), `${context}: duplicate port ${p} on ${srv.id}`).toBe(false);
      serverPorts.add(p);
    }
  }

  for (const [cred, owners] of deviceToServers.entries()) {
    expect(owners.length, `${context}: credential ${cred} emitted on >1 server (${owners.join(",")})`).toBeLessThanOrEqual(1);
  }
}

describe("PBT-024 tunnel-worker Direct registry and IPv6 normalization", () => {
  it("PBT-024 direct registry preserves unique ports, single-server authfile isolation, server ACL across code switches, and drained-server guards", async () => {
    const CODE_VIP = "gtd-vip000000000000000000001";
    const CODE_STD_A = "gtd-stda00000000000000000002";
    const CODE_STD_B = "gtd-stdb00000000000000000003";
    const CODE_PRIV = "gtd-priv00000000000000000004";
    const allCodes = [CODE_VIP, CODE_STD_A, CODE_STD_B, CODE_PRIV];
    const devices = Array.from({ length: 8 }, (_, i) => `device-pbt-${String(i).padStart(8, "0")}`);
    const regions = ["us-west", "cn-shanghai", "eu-central"];

    // Regression 1: Switching from a VIP code on a reserved server to an unauthorized code
    // must relocate to an authorized server (preserving secret & port) rather than keeping the VIP server.
    {
      const kv = new MemKV();
      for (const c of allCodes) kv.m.set(c, JSON.stringify({ label: c }));
      const servers: Server[] = [
        { id: "vip", url: "https://vip.example.dev", region: "cn-shanghai", accepting: true, codes: [CODE_VIP], sync: "sync-vip" },
        { id: "pub", url: "https://pub.example.dev", region: "us-west", accepting: true, sync: "sync-pub" },
      ];
      kv.m.set(SERVERS_KEY, JSON.stringify({ servers }));

      const r1 = await redeem(CODE_VIP, devices[0], { kv, url: "https://fallback.example.dev", cap: 3, now: 1000, server: "vip" });
      expect(r1.status).toBe(200);
      expect(r1.body.server).toBe("vip");

      const r2 = await redeem(CODE_STD_A, devices[0], { kv, url: "https://fallback.example.dev", cap: 3, now: 2000 });
      expect(r2.status).toBe(200);
      expect(r2.body.server).toBe("pub");
      expect(r2.body.secret).toBe(r1.body.secret);
      expect(r2.body.port).toBe(r1.body.port);
      await assertRegistryInvariants(kv, servers, "regression-relocate");
    }

    // Regression 2: Switching to a code with NO authorized accepting server must fail closed
    // without mutating the registry.
    {
      const kv = new MemKV();
      for (const c of allCodes) kv.m.set(c, JSON.stringify({ label: c }));
      const servers: Server[] = [
        { id: "vip", url: "https://vip.example.dev", region: "cn-shanghai", accepting: true, codes: [CODE_VIP], sync: "sync-vip" },
        { id: "drained", url: "https://drained.example.dev", region: "us-west", accepting: false, sync: "sync-drained" },
      ];
      kv.m.set(SERVERS_KEY, JSON.stringify({ servers }));

      const r1 = await redeem(CODE_VIP, devices[0], { kv, url: "https://fallback.example.dev", cap: 3, now: 1000, server: "vip" });
      expect(r1.status).toBe(200);

      const r2 = await redeem(CODE_STD_A, devices[0], { kv, url: "https://fallback.example.dev", cap: 3, now: 2000 });
      expect(r2.status).toBe(404);
      const reg = await loadRegistry(kv);
      expect(reg.accounts[devices[0]].code).toBe(CODE_VIP);
      expect(reg.accounts[devices[0]].server).toBe("vip");

      // New device cannot be assigned to a drained server even when naming it explicitly.
      const r3 = await redeem(CODE_STD_A, devices[1], { kv, url: "https://fallback.example.dev", cap: 3, now: 3000, server: "drained" });
      expect(r3.status).toBe(404);
      expect(pickServer(servers, { code: CODE_STD_A })).toBeUndefined();

      // Already-assigned device on a drained server keeps it on idempotent re-redeem.
      servers[0].accepting = false;
      kv.m.set(SERVERS_KEY, JSON.stringify({ servers }));
      const r4 = await redeem(CODE_VIP, devices[0], { kv, url: "https://fallback.example.dev", cap: 3, now: 4000, server: "vip" });
      expect(r4.status).toBe(200);
      expect(r4.body.server).toBe("vip");
      const r5 = await redeem(CODE_VIP, devices[0], { kv, url: "https://fallback.example.dev", cap: 3, now: 5000 });
      expect(r5.status).toBe(200);
      expect(r5.body.server).toBe("vip");
    }

    // Randomized property trials: 220 seeded sequences of redeem/code-switch/move/revoke.
    const rng = new Rng(0x2401_b7a3);
    for (let trial = 0; trial < 220; trial++) {
      const kv = new MemKV();
      for (const c of allCodes) kv.m.set(c, JSON.stringify({ label: c }));

      const serverCount = rng.int(2, 5);
      const servers: Server[] = [];
      for (let s = 0; s < serverCount; s++) {
        const restricted = rng.bool(0.45);
        const codes = restricted
          ? allCodes.filter(() => rng.bool(0.5))
          : undefined;
        if (codes && codes.length === 0) codes.push(rng.pick(allCodes));
        servers.push({
          id: `srv-${s}`,
          url: `https://srv-${s}.example.dev`,
          region: rng.pick(regions),
          accepting: rng.bool(0.75),
          codes,
          sync: `secret-sync-${trial}-${s}`,
        });
      }
      kv.m.set(SERVERS_KEY, JSON.stringify({ servers }));

      // Property: offered() never leaks sync or codes and respects mayUse.
      for (const code of ["", ...allCodes]) {
        const pub = offered(servers, code);
        for (const item of pub) {
          expect("sync" in item).toBe(false);
          expect("codes" in item).toBe(false);
          const full = servers.find((s) => s.id === item.id)!;
          expect(mayUse(full, code)).toBe(true);
        }
        const expectedCount = servers.filter((s) => mayUse(s, code)).length;
        expect(pub.length).toBe(expectedCount);
      }

      const cap = rng.int(1, 4);
      const steps = rng.int(8, 18);
      for (let step = 0; step < steps; step++) {
        const op = rng.int(0, 9);
        const dev = rng.pick(devices);
        const code = rng.pick(allCodes);
        const beforeReg = await loadRegistry(kv);
        const prevAcct = beforeReg.accounts[dev];

        if (op <= 5) {
          const explicitServer = rng.bool(0.45) ? rng.pick(servers).id : undefined;
          const region = !explicitServer && rng.bool(0.4) ? rng.pick(regions) : undefined;
          const res = await redeem(code, dev, {
            kv,
            url: "https://fallback.example.dev",
            cap,
            now: 10_000 + trial * 100 + step,
            server: explicitServer,
            region,
          });
          if (res.status === 200) {
            const assigned = servers.find((s) => s.id === res.body.server)!;
            expect(assigned).toBeDefined();
            expect(mayUse(assigned, code)).toBe(true);
            // If this was a new device or moved to a different server, target must be accepting.
            if (!prevAcct || serverOf(prevAcct) !== assigned.id) {
              expect(assigned.accepting !== false).toBe(true);
            }
            if (prevAcct) {
              expect(res.body.secret).toBe(`${prevAcct.user}:${prevAcct.pass}`);
            }
          } else {
            // Refused redeem must not alter the device's existing record.
            const afterReg = await loadRegistry(kv);
            expect(afterReg.accounts[dev]).toEqual(prevAcct);
          }
        } else if (op <= 8) {
          const targetServer = rng.pick(servers).id;
          const secret = prevAcct && rng.bool(0.85) ? `${prevAcct.user}:${prevAcct.pass}` : "d0000:bad";
          const res = await move(dev, secret, { kv, url: "https://fallback.example.dev", server: targetServer });
          if (res.status === 200) {
            expect(prevAcct).toBeDefined();
            const assigned = servers.find((s) => s.id === res.body.server)!;
            expect(mayUse(assigned, prevAcct!.code)).toBe(true);
            if (serverOf(prevAcct!) !== assigned.id) {
              expect(assigned.accepting !== false).toBe(true);
            }
            expect(res.body.port).toBe(prevAcct!.port);
          }
        } else {
          const res = await revokeDirectCode(code, { kv });
          expect(res.status).toBe(200);
          const afterReg = await loadRegistry(kv);
          for (const acct of Object.values(afterReg.accounts)) {
            expect(acct.code).not.toBe(code);
          }
          // Re-activate code for later steps in the trial.
          kv.m.set(code, JSON.stringify({ label: code }));
        }

        await assertRegistryInvariants(kv, servers, `trial=${trial} step=${step}`);
      }
    }
  });

  it("PBT-024 normalizeClientIP collapses IPv6 /64 forms including brackets, ports, zones, and IPv4-mapped forms identically and idempotently", () => {
    const rng = new Rng(0x2402_c91e);

    // Explicit bracketed & zone-ID regressions.
    expect(normalizeClientIP("[2001:db8::1]")).toBe("2001:0db8:0000:0000::/64");
    expect(normalizeClientIP("[2001:db8::1%eth0]")).toBe("2001:0db8:0000:0000::/64");
    expect(normalizeClientIP("[2001:db8::1]:443")).toBe("2001:0db8:0000:0000::/64");
    expect(normalizeClientIP("[2001:db8::1%en0]:8443")).toBe("2001:0db8:0000:0000::/64");
    expect(normalizeClientIP("[::ffff:203.0.113.7]")).toBe("203.0.113.7");
    expect(normalizeClientIP("[::ffff:203.0.113.7%eth0]:443")).toBe("203.0.113.7");
    expect(normalizeClientIP("[::]")).toBe("0000:0000:0000:0000::/64");

    // 300 randomized IPv6 /64 equivalence & idempotence trials.
    const zones = ["eth0", "en0", "utun3", "25eth0"];
    for (let i = 0; i < 300; i++) {
      const prefix = [
        rng.bool(0.2) ? 0 : rng.int(1, 0xffff),
        rng.bool(0.25) ? 0 : rng.int(0, 0xffff),
        rng.bool(0.25) ? 0 : rng.int(0, 0xffff),
        rng.bool(0.25) ? 0 : rng.int(0, 0xffff),
      ];
      // Avoid 0:0:0:0 + 0:ffff (IPv4-mapped) in this loop; tested separately below.
      if (prefix[0] === 0 && prefix[1] === 0 && prefix[2] === 0 && prefix[3] === 0) {
        prefix[0] = 0x2001;
      }
      const expected = prefix.map((g) => g.toString(16).padStart(4, "0")).join(":") + "::/64";

      const iidA = [rng.int(0, 0xffff), rng.int(0, 0xffff), rng.int(0, 0xffff), rng.int(0, 0xffff)];
      const iidB = [rng.bool(0.5) ? 0 : rng.int(0, 0xffff), 0, 0, rng.int(0, 0xffff)];
      const fullLower = formatIPv6Full([...prefix, ...iidA], false);
      const fullUpper = formatIPv6Full([...prefix, ...iidB], true);
      const compLower = formatIPv6Compressed([...prefix, ...iidB], false);
      const compUpper = formatIPv6Compressed([...prefix, ...iidA], true);
      const zone = rng.pick(zones);
      const port = rng.int(1, 65535);

      const forms = [
        fullLower,
        fullUpper,
        compLower,
        compUpper,
        `${compLower}%${zone}`,
        `[${fullLower}]`,
        `[${compUpper}]`,
        `[${compLower}%${zone}]`,
        `[${compUpper}]:${port}`,
        `  [${fullUpper}%${zone}]:${port}  `,
      ];

      for (const form of forms) {
        const norm = normalizeClientIP(form);
        expect(norm, `trial=${i} form=${form}`).toBe(expected);
        expect(normalizeClientIP(norm), `idempotent trial=${i} norm=${norm}`).toBe(norm);
      }
    }

    // 250 randomized IPv4 & IPv4-mapped IPv6 trials.
    for (let i = 0; i < 250; i++) {
      const a = rng.int(0, 255);
      const b = rng.int(0, 255);
      const c = rng.int(0, 255);
      const d = rng.int(0, 255);
      const v4 = `${a}.${b}.${c}.${d}`;
      const hi = ((a << 8) | b).toString(16);
      const lo = ((c << 8) | d).toString(16);
      const zone = rng.pick(zones);
      const port = rng.int(1, 65535);

      const forms = [
        v4,
        `  ${v4}  `,
        `::ffff:${v4}`,
        `::FFFF:${v4}`,
        `0:0:0:0:0:ffff:${v4}`,
        `0000:0000:0000:0000:0000:FFFF:${hi.padStart(4, "0")}:${lo.padStart(4, "0")}`,
        `::ffff:${hi}:${lo}`,
        `[::ffff:${v4}]`,
        `[::ffff:${v4}%${zone}]`,
        `[::FFFF:${v4}]:${port}`,
        `[::ffff:${hi}:${lo}%${zone}]:${port}`,
      ];

      for (const form of forms) {
        const norm = normalizeClientIP(form);
        expect(norm, `v4 trial=${i} form=${form}`).toBe(v4);
        expect(normalizeClientIP(norm)).toBe(v4);
      }
    }

    // 200 adversarial/malformed strings: never throw and always idempotent.
    const alphabet = "0123456789abcdefABCDEF:.[]%/-xyz \t";
    for (let i = 0; i < 200; i++) {
      const len = rng.int(0, 48);
      let s = "";
      for (let j = 0; j < len; j++) s += alphabet[rng.int(0, alphabet.length - 1)];
      const once = normalizeClientIP(s);
      const twice = normalizeClientIP(once);
      expect(twice, `malformed idempotence input=${JSON.stringify(s)}`).toBe(once);
    }
  });
});
