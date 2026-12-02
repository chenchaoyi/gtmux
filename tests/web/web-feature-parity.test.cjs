'use strict';

const assert = require('node:assert/strict');
const {scenario} = require('./harness.cjs');

scenario(
  'WFP-003 Web HQ Hub tabs, Workbench All-Panes plain tile, in-app Layout Preset modal, and Settings Disconnect',
  {locale: 'en-US', viewport: {width: 1280, height: 900}},
  async (page, fixture) => {
    fixture.state.workspace = {
      matters: [
        {id: 'm-1', title: 'Ship Web parity', state: 'open', updated_at: Math.floor(Date.now() / 1000) - 60, revision: 2, participants: []},
      ],
      overview: {human_input: [], needs_input: [], following: []},
    };
    fixture.state.matters['m-1'] = {
      schema: 1,
      matter: fixture.state.workspace.matters[0],
      messages: [],
    };

    // Fail loudly if native window.prompt is ever invoked.
    await page.addInitScript(() => {
      window.prompt = () => { throw new Error('window.prompt must not be called'); };
    });

    await page.goto(fixture.url + '/#code=TEST-1234');
    await page.locator('#workbench').waitFor({state: 'visible'});

    // 1. Web HQ Hub tabs: Matters -> Board -> Knowledge (search + candidates + detail) -> Events (severity + acts).
    const hqBtn = page.locator('[data-testid="hq-hub-btn"]').first();
    await hqBtn.click();
    const hqDialog = page.locator('dialog.hq-matters-dialog[open]');
    await hqDialog.waitFor({state: 'visible'});
    await hqDialog.getByText('Ship Web parity').waitFor({state: 'visible'});

    await hqDialog.locator('[data-hq-tab="board"]').click();
    await hqDialog.locator('[data-testid="hq-board-view"]').waitFor({state: 'visible'});
    await hqDialog.getByText('Fleet Board').waitFor({state: 'visible'});

    await hqDialog.locator('[data-hq-tab="knowledge"]').click();
    await hqDialog.locator('[data-testid="hq-kb-view"]').waitFor({state: 'visible'});
    const cand = hqDialog.locator('[data-testid="hq-kb-candidates"]');
    await cand.waitFor({state: 'visible'});
    await cand.locator('summary').click();
    await cand.getByText('Use /bin/rm in automation scripts').waitFor({state: 'visible'});

    await hqDialog.locator('[data-testid="hq-kb-search"]').fill('alias');
    await hqDialog.locator('[data-testid="hq-kb-search"]').press('Enter');
    await hqDialog.locator('[data-kb-id="pitfalls/alias-noop"]').waitFor({state: 'visible'});
    assert.equal(await hqDialog.locator('[data-kb-id="workflows/release-flow"]').count(), 0);
    await hqDialog.locator('[data-kb-id="pitfalls/alias-noop"]').click();
    await hqDialog.locator('[data-testid="hq-kb-detail"]').waitFor({state: 'visible'});
    await hqDialog.getByText('/bin/rm').waitFor({state: 'visible'});
    await hqDialog.locator('[data-testid="hq-kb-back"]').click();
    await hqDialog.locator('[data-testid="hq-kb-view"]').waitFor({state: 'visible'});

    await hqDialog.locator('[data-hq-tab="events"]').click();
    await hqDialog.locator('[data-testid="hq-events-view"]').waitFor({state: 'visible'});
    await hqDialog.getByText('Approve deploy plan').waitFor({state: 'visible'});
    await hqDialog.locator('[data-event-severity="important"]').click();
    await hqDialog.getByText('Approve deploy plan').waitFor({state: 'visible'});
    assert.equal(await hqDialog.getByText('Retries verified').count(), 0);
    await hqDialog.locator('[data-event-severity="all"]').click();
    await hqDialog.locator('[data-testid="hq-events-acts"]').click();
    await hqDialog.getByText('gtmux:audit:send').waitFor({state: 'visible'});

    await hqDialog.locator('.dialog-close').click();
    await hqDialog.waitFor({state: 'detached'});

    // 2. Desktop Workbench All-Panes switcher: Back returns to Workbench; selecting plain shell pane %904 opens tile.
    await page.locator('#wb-panes').click();
    await page.locator('#panes').waitFor({state: 'visible'});
    await page.locator('#panes-back').click();
    await page.locator('#workbench').waitFor({state: 'visible'});

    await page.locator('#wb-panes').click();
    await page.locator('#panes-list .pb-row').filter({hasText: '%904'}).click();
    await page.locator('#workbench').waitFor({state: 'visible'});
    await page.locator('#board .tile').filter({hasText: '%904'}).waitFor({state: 'visible'});

    // 3. In-app Layout Preset save modal (rejects empty, saves valid name without window.prompt).
    await page.locator('#wb-preset').click();
    await page.locator('#wb-preset-menu .pm-save').click();
    const presetDialog = page.locator('dialog.wb-preset-dialog[open]');
    await presetDialog.waitFor({state: 'visible'});
    const presetInput = presetDialog.locator('[data-testid="wb-preset-input"]');
    await presetInput.fill('   ');
    await presetDialog.locator('[data-testid="wb-preset-save-submit"]').click();
    await presetDialog.locator('.wb-preset-error').waitFor({state: 'visible'});
    await presetInput.fill('Ops Grid');
    await presetDialog.locator('[data-testid="wb-preset-save-submit"]').click();
    await presetDialog.waitFor({state: 'detached'});
    assert.match(await page.locator('#wb-preset-cur').innerText(), /Ops Grid/);

    // 4. Web Settings Disconnect clears token & current-base compose drafts and lands on #gate.
    await page.evaluate(() => localStorage.setItem('gtmux.compose:/p8765:test-draft', 'pending draft'));
    await page.locator('#wb-gear').click();
    await page.locator('#settings').waitFor({state: 'visible'});
    await page.locator('#settings-disconnect').click();
    await page.locator('#settings-disconnect-confirm').waitFor({state: 'visible'});
    await page.locator('#settings-disconnect-yes').click();
    await page.locator('#gate').waitFor({state: 'visible'});
    await page.locator('#gate-code-input').waitFor({state: 'visible'});
    const remaining = await page.evaluate(() => ({
      token: localStorage.getItem('gtmux.token'),
      composeKeys: Object.keys(localStorage).filter(k => k.startsWith('gtmux.compose:/p8765:')),
    }));
    assert.equal(remaining.token, null);
    assert.deepEqual(remaining.composeKeys, []);
  }
);
