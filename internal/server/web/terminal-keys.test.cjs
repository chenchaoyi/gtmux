const {test} = require('node:test');
const assert = require('node:assert/strict');
const {create, supports} = require('./terminal-keys.js');

function dom() {
  class El {
    constructor(tag) {this.tagName = tag; this.children = [];this.dataset = {};this.attrs = {};this.disabled = false;this.textContent = '';}
    appendChild(el) {el.parent = this;this.children.push(el);return el;}
    remove() {if (this.parent) this.parent.children = this.parent.children.filter(x => x !== this);this.parent = null;}
    set innerHTML(_) {this.children = [];}
    setAttribute(k,v) {this.attrs[k] = v;}
    addEventListener(k,v) {this[k] = v;}
    focus() {document.activeElement = this;}
    get isConnected() {return this === document.body || !!this.parent?.isConnected;}
    get offsetParent() {return this.parent;}
    querySelectorAll() {return walk(this).filter(x => x.tagName === 'button' && !x.disabled);}
    click() {if (!this.disabled) this.onclick?.({target: this, preventDefault() {}});}
  }
  global.document = {createElement: tag => new El(tag), hidden: false, addEventListener() {}, removeEventListener() {}};document.body = new El('body');
  return document;
}
function walk(el) {return [el, ...el.children.flatMap(walk)];}
const flush = async () => {for (let i=0;i<12;i++) await Promise.resolve();};
const cap = () => ({version: 1, context: {boot:'b',pane_binding:'p',proof:'proof',expires_at:Math.floor(Date.now()/1000)+120},can_input:true,actions:[],keys:[{key:'F2',label:'F2',label_zh:'F2',group:'function',modifier_sets:[[],['shift']]}]});

test('unsupported combinations are not fabricated', () => {
  assert.equal(supports(cap().keys[0], ['shift']), true);
  assert.equal(supports(cap().keys[0], ['control']), false);
});

test('legacy fallback stops after an uncertain response and cannot chain a digit or Enter', async () => {
  dom();const sent = [];
  const keyboard = create({zh:false,getId:()=>'%1',canInput:()=>true,request:async()=>({ok:false}),send:async(id,body)=>{sent.push({id,body});return {ok:false,status:503,json:async()=>({})};},echo:()=>{}});
  document.body.appendChild(keyboard.button);
  try {
    await keyboard.refresh();keyboard.legacy('Down');await flush();
    assert.equal(sent.length,1);assert.equal(sent[0].body.key,'Down');
    keyboard.digit(1);keyboard.legacy('Enter');await flush();
    assert.equal(sent.length,1);
  } finally {keyboard.dispose();delete global.document;}
});

test('real panel handler sends F2/Shift+F2, clears modifiers, serializes taps and preserves a draft outside the panel', async () => {
  dom();const sent = [];const current = cap();
  const keyboard = create({zh:false,getId:()=>'%1',canInput:()=>true,request:async()=>({ok:true,json:async()=>current}),send:async(id,body)=>{sent.push({id,body});return {ok:true,json:async()=>({text:'received'})};},echo:()=>{}});
  document.body.appendChild(keyboard.button);document.body.appendChild(keyboard.notice);
  try {
    await keyboard.refresh();keyboard.button.click();
    walk(document.body).find(x=>x.textContent==='Function').click();
    walk(document.body).find(x=>x.textContent==='Shift').click();
    const f2 = walk(document.body).find(x=>x.dataset.key==='F2');f2.click();f2.click();await flush();
    assert.equal(sent.length,1);assert.deepEqual(sent[0].body.key_event,{key:'F2',modifiers:['shift']});
    assert.equal('enter' in sent[0].body,false);assert.equal('text' in sent[0].body,false);
    assert.ok(walk(document.body).some(x=>x.textContent==='Shift'));
    walk(document.body).find(x=>x.dataset.key==='F2').click();await flush();
    assert.equal(sent.length,2);assert.deepEqual(sent[1].body.key_event.modifiers,[]);
  } finally {keyboard.dispose();delete global.document;}
});

test('network uncertainty blocks later input and retry uses the same payload, never a refreshed context', async () => {
  dom();const sent=[];const current=cap();
  const keyboard=create({zh:true,getId:()=>'%1',canInput:()=>true,request:async()=>({ok:true,json:async()=>current}),send:async(id,body)=>{sent.push(body);throw Error('offline');},echo:()=>{}});
  document.body.appendChild(keyboard.button);document.body.appendChild(keyboard.notice);
  try {
    await keyboard.refresh();keyboard.button.click();walk(document.body).find(x=>x.textContent==='功能').click();walk(document.body).find(x=>x.dataset.key==='F2').click();await flush();
    assert.equal(keyboard.blocked(),true);assert.equal(sent.length,1);
    walk(document.body).find(x=>x.textContent==='重试同一按键').click();await flush();
    assert.equal(sent.length,2);assert.equal(sent[0],sent[1]);
    walk(document.body).find(x=>x.textContent==='不重试，继续操作').click();assert.equal(keyboard.blocked(),false);
  } finally {keyboard.dispose();delete global.document;}
});


