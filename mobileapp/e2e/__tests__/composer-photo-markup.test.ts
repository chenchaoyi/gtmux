import path from 'node:path';
import sharp from 'sharp';
import {confirmationPoint, fixtureRow, sampleWidth} from '../setup/photos-fixture';
import {getDriver} from '../setup/driver';
import {captureOnFailure, screenshot} from '../setup/screenshot';
import {launchWithFlags, settle} from '../setup/app';
import {TestIds} from '../../src/constants/testIds';
import {startFake, Fake} from '../fake-serve/server';

// A photo from the library, marked up, uploaded and referenced in the message that goes to
// the Mac: attach → Photos → pick → the markup editor (redact a region, Undo comes alive)
// → Done → upload → send carries the uploaded path.
//
// The multi-select picker requires explicit confirmation even for one image.
// Its Done button is not proof that the markup editor ever appeared.
let fake: Fake;
beforeAll(async () => {
  fake = await startFake();
  fake.world.seedLongChat('%13', 12);
});
afterAll(async () => {
  await fake?.close();
});

const label = (l: string) => getDriver().$(`-ios predicate string:label == "${l}" AND visible == 1`);

// iOS 27 may hide the remote Photos view from XCUITest. Only use visual
// matching on disposable CI simulators seeded by device_journeys.py.
async function chooseSeededPhoto() {
  const driver = getDriver();
  const icon = await sharp(path.resolve(__dirname, '../../ios/GtmuxMobile/Images.xcassets/AppIcon.appiconset/icon-1024-tinted.png'))
    .resize(sampleWidth / 3).greyscale().raw().toBuffer();
  const scale = (await driver.getWindowSize()).width / sampleWidth;
  const tap = async ({x, y}: {x: number; y: number}) => {
    await driver.action('pointer', {parameters: {pointerType: 'touch'}})
      .move({x: Math.round(x * scale), y: Math.round(y * scale)}).down().pause(80).up().perform();
  };
  // A hosted screenshot can finish after the WebDriver wait timer has fired.
  // Sample serially, evaluate every returned frame and surface capture errors.
  const locate = async (target: 'thumbnail' | 'confirmation') => {
    const started = Date.now();
    for (let frames = 1; ; frames++) {
      const shot = Buffer.from(await driver.takeScreenshot(), 'base64');
      const image = sharp(shot).resize(sampleWidth).removeAlpha();
      const {data, info} = await (target === 'thumbnail' ? image.greyscale() : image.toColourspace('srgb'))
        .raw().toBuffer({resolveWithObject: true});
      if (info.channels !== (target === 'thumbnail' ? 1 : 3)) {
        throw new Error(`Unexpected Photos channel count: ${info.channels}`);
      }
      const row = target === 'thumbnail' ? fixtureRow(data, icon) : null;
      const point = target === 'confirmation' ? confirmationPoint(data)
        : row === null ? null : {x: sampleWidth / 6, y: row};
      const elapsed = Date.now() - started;
      if (point || elapsed >= 90_000) {
        const stats = `${frames} frames, ${info.width}x${info.height}, ${elapsed} ms`;
        if (!point) throw new Error(`Photos ${target} missing after ${stats}`);
        // eslint-disable-next-line no-console
        console.info(`Photos ${target} located after ${stats}`);
        return point;
      }
      await settle(750);
    }
  };
  await tap(await locate('thumbnail'));
  await tap(await locate('confirmation'));
}

