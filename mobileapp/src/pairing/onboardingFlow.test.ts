import {
  SETUP_GUIDES,
  canSubmitManual,
  detectPastedLink,
  initialOnboardingStep,
  stepBack,
} from './onboardingFlow';

describe('onboardingFlow', () => {
  test('initialOnboardingStep starts on welcome for first run and choose for returning users', () => {
    expect(initialOnboardingStep(true)).toBe('welcome');
    expect(initialOnboardingStep(false)).toBe('choose');
  });

  test('stepBack unwinds open guide first, then qr/manual to choose, then welcome or dismiss', () => {
    expect(stepBack('qr', true, true)).toEqual({nextStep: 'qr', closeGuide: true, dismiss: false});
    expect(stepBack('manual', false, true)).toEqual({nextStep: 'manual', closeGuide: true, dismiss: false});
    expect(stepBack('qr', true, false)).toEqual({nextStep: 'choose', closeGuide: false, dismiss: false});
    expect(stepBack('manual', false, false)).toEqual({nextStep: 'choose', closeGuide: false, dismiss: false});
    expect(stepBack('choose', true, false)).toEqual({nextStep: 'welcome', closeGuide: false, dismiss: false});
    expect(stepBack('choose', false, false)).toEqual({nextStep: null, closeGuide: false, dismiss: true});
    expect(stepBack('welcome', true, false)).toEqual({nextStep: null, closeGuide: false, dismiss: true});
  });

  test('detectPastedLink recognizes owner #c=, gtmux://, pairing JSON, and guest share links', () => {
    const owner = detectPastedLink('https://tunnel.example/p12345/#c=AB12CD34');
    expect(owner?.kind).toBe('enroll');
    expect(owner?.parsed).toEqual({
      kind: 'enroll',
      url: 'https://tunnel.example/p12345',
      enrollCode: 'AB12CD34',
      name: 'tunnel',
    });

    const shareCode = detectPastedLink('https://tunnel.example/p99#code=4F7K-Q9X2');
    expect(shareCode?.kind).toBe('guestCode');
    expect(shareCode?.parsed).toEqual({
      kind: 'guestCode',
      url: 'https://tunnel.example/p99',
      code: '4F7K-Q9X2',
      name: 'tunnel',
    });

    const shareTok = detectPastedLink('https://tunnel.example/p99/#g=guest-tok-1');
    expect(shareTok?.kind).toBe('guest');

    const customScheme = detectPastedLink('gtmux://pair?url=https%3A%2F%2Fbox.example%2Fp7&c=ENROLL99');
    expect(customScheme?.kind).toBe('enroll');
    expect(customScheme?.parsed).toEqual({
      kind: 'enroll',
      url: 'https://box.example/p7',
      enrollCode: 'ENROLL99',
      name: 'box',
    });

    const jsonQr = detectPastedLink(JSON.stringify({v: 2, url: 'https://mac.example', enrollCode: 'XYZ123'}));
    expect(jsonQr?.kind).toBe('enroll');

    expect(detectPastedLink('studio.local:8765')).toBeNull();
    expect(detectPastedLink('https://studio.example')).toBeNull();
    expect(detectPastedLink('   ')).toBeNull();
  });

  test('canSubmitManual enables submit for complete links or host plus token', () => {
    expect(canSubmitManual('', '')).toBe(false);
    expect(canSubmitManual('studio.local', '')).toBe(false);
    expect(canSubmitManual('', 'tok-123')).toBe(false);
    expect(canSubmitManual('studio.local', 'tok-123')).toBe(true);
    expect(canSubmitManual('https://box.example/#c=CODE123', '')).toBe(true);
    expect(canSubmitManual('https://box.example/#code=4F7K-Q9X2', '')).toBe(true);
  });

  test('SETUP_GUIDES provides bilingual copyable commands for macOS and Linux', () => {
    expect(SETUP_GUIDES.macos.steps.some(s => s.command === 'gtmux pair')).toBe(true);
    expect(SETUP_GUIDES.macos.steps.some(s => s.command?.includes('brew install'))).toBe(true);
    expect(SETUP_GUIDES.linux.steps.some(s => s.command === 'gtmux pair')).toBe(true);
    expect(SETUP_GUIDES.linux.steps.some(s => s.command?.includes('downloads.gtmux.ccy.dev/install.sh'))).toBe(true);
    for (const guide of [SETUP_GUIDES.macos, SETUP_GUIDES.linux]) {
      expect(guide.title.en.length).toBeGreaterThan(0);
      expect(guide.title.zh.length).toBeGreaterThan(0);
      for (const step of guide.steps) {
        expect(step.en.length).toBeGreaterThan(0);
        expect(step.zh.length).toBeGreaterThan(0);
      }
    }
  });
});
