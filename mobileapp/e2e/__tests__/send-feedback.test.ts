import {getDriver} from '../setup/driver';
import {screenshot, captureOnFailure} from '../setup/screenshot';
import {launchWithFlags, settle} from '../setup/app';
import {TestIds} from '../../src/constants/testIds';
import {busyNote} from '../../src/ui/sendFailure';
import {startFake, Fake} from '../fake-serve/server';

// What the phone says about a send it just made. Both cases need a server that refuses on
// command or a session that is mid-turn, which is why they were never driven before.
let fake: Fake;
beforeEach(async () => {
  fake = await startFake();
});
afterEach(async () => {
  await fake?.close();
});

const openComposer = async (pane: string) => {
  const driver = getDriver();
  await launchWithFlags({
    GTMUX_DEBUG_PAIR_URL: fake.url,
    GTMUX_DEBUG_PAIR_TOKEN: fake.token,
    GTMUX_DEBUG_NO_PUSH: '1',
    // Both cases assert English sentences; the app otherwise follows a language a previous
    // file or the device left set (%12's review of 49a7660c).
    GTMUX_DEBUG_LANG: 'en',
  });
  await driver.$(`~${TestIds.radar.screen}`).waitForDisplayed({timeout: 25_000});
  await settle(2200);
  await driver.$(`~agent-row-${pane}`).click();
  await settle(2500);
  await driver.$(`~${TestIds.composer.keyboard}`).click();
  const input = driver.$(`~${TestIds.composer.input}`);
  await input.waitForDisplayed({timeout: 8000});
  return input;
};

it('a refusal names the pane someone is typing in', async () => {
  const driver = getDriver();
  fake.world.drafts.set('%12', 'half a thought'); // the core refuses this send
  let input;
  try {
    input = await openComposer('%12');
  } catch (err) {
    return captureOnFailure('sf-no-composer', err);
  }
  await input.setValue('继续');
  await driver.$(`~${TestIds.composer.send}`).click();
  await settle(1800);
  await screenshot('sf-1-draft-refusal');
  const src = await driver.getPageSource();
  expect(src).toContain('Unsent draft on Mac. Resolve it and try again.');
  expect(await driver.$('~send-failed-retry').isDisplayed()).toBe(true);
  // The text is still held, so the retry is a promise the reader can check.
  expect(src).toContain('继续');
});

// The note is #1357's sentence, read from the app's own busyNote: it makes no promise of
// "after the current turn" (the server does not report when the agent takes it), and this
// test kept asserting that phrase after the app stopped saying it (F19, %6, 2026-10-06).
it('a send into a running session says it went, and that the agent may finish first', async () => {
  const driver = getDriver();
  const input = await openComposer('%12'); // working in the fixtures
  await input.setValue('顺带看下这个');
  await driver.$(`~${TestIds.composer.send}`).click();
  // The hint expires in six seconds. Read it before a slow screenshot can
  // consume that window. Keep the actual send and exact UI wording checks.
  const src = await driver.waitUntil(async () => {
    const page = await driver.getPageSource();
    return page.includes('send-busy-note') ? page : false;
  }, {timeout: 20_000, timeoutMsg: 'Working hint did not appear'});
  await screenshot('sf-2-busy-note');
  // The app sent exactly this text to this pane (every POST is recorded, refused or not);
  // that the fake accepted it is the note itself, which the app shows only on an accepted
  // send. Whether a real agent took it is beyond this test.
  expect(fake.world.writesTo('/api/send')).toEqual(
    expect.arrayContaining([expect.objectContaining({id: '%12', text: '顺带看下这个'})]),
  );
  expect(src).toContain(busyNote('working', false));
  expect(src).not.toContain('after the current turn');
});
