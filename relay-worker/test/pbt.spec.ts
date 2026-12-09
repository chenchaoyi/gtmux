// Property-based tests for relay-worker IPv6 normalization parity and LRU
// rate-limit fairness under map saturation (PBT-024).
// Runs via Node's built-in test runner:
//   node --experimental-strip-types --test test/pbt.spec.ts
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {
  MAX_TRACKED_IPS,
  RATE_WINDOW_MS,
  allowIPRequest,
  normalizeRelayClientIP,
  resetRelayRateLimit,
} from '../src/index.ts';
import {normalizeClientIP as normalizeTunnelClientIP} from '../../tunnel-worker/src/index.ts';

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

function formatIPv6Full(groups: number[], uppercase: boolean): string {
  const s = groups.map(g => g.toString(16).padStart(4, '0')).join(':');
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
  if (bestLen < 2) return groups.map(hex).join(':');
  const left = groups.slice(0, bestStart).map(hex).join(':');
  const right = groups.slice(bestStart + bestLen).map(hex).join(':');
  return `${left}::${right}`;
}

test('PBT-024 normalizeRelayClientIP collapses IPv6 /64, bracketed, zone-ID, and IPv4-mapped forms idempotently with tunnel-worker parity', () => {
  const rng = new Rng(0x2403_a51d);
  const zones = ['eth0', 'en0', 'utun0', '25eth0'];

  for (const [input, expected] of [
    ['[2001:db8::1]', '2001:0db8:0000:0000::/64'],
    ['[2001:db8::1%eth0]', '2001:0db8:0000:0000::/64'],
    ['[2001:db8::1]:443', '2001:0db8:0000:0000::/64'],
    ['[2001:db8::1%en0]:8443', '2001:0db8:0000:0000::/64'],
    ['[::ffff:198.51.100.4]', '198.51.100.4'],
    ['[::ffff:198.51.100.4%eth0]:443', '198.51.100.4'],
    ['[::1]', '0000:0000:0000:0000::/64'],
    ['unknown', 'unknown'],
    ['', 'unknown'],
  ] as const) {
    const relayOut = normalizeRelayClientIP(input);
    const tunnelOut = normalizeTunnelClientIP(input);
    assert.equal(relayOut, expected, `relay(${input})`);
    assert.equal(relayOut, tunnelOut, `parity(${input})`);
    assert.equal(normalizeRelayClientIP(relayOut), relayOut, `idempotent(${input})`);
  }

  // 300 randomized IPv6 /64 trials verifying cross-form collapse, idempotence, and tunnel parity.
  for (let i = 0; i < 300; i++) {
    const prefix = [
      rng.bool(0.2) ? 0 : rng.int(1, 0xffff),
      rng.bool(0.25) ? 0 : rng.int(0, 0xffff),
      rng.bool(0.25) ? 0 : rng.int(0, 0xffff),
      rng.bool(0.25) ? 0 : rng.int(0, 0xffff),
    ];
    if (prefix[0] === 0 && prefix[1] === 0 && prefix[2] === 0 && prefix[3] === 0) {
      prefix[0] = 0x2001;
    }
    const expected = prefix.map(g => g.toString(16).padStart(4, '0')).join(':') + '::/64';
    const iidA = [rng.int(0, 0xffff), rng.int(0, 0xffff), rng.int(0, 0xffff), rng.int(0, 0xffff)];
    const iidB = [rng.bool(0.5) ? 0 : rng.int(0, 0xffff), 0, 0, rng.int(0, 0xffff)];
    const zone = rng.pick(zones);
    const port = rng.int(1, 65535);

    const forms = [
      formatIPv6Full([...prefix, ...iidA], false),
      formatIPv6Full([...prefix, ...iidB], true),
      formatIPv6Compressed([...prefix, ...iidA], false),
      formatIPv6Compressed([...prefix, ...iidB], true),
      `${formatIPv6Compressed([...prefix, ...iidA], false)}%${zone}`,
      `[${formatIPv6Full([...prefix, ...iidA], false)}]`,
      `[${formatIPv6Compressed([...prefix, ...iidB], true)}]`,
      `[${formatIPv6Compressed([...prefix, ...iidA], false)}%${zone}]`,
      `[${formatIPv6Compressed([...prefix, ...iidB], false)}]:${port}`,
      ` [${formatIPv6Full([...prefix, ...iidB], true)}%${zone}]:${port} `,
    ];

    for (const form of forms) {
      const relayOut = normalizeRelayClientIP(form);
      const tunnelOut = normalizeTunnelClientIP(form);
      assert.equal(relayOut, expected, `ipv6 trial=${i} form=${form}`);
      assert.equal(relayOut, tunnelOut, `ipv6 parity trial=${i} form=${form}`);
      assert.equal(normalizeRelayClientIP(relayOut), relayOut, `ipv6 idempotent trial=${i} form=${form}`);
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
      `::ffff:${v4}`,
      `::FFFF:${v4}`,
      `0:0:0:0:0:ffff:${v4}`,
      `::ffff:${hi}:${lo}`,
      `[::ffff:${v4}]`,
      `[::ffff:${v4}%${zone}]`,
      `[::FFFF:${v4}]:${port}`,
      `[::ffff:${hi}:${lo}%${zone}]:${port}`,
    ];

    for (const form of forms) {
      const relayOut = normalizeRelayClientIP(form);
      const tunnelOut = normalizeTunnelClientIP(form);
      assert.equal(relayOut, v4, `v4 trial=${i} form=${form}`);
      assert.equal(relayOut, tunnelOut, `v4 parity trial=${i} form=${form}`);
      assert.equal(normalizeRelayClientIP(relayOut), v4);
    }
  }

  // 200 arbitrary/malformed strings: zero throws, idempotence, 100% parity with tunnel-worker.
  const alphabet = '0123456789abcdefABCDEF:.[]%/-xyz \t';
  for (let i = 0; i < 200; i++) {
    const len = rng.int(0, 48);
    let s = '';
    for (let j = 0; j < len; j++) s += alphabet[rng.int(0, alphabet.length - 1)];
    const relayOnce = normalizeRelayClientIP(s);
    const relayTwice = normalizeRelayClientIP(relayOnce);
    const tunnelOnce = normalizeTunnelClientIP(s);
    assert.equal(relayTwice, relayOnce, `malformed idempotence input=${JSON.stringify(s)}`);
    assert.equal(relayOnce, tunnelOnce, `malformed parity input=${JSON.stringify(s)}`);
  }
});

