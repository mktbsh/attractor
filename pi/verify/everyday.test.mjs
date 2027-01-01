import assert from "node:assert/strict";
import {test} from "node:test";
import {mkdtemp,mkdir,writeFile,chmod,rm,symlink,stat} from "node:fs/promises";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {classify,createDesk} from "../everyday.mjs";
import {everydayInput} from "../commands.mjs";

test("route Japanese and English goals without silently executing flags or old commands",()=>{
 for(const [s,route] of [["fix the parser","fix"],["表示が遅い","perf"],["機能を追加","feature"],["review this performance change","review"],["仕組みを教えて","investigate"]]) {
   assert.equal(classify(everydayInput(s).goal),route);
 }
 for(const s of ["run --allow-evaluator","new --input","help",'"help"',"'status'",'"help" extra',"'verify' --store x",'"not closed',"forx --out x","scope --id x"])assert.equal(everydayInput(s),null);
 assert.equal(everydayInput("goal review the --json option").goal,"review the --json option");
 assert.deepEqual(everydayInput('daily note "next step"'),{args:["note","next step"]});
 assert.throws(()=>everydayInput("hidden\u202eparam"));
});

test("worksheet failure cases cannot overwrite drafts, execute tools, resume untrusted state as evidence or read marker content",async()=>{
 const cwd=await mkdtemp(join(tmpdir(),"attractor-sheet-"));
 const desk=createDesk({inspect:()=>assert.fail("unexpected core call")});
 let editor="unsent";
 const ctx={cwd,mode:"tui",sessionManager:{getSessionId:()=>"local"},isIdle:()=>true,hasPendingMessages:()=>false,ui:{getEditorText:()=>editor,setEditorText:x=>{editor=x}}};
 const invoke=s=>desk(everydayInput(s),ctx);
 try{
  await writeFile(join(cwd,"bad"),"SECRET_FIXTURE");
  await symlink(join(cwd,"bad"),join(cwd,"go.mod"));
  await assert.rejects(invoke("fix the bug"),/not empty/);
  editor="";await invoke("fix the bug");
  assert(!editor.includes("SECRET_FIXTURE"));
  await assert.rejects(invoke("daily check go"));
  await assert.rejects(invoke("daily route constructor"));
  await assert.rejects(invoke("daily pause bad"));
  editor="";await invoke("daily brief");assert.match(editor,/Reproduce/);
  await invoke("daily pause private.json");
  editor="";
  await symlink(join(cwd,"private.json"),join(cwd,"link"));
  await assert.rejects(invoke("daily resume link"));
  await chmod(join(cwd,"private.json"),0o644);await assert.rejects(invoke("daily resume private.json"));
  await writeFile(join(cwd,"bad.json"),'{"schema":1,"approval":"pass"}',{mode:0o600});
  await assert.rejects(invoke("daily resume bad.json"));assert.equal(editor,"");
  await assert.rejects(invoke("daily brief"),/No active/);
  await writeFile(join(cwd,"malformed.json"),'PRIVATE_SECRET',{mode:0o600});
  await assert.rejects(invoke("daily resume malformed.json"),e=>e.message==="Invalid checkpoint JSON."&&!e.message.includes("PRIVATE_SECRET"));
 }finally{await rm(cwd,{force:true,recursive:true})}
});

test("RPC never reads unknown composer state or overwrites an unsent client draft",async()=>{
 const cwd=await mkdtemp(join(tmpdir(),"attractor-rpc-sheet-"));
 const desk=createDesk({inspect:()=>assert.fail("unexpected core call")});
 const ctx={cwd,mode:"rpc",sessionManager:{getSessionId:()=>"local"},isIdle:()=>true,hasPendingMessages:()=>false,ui:{
  getEditorText:()=>assert.fail("RPC cannot inspect the composer"),
  setEditorText:()=>assert.fail("RPC must not change the composer"),
 }};
 const invoke=s=>desk(everydayInput(s),ctx);
 try{
  const started=await invoke("fix the bug");
  assert.match(started,/composer is unchanged/);
  for(const command of ["daily brief","daily pr","daily lesson"])assert.match(await invoke(command),/\n\nAttractor everyday \| fix\nGoal: fix the bug/);
  await invoke("daily pause private.json");
  assert.match(await invoke("daily resume private.json"),/Goal: fix the bug/);
 }finally{await rm(cwd,{force:true,recursive:true})}
});

test("UTF-8 checkpoint byte limit preserves worksheet on failed pause and supports roundtrip",async()=>{
 const root=await mkdtemp(join(tmpdir(),"attractor-sheet-size-"));
 const cwd=join(root,...Array(12).fill("x".repeat(200))); // valid deep project path
 try{
  await mkdir(cwd,{recursive:true});
  const ctx={cwd,mode:"rpc",sessionManager:{getSessionId:()=>"local"},isIdle:()=>true,hasPendingMessages:()=>false};
  let desk=createDesk({inspect:()=>assert.fail("unexpected core call")});
  const invoke=s=>desk(everydayInput(s),ctx);
  const goal="改".repeat(1000), note="修".repeat(1000);
  await invoke(goal);
  await invoke("daily note "+note);
  const before=await invoke("daily brief");
  await assert.rejects(invoke("daily pause oversize.json"),/Checkpoint is too large/);
  await assert.rejects(stat(join(cwd,"oversize.json")),e=>e.code==="ENOENT");
  assert.equal(await invoke("daily brief"),before);
  await invoke("daily note short");
  const shortened=await invoke("daily brief");
  await invoke("daily pause private.json");
  assert((await stat(join(cwd,"private.json"))).size<=8192);
  desk=createDesk({inspect:()=>assert.fail("unexpected core call")});
  const resumed=await invoke("daily resume private.json");
  assert.equal(resumed.split("\n\n")[1],shortened.split("\n\n")[1]);
 }finally{await rm(root,{force:true,recursive:true})}
});
