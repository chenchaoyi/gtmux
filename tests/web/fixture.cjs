// Real embedded assets, synthetic HTTP responses, random loopback port. Never
// contacts a running gtmux, writes a user record or sends to a real pane.
const http = require('node:http');
const crypto = require('node:crypto');
const fs = require('node:fs/promises');
const path = require('node:path');
const root = path.resolve(__dirname, '../../internal/server/web');
const now = Math.floor(Date.now() / 1000);
// This fake models legacy seed matters only, not production intent dispatch.
function legacyResponsibility(matter) {
  const followup_id = 'goal-' + crypto.createHash('sha256')
    .update(JSON.stringify([matter.id, 'verify', '', ''])).digest('hex');
  if (matter.merged_into || ['completed', 'closed'].includes(matter.state)) {
    return {followup_id, state: 'terminal', reason: 'explicit terminal state'};
  }
  if (matter.state === 'needs-input' && matter.user_input && !matter.user_input.answer_id) {
    return {followup_id, state: 'waiting-user', reason: matter.user_input.prompt};
  }
  return {followup_id, state: 'verify', reason: matter.state === 'needs-input' && !matter.user_input
    ? 'HQ must clarify the legacy unstructured question'
    : 'HQ must verify authority and next responsibility; legacy records do not authorize execution'};
}

function legacyBriefing(matter) {
  const terminal = !!matter.merged_into || ['completed', 'closed'].includes(matter.state);
  const unanswered = matter.state === 'needs-input' && !!matter.user_input && !matter.user_input.answer_id;
  const lastAt = matter.updated_at || 0;
  const summary = (matter.assessment || '').trim();
  const hasOngoingExec = (matter.participants || []).some(p => !p.removed_at && p.role === 'execution' && !p.until);
  const out = {
    health: terminal ? 'terminal' : unanswered ? 'needs-input' : 'quiet',
    active_session_count: 0,
    working_session_count: 0,
    waiting_session_count: 0,
    live_sessions_known: !hasOngoingExec,
    human_action_needed: unanswered,
    summary_kind: summary ? 'assessment' : 'empty',
  };
  if (lastAt > 0) {
    out.last_activity_at = lastAt;
    out.idle_seconds = 86400;
  }
  if (unanswered) {
    out.stale = true;
    out.next_step = matter.user_input.prompt.trim();
  }
  if (summary) out.summary = summary;
  return out;
}
const agents = [
  {pane_id: '%901', session: 'Web QA', agent: 'Codex', task: 'Investigate retries', status: 'working', since: now, source: 'tmux'},
  {pane_id: '%902', session: 'Web QA', agent: 'Claude Code', task: 'Review notes', status: 'waiting', since: now, source: 'tmux'},
  {pane_id: '%903', session: 'hq', agent: 'Codex', task: 'Gtmux HQ', role: 'supervisor', status: 'idle', since: now, source: 'tmux'},
  {pane_id: '', session_id: 'synthetic-native', agent: 'Codex', task: 'Desktop research', status: 'idle', since: now, source: 'native', client: 'chatgpt_desktop'},
];
const turns = () => [{prompt: 'Check **retries**', response: 'Initial finding',
  segments: [{text: 'Initial finding', steps: [{title: 'Read logs', detail: 'Synthetic detail'}]}]}];