test('catalog cache is tied to the server boot and new schema-compatible keys render', async () => {
 dom();let current=cap();const urls=[];
 const keyboard=create({zh:false,getId:()=>'%1',canInput:()=>true,request:async url=>{urls.push(url);return {ok:true,json:async()=>current};},send:async()=>null,echo:()=>{}});
 document.body.appendChild(keyboard.button);
 try {
  await keyboard.refresh();await flush();await keyboard.refresh();
  assert.match(urls.at(-1),/catalog_version=1&catalog_boot=b/);
  current={...cap(),context:{...cap().context,boot:'new-server'},keys:[{key:'F9',label:'F9',label_zh:'F9',group:'function',modifier_sets:[[]]}]};
  await keyboard.refresh();keyboard.button.click();walk(document.body).find(x=>x.textContent==='Function').click();
  assert.ok(walk(document.body).some(x=>x.dataset.key==='F9'));
 } finally {keyboard.dispose();delete global.document;}
});


test('a question action reveals its view only when dispatch is accepted', async () => {
 dom();const current=cap(),sent=[],opened=[];
 current.actions=[{id:'codex.view-question',revision:'rev-1',count:1,event:{key:'g',modifiers:['control']}}];
 const keyboard=create({zh:false,getId:()=>'%1',canInput:()=>true,request:async()=>({ok:true,json:async()=>current}),send:async(id,body)=>{sent.push(body);return {ok:true,json:async()=>({})};},onAction:a=>opened.push(a),echo:()=>{}});
 document.body.appendChild(keyboard.notice);
 try {
  await keyboard.refresh();keyboard.notice.children[0].click();await flush();
  assert.equal(opened.length,1);assert.equal(opened[0].id,'codex.view-question');
  assert.deepEqual(sent[0].action,{id:'codex.view-question',revision:'rev-1'});
  assert.equal(sent[0].text,undefined);assert.equal(sent[0].enter,undefined);
  current.context.expires_at=1;await keyboard.refresh();keyboard.notice.children[0].click();await flush();
  assert.equal(opened.length,1);assert.equal(sent.length,1);
 }finally{keyboard.dispose();delete global.document;}
});

// UCP-002: uncertain legacy/digit key sends survive capability refresh, keep their original label on retry, and localize refusals.
test('UCP-002 uncertain legacy key survives capability refresh, retries with its original key label, and renders dismiss', async () => {
  dom();
  let capAvailable = false;
  let succeedOnRetry = false;
  const sent = [];
  const keyboard = create({
    zh: true,
    getId: () => '%1',
    canInput: () => true,
    request: async () => capAvailable ? {ok: true, json: async () => cap()} : {ok: false},
    send: async (id, body) => {
      sent.push({id, body});
      return succeedOnRetry
        ? {ok: true, json: async () => ({text: 'ok'})}
        : {ok: false, status: 503, json: async () => ({})};
    },
    echo: () => {},
  });
  document.body.appendChild(keyboard.button);
  document.body.appendChild(keyboard.notice);
  try {
    await keyboard.refresh();
    keyboard.legacy('Down');
    await flush();
    assert.equal(keyboard.blocked(), true);
    assert.equal(sent.length, 1);
    assert.equal(sent[0].body.input_context, undefined);

    // Capabilities load while legacy pending has no input_context: must not throw TypeError.
    capAvailable = true;
    await assert.doesNotReject(() => keyboard.refresh());
    keyboard.button.click();
    const dismiss = walk(document.body).find(x => x.textContent === '不重试，继续操作');
    const retry = walk(document.body).find(x => x.textContent === '重试同一按键');
    assert.ok(dismiss, 'Continue without retry must render even without pending.input_context');
    assert.ok(retry, 'Legacy pending on the same pane remains retryable');

    succeedOnRetry = true;
    retry.click();
    await flush();
    assert.equal(sent.length, 2);
    assert.equal(sent[1].body, sent[0].body);
    assert.equal(keyboard.blocked(), false);
    assert.ok(walk(keyboard.notice).some(x => x.textContent === 'Down · 已发送到终端'));
  } finally {
    keyboard.dispose();
    delete global.document;
  }
});

