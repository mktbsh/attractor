import assert from "node:assert/strict";
import {test} from "node:test";
import {mkdtemp,writeFile,chmod,rm,symlink} from "node:fs/promises";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {classify,createDesk} from "../everyday.mjs";
import {everydayInput} from "../commands.mjs";

test("route Japanese and English goals without silently executing flags or old commands",()=>{
 for(const [s,route] of [["fix the parser","fix"],["表示が遅い","perf"],["機能を追加","feature"],["review this performance change","review"],["仕組みを教えて","investigate"]]) {
   assert.equal(classify(everydayInput(s).goal),route);
 }
 for(const s of ["run --allow-evaluator","new --input","help","forx --out x","scope --id x"])assert.equal(everydayInput(s),null);
 assert.equal(everydayInput("goal review the --json option").goal,"review the --json option");
 assert.deepEqual(everydayInput('daily note "next step"'),{args:["note","next step"]});
 assert.throws(()=>everydayInput("hidden\u202eparam"));
});

test("worksheet failure cases cannot overwrite drafts, execute tools, resume untrusted state as evidence or read marker content",async()=>{
 const cwd=await mkdtemp(join(tmpdir(),"attractor-sheet-"));
 const desk=createDesk({inspect:()=>assert.fail("unexpected core call")});
 let editor="unsent";
 const ctx={cwd,sessionManager:{getSessionId:()=>"local"},isIdle:()=>true,hasPendingMessages:()=>false,ui:{getEditorText:()=>editor,setEditorText:x=>{editor=x}}};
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
 }finally{await rm(cwd,{force:true,recursive:true})}
});