async function start() {
  const state = {follow:{hq:false,notify:false,knowledge:false,revision:0}, deny: false, agents: agents.map(a => ({...a})), screens: {}, uploads: [], uploadStatus: 200, expectedHttpErrors: [], share: {input: true, all: true, panes: [], view_panes: []}, turns: {}, historyPages: {}, transcriptMeta: {}, matters: {}, sends: []};
  const json = (res, status, body) => {
    res.writeHead(status, {'Content-Type': 'application/json', 'Cache-Control': 'no-store'});
    res.end(JSON.stringify(body));
  };
  const body = async req => {
    let data = '';
    for await (const chunk of req) data += chunk;
    return data ? JSON.parse(data) : {};
  };
  const server = http.createServer(async (req, res) => {
    try {
      const url = new URL(req.url, 'http://localhost');
      const p = url.pathname.replace(/^\/p8765/, '');
      if (p.startsWith('/api/')) {
        if (p === '/api/enroll') {
          const input = await body(req);
          return json(res, input.enrollCode === 'WRONG-1234' ? 401 : 200,
            input.enrollCode === 'WRONG-1234' ? {error: 'invalid'} : {token: 'synthetic-token'});
        }
        if (state.requireAuth && req.headers.authorization !== 'Bearer '+state.requireAuth) return json(res,401,{error:'unauthorized'});
        if (state.deny) return json(res, 401, {error: 'unauthorized'});
        if (p === '/api/upload') {
          const chunks = []; for await (const chunk of req) chunks.push(chunk);
          const input = Buffer.concat(chunks), name = /filename="([^"]+)"/.exec(input.toString('utf8'))?.[1] || 'file';
          state.uploads.push({name, bytes: input.length});
          return json(res, state.uploadStatus, state.uploadStatus === 200 ? {path: '/tmp/gtmux-test-uploads/' + name} : {error: 'synthetic upload refusal'});
        }
        const id = url.searchParams.get('id');
        if (['/api/pane', '/api/transcript', '/api/diff'].includes(p) && !id) return json(res, 400, {error: 'missing id'});
        if (p === '/api/hq/proposals') {
          res.setHeader('Cache-Control', 'no-store');
          if (!state.share.all) return json(res, 403, {error: 'forbidden: not shared'});
          const all = url.searchParams.get('all') === '1' || url.searchParams.get('all') === 'true';
          const list = (state.hqProposals || []).filter(item => all || item.status === 'pending');
          return json(res, 200, {proposals: list});
        }
        if (p === '/api/hq/proposals/act') {
          if (!state.share.all) return json(res, 403, {error: 'forbidden: not shared'});
          if (req.method !== 'POST') return json(res, 405, {error: 'method not allowed'});
          const input = await body(req);
          state.proposalActs = state.proposalActs || [];
          state.proposalActs.push(input);
          const found = (state.hqProposals || []).find(item => item.id === input.id);
          if (!found) return json(res, 404, {error: 'proposal not found'});
          found.status = input.action === 'approve' ? 'approved' : input.action === 'defer' ? 'deferred' : input.action === 'dismiss' ? 'dismissed' : 'approved';
          return json(res, 200, {ok: true, proposal: found});
        }
        if (p === '/api/insights') {
          res.setHeader('Cache-Control', 'no-store');
          if (!state.share.all) return json(res, 403, {error: 'forbidden: not shared'});
          const days = Number(url.searchParams.get('days') || '30');
          state.insightsQueries = state.insightsQueries || [];
          state.insightsQueries.push({days, agent: url.searchParams.get('agent') || '', project: url.searchParams.get('project') || ''});
          const base = state.insightsReport ? structuredClone(state.insightsReport) : {
            days,
            summary: {sessions: 0, prompts: 0, turns: 0, avg_turns: 0, total_tokens: 0, cache_hit_rate: 0, correction_rate: 0, high_friction_count: 0, high_friction_rate: 0},
            prompt_buckets: [],
            skills: [],
            dormant_skills: [],
            tools: [],
            friction: [],
            heatmap: {cells: [], peak_hour: 10, late_night_pct: 0},
            agents: [],
            projects: [],
          };
          base.days = days;
          if (state.insightsReview) base.latest_review = structuredClone(state.insightsReview);
          return json(res, 200, base);
        }
        if (p === '/api/insights/review') {
          if (!state.share.all) return json(res, 403, {error: 'forbidden: not shared'});
          if (req.method !== 'POST') return json(res, 405, {error: 'method not allowed'});
          const input = await body(req);
          state.insightsReviewCalls = state.insightsReviewCalls || [];
          state.insightsReviewCalls.push(input);
          const rev = state.insightsReviewOnGenerate ? structuredClone(state.insightsReviewOnGenerate) : {
            id: 'rev-e2e-1',
            generated_at: now,
            days: input.days || 30,
            engine: 'deterministic',
            sampled_sessions: 4,
            redacted_hits: 2,
            headline: 'Reviewed 12 sessions (4 sampled, 2 sensitive spans masked).',
            strengths: [{title: 'File-grounded prompts', detail: 'Converge fast.', evidence: '2.4 turns', metric: '2.4 turns', severity: 'positive'}],
            improvements: [{title: 'Recurring shell failures', detail: 'Check prerequisites first.', evidence: 'run_command 2 loops', metric: '18% fail', severity: 'high'}],
            recommendations: [{id: 'rec-grounding', title: 'Lead prompts with file paths', topic: 'workflows', lesson: 'Always include exact target paths and acceptance checks.', kind: 'kb_rule', evidence: '2.4 vs 9.1 turns'}],
          };
          state.insightsReview = structuredClone(rev);
          return json(res, 200, rev);
        }
        if (p === '/api/insights/kb') {
          if (!state.share.all) return json(res, 403, {error: 'forbidden: not shared'});
          if (req.method !== 'POST') return json(res, 405, {error: 'method not allowed'});
          const input = await body(req);
          state.insightsKBSaves = state.insightsKBSaves || [];
          state.insightsKBSaves.push(input);
          if (state.insightsReview && Array.isArray(state.insightsReview.recommendations)) {
            for (const rec of state.insightsReview.recommendations) {
              if (rec.id === input.recommendation_id) rec.saved_to_kb = true;
            }
          }
          return json(res, 200, {ok: true, saved_to_kb: true, id: 'workflows/lead-prompts'});
        }
        if (p === '/api/hq/board') {
          res.setHeader('Cache-Control', 'no-store');
          if (!state.share.all) return json(res, 403, {error: 'forbidden: not shared'});
          return json(res, 200, state.hqBoard || {exists: true, updated_at: now - 120, text: '## Fleet Board\n\n- **Web QA** investigating retries\n- Release v1.0.225 healthy'});
        }
        if (p === '/api/hq/knowledge') {
          res.setHeader('Cache-Control', 'no-store');
          if (!state.share.all) return json(res, 403, {error: 'forbidden: not shared'});
          const base = state.hqKnowledge || {
            entries: [
              {id: 'pitfalls/alias-noop', topic: 'pitfalls', kind: 'pitfalls', title: 'Interactive alias skips rm', lang: 'en', alt_lang: 'zh', alt_title: '交互式别名跳过 rm', at: now - 300, hits: 4, promoted_at: now - 100},
              {id: 'workflows/release-flow', topic: 'workflows', kind: 'howto', title: 'Release verification steps', lang: 'en', at: now - 3600, hits: 11, landed_at: now - 500, landed_ref: 'PR #2016'},
            ],
            topics: [
              {name: 'pitfalls', count: 1, builtin: true},
              {name: 'workflows', count: 1, builtin: true},
            ],
            promotions: {pending: 1},
            candidates: {pending: 1},
            candidate_items: [
              {key: 'pitfalls/bin-rm', topic: 'pitfalls', lesson: 'Use /bin/rm in automation scripts', source: 'transcript', pane: '%901', at: now - 60},
            ],
          };
          const q = (url.searchParams.get('q') || '').trim().toLowerCase();
          const topic = (url.searchParams.get('topic') || '').trim();
          const entries = (base.entries || []).filter(e => {
            if (topic && e.topic !== topic) return false;
            if (!q) return true;
            return [e.id, e.title, e.alt_title, e.topic, e.kind].some(v => String(v || '').toLowerCase().includes(q));
          });
          return json(res, 200, {...base, entries});
        }
        if (p === '/api/hq/knowledge/entry') {
          res.setHeader('Cache-Control', 'no-store');
          if (!state.share.all) return json(res, 403, {error: 'forbidden: not shared'});
          const entryId = url.searchParams.get('id') || '';
          const map = state.hqKnowledgeEntries || {
            'pitfalls/alias-noop': {id: 'pitfalls/alias-noop', topic: 'pitfalls', kind: 'pitfalls', title: 'Interactive alias skips rm', lang: 'en', alt_lang: 'zh', alt_title: '交互式别名跳过 rm', at: now - 300, hits: 4, body: 'Always call `/bin/rm` in non-interactive shells.', alt_body: '在非交互脚本中始终使用 `/bin/rm`。'},
            'workflows/release-flow': {id: 'workflows/release-flow', topic: 'workflows', kind: 'howto', title: 'Release verification steps', lang: 'en', at: now - 3600, hits: 11, landed_ref: 'PR #2016', body: 'Run `make check` and verify local install.'},
          };
          const found = map[entryId];
          return json(res, found ? 200 : 404, found || {error: 'no such entry'});
        }
        if (p === '/api/hq/events') {
          res.setHeader('Cache-Control', 'no-store');
          if (!state.share.all) return json(res, 403, {error: 'forbidden: not shared'});
          const allEvents = state.hqEvents || [
            {event: 'Waiting', severity: 'important', agent: 'Claude Code', pane: '%902', session: 'Web QA', ts: now - 60, summary: 'Approve deploy plan'},
            {event: 'Stop', severity: 'notable', agent: 'Codex', pane: '%901', session: 'Web QA', ts: now - 180, summary: 'Retries verified'},
            {event: 'gtmux:audit:send', severity: 'routine', pane: '%901', ts: now - 240, outcome: 'landed'},
          ];
          const sev = url.searchParams.get('severity') || '';
          const acts = url.searchParams.get('acts') === '1';
          const rank = {routine: 0, notable: 1, important: 2};
          const floor = rank[sev] || 0;
          const rows = allEvents.filter(ev => (rank[ev.severity || 'routine'] || 0) >= floor && (!acts || String(ev.event || '').startsWith('gtmux:audit:')));
          return json(res, 200, rows);
        }
        if (p === '/api/hq/workspace') {
          res.setHeader('Cache-Control','no-store');
          if(!state.share.all)return json(res,403,{error:'forbidden: not shared'});
          if(req.method!=='GET'){res.setHeader('Allow','GET');return json(res,405,{error:'GET required'});}
          const matter=url.searchParams.get('matter')||'', before=url.searchParams.get('before');
          if(matter.length>80 || /[/\\\u0000]/.test(matter) || ['global','activity'].includes(matter)) return json(res,400,{error:'invalid matter'});
          if(before!==null && (!matter || !/^\d+$/.test(before) || BigInt(before)>18446744073709551615n)) return json(res,400,{error:'invalid cursor'});
          if(!state.workspace)return json(res,501,{error:'workspace unavailable'});
          if(!matter){
            const snapshot=structuredClone(state.workspace);
            for(const key of ['human_input','needs_input'])for(const item of snapshot.overview[key]||[]) {
              const source=snapshot.matters.find(row=>row.id===item.matter_id);
              if(source){item.next_responsibility=legacyResponsibility(source);item.briefing=legacyBriefing(source);}
              const question=source?.user_input;
              if(question&&!question.answer_id)item.preview={message_id:question.id,kind:'question',body:question.prompt,at:question.at};
            }
            if (Array.isArray(state.hqProposals)) {
              snapshot.overview = snapshot.overview || {};
              snapshot.overview.proposals = state.hqProposals.filter(item => item.status === 'pending');
            }
            if (snapshot.overview) {
              const blockingCount = Array.isArray(snapshot.overview.human_input) ? snapshot.overview.human_input.length : 0;
              const suggestionsCount = Array.isArray(snapshot.overview.proposals) ? snapshot.overview.proposals.length : 0;
              snapshot.overview.decisions = {
                blocking_count: blockingCount,
                suggestions_count: suggestionsCount,
                total_count: blockingCount + suggestionsCount,
              };
            }
            return json(res,200,snapshot);
          }
          const detail=state.matters[matter];
          return json(res,detail?200:404,detail?{...detail,projection:{next_responsibility:legacyResponsibility(detail.matter),briefing:legacyBriefing(detail.matter)}}:{error:'matter not found'});
        }
        if (state.documents && (p === '/api/artifacts/resolve' || p === '/api/artifacts/content')) {
          if(!state.share.all)return json(res,403,{error:'forbidden: not shared'});
          if(p.endsWith('/resolve')){
            const input=await body(req);
            if(Object.keys(input).some(k=>!['reference','session_id','home_id','parent_id'].includes(k)) || !input.session_id)return json(res,400,{error:'valid document reference required'});
            const doc=state.documents[input.reference];
            if(!doc || doc.session!==input.session_id || doc.home!==(input.home_id||''))return json(res,404,{error:'file is unavailable for this conversation',code:'document_unpublished'});
            res.setHeader('Cache-Control','no-store');
            return json(res,200,{id:doc.id,name:path.basename(input.reference),kind:doc.kind,media_type:doc.media,bytes:Buffer.byteLength(doc.body),sha256:crypto.createHash('sha256').update(doc.body).digest('hex'),created_at:1700000000,sequence:0,session_id:doc.session,...(doc.home?{home_id:doc.home}:{}),source:input.reference});
          }
          const doc=Object.values(state.documents).find(d=>d.id===url.searchParams.get('id'));
          if(!doc || doc.session!==url.searchParams.get('session_id') || doc.home!==(url.searchParams.get('home_id')||''))return json(res,404,{error:'document unavailable'});
          const digest=crypto.createHash('sha256').update(doc.body).digest('hex');
          res.writeHead(200,{'Content-Type':'application/octet-stream','Content-Disposition':'attachment; filename=report.md','Content-Security-Policy':"sandbox; default-src 'none'",'X-Content-Type-Options':'nosniff','Cache-Control':'no-store','X-Gtmux-SHA256':digest,ETag:'"'+digest+'"'});return res.end(doc.body);
        }
        if (p === '/api/artifacts/resolve' || p === '/api/artifacts/content') {
          state.documentReads = (state.documentReads || 0) + 1;
          if (!state.share.all) return json(res,403,{error:'forbidden'});
          const image = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=','base64');
          if (p.endsWith('/resolve')) {
            const input=await body(req);
            if(input.session_id!=='image-session'||input.home_id!=='image-home'||input.reference!=='/tmp/synthetic.png') return json(res,404,{error:'unpublished'});
            return json(res,200,{id:'a'.repeat(32),name:'synthetic.png',kind:'image',media_type:'image/png',bytes:image.length,sha256:crypto.createHash('sha256').update(image).digest('hex'),created_at:1793180000,session_id:'image-session',home_id:'image-home',source:'/tmp/synthetic.png'});
          }
          if(url.searchParams.get('session_id')!=='image-session'||url.searchParams.get('home_id')!=='image-home')return json(res,404,{error:'unpublished'});
          res.writeHead(200,{'Content-Type':'application/octet-stream'}); return res.end(state.corruptDocument?Buffer.from('wrong'):image);
        }
        if (p === '/api/agents') return json(res, 200, state.agents);
        if (p === '/api/share') return json(res, 200, state.share);
        if (p === '/api/remotes') return json(res, 200, {local: {name: 'Fixture', host: 'Fixture'}, remotes: []});
        if (p === '/api/panes') return json(res, 200, [...state.agents.filter(a => a.pane_id).map(a => ({...a, tier: 'agent', window: '0', command: a.agent})),
          {pane_id: '%904', session: 'Shell', tier: 'plain', command: 'bash', window: '0', cwd: '/tmp/synthetic'}]);
        if (p === '/api/pane') return json(res, 200, {id, text: state.screens[id] ?? 'Synthetic terminal\n› Ready', cols: 90});
        if (p === '/api/transcript') {
          if(!state.share.all && !state.share.view_panes.includes(id))return json(res,403,{error:'forbidden: pane not shared'});
          const before=url.searchParams.get('before');
          let rows=state.turns[id]||turns(), meta=state.transcriptMeta[id];
          if(before){rows=state.historyPages[id+':'+before];if(!rows)return json(res,409,{error:'history page unavailable; refresh and retry'});res.setHeader('X-Gtmux-History-Page','1');res.setHeader('Cache-Control','no-store');meta=null;}
          const context=state.share.all && url.searchParams.get('context')==='1';
          let etag=meta?.etag;
          if(etag && JSON.stringify(rows).includes('"context"'))etag='W/"'+crypto.createHash('sha256').update((context?'context-v1-reader:':'context-v1-public:')+etag).digest('hex')+'"';
          if(meta?.dropped)res.setHeader('X-Gtmux-Turns-Dropped',String(meta.dropped));
          if(etag){res.setHeader('ETag',etag);if(req.headers['if-none-match']===etag){res.writeHead(304);return res.end();}}
          return json(res,200,context?rows:rows.map(turn=>({...turn,...(turn.segments?{segments:turn.segments.flatMap(({context:_,...rest})=>Object.keys(rest).length?[rest]:[])}:{})})));
        }
        if (p === '/api/session/transcript') {
          if (state.externalSessions) {
            const record=state.externalSessions[url.searchParams.get('session_id')+'\u0000'+url.searchParams.get('home_id')];
            return json(res,record?200:404,record||{error:'not found'});
          }
          if (url.searchParams.get('home_id') !== 'synthetic-dsh-home') return json(res,422,{error:'home'});
          res.setHeader('ETag','W/"dsh-test-1"');res.setHeader('X-Gtmux-Turns-Dropped','2');
          if(req.headers['if-none-match']==='W/"dsh-test-1"'){res.writeHead(304);return res.end();}
          return json(res,200,turns());
        }
        if (p === '/api/tool-input') { state.toolReads = (state.toolReads || 0) + 1; const record = state.toolInputs && state.toolInputs[url.searchParams.get('ref')]; return json(res, record ? 200 : 404, record || {error:'not found'}); }
        if (p === '/api/session-follow') {
          if(req.method==='POST') {const input=await body(req);if(input.home_id!=='synthetic-dsh-home')return json(res,422,{error:'home'});
            if(input.settings.revision!==state.follow.revision)return json(res,409,{error:'conflict'});
            state.follow={...input.settings,revision:state.follow.revision+1};}
          return json(res,200,state.follow);
        }
        const icon = {'Codex':'codex', 'Claude Code':'claude', 'Kimi':'kimi', 'OpenCode':'opencode', 'DeepSeek Harness':'dsh'}[url.searchParams.get('agent')];
        if (p === '/api/icon' && icon) {
          const image=await fs.readFile(path.resolve(__dirname,'../../assets/agent-icons/'+icon+'.png'));res.writeHead(200,{'Content-Type':'image/png'});return res.end(image);
        }
        if (p === '/api/input-capabilities') return json(res, 200, {version:1, can_input:state.share.input, context:{boot:'fixture',pane_binding:id,proof:'synthetic',expires_at:Math.floor(Date.now()/1000)+120}, actions:[], retry_seconds:120, ...require('../../mobileapp/src/api/terminalKeysCatalog.json')});
        if (p === '/api/interaction') return json(res, 200, state.interaction || {text: 'Choose projects\n❯ [ ] Alpha\n  [x] Beta\nSpace to toggle, Enter to submit', options: [], awaiting_reply: id === '%902', truncated: false});
        if (p === '/api/options') return json(res, 200, {options: id === '%902' ? [{n: 1, label: 'Proceed'}, {n: 2, label: 'Cancel'}] : []});
        if (p === '/api/icon') { res.writeHead(200, {'Content-Type': 'image/svg+xml'}); return res.end('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" rx="8" fill="#ececef"/><path d="m10 10-5 6 5 6m12-12 5 6-5 6" fill="none" stroke="#333" stroke-width="3"/></svg>'); }
        if (p === '/api/theme') return json(res, 200, {});
        if (p === '/api/participant-profile') {
          const sid=url.searchParams.get('session_id'),at=url.searchParams.get('at');
          const selected=state.profiles?.[sid+'@'+at];
          const agent=state.agents.find(a=>a.pane_id===id||a.session_id===sid)?.agent||'Codex';
          return json(res,200,selected||{agent,name:agent,session_id:sid||'fixture-session',historical:!!at,facts:[]});
        }
        if (p === '/api/diff') return json(res, 200, {diff: state.diff === undefined ? 'diff --git a/a b/a\n--- a/a\n+++ b/a\n@@ -1 +1 @@\n-old\n+new' : state.diff});
        if (p === '/api/send') {state.sends.push(await body(req)); return json(res, 200, {status: 'ok'});}
        return json(res, 404, {error: 'not found'});
      }
      if (p === '/favicon.ico') {res.writeHead(204); return res.end();}
      const file = path.resolve(root, '.' + (p === '' || p === '/' ? '/index.html' : p));
      if (!file.startsWith(root + path.sep)) {res.writeHead(404); return res.end();}
      const content = await fs.readFile(file);
      res.writeHead(200, {'Content-Type': {'.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.woff2': 'font/woff2', '.svg': 'image/svg+xml'}[path.extname(file)] || 'application/octet-stream'});
      res.end(content);
    } catch {res.writeHead(404); res.end();}
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  return {state, turns, url: `http://127.0.0.1:${server.address().port}/p8765`,
    close: () => new Promise(resolve => {server.close(resolve); server.closeAllConnections();})};
}
module.exports = {start};
