import fc from 'fast-check';
import {DiagBuffer, REDACTED, Redactor} from './index';

const NUM_RUNS = Math.max(10, Number(process.env.FAST_CHECK_NUM_RUNS) || 100);
const SEED = process.env.FAST_CHECK_SEED ? Number(process.env.FAST_CHECK_SEED) : undefined;
const fcOpts = SEED !== undefined ? {numRuns: NUM_RUNS, seed: SEED} : {numRuns: NUM_RUNS};

const SECRET_CHARS = 'abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_.-~';
const secretArb = fc
  .array(fc.constantFrom(...SECRET_CHARS.split('')), {minLength: 10, maxLength: 36})
  .map(chars => chars.join(''));

test('PBT-008 mobile diag redaction guarantees zero secret leakage and idempotence', () => {
  fc.assert(
    fc.property(
      secretArb,
      secretArb,
      secretArb,
      secretArb,
      fc.constantFrom('#c=', '#code=', '#g=', '#t=', '&code=', '&c=', '&g=', '&t='),
      fc.constantFrom('Bearer ', 'Basic ', ''),
      (fragSecret, bearerSecret, authSecret, regSecretRaw, fragKey, scheme) => {
        const regSecret = `mobreg_${regSecretRaw}`;
        const redactor = new Redactor();
        redactor.register(regSecret);

        const raw = `pair=https://mac.example/p${fragKey}${fragSecret}&safe=1 hdr=Bearer ${bearerSecret} Authorization: ${scheme}${authSecret} raw=${regSecret}`;
        const once = redactor.text(raw);

        for (const secret of [fragSecret, bearerSecret, authSecret, regSecret]) {
          expect(once).not.toContain(secret);
        }
        expect(once).toContain(`${fragKey}${REDACTED}`);
        expect(once).toContain('&safe=1');

        // Idempotence: redacting an already-redacted string produces identical output.
        expect(redactor.text(once)).toBe(once);

        // End-to-end DiagBuffer recording must also never retain raw credentials.
        const buf = new DiagBuffer(null);
        buf.redact.register(regSecret);
        buf.record({
          level: 'info',
          kind: 'diag',
          event: 'pbt.redact',
          msg: raw,
          attrs: {token: fragSecret, detail: raw, safe_key: 'ok'},
        });
        const exported = JSON.stringify(buf.entries());
        for (const secret of [fragSecret, bearerSecret, authSecret, regSecret]) {
          expect(exported).not.toContain(secret);
        }
        expect(exported).toContain('"safe_key":"ok"');
      },
    ),
    fcOpts,
  );
});