// Hosted Duo can take over 200s to reach Photos.
it('a library photo goes through markup and reaches the Mac with the message', async () => {
  const driver = getDriver();
  await launchWithFlags({GTMUX_DEBUG_PAIR_URL: fake.url, GTMUX_DEBUG_PAIR_TOKEN: fake.token, GTMUX_DEBUG_NO_PUSH: '1', GTMUX_DEBUG_LANG: 'en'});
  await driver.$(`~${TestIds.radar.screen}`).waitForDisplayed({timeout: 25_000});
  await settle(2000);
  await driver.$('~agent-row-%13').click();
  const chat = driver.$(`~${TestIds.detail.modeChat}`);
  await chat.waitForDisplayed({timeout: 8000});
  await chat.click();
  await settle(1200);
  await driver.$(`~${TestIds.composer.keyboard}`).click();
  await driver.$(`~${TestIds.composer.input}`).waitForDisplayed({timeout: 8000});
  const input = driver.$(`~${TestIds.composer.input}`);
  await input.setValue('look at this');
  const chooseOne = async (captureMenu = false) => {
    await driver.$(`~${TestIds.composer.attach}`).click();
    const photo = driver.$('~attach-0');
    await photo.waitForDisplayed({timeout: 8000});
    if (captureMenu) {
      const video = driver.$('~attach-video');
      await video.waitForDisplayed({timeout: 8000});
      expect(await video.getAttribute('label')).toBe('Video');
      await screenshot('composer-attachment-menu');
    }
    await photo.click();
    if (process.env.GTMUX_E2E_CAPTURE_CI === '1') {
      await chooseSeededPhoto();
    } else {
      // Photos exposes the grid but not its individual thumbnails. Anchor
      // the first tap below any first-use privacy banner, never to the screen.
      const grid = driver.$('~photos_sectioned_layout');
      await grid.waitForDisplayed({timeout: 25_000});
      const {x, y} = await grid.getLocation();
      const offset = Math.round((await grid.getSize()).width / 6);
      await driver.action('pointer', {parameters: {pointerType: 'touch'}})
        .move({x: x + offset, y: y + offset}).down().pause(80).up().perform();
      // Some Photos versions only expose the confirmation after selection.
      // Never fall back to an arbitrary button or an editor action.
      const confirm = driver.$(
        '-ios predicate string:type == "XCUIElementTypeButton" AND visible == 1 AND enabled == 1 ' +
        'AND (label == "Done" OR label == "Add" OR label BEGINSWITH "Add (" OR label == "Add 1 Photo" OR label == "Select")',
      );
      await confirm.waitForExist({timeout: 12_000});
      await confirm.click();
    }
    await driver.$('~markup-done').waitForDisplayed({timeout: 15_000});
    // A transient first frame during the Photos dismissal must not pass.
    await settle(1200);
    expect(await driver.$('~markup-undo').isDisplayed()).toBe(true);
    expect(await driver.$('~markup-done').isDisplayed()).toBe(true);
  };
  try {
    await chooseOne(true);
    await label('Cancel').click();
    await driver.$('~markup-done').waitForExist({reverse: true, timeout: 8000});
    expect(await input.getAttribute('value')).toBe('look at this');
    expect(fake.world.writesTo('/api/upload')).toHaveLength(0);
    await chooseOne();

    const undo = driver.$('~markup-undo');
    expect(await undo.getAttribute('enabled')).toBe('false');
    await driver.$('~markup-tool-redact').click();
    const frame = driver.$('~markup-frame');
    // XCUITest reports this non-accessible container as hidden even when
    // its image is visible. Check geometry and the editor's readiness.
    await frame.waitForExist({timeout: 15_000});
    await driver.$('~markup-done').waitForEnabled({timeout: 15_000});
    const {x, y, width, height} = await driver.getElementRect(await frame.elementId);
    expect(Math.min(width, height)).toBeGreaterThan(0);
    const at = (u: number, v: number) => ({
      x: Math.round(x + width * u),
      y: Math.round(y + height * v),
    });
    await driver
      .action('pointer', {parameters: {pointerType: 'touch'}})
      .move(at(0.25, 0.42))
      .down()
      .pause(100)
      .move({duration: 300, ...at(0.55, 0.5)})
      .up()
      .perform();
    await driver.waitUntil(async () => {
      const current = driver.$('~markup-undo');
      return await current.isDisplayed() && await current.isEnabled();
    }, {timeout: 15_000, timeoutMsg: 'Redaction did not enable Undo in the editor'});
    await screenshot('photo-markup-drawn');
    await driver.$('~markup-done').click();
  } catch (error) {
    await captureOnFailure('photo-editor-handoff', error);
  }
  await settle(4000);

  expect(await input.getAttribute('value')).toBe('look at this');
  await driver.$(`~${TestIds.composer.send}`).click();
  await settle(4000);
  await screenshot('photo-markup-sent');

  const uploads = fake.world.writesTo('/api/upload') as Array<{bytes: number; type: string; path: string; body: Buffer}>;
  expect(uploads).toHaveLength(1);
  expect(uploads[0].type).toBe('multipart/form-data');
  // What went up is the marked-up image as a JPEG: since #1333 the markup is exported at the
  // photo's own size as markup.jpg (ui/markupGeometry MARKUP_FILE), not as a PNG.
  expect(uploads[0].body.includes(Buffer.from('Content-Type: image/jpeg', 'latin1')) || uploads[0].body.includes(Buffer.from('content-type: image/jpeg', 'latin1'))).toBe(true);
  expect(uploads[0].body.includes(Buffer.from([0xff, 0xd8, 0xff]))).toBe(true);
  const sends = fake.world.writesTo('/api/send') as Array<{id: string; text: string; enter: boolean}>;
  expect(sends[sends.length - 1]).toMatchObject({id: '%13', text: `look at this\n${uploads[0].path}`, enter: true});
}, process.env.GTMUX_E2E_CAPTURE_CI === '1' ? 600_000 : 180_000);
