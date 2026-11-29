package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestDSHTerminalNativeRequestContract(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node unavailable")
	}
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("GTMUX_LANG", "en")
	inst := agentInstallers["dsh"]
	t.Setenv("DSH_HOME", filepath.Join(root, ".dsh"))
	if err := updateDSHPlugin(inst, "/opt/gtmux", true); err != nil {
		t.Fatal(err)
	}
	module := filepath.Join(filepath.Dir(inst.configPath()), "terminal-dst", "bridge.mjs")
	script := `
import assert from 'node:assert/strict';
import {pathToFileURL} from 'node:url';
import {mkdirSync,writeFileSync,readFileSync,existsSync,symlinkSync,chmodSync,statSync,fsyncSync,linkSync,unlinkSync} from 'node:fs';
import {join} from 'node:path';
const {receive,foreground,apply}=await import(pathToFileURL(process.argv[2]));
const root=process.argv[3];
process.umask(0);
const dir=join(root,'requests');mkdirSync(dir,{mode:0o700});
const now=1900000000000;
const target={instance:'a'.repeat(32),pid:100,home_id:'home',session_id:'expected',binding_epoch:7,server_epoch:'9',pane:'%44'};
const queued=[];
const agent=id=>({session:{id,header:{version:4}},followup:message=>queued.push({id,message})});
const make=(id,extra={})=>{
 const request={version:1,request_id:id,...target,created_at:now,text:'Inspect the synthetic fixture',...extra};
 writeFileSync(join(dir,id+'.pending.json'),JSON.stringify(request),{mode:0o600});
 writeFileSync(join(dir,id+'.index.json'),JSON.stringify({...request,text:''}),{mode:0o600});
 return request;
};
const invoke=(id,receiving='expected',expected=target,ops)=>receive(dir,expected,{rawInput:' '+id,agent:agent(receiving),signal:new AbortController().signal},now,undefined,ops);
const wrong='1'.repeat(32);make(wrong);
assert.equal(invoke(wrong,'different').kind,'error');assert.equal(queued.length,0);
assert.equal(existsSync(join(dir,wrong+'.claimed.json')),false);
assert.equal(JSON.parse(readFileSync(join(dir,wrong+'.receipt.json'),'utf8')).state,'refused');
const good='2'.repeat(32);make(good);
assert.equal(invoke(good).kind,'success');assert.equal(queued.length,1);
for (const suffix of ['.claimed.json','.receipt.json']) assert.equal(statSync(join(dir,good+suffix)).mode & 0o777,0o600);
assert.equal(queued[0].id,'expected');assert.equal(queued[0].message.id,good);
assert.deepEqual(queued[0].message.source,{kind:'user'});
assert.equal(queued[0].message.content[0].text,'Inspect the synthetic fixture');
assert.equal(existsSync(join(dir,good+'.pending.json')),false);
assert.equal(invoke(good).kind,'success');assert.equal(queued.length,1,'retry must not enqueue twice');
for(const [n,extra] of [[3,{binding_epoch:6}],[4,{instance:'b'.repeat(32)}],[5,{home_id:'other'}],[6,{pid:101}],[7,{created_at:now-16000}]]){
 const id=String(n).repeat(32);make(id,extra);assert.equal(invoke(id).kind,'error');
}
assert.equal(queued.length,1);
const claimed='8'.repeat(32);make(claimed);writeFileSync(join(dir,claimed+'.claimed.json'),'',{mode:0o600});
assert.equal(invoke(claimed).kind,'error');assert.equal(queued.length,1,'unknown claim must not retry');
assert.equal(receive(dir,target,{rawInput:'../escape',agent:agent('expected')},now).kind,'error');
const linked='9'.repeat(32), foreign=join(root,'foreign.json');writeFileSync(foreign,'{}',{mode:0o600});
symlinkSync(foreign,join(dir,linked+'.pending.json'));
assert.equal(invoke(linked).kind,'error');assert.equal(readFileSync(foreign,'utf8'),'{}');
const broken='a'.repeat(32);
const brokenPath=join(dir,broken+'.pending.json');
const valid=JSON.stringify(make(broken,{text:'合成验证 😀'}));
for (const damaged of [
 '{"reque\\u0073t_id":"'+broken+'",'+valid.slice(1),
 valid+'{}',
 valid.replace('"version":1','"version":1.0'),
 Buffer.concat([Buffer.from(valid.slice(0,-1)+',"text":"'),Buffer.from([255]),Buffer.from('"}')])
]) {
 writeFileSync(brokenPath,damaged);
 assert.equal(invoke(broken).kind,'error');
 assert.equal(queued.length,1);
 assert.equal(existsSync(brokenPath),true);
 assert.equal(existsSync(join(dir,broken+'.claimed.json')),false);
 assert.equal(existsSync(join(dir,broken+'.receipt.json')),false);
}
writeFileSync(brokenPath,valid);
assert.equal(invoke(broken).kind,'success');
assert.equal(queued[1].message.content[0].text,'合成验证 😀');
const acceptedPath=join(dir,broken+'.receipt.json');
const accepted=readFileSync(acceptedPath,'utf8');
const damagedReceipt='{"st\\u0061te":"accepted",'+accepted.slice(1);
writeFileSync(acceptedPath,damagedReceipt);
assert.equal(invoke(broken).kind,'error');
assert.equal(queued.length,2);
assert.equal(readFileSync(acceptedPath,'utf8'),damagedReceipt);
const persistenceFault = () => { throw new Error('synthetic persistence failure'); };
for (const [key,phase] of [['b','claim file'],['c','claim directory'],['d','receipt file'],['e','link'],['f','receipt directory'],['01','index file'],['03','parent directory']]) {
 const id=key.repeat(32/key.length);
 make(id);
 const before=queued.length, trace=[];
 let files=0, dirs=0;
 const ops={
  syncFile(fd) {
   trace.push('file');
   if (++files===1 && phase==='claim file' || files===2 && phase==='index file' || files===3 && phase==='receipt file') persistenceFault();
   fsyncSync(fd);
  },
  syncDir(fd) {
   trace.push('directory');
   if (++dirs===1 && phase==='claim directory' || dirs===2 && phase==='receipt directory') persistenceFault();
   fsyncSync(fd);
  },
  syncParent(fd) { if(phase==='parent directory') persistenceFault(); fsyncSync(fd); },
  link(src,dst) { trace.push('link'); if(phase==='link') persistenceFault(); linkSync(src,dst); },
  unlink(path) { trace.push(path.endsWith('.pending.json')?'pending':path.endsWith('.claimed.json')?'claim cleanup':'temporary'); unlinkSync(path); },
 };
 const result=invoke(id,'expected',target,ops);
 const claimed=join(dir,id+'.claimed.json'), pending=join(dir,id+'.pending.json'), receipt=join(dir,id+'.receipt.json');
 assert.equal(result.kind,'error',phase);
 assert.equal(existsSync(claimed),true,phase);
 assert.equal(trace.includes('claim cleanup'),false,phase);
 if (phase.startsWith('claim') || phase==='index file' || phase==='parent directory') {
  assert.equal(queued.length,before,phase);
  assert.equal(existsSync(pending),true,phase);
  assert.equal(existsSync(receipt),false,phase);
 } else {
  assert.match(result.text,/uncertain/);
  assert.deepEqual(trace.slice(0,5),['file','file','directory','pending','file']);
  assert.equal(queued.length,before+1,phase);
  assert.equal(existsSync(pending),false,phase);
  const visible=phase==='receipt directory';
  assert.equal(existsSync(receipt),visible,phase);
  if (visible) {
   const bytes=readFileSync(receipt,'utf8');
   assert.equal(invoke(id,'expected',target,{...ops,syncDir:persistenceFault}).kind,'error');
   assert.equal(invoke(id).kind,'success');
   assert.equal(readFileSync(receipt,'utf8'),bytes);
  } else {
   assert.match(invoke(id).text,/uncertain/);
  }
  assert.equal(queued.length,before+1,phase+' replayed');
  assert.equal(existsSync(claimed),true,phase);
 }
}
const competing='0'.repeat(32);
make(competing);
const beforeLink=queued.length;
const incumbent={version:1,request_id:competing,instance:target.instance,home_id:target.home_id,
 session_id:target.session_id,pid:target.pid,state:'uncertain',error:'incumbent',created_at:now};
const outcome=invoke(competing,'expected',target,{syncFile:fsyncSync,syncDir:fsyncSync,unlink:unlinkSync,
 link(src,dst) { writeFileSync(dst,JSON.stringify(incumbent),{mode:0o600,flag:'wx'}); linkSync(src,dst); }});
assert.match(outcome.text,/uncertain/);
assert.deepEqual(JSON.parse(readFileSync(join(dir,competing+'.receipt.json'),'utf8')),incumbent);
assert.equal(invoke(competing).kind,'error');
assert.equal(queued.length,beforeLink+1);
assert.equal(existsSync(join(dir,competing+'.claimed.json')),true);
const missingIndex='09'.repeat(16), beforeMissing=queued.length;
make(missingIndex);
unlinkSync(join(dir,missingIndex+'.index.json'));
assert.equal(invoke(missingIndex).kind,'error');
assert.equal(queued.length,beforeMissing);
assert.equal(existsSync(join(dir,missingIndex+'.pending.json')),true);
assert.equal(existsSync(join(dir,missingIndex+'.receipt.json')),false);
const meta=join(root,'metadata');mkdirSync(join(meta,'inject'),{recursive:true,mode:0o700});
const put=(path,value)=>writeFileSync(path,JSON.stringify(value),{mode:0o600});
put(join(meta,'inject','servers.json'),[{pid:100,sessionId:'expected',startedAt:7}]);
put(join(meta,'session-mounts.json'),{version:1,owners:[{pid:100,sessionIds:['expected','background']}]});
assert.equal(foreground(meta,100).session_id,'expected');
put(join(meta,'session-mounts.json'),{version:1,owners:[{pid:100,sessionIds:['expected','codex:expected']}]});
assert.equal(foreground(meta,100),undefined,'backend collision must not borrow DSH identity');
// A shipped plugin is a gtmux writer even though an agent hosts its process.
// Refuse a wide managed root before making bridge directories or running tmux.
const home=join(root,'plugin-home'), managed=join(home,'.local','share','gtmux');
mkdirSync(managed,{recursive:true,mode:0o700});chmodSync(managed,0o755);
process.env.HOME=home;process.env.TMUX_PANE='%44';process.env.PATH='/no-fixture-executables';
apply({});
assert.equal(existsSync(join(managed,'terminal-clients')),false,'wide root must refuse publication');
assert.equal(existsSync(join(managed,'terminal-input')),false);

`
	cmd := exec.Command(node, "--input-type=module", "-", module, root)
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("native terminal contract: %v\n%s", err, out)
	}
}

