// Deterministic contract tests for iOS and Android native hardening invariants
// that cannot execute inside Jest's JS runtime (native Swift/Manifest checks).
const fs = require('fs') as {readFileSync: (p: string, e: string) => string};
const path = require('path') as {join: (...p: string[]) => string};

const mobileRoot = path.join(__dirname, '..', '..');
const readMobile = (...parts: string[]) => fs.readFileSync(path.join(mobileRoot, ...parts), 'utf8');

test('HQMemory unlocks self.lock via defer around throwing replaceItemAt and moveItem calls', () => {
  const src = readMobile('ios', 'GtmuxMobile', 'HQMemory.swift');
  const lockBlock = src.slice(src.indexOf('let committed: Bool = try'), src.indexOf('guard committed else'));
  expect(lockBlock).toContain('self.lock.lock()');
  expect(lockBlock).toContain('defer { self.lock.unlock() }');
  expect(lockBlock).toContain('fm.replaceItemAt(dst, withItemAt: temp)');
  expect(lockBlock).toContain('fm.moveItem(at: temp, to: dst)');
});

test('iOS NotificationService handles hq-highlight explicitly with cyan badge instead of done fallback', () => {
  const src = readMobile('ios', 'GtmuxNotificationService', 'NotificationService.swift');
  expect(src).toContain('case "hq-highlight":');
  expect(src).toContain('red: 0x06 / 255, green: 0xB6 / 255, blue: 0xD4 / 255');
  expect(src).toMatch(/kind == "hq-highlight"/);
});

test('iOS WebPreviewController separates displayTitle from canonical targetHostPort', () => {
  const src = readMobile('ios', 'Preview', 'WebPreviewController.swift');
  expect(src).toContain('private let displayTitle: String');
  expect(src).toContain('self.targetHostPort = canonicalHostPort');
  expect(src).toContain('self.displayTitle = rawTitle.isEmpty ? canonicalHostPort : rawTitle');
  expect(src).toContain('titleLabel.text = displayTitle');
  expect(src).toContain('let targetURLString = "http://\\(targetHostPort)');
  expect(src).toContain('let full = "http://\\(targetHostPort)\\(currentTargetPath)"');
});

test('iOS AppDelegate chains dismissPane removal before fetchCompletionHandler and ends background task on drain', () => {
  const appDelegate = readMobile('ios', 'GtmuxMobile', 'AppDelegate.swift');
  const responses = readMobile('ios', 'GtmuxMobile', 'NotificationResponses.swift');
  const payload = readMobile('ios', 'GtmuxMobile', 'NotificationResponsePayload.swift');

  const dismissIdx = appDelegate.indexOf('removeDeliveredNotifications(withIdentifiers: ids)');
  const chainedIdx = appDelegate.indexOf('RNCPushNotificationIOS.didReceiveRemoteNotification(userInfo, fetchCompletionHandler: completionHandler)', dismissIdx);
  const returnIdx = appDelegate.indexOf('return', chainedIdx);
  expect(dismissIdx).toBeGreaterThan(0);
  expect(chainedIdx).toBeGreaterThan(dismissIdx);
  expect(returnIdx).toBeGreaterThan(chainedIdx);

  expect(payload).toContain('static var isEmpty: Bool');
  expect(appDelegate).toContain('func endResponseBackgroundTaskIfIdle()');
  expect(responses).toContain('(UIApplication.shared.delegate as? AppDelegate)?.endResponseBackgroundTaskIfIdle()');
});

test('AndroidManifest declares fontScale and density configChanges on DocumentActivity and WebPreviewActivity', () => {
  const manifest = readMobile('android', 'app', 'src', 'main', 'AndroidManifest.xml');
  const docLine = manifest.split('\n').find(l => l.includes('android:name=".DocumentActivity"')) ?? '';
  const previewLine = manifest.split('\n').find(l => l.includes('android:name=".WebPreviewActivity"')) ?? '';
  expect(docLine).toContain('fontScale|density');
  expect(previewLine).toContain('fontScale|density');
});

test('iOS LiveActivityCoordinator matches strictly by serverId when both sides present and replaces legacy empty-serverId cards', () => {
  const src = readMobile('ios', 'GtmuxMobile', 'LiveActivityModule.swift');
  expect(src).toContain('static func matchesActivity(');
  expect(src).toContain('if !sid.isEmpty && !actSid.isEmpty {\n      return actSid == sid\n    }');
  expect(src).toContain('return !srv.isEmpty && actSrv == srv');
  expect(src).not.toContain('Self.keyForActivity(act) != key && act.attributes.server != server');
  expect(src).toContain('existing.attributes.serverId == serverId');
});

export {};
