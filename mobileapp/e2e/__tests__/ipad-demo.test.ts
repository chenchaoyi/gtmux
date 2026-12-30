import {execFileSync} from 'child_process';
import {mkdirSync} from 'fs';
import {join, resolve} from 'path';
import {storeCaptureTimeout} from '../setup/capabilities';
import {captureWithRetry} from '../setup/captureRetry';
import {getDriver} from '../setup/driver';
import {launchWithFlags, settle} from '../setup/app';
import {demoEntrySelector} from '../setup/demoEntry';
import {TestIds} from '../../src/constants/testIds';

/**
 * The demo on an iPad is the regular shell over sample data (SURFACES.md §3, App Review's
 * only view of the iPad app): sidebar + main pane, the DEMO banner and the pairing call to
 * action inside the sidebar, a row opening in place, the HQ card opening the HQ page.
 *
 *   GTMUX_E2E_UDID="${AUDIT_IPAD_UDID:?the owned iPad simulator UDID}" GTMUX_E2E_DEVICE='iPad Pro 13-inch (M5)' npm run test:e2e -- ipad-demo
 */
const gated = /ipad/i.test(process.env.GTMUX_E2E_DEVICE || '') ? describe : describe.skip;
const UDID = process.env.GTMUX_E2E_UDID || 'booted';
const OUT = resolve(__dirname, '../../.e2e-artifacts/ipad');

function shot(name: string): void {
  captureWithRetry(() => {
    execFileSync('xcrun', ['simctl', 'io', UDID, 'screenshot', join(OUT, `${name}.png`)], {stdio: 'ignore', timeout: 30_000});
  });
  if (process.env.GTMUX_E2E_CAPTURE_CI === '1') console.info('[ipad-demo] captured', name);
}

gated('the demo on an iPad', () => {
  it('is the regular shell over sample data', async () => {
    mkdirSync(OUT, {recursive: true});
    const driver = getDriver();
    await driver.setOrientation('LANDSCAPE').catch(() => {});
    await launchWithFlags({GTMUX_DEBUG_NO_PUSH: '1', GTMUX_DEBUG_RESET_SERVERS: '1'});
    const demo = driver.$(demoEntrySelector());
    await demo.waitForDisplayed({timeout: 16_000});
    await demo.click();
    await driver.$(`~${TestIds.radar.split}`).waitForDisplayed({timeout: 15_000});
    await settle(1500);
    shot('12-demo-landscape');
    // The demo's own affordances live inside the sidebar panel.
    expect(await driver.$('~Pair your server').isExisting() || await driver.$('~配对你的服务器').isExisting()).toBe(true);
    expect(await driver.$(`~${TestIds.detail.back}`).isExisting()).toBe(false);
    // The HQ card opens the HQ page in the main pane.
    const hqCard = driver.$('~radar-hq-card');
    await hqCard.waitForDisplayed({timeout: 8_000});
    await hqCard.click();
    // The overview is now the landing page. The inspector only exists at some widths.
    await driver.$('~hq-overview').waitForDisplayed({timeout: 12_000});
    await driver.$('~hq-overview-talk').click();
    await driver.$('~running-row').waitForDisplayed({timeout: 12_000});
    await settle(1000);
    shot('13-demo-hq');
    // HQ is a separate page from DetailView on iPad. Its own task control must lead
    // to a real pane in the split shell, including in the App Review demo.
    await driver.$('~running-row').click();
    await driver.$('~task-d1').waitForDisplayed({timeout: 8_000});
    shot('13-demo-hq-tasks');
    await driver.$('~task-d1').click();
    await driver.$(`~${TestIds.detail.screen}`).waitForDisplayed({timeout: 10_000});
    expect(await driver.$(`~${TestIds.detail.back}`).isExisting()).toBe(false);
    // All panes in the main pane — the browser polls without a navigator here (it used to
    // reach for the navigation focus and crash the demo on the iPad).
    await driver.$(`~${TestIds.radar.panes}`).click();
    await driver.$(`~${TestIds.panes.search}`).waitForDisplayed({timeout: 10_000});
    await settle(800);
    shot('14-demo-panes');
    // Leave the demo: the exit lives in the sidebar header.
    const exit = driver.$('~Close demo');
    if (await exit.isExisting()) await exit.click();
    else await driver.$('~关闭演示').click();
    // Closing the demo restores the server list. Reopen pairing from there.
    const add = driver.$(`~${TestIds.servers.add}`);
    await add.waitForDisplayed({timeout: 12_000});
    await add.click();
    await driver.$(`~${TestIds.pairing.screen}`).waitForDisplayed({timeout: 12_000});
  }, storeCaptureTimeout());
});