test('PBT-024 allowIPRequest enforces true LRU eviction under 4096-IP map saturation without resetting active rate-limited callers', () => {
  try {
    // Regression: active rate-limited spammer inserted FIRST must never be evicted
    // and reset to 0 while it keeps hitting the relay during a 4096-IP decoy flood.
    resetRelayRateLimit();
    const spammer = normalizeRelayClientIP('[2001:db8:dead:beef::1]');
    const limit = 3;
    let now = 1_000_000;

    for (let i = 0; i < limit; i++) {
      assert.equal(allowIPRequest(spammer, limit, now), true, `initial burst ${i}`);
      now += 10;
    }
    assert.equal(allowIPRequest(spammer, limit, now), false, 'spammer is now rate-limited');

    // Flood MAX_TRACKED_IPS + 500 distinct decoy IPs within the same 60s window while
    // the spammer keeps retrying periodically.
    for (let i = 0; i < MAX_TRACKED_IPS + 500; i++) {
      now += 5;
      if (i % 500 === 0) {
        // Active spammer retries: must stay throttled and refresh its LRU recency.
        assert.equal(allowIPRequest(spammer, limit, now), false, `spammer must stay throttled at flood step ${i}`);
      }
      const decoy = `10.${(i >> 16) & 255}.${(i >> 8) & 255}.${i & 255}`;
      assert.equal(allowIPRequest(decoy, limit, now), true, `fresh decoy ${i} should be allowed`);
    }

    // Even after saturating and overflowing MAX_TRACKED_IPS, spammer is still within 60s and throttled.
    assert.equal(now - 1_000_000 < RATE_WINDOW_MS, true, 'still inside single 60s rate window');
    assert.equal(allowIPRequest(spammer, limit, now), false, 'spammer must NOT reset to 0 on saturation');

    // Once the sliding window fully expires, the spammer recovers cleanly.
    now += RATE_WINDOW_MS + 1;
    assert.equal(allowIPRequest(spammer, limit, now), true, 'recovers after window expires');

    // 200 randomized property trials: multi-IP sliding-window fairness and bounded allowance.
    const rng = new Rng(0x2404_f19b);
    for (let trial = 0; trial < 200; trial++) {
      resetRelayRateLimit();
      const trialLimit = rng.int(1, 8);
      const hotIPs = Array.from({length: rng.int(2, 6)}, (_, idx) =>
        normalizeRelayClientIP(`[2001:db8:${trial.toString(16)}:${idx.toString(16)}::${rng.int(1, 99)}]`),
      );
      const oracle = new Map<string, number[]>();
      let t = 5_000_000 + trial * 100_000;

      const steps = rng.int(25, 60);
      for (let s = 0; s < steps; s++) {
        t += rng.int(0, 4_500);
        const ip = rng.pick(hotIPs);
        const cutoff = t - RATE_WINDOW_MS;
        const expectedStamps = (oracle.get(ip) ?? []).filter(ts => ts > cutoff);
        const expectedAllowed = expectedStamps.length < trialLimit;
        const gotAllowed = allowIPRequest(ip, trialLimit, t);
        assert.equal(gotAllowed, expectedAllowed, `trial=${trial} step=${s} ip=${ip}`);
        if (expectedAllowed) expectedStamps.push(t);
        oracle.set(ip, expectedStamps);
      }
    }

    // Randomized saturation-vs-active-set trials (20 full saturation trials, >85k operations total).
    for (let sat = 0; sat < 20; sat++) {
      resetRelayRateLimit();
      const trialLimit = rng.int(1, 5);
      const hotCount = rng.int(2, 5);
      const hotIPs = Array.from({length: hotCount}, (_, idx) => `2001:0db8:00aa:${(sat * 16 + idx).toString(16).padStart(4, '0')}::/64`);
      let t = 9_000_000 + sat * 1_000_000;

      // Exhaust every hot IP immediately.
      for (const ip of hotIPs) {
        for (let k = 0; k < trialLimit; k++) {
          assert.equal(allowIPRequest(ip, trialLimit, t), true);
        }
        assert.equal(allowIPRequest(ip, trialLimit, t), false);
      }

      // Saturate map beyond MAX_TRACKED_IPS while keeping hot IPs refreshed via retries.
      const overflowCount = MAX_TRACKED_IPS + rng.int(50, 300);
      for (let i = 0; i < overflowCount; i++) {
        t += 2;
        if (i % 1000 === 0) {
          for (const ip of hotIPs) {
            assert.equal(allowIPRequest(ip, trialLimit, t), false, `sat=${sat} i=${i} ip=${ip} must stay limited`);
          }
        }
        const decoy = `192.${sat}.${(i >> 8) & 255}.${i & 255}`;
        assert.equal(allowIPRequest(decoy, trialLimit, t), true);
      }

      for (const ip of hotIPs) {
        assert.equal(allowIPRequest(ip, trialLimit, t), false, `sat=${sat} post-flood ip=${ip} must stay limited`);
      }
    }
  } finally {
    resetRelayRateLimit();
  }
});