test('UCP-002 key input refusals map HTTP 403/409/422/429 to localized messages instead of raw English errors', async () => {
  for (const [zh, expected] of [
    [false, {403: /not allowed/, 409: /Unsent draft on Mac/, 422: /not supported/, 429: /Too many requests/}],
    [true, {403: /不允许输入/, 409: /未提交草稿/, 422: /不支持此按键组合/, 429: /请求过于频繁/}],
  ]) {
    dom();
    let reply = {status: 403, body: {error: 'input not shared for this pane'}};
    const keyboard = create({
      zh,
      getId: () => '%1',
      canInput: () => true,
      request: async () => ({ok: true, json: async () => cap()}),
      send: async () => ({ok: false, status: reply.status, json: async () => reply.body}),
      echo: () => {},
    });
    document.body.appendChild(keyboard.button);
    document.body.appendChild(keyboard.notice);
    try {
      await keyboard.refresh();
      keyboard.button.click();
      walk(document.body).find(x => x.textContent === (zh ? '功能' : 'Function')).click();
      for (const [status, body] of [
        [403, {error: 'input not shared for this pane'}],
        [409, {code: 'draft-present', error: 'unsent text is in the input box'}],
        [422, {error: 'unsupported key combination'}],
        [429, {error: 'too many attempts; wait a minute'}],
      ]) {
        reply = {status, body};
        walk(document.body).find(x => x.dataset.key === 'F2').click();
        await flush();
        const statusText = walk(keyboard.notice).map(x => x.textContent).join(' ');
        assert.match(statusText, expected[status]);
        if (zh) assert.doesNotMatch(statusText, /input not shared|unsent text|unsupported key|too many attempts/);
      }
    } finally {
      keyboard.dispose();
      delete global.document;
    }
  }
});

test('HTR-003 digit(0) sends key 0 for zero-indexed inline prompts in capability and legacy modes', async () => {
  dom();
  const sent = [];
  const current = cap();
  const keyboard = create({
    zh: false,
    getId: () => '%33',
    canInput: () => true,
    request: async () => ({ok: true, json: async () => current}),
    send: async (id, body) => {sent.push({id, body}); return {ok: true, json: async () => ({})};},
    echo: () => {},
  });
  document.body.appendChild(keyboard.button);
  try {
    await keyboard.refresh();
    keyboard.digit(0);
    await flush();
    assert.equal(sent.length, 1);
    assert.deepEqual(sent[0].body.key_event, {key: '0', modifiers: []});
    assert.equal('enter' in sent[0].body, false);
  } finally {
    keyboard.dispose();
    delete global.document;
  }

  dom();
  const legacySent = [];
  const legacyKb = create({
    zh: false,
    getId: () => '%34',
    canInput: () => true,
    request: async () => ({ok: false}),
    send: async (id, body) => {legacySent.push({id, body}); return {ok: true, json: async () => ({})};},
    echo: () => {},
  });
  document.body.appendChild(legacyKb.button);
  try {
    await legacyKb.refresh();
    legacyKb.digit(0);
    await flush();
    assert.equal(legacySent.length, 1);
    assert.equal(legacySent[0].body.text, '0');
    assert.equal('enter' in legacySent[0].body, false);
  } finally {
    legacyKb.dispose();
    delete global.document;
  }
});

test('P1C-001 Web Terminal keys panel renders pinned quick-combo bar (Ctrl+C/D/L/R) and fires one-tap control events', async () => {
  dom();
  const sent = [];
  const current = cap();
  current.keys = [
    ...current.keys,
    {key: 'c', group: 'characters', label: 'c', label_zh: 'c', modifier_sets: [[], ['control']]},
    {key: 'd', group: 'characters', label: 'd', label_zh: 'd', modifier_sets: [[], ['control']]},
    {key: 'l', group: 'characters', label: 'l', label_zh: 'l', modifier_sets: [[], ['control']]},
    {key: 'r', group: 'characters', label: 'r', label_zh: 'r', modifier_sets: [[]]},
  ];
  const keyboard = create({
    zh: false,
    getId: () => '%35',
    canInput: () => true,
    request: async () => ({ok: true, json: async () => current}),
    send: async (id, body) => { sent.push({id, body}); return {ok: true, json: async () => ({})}; },
    echo: () => {},
  });
  document.body.appendChild(keyboard.button);
  try {
    await keyboard.refresh();
    keyboard.open();
    const buttons = walk(document.body).filter(x => x.dataset && x.dataset.quickCombo);
    assert.deepEqual(buttons.map(x => x.dataset.quickCombo), ['ctrl-c', 'ctrl-d', 'ctrl-l', 'ctrl-r']);
    const ctrlC = buttons.find(x => x.dataset.quickCombo === 'ctrl-c');
    const ctrlL = buttons.find(x => x.dataset.quickCombo === 'ctrl-l');
    const ctrlR = buttons.find(x => x.dataset.quickCombo === 'ctrl-r');
    assert.equal(ctrlC.disabled, false);
    assert.equal(ctrlR.disabled, true, 'unsupported control+r must stay disabled');

    ctrlC.click();
    await flush();
    ctrlL.click();
    await flush();
    assert.equal(sent.length, 2);
    assert.deepEqual(sent[0].body.key_event, {key: 'c', modifiers: ['control']});
    assert.deepEqual(sent[1].body.key_event, {key: 'l', modifiers: ['control']});
  } finally {
    keyboard.dispose();
    delete global.document;
  }
});