func TestDSHTerminalArtifactPreflightPreservesForeignFiles(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DSH_HOME", t.TempDir())
	inst := agentInstallers["dsh"]
	if err := updateDSHPlugin(inst, "/opt/gtmux", true); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(inst.configPath())
	path := filepath.Join(filepath.Dir(inst.configPath()), "terminal-dst", "dsh-plugin.json")
	if err := os.WriteFile(path, []byte(`{"id":"foreign"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if updateDSHPlugin(inst, "/different/gtmux", true) == nil || updateDSHPlugin(inst, "", false) == nil {
		t.Fatal("foreign native component was replaced or removed")
	}
	after, _ := os.ReadFile(inst.configPath())
	if string(before) != string(after) {
		t.Fatal("preflight modified another artifact before refusal")
	}
}

// STM-001: DSH native terminal bridge accepts active v2 purpose input stores
// after a simulated APFS st_dev change across reboot, while rejecting tampered inodes.
func TestSTM001_DSHTerminalSurvivesRebootDevRenumbering(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DSH_HOME", filepath.Join(home, ".dsh"))
	if err := os.MkdirAll(filepath.Join(home, ".dsh"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := state.InitializePurposeStorage(); err != nil {
		t.Fatal(err)
	}
	inst := agentInstallers["dsh"]
	if err := updateDSHPlugin(inst, "/opt/gtmux", true); err != nil {
		t.Fatal(err)
	}
	root := state.Dir()
	for _, rel := range []string{".storage-layout-transition.json", "terminal-input-cutover.json"} {
		p := filepath.Join(root, rel)
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		if m, ok := doc["Marker"].(map[string]any); ok {
			m["Dev"] = uint64(66666661)
		}
		if bm, ok := doc["BaseMarker"].(map[string]any); ok {
			bm["Dev"] = uint64(66666661)
		}
		if d, ok := doc["directory"].(map[string]any); ok {
			d["dev"] = "66666661"
		}
		if m, ok := doc["marker"].(map[string]any); ok {
			m["dev"] = "66666661"
		}
		out, _ := json.Marshal(doc)
		if err := state.WritePrivateFile(p, out); err != nil {
			t.Fatal(err)
		}
	}

	bin := t.TempDir()
	tmuxStub := filepath.Join(bin, "tmux")
	if err := os.WriteFile(tmuxStub, []byte("#!/bin/sh\nprintf '1700000000\\n'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	bridge := filepath.Join(filepath.Dir(inst.configPath()), "terminal-dst", "bridge.mjs")
	script := `
import assert from 'node:assert/strict';
import {existsSync, readFileSync, writeFileSync} from 'node:fs';
import {join} from 'node:path';
import {pathToFileURL} from 'node:url';
const [bridgePath, home] = process.argv.slice(2);
process.env.HOME = home;
process.env.DSH_HOME = join(home, '.dsh');
process.env.TMUX_PANE = '%12';
const {apply} = await import(pathToFileURL(bridgePath).href);
apply({get(){return undefined;}, on(){}, inject(){}});
const clientsDir = join(home, '.local', 'share', 'gtmux', 'sessions', 'clients', 'terminal-clients');
assert.equal(existsSync(clientsDir), true, 'expected purpose terminal-clients directory after simulated st_dev reboot');
`
	cmd := exec.Command(node, "--input-type=module", "-", bridge, home)
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("DSH reboot st_dev resilience failed: %v\n%s", err, out)
	}
}
