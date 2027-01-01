import assert from "node:assert/strict";
import { createServer } from "node:http";
import { spawn, execFileSync } from "node:child_process";
import { mkdtemp, mkdir, readFile, writeFile, stat, rm, readdir, cp } from "node:fs/promises";
import { existsSync } from "node:fs";
import { resolve, join, dirname } from "node:path";
import { tmpdir } from "node:os";
import { fileURLToPath } from "node:url";

const packageRoot=resolve(dirname(fileURLToPath(import.meta.url)),"../..");
const pi=join(packageRoot,"pi/verify/node_modules/.bin/pi");
const core=resolve(process.argv[2]??"");
assert(existsSync(core),"Pass an existing Attractor executable");
const temp=await mkdtemp(join(tmpdir(),"attractor-pi-smoke-"));
const cwd=join(temp,"project with space");
const profile=join(temp,"profile");
const agentDir=join(profile,".pi/agent");
await mkdir(cwd,{recursive:true});
await mkdir(agentDir,{recursive:true});
const env={PATH:process.env.PATH,HOME:profile,PI_CODING_AGENT_DIR:agentDir,PI_OFFLINE:"1",ATTRACTOR_BINARY:core,GIT_CONFIG_NOSYSTEM:"1",GIT_CONFIG_GLOBAL:"/dev/null",GIT_TERMINAL_PROMPT:"0"};
const run=(program,args,extra={})=>execFileSync(program,args,{cwd,env,timeout:45_000,maxBuffer:1<<20,encoding:"utf8",...extra});
const git=(...args)=>run("git",args).trim();
const cmd=(...args)=>JSON.parse(run(core,args));
const quote=(s)=>"'"+s+"'";
let proc;
const briefFrom=s=>{const mark="\n\nAttractor everyday | ";const index=s.indexOf(mark);assert(index>=0,"Expected full draft notification");return s.slice(index+2);};
class RPC {
 constructor(profileEnv=env,extraArgs=[]) {
  this.pending=new Map();this.notifications=[];this.composer="UNSENT_CLIENT_DRAFT";this.editorMutations=0;this.sequence=0;this.events=[];this.lines="";
  this.child=spawn(pi,["--mode","rpc","--no-session","--no-approve","--offline","--no-tools","--no-mcp","--no-context-files",...extraArgs],{cwd,env:profileEnv,stdio:["pipe","pipe","pipe"]});
  this.child.stderr.resume();
  this.child.stdout.on("data",chunk=>{
    this.lines+=chunk.toString("utf8");
    if(this.lines.length>(1<<20)){this.child.kill("SIGKILL");throw Error("RPC framing exceeded bound");}
    for(let i;(i=this.lines.indexOf("\n"))>=0;){
      const line=this.lines.slice(0,i);this.lines=this.lines.slice(i+1);
      const record=JSON.parse(line);
      if(record.type==="extension_ui_request"&&record.method==="set_editor_text"){this.composer=record.text;this.editorMutations++;}
      if(record.type==="extension_ui_request"&&record.method==="notify")this.notifications.push(record);
      if(["agent_start","agent_end","agent_settled","message_start","tool_execution_start"].includes(record.type))this.events.push(record);
      if(record.type==="response"&&this.pending.has(record.id)){
        const {resolve,reject,timer}=this.pending.get(record.id);clearTimeout(timer);this.pending.delete(record.id);
        if(record.success)resolve(record);else reject(new Error("RPC response failed: "+record.command));
      }
    }
  });
  this.child.on("exit",()=>{for(const {reject,timer} of this.pending.values()){clearTimeout(timer);reject(new Error("Pi exited before response"));}this.pending.clear()});
 }
 request(type,extra={}) {
  const id=String(++this.sequence);
  return new Promise((resolve,reject)=>{
   const timer=setTimeout(()=>{this.pending.delete(id);reject(new Error("RPC deadline: "+type));this.child.kill("SIGKILL")},15_000);
   this.pending.set(id,{resolve,reject,timer});
   this.child.stdin.write(JSON.stringify({type,id,...extra})+"\n");
  });
 }
 async slash(command, expectedType="info") {
  const before=this.notifications.length;
  const response=await this.request("prompt",{message:"/attractor "+command});
  assert.equal(response.data.disposition,"handled","slash must not initiate model request");
  const notices=this.notifications.slice(before);
  assert.equal(notices.length,1);
  assert.equal(notices[0].notifyType,expectedType,notices[0].message);
  assert.equal(this.events.length,0,"no model or tool activity");
  assert.equal(this.editorMutations,0,"no unobservable RPC editor mutation");
  assert.equal(this.composer,"UNSENT_CLIENT_DRAFT");
  return notices[0].message;
 }
 async close(){
  this.child.stdin.end();
  if(this.child.exitCode!==null)return;
  let timer;
  await new Promise(resolve=>{
   this.child.once("exit",resolve);
   timer=setTimeout(()=>this.child.kill("SIGKILL"),2000);
  });clearTimeout(timer);
 }
}
try{
  assert.equal(run(pi,["--version"]).trim(),"1.12.0");
  // Verify actual local package install from root manifest as users do.
  run(pi,["install",packageRoot]);
  assert(run(pi,["list"]).includes(packageRoot));
  proc=new RPC();
  let response=await proc.request("get_commands");
  for(const name of ["attractor","skill:attractor"])assert(response.data.commands.some(v=>v.name===name&&v.sourceInfo.origin==="package"));
  assert((await proc.slash("help")).includes("/attractor new"));
  assert((await proc.slash("status")).includes("Role Protocol available"));
  assert((await proc.slash('"help"')).includes("/attractor new"));
  assert((await proc.slash("'status'")).includes("Role Protocol available"));
  await proc.slash('"help" extra',"error");
  assert((await proc.slash("run --allow-evaluator", "error")).includes("Unknown"));
  // Freeze a real small Git contract. No evaluator invocation (checker path
  // deliberately absent). The selected core CLI creates/verifies all roots.
  git("init","-q");git("config","user.name","Attractor fixture");git("config","user.email","attractor@example.invalid");git("config","commit.gpgSign","false");
  await writeFile(join(cwd,"data"),"baseline");git("add","data");git("commit","-qm","base");const base=git("rev-parse","HEAD");
  git("checkout","-qb","cache");await writeFile(join(cwd,"cache"),"cache");git("add","cache");git("commit","-qm","cache");const a=git("rev-parse","HEAD");
  git("checkout","-q","--detach",base);await writeFile(join(cwd,"retry"),"retry");git("add","retry");git("commit","-qm","retry");const b=git("rev-parse","HEAD");
  git("checkout","-q","--detach",base);
  const contract={schema:1,task:"Fixture no evaluator",base,oracle:{checker_sha256:"a".repeat(64),environment_sha256:"b".repeat(64),mode:"trusted-local"},budget:{timeout_seconds:30,max_executions:8},checks:[{id:"one",required:true,expected:true,description:"fixture"}],worlds:[{id:"cache",strategy:"cache",baseline:a},{id:"retry",strategy:"retry",baseline:b}],hypothesis:{id:"fixture",variable:"data",outcome_check:"one",from:"c".repeat(64),to:"d".repeat(64),control_path:"data",sham_path:"label",claim:"Fixture only",refutation:"Fixture only"}};
  const store=join(cwd,"private evidence");
  await writeFile(join(cwd,"contract.json"),JSON.stringify(contract));
  const getId=(text,key)=>{const m=text.match(new RegExp('"'+key+'":"([0-9a-f]{64})"'));assert(m,"Expected "+key);return m[1];};
  const exp=getId(await proc.slash("seal-experiment --store "+quote(store)+" --input contract.json"),"contract");
  const roles=["navigator","theorist","foresight","builder","verifier","adversary"];
  const plan={schema:1,task:"Smoke",scope:"contract:"+exp,base,experiment:exp,knowledge:[],assignments:roles.map(role=>({role,principal:"principal-"+role,context:"context-"+role,budget:{calls:1,tokens:100,seconds:30}}))};
  await writeFile(join(cwd,"plan.json"),JSON.stringify(plan));
  const p=getId(await proc.slash("new --store "+quote(store)+" --input plan.json"),"plan");
  const o=getId(await proc.slash("open --store "+quote(store)+" --id "+p),"open");
  const viewFile=join(cwd,"navigator view.json");
  const viewCommand="view --store "+quote(store)+" --id "+o+" --role navigator --out "+quote(viewFile);
  const viewNotice=await proc.slash(viewCommand);
  assert(viewNotice.includes("Saved selected"));
  const view=JSON.parse(await readFile(viewFile,"utf8"));
  const shownView=viewNotice.match(/View digest: ([0-9a-f]{64})\./)?.[1];
  assert.equal(shownView,view.view,"operator notification must expose actual view ID, not just file checksum");
  assert.equal(view.assignment_view.assignment.role,"navigator");
  assert.equal(view.assignment_view.separation,"procedural-unverified");
  assert.equal((await stat(viewFile)).mode&0o777,0o600);
  await proc.slash(viewCommand,"error"); // no overwrite
  // A real deterministic worker adapter launches a fresh Pi offline RPC
  // process in its private cwd via the pinned native worker interface. The
  // outer smoke only inspects its immutable metadata; no model prompt.
  const rpcWorker=join(cwd,"worker-adapter.sh");
  const workerView=shownView;
  // The inner extension constructs the candidate from the actual projected
  // brief. The adapter relays the observed RPC payload exactly; it must not
  // invent candidate text after the inner process returns.
  const extBody=`import {readFile} from "node:fs/promises";
export default function(pi){pi.registerCommand("fixture-worker",{handler:async(_args,ctx)=>{
  const brief=JSON.parse(await readFile("role-brief.json","utf8"));
  const candidate={schema:1,view:brief.view,role:brief.assignment_view.assignment.role,statement:"private marker for "+brief.task+" "+brief.view.slice(0,10),falsifier:"",horizon:""};
  ctx.ui.notify(JSON.stringify(candidate),"info")
}})}`;
  const piScript=await (await import("node:fs/promises")).realpath(pi);
  const jsBody=`import {spawn} from "node:child_process";import assert from "node:assert/strict";import {mkdir,writeFile} from "node:fs/promises";
let buf=[];for await(const chunk of process.stdin)buf.push(chunk);const input=Buffer.concat(buf);const brief=JSON.parse(input);assert.equal(brief.view,${JSON.stringify(workerView)});assert.equal(brief.assignment_view.assignment.role,"navigator");assert(!process.env.OPENAI_API_KEY);assert(!process.env.ATTRACTOR_BINARY);
await writeFile("role-brief.json",input,{flag:"wx",mode:0o600});
await mkdir(".pi/agent",{recursive:true}); const p=spawn(${JSON.stringify(process.execPath)},[${JSON.stringify(piScript)},"--mode","rpc","--no-session","--no-approve","--offline","--no-tools","--no-mcp","--no-context-files","--no-extensions","-e","./extension.mjs"],{cwd:process.cwd(),env:{PATH:process.env.PATH,HOME:process.cwd(),PI_CODING_AGENT_DIR:process.cwd()+"/.pi/agent",PI_OFFLINE:"1"},stdio:["pipe","pipe","pipe"]});
p.stderr.resume();let raw="",handled=false,observed=null;const timer=setTimeout(()=>p.kill("SIGKILL"),10000);
p.stdout.on("data",chunk=>{raw+=chunk;for(let i;(i=raw.indexOf("\\n"))>=0;){const v=JSON.parse(raw.slice(0,i));raw=raw.slice(i+1);assert(!["agent_start","tool_execution_start","agent_settled"].includes(v.type));if(v.id==="commands"){assert(v.data.commands.some(c=>c.name==="fixture-worker"));p.stdin.write(JSON.stringify({id:"prompt",type:"prompt",message:"/fixture-worker"})+"\\n")}if(v.type==="extension_ui_request"&&typeof v.message==="string"&&v.message.startsWith("{")){assert.equal(observed,null);const c=JSON.parse(v.message);assert.equal(c.view,brief.view);assert.equal(c.role,brief.assignment_view.assignment.role);assert.equal(c.statement,"private marker for "+brief.task+" "+brief.view.slice(0,10));observed=v.message}if(v.id==="prompt"){assert.equal(v.data.disposition,"handled");handled=true;p.stdin.end()}}});
p.stdin.write(JSON.stringify({id:"commands",type:"get_commands"})+"\\n");p.on("exit",code=>{clearTimeout(timer);assert.equal(code,0);assert(observed!==null&&handled);process.stdout.write(observed)});`;
  // The worker hash covers this exact trusted adapter script, including
  // its absolute reviewed interpreter path and inline JS source bytes.
  // Do not read mutable JS after the grant: embed them into the script.
  const workerScript=`#!/bin/sh
set -eu
cat > extension.mjs <<'EXT'
${extBody}
EXT
cat > worker.mjs <<'JS'
${jsBody}
JS
exec '${process.execPath}' worker.mjs
`;
  await writeFile(rpcWorker,workerScript,{mode:0o700});
  const workerSha=(await import("node:crypto")).createHash("sha256").update(workerScript).digest("hex");
  const wg=cmd("role","worker-grant","-store",store,"-id",shownView,"-worker-sha256",workerSha,"-operator","fixture-operator","-timeout-seconds","15","-output-bytes","8192","-allow");
  const receiptBefore=(await readdir(store)).length;
  await proc.slash("worker-run --store "+quote(store)+" --id "+wg.grant+" --worker "+quote(rpcWorker)+" --allow true","error");
  assert.equal((await readdir(store)).length,receiptBefore);
  const wr=cmd("role","worker-run","-store",store,"-id",wg.grant,"-worker",rpcWorker,"-allow");
  assert.equal(wr.status,"completed");assert.equal(wr.assessment,"not-submitted");
  const workerOut=join(cwd,"worker-output.json");
  cmd("role","worker-export","-store",store,"-id",wr.receipt,"-out",workerOut);
  const actualCandidate=JSON.parse(await readFile(workerOut,"utf8"));
  const expectedStatement="private marker for "+view.task+" "+shownView.slice(0,10);
  assert.equal(actualCandidate.statement,expectedStatement);
  assert.equal(actualCandidate.view,shownView);
  assert.deepEqual(actualCandidate,{schema:1,view:shownView,role:"navigator",statement:expectedStatement,falsifier:"",horizon:""});
  const candidateRaw=await readFile(workerOut);
  assert.equal(wr.stdout_sha256,(await import("node:crypto")).createHash("sha256").update(candidateRaw).digest("hex"));
  assert.equal(wr.stdout_bytes,candidateRaw.length);
  const workerNotice=await proc.slash("worker-inspect --store "+quote(store)+" --id "+wr.receipt);
  assert(workerNotice.includes('"assessment":"not-submitted"')&&workerNotice.includes('"status":"completed"'));
  assert(!workerNotice.includes(expectedStatement));
  assert(workerNotice.includes(shownView)&&workerNotice.includes(workerSha)&&workerNotice.includes(wr.brief_sha256));
  const draftPath=join(cwd,"submission draft.json");
  const draftCommand="draft --store "+quote(store)+" --id "+shownView+" --out "+quote(draftPath);
  const draftNotice=await proc.slash(draftCommand);
  assert(draftNotice.includes("Draft is unsubmitable"));
  await proc.slash(draftCommand,"error");
  const draft=JSON.parse(await readFile(draftPath,"utf8"));
  assert.equal((await stat(draftPath)).mode&0o777,0o600);
  assert.equal(draft.state,"draft");assert.equal(draft.reads,null);assert.equal(draft.statement,"");
  assert.deepEqual(draft.usage,{calls:null,tokens:null,seconds:null});
  const priorNodes=(await readdir(store)).length;
  await proc.slash("submit --store "+quote(store)+" --id "+o+" --input "+quote(draftPath),"error");
  assert.equal((await readdir(store)).length,priorNodes);
  const submission={view:view.view,role:"navigator",principal:"principal-navigator",context:"context-navigator",reads:view.assignment_view.allowed,state:"submitted",kind:"frame",statement:expectedStatement,commit:"",evidence:"",judgment:"",falsifier:"",horizon:"",usage:{calls:null,tokens:null,seconds:null}};
  const workerDraftPath=join(cwd,"worker candidate draft.json");
  const shownReceipt=getId(workerNotice,"receipt");
  assert.equal(shownReceipt,wr.receipt);
  const workerDraftCommand="worker-draft --store "+quote(store)+" --id "+shownReceipt+" --out "+quote(workerDraftPath);
  const beforeDraft=(await readdir(store)).sort();
  const workerDraftNotice=await proc.slash(workerDraftCommand);
  assert(workerDraftNotice.includes(shownReceipt)&&workerDraftNotice.includes(shownView)&&workerDraftNotice.includes("Draft is unsubmitable"));
  assert(!workerDraftNotice.includes(submission.statement));
  const workerDraft=JSON.parse(await readFile(workerDraftPath,"utf8"));
  assert.equal((await stat(workerDraftPath)).mode&0o777,0o600);
  assert.deepEqual(workerDraft,{...draft,statement:submission.statement});
  assert.deepEqual((await readdir(store)).sort(),beforeDraft);
  await proc.slash(workerDraftCommand,"error");
  await proc.slash("worker-draft --store "+quote(store)+" --id "+shownView+" --out "+quote(join(cwd,"not-a-receipt.json")),"error");
  await proc.slash("submit --store "+quote(store)+" --id "+o+" --input "+quote(workerDraftPath),"error");
  assert.deepEqual((await readdir(store)).sort(),beforeDraft);
  // Explicit operator accepts the candidate text and declares state/reads
  // (usage remains unknown); only this later submit stores a role result.
  const completed={...workerDraft,state:"submitted",reads:submission.reads};
  assert.deepEqual(completed,submission);
  await writeFile(join(cwd,"submission.json"),JSON.stringify(completed));
  const receipt=getId(await proc.slash("submit --store "+quote(store)+" --id "+o+" --input submission.json"),"submission");
  await writeFile(join(cwd,"close.json"),JSON.stringify({submissions:[receipt]}));
  const close=getId(await proc.slash("close --store "+quote(store)+" --id "+o+" --input close.json"),"close");
  const reportFile=join(cwd,"report.json");
  await proc.slash("inspect --store "+quote(store)+" --id "+close+" --out "+quote(reportFile));
  const report=JSON.parse(await readFile(reportFile,"utf8"));
  assert.equal(report.close,close);
  assert.equal(report.stages[0].rows[0].assessment.state,"submitted");
  assert.equal(report.stages[0].rows[0].assessment.budget,"unknown");
  assert.deepEqual(report,cmd("role","inspect","-store",store,"-id",close));
  // Advance combines an explicit selected close and its deterministic next
  // stage open. Neither a current cursor nor an implicit "latest" exists.
  const advanceCommand="advance --store "+quote(store)+" --id "+o+" --input close.json";
  const advanced=await proc.slash(advanceCommand);
  assert.equal(getId(advanced,"close"),close);
  const next=getId(advanced,"open");
  assert.equal(next,cmd("role","open","-store",store,"-id",close).open);
  assert.equal(await proc.slash(advanceCommand),advanced);
  const progress=await proc.slash("progress --store "+quote(store)+" --id "+next);
  assert(progress.includes('"stage":2')&&progress.includes('"closed_stages":1')&&progress.includes('"roles":["theorist","foresight"]'));
  await proc.slash("advance --store "+quote(store)+" --id "+close+" --input close.json","error");
  await proc.slash(advanceCommand+" --allow true","error");
  assert(!proc.notifications.some(n=>n.message.includes(submission.statement)));
  // Seal and execute both exact stage-two text roles through terminal
  // authorization; their independent private processes return deterministic
  // typed bytes. The actual Pi command may only inspect or project a receipt.
  const batchGrants=[],batchBindings=[],batchExpected=[];
  for(const role of ["theorist","foresight"]){
    const projected=cmd("role","view","-store",store,"-id",next,"-role",role);
    const candidate={schema:1,view:projected.view,role,statement:"private batch candidate "+role+" "+projected.view.slice(0,8),falsifier:role==="foresight"?"check:ok=fail":"opposite observation",horizon:role==="foresight"?"one trial":""};
    // The check ID is from the actual frozen role contract, not a guessed
    // check name.
    if(role==="foresight")candidate.falsifier="check:"+projected.checks[0].id+"=fail";
    const body="#!/bin/sh\nset -eu\ncat <<'CANDIDATE'\n"+JSON.stringify(candidate)+"\nCANDIDATE\n";
    const path=join(cwd,role+"-worker");
    await writeFile(path,body,{mode:0o700});
    const hash=(await import("node:crypto")).createHash("sha256").update(body).digest("hex");
    const grant=cmd("role","worker-grant","-store",store,"-id",projected.view,"-worker-sha256",hash,"-operator","fixture-operator","-timeout-seconds","5","-output-bytes","8192","-allow");
    batchGrants.push(grant.grant);batchBindings.push({grant:grant.grant,path});batchExpected.push(candidate);
  }
  const batchPlanPath=join(cwd,"batch-plan.json"), batchInputPath=join(cwd,"batch-input.json");
  await writeFile(batchPlanPath,JSON.stringify({schema:1,open:next,grants:batchGrants,parallelism:2,timeout_seconds:10}));
  await writeFile(batchInputPath,JSON.stringify({schema:1,workers:batchBindings}));
  const bp=cmd("role","worker-batch-seal","-store",store,"-id",next,"-input",batchPlanPath);
  const beforeBatch=(await readdir(store)).sort();
  await proc.slash("worker-batch-run --store "+quote(store)+" --id "+bp.batch_plan+" --input "+quote(batchInputPath)+" --allow true","error");
  assert.deepEqual((await readdir(store)).sort(),beforeBatch);
  const br=cmd("role","worker-batch-run","-store",store,"-id",bp.batch_plan,"-input",batchInputPath,"-allow");
  assert.equal(br.completed,2); assert.equal(br.unknown,0);assert.equal(br.assessment,"not-submitted");
  const afterBatch=(await readdir(store)).sort();assert.equal(afterBatch.length,beforeBatch.length+4);
  const batchNotice=await proc.slash("worker-batch-inspect --store "+quote(store)+" --id "+br.batch_result);
  assert(batchNotice.includes('"completed":2')&&batchNotice.includes(br.batch_attempt)&&batchNotice.includes(br.batch_result));
  for(let i=0;i<br.rows.length;i++){
    assert(batchNotice.includes(br.rows[i].receipt));assert(!batchNotice.includes(batchExpected[i].statement));
    const dest=join(cwd,"batch-draft-"+i+".json");
    await proc.slash("worker-draft --store "+quote(store)+" --id "+br.rows[i].receipt+" --out "+quote(dest));
    const draft=JSON.parse(await readFile(dest,"utf8"));
    assert.equal(draft.statement,batchExpected[i].statement);assert.equal(draft.state,"draft");assert.equal(draft.reads,null);
    assert.equal((await stat(dest)).mode&0o777,0o600);
  }
  assert.deepEqual((await readdir(store)).sort(),afterBatch);
  assert.equal(cmd("role","progress","-store",store,"-id",next).state,"open");
  // Actual stage-three Builder candidate creation is terminal-authorized.
  // The original Git checkout stays untouched and the artifact is imported
  // only by this explicit synthetic operator fixture.
  await writeFile(join(cwd,"empty-stage.json"),JSON.stringify({submissions:[]}));
  const buildOpen=cmd("role","advance","-store",store,"-id",next,"-input",join(cwd,"empty-stage.json")).open;
  const buildView=cmd("role","view","-store",store,"-id",buildOpen,"-role","builder");
  const builder=join(cwd,"builder-worker"), builderInput=join(cwd,"builder-paths.json");
  const builderScript="#!/bin/sh\nset -eu\ntest \"$(cat data)\" = baseline\ntest -z \"${OPENAI_API_KEY-}\"\nprintf 'review candidate' > data\nprintf 'private builder stdout marker'\n";
  await writeFile(builder,builderScript,{mode:0o700});
  await writeFile(builderInput,JSON.stringify({paths:["data"]}));
  const builderHash=(await import("node:crypto")).createHash("sha256").update(builderScript).digest("hex");
  const bg=cmd("role","worker-builder-grant","-store",store,"-id",buildView.view,"-repo",cwd,"-input",builderInput,"-worker-sha256",builderHash,"-operator","fixture","-timeout-seconds","5","-output-bytes","8192","-allow");
  const preBuild=(await readdir(store)).sort();
  await proc.slash("worker-builder-run --store "+quote(store)+" --id "+bg.grant+" --repo "+quote(cwd)+" --worker "+quote(builder)+" --allow true","error");
  assert.deepEqual((await readdir(store)).sort(),preBuild);
  const artifact=cmd("role","worker-builder-run","-store",store,"-id",bg.grant,"-repo",cwd,"-worker",builder,"-allow");
  assert.equal(artifact.status,"candidate-recorded");assert.equal(artifact.parent,base); assert.equal(artifact.assessment,"not-submitted");
  assert.equal((await readdir(store)).length,preBuild.length+1);
  assert.equal(await readFile(join(cwd,"data"),"utf8"),"baseline");assert.equal(git("rev-parse","HEAD"),base);
  const artifactNotice=await proc.slash("worker-builder-inspect --store "+quote(store)+" --id "+artifact.builder_receipt);
  assert(artifactNotice.includes(artifact.candidate_commit)&&artifactNotice.includes(artifact.builder_receipt)&&artifactNotice.includes("candidate-recorded"));
  assert(!artifactNotice.includes("private builder stdout marker")&&!artifactNotice.includes("review candidate"));
  const bundlePath=join(cwd,"review-candidate.bundle");
  cmd("role","worker-builder-export","-store",store,"-id",artifact.builder_receipt,"-out",bundlePath);
  assert.equal((await stat(bundlePath)).mode&0o777,0o600);
  git("bundle","verify",bundlePath);git("fetch",bundlePath,"refs/heads/attractor-candidate:refs/heads/review-candidate");
  const verified=cmd("role","worker-builder-verify","-store",store,"-id",artifact.builder_receipt,"-repo",cwd);
  assert.equal(verified.git_verification,"verified-imported-candidate");assert.equal(git("rev-parse","refs/heads/review-candidate^"),base);
  assert.equal(git("show","refs/heads/review-candidate:data"),"review candidate");
  assert.equal(cmd("role","progress","-store",store,"-id",buildOpen).state,"open");
  // Actual six-role artifact-review fixture runs pinned checkers with
  // explicit terminal authorization. Pi can inspect and export only the
  // selected verifier projection, never execute or submit it implicitly.
  const scopedFixture=join(temp,"artifact-review");
  run("bash",[join(packageRoot,"examples/roles/builder-link-demo.sh"),core,scopedFixture]);
  const scoped=JSON.parse(await readFile(join(scopedFixture,"final-measurement.json"),"utf8"));
  const scopedStore=join(scopedFixture,"store"),scopedResult=scoped.challenger.result;
  const marker=await readFile(join(scopedFixture,"count"));
  const scopedNotice=await proc.slash("artifact-inspect --store "+quote(scopedStore)+" --id "+scopedResult);
  assert(scopedNotice.includes('"scope":"single-artifact"')&&scopedNotice.includes('"judgment":"pass"')&&scopedNotice.includes(scoped.candidate)&&scopedNotice.includes(scopedResult));
  assert(!scopedNotice.includes("checked-port")&&!scopedNotice.includes("Artifact required"));
  const artifactObs=join(cwd,"scoped-observation.json");
  const observationNotice=await proc.slash("observation --store "+quote(scopedStore)+" --id "+scoped.stage+" --result "+getId(scopedNotice,"result")+" --out "+quote(artifactObs));
  assert(observationNotice.includes("Result digest: "+scopedResult));assert(!observationNotice.includes("checked-port"));
  assert.equal((await stat(artifactObs)).mode&0o777,0o600);
  const scopedProjection=JSON.parse(await readFile(artifactObs,"utf8"));
  assert.deepEqual(scopedProjection,cmd("role","observation","-store",scopedStore,"-id",scoped.stage,"-role","verifier","-result",scopedResult));
  assert.equal(scopedProjection.judgment,"pass");assert.equal(scopedProjection.checks[0].facts[0].id,"checked-port");
  const nodeCount=(await readdir(scopedStore)).length;
  await proc.slash("artifact-observe --store "+quote(scopedStore)+" --id "+scoped.stage+" --allow-evaluator true","error");
  await proc.slash("observation --store "+quote(scopedStore)+" --id "+scoped.stage+" --result "+scopedResult+" --out "+quote(artifactObs),"error");
  assert.equal((await readdir(scopedStore)).length,nodeCount);
  assert.deepEqual(await readFile(join(scopedFixture,"count")),marker);
  const linked=JSON.parse(await readFile(join(scopedFixture,"link-measurement.json"),"utf8"));
  const linkedViewFile=join(cwd,"linked-verifier-view.json");
  await proc.slash("view --store "+quote(scopedStore)+" --id "+linked.linked.review_open+" --role verifier --out "+quote(linkedViewFile));
  const linkedView=JSON.parse(await readFile(linkedViewFile,"utf8"));
  assert.equal(linkedView.knowledge.length,1);
  assert.equal(linkedView.knowledge[0].content.builder_receipt,linked.builder_receipt);
  assert(!("bundle_base64" in linkedView.knowledge[0].content));
  assert.equal(linkedView.knowledge[0].content.commit,linked.candidate);
  const linkedArtifactNotice=await proc.slash("artifact-inspect --store "+quote(scopedStore)+" --id "+linked.linked.result);
  assert(linkedArtifactNotice.includes(linked.linked.result)&&linkedArtifactNotice.includes('"judgment":"pass"'));
  const linkedCloseNotice=await proc.slash("inspect --store "+quote(scopedStore)+" --id "+linked.linked.close);
  assert(linkedCloseNotice.includes("eligible-for-human-review"));
  assert.deepEqual(await readFile(join(scopedFixture,"count")),marker);
  // Drive the everyday workflow through the installed Pi host, including a
  // process restart, and use real evidence from the core's independent fixture.
  await writeFile(join(cwd,"go.mod"),"module fixture\ngo 1.27.5\n");
  const goal="不具合を修正：ユーザー名 O'Brien を保持する";
  const initial=await proc.slash(goal);
  assert.match(initial,/Everyday: fix/);
  assert.match(initial,/composer is unchanged/);
  assert(briefFrom(initial).includes(goal));
  await proc.slash("daily check go");
  await proc.slash("daily budget standard");
  await proc.slash('daily note "Reproduced the apostrophe case; run regression next."');
  const work=briefFrom(await proc.slash("daily brief")), card=join(temp,"private card.json");
  assert.match(work,/go test \.\/\.\.\./);
  await proc.slash("daily pause "+quote(card));
  assert.equal((await stat(card)).mode&0o777,0o600);
  await proc.close();proc=new RPC();
  await proc.slash("daily brief","error");
  assert.equal(briefFrom(await proc.slash("daily resume "+quote(card))),work);
  await proc.slash("daily pause "+quote(card),"error"); // does not discard the active task
  const observe="daily observe --store "+quote(scopedStore)+" --id "+scopedResult+" --commit ";
  await proc.slash(observe+base,"error");
  assert.match(briefFrom(await proc.slash("daily pr")),/Verification unknown/);
  await proc.slash(observe+scoped.candidate);
  const pr=briefFrom(await proc.slash("daily pr"));assert(pr.includes(scopedResult));
  assert(!pr.includes(scopedStore));assert.match(pr,/not fresh execution/);
  assert.match(briefFrom(await proc.slash("daily lesson")),/Do not store or adopt/);
  await proc.slash(observe+base,"error");
  assert.match(briefFrom(await proc.slash("daily pr")),/Verification unknown/);
  await proc.slash("daily discard");
  assert.deepEqual(await readFile(join(scopedFixture,"count")),marker);
  // Offline replay of a genuine prior measured receipt through Pi. No
  // checker launch, only frozen typed evidence, no mutation of source.
  const archived=join(packageRoot,"dogfood/roles/retrospective/store");
  const result="28e7e21e97178d8ecc6769c17c8ae63de9378764d67941f3eeb7e3169ea4c10c";
  assert((await proc.slash("verify --store "+quote(archived)+" --id "+result)).includes("verified-saved-claims"));
  const out=join(cwd,"replay.json");
  await proc.slash("replay --store "+quote(archived)+" --id "+result+" --out "+quote(out));
  assert.deepEqual(JSON.parse(await readFile(out,"utf8")),cmd("experiment","replay","-store",archived,"-id",result));
  // A real fixture generates capsule and trajectory records with the
  // existing core CLI, independently from Pi's read-only commands.
  const fixture=join(temp,"capsule-fixture");
  run("bash",[join(packageRoot,"examples/capsule/demo.sh"),core,fixture]);
  const capsStore=join(fixture,"store");
  const findKind=async(dir,kind)=>{
    for(const name of await readdir(dir)){
      if(!/^[a-f0-9]{64}\.json$/.test(name))continue;
      const node=JSON.parse(await readFile(join(dir,name),"utf8"));
      if(node.kind===kind)return name.slice(0,64);
    }
    throw new Error("No fixture evidence kind "+kind);
  };
  const capId=await findKind(capsStore,"capsule-receipt");
  const capSummary=await proc.slash("capsule --store "+quote(capsStore)+" --id "+capId);
  assert(capSummary.includes('"status":"completed"'));
  assert(capSummary.includes('"isolation":"none-trusted-local"'));
  const trajStore=join(fixture,"kernel/store");
  const trajId=await findKind(trajStore,"trajectory");
  const trajSummary=await proc.slash("trajectory --store "+quote(trajStore)+" --id "+trajId);
  assert(trajSummary.includes('"convergence":"no-observed-convergence"'));
  assert(trajSummary.includes('"tracks":2'));
  // The original routing demo creates a real deterministic JSON receipt.
  const world=join(temp,"worldline-fixture");
  run("bash",[join(packageRoot,"examples/routing/demo.sh"),core,world]);
  const worldReceipts=(await readdir(join(world,"records"))).filter(n=>/^[a-f0-9]{64}\.json$/.test(n));
  assert(worldReceipts.length>=1);
  // Use actual fixture Git repository for replay, not Pi's unrelated project.
  // RPC client cwd remains the project; import the archived refs/objects
  // into its Git store before testing replay against those exact objects.
  const worldRepo=join(world,"router");
  // Detached worktrees do not automatically contribute refs to a bundle.
  // Preserve each selected receipt candidate with an explicit fixture ref.
  let n=0;
  for(const receiptName of worldReceipts){
    const receipt=JSON.parse(await readFile(join(world,"records",receiptName),"utf8"));
    for(const candidate of receipt.manifest.candidates){
      if(/^(?:[a-f0-9]{40}|[a-f0-9]{64})$/.test(candidate.commit))run("git",["-C",worldRepo,"update-ref","refs/heads/pi-smoke-"+(++n),candidate.commit]);
    }
  }
  run("git",["-C",worldRepo,"bundle","create",join(temp,"world.bundle"),"--all"]);
  run("git",["fetch",join(temp,"world.bundle"),"refs/*:refs/pi-smoke/*"]);
  const worldSummary=await proc.slash("worldline-replay --receipt "+quote(join(world,"records",worldReceipts[0])));
  assert(worldSummary.includes('"manifest_sha256"'));
  assert(worldSummary.includes('"worldlines"'));
  assert.equal(proc.events.length,0);
  await proc.close();proc=null;
  // A separate fresh profile, same host and a committed local git package.
  // Pi does not parse git:file:// as a git source in 1.12.0. Git's
  // explicit URL rewrite maps the accepted https URL to a private local
  // repository; no network, remote service, or credentials are involved.
  const gitPkg=join(temp,"git-package");
  await mkdir(gitPkg);
  await cp(join(packageRoot,"package.json"),join(gitPkg,"package.json"));
  await cp(join(packageRoot,"pi/extension.mjs"),join(gitPkg,"pi/extension.mjs"),{recursive:true,force:false});
  await cp(join(packageRoot,"pi/commands.mjs"),join(gitPkg,"pi/commands.mjs"));
  await cp(join(packageRoot,"pi/everyday.mjs"),join(gitPkg,"pi/everyday.mjs"));
  await cp(join(packageRoot,"pi/skills"),join(gitPkg,"pi/skills"),{recursive:true});
  const gp=(...args)=>run("git",args,{cwd:gitPkg}).trim();
  gp("init","-q");gp("config","user.name","Attractor fixture");gp("config","user.email","attractor@example.invalid");gp("config","commit.gpgSign","false");gp("add",".");gp("commit","-qm","fixture package");
  const gitRef=gp("rev-parse","HEAD");
  // Pi OFFLINE suppresses startup fetch, not explicit local install.
  // No local-package configuration is carried to this fresh profile.
  const gitProfile=join(temp,"git-profile");
  const gitAgentDir=join(gitProfile,".pi/agent");
  await mkdir(gitAgentDir,{recursive:true});
  const freshEnv={...env,HOME:gitProfile,PI_CODING_AGENT_DIR:gitAgentDir};
  const gitSource="https://attractor-pi.invalid/fixture/attractor.git";
  const localConfig=join(gitProfile,".gitconfig");
  // URL mapping is scoped exclusively to this fixture process/environment.
  run("git",["config","--file",localConfig,"url.file://"+gitPkg+".insteadOf",gitSource]);
  const gitEnv={...freshEnv,GIT_CONFIG_GLOBAL:localConfig,GIT_ALLOW_PROTOCOL:"file:https",PI_OFFLINE:"0"};
  run(pi,["install","git:"+gitSource+"@"+gitRef],{env:gitEnv});
  assert(run(pi,["list"],{env:freshEnv}).includes("attractor-pi.invalid"));
  proc=new RPC(freshEnv);response=await proc.request("get_commands");
  for(const name of ["attractor","skill:attractor"]){
    const resource=response.data.commands.find(v=>v.name===name);
    assert(resource&&resource.sourceInfo.origin==="package");
    assert(resource.sourceInfo.path.startsWith(join(gitAgentDir,"git")));
  }
  await proc.slash("status");
  assert.equal(proc.events.length,0);
  await proc.close();proc=null;
  // Explicit operator send through a real pinned Pi turn; local deterministic
  // responder only. Merely preparing the notification draft must not make a request.
  const arrivals=[];
  const local=createServer(async(req,res)=>{
    let bytes=0,body=[];
    for await(const chunk of req){bytes+=chunk.length;if(bytes>131072){res.writeHead(413).end();return;}body.push(chunk);}
    const wire=JSON.parse(Buffer.concat(body));
    arrivals.push({method:req.method,path:req.url,model:wire.model,last:wire.messages.at(-1),tools:wire.tools??[]});
    const message=(delta,finish_reason)=>"data: "+JSON.stringify({id:"local",object:"chat.completion.chunk",created:0,model:"desk",choices:[{index:0,delta,finish_reason}]})+"\n\n";
    res.writeHead(200,{"content-type":"text/event-stream"});
    res.end(message({role:"assistant"},null)+message({content:"FIXTURE_ACK"},null)+message({},"stop")+"data: [DONE]\n\n");
  });
  try{
    await new Promise((res,rej)=>{local.once("error",rej);local.listen(0,"127.0.0.1",res);});
    await writeFile(join(gitAgentDir,"models.json"),JSON.stringify({providers:{local:{
      baseUrl:"http://127.0.0.1:"+local.address().port+"/v1",api:"openai-completions",apiKey:"synthetic-only",
      models:[{id:"desk",name:"desk",reasoning:false,input:["text"],contextWindow:32768,maxTokens:256,cost:{input:0,output:0,cacheRead:0,cacheWrite:0}}]
    }}}),{flag:"wx",mode:0o600});
    proc=new RPC(gitEnv,["--provider","local","--model","desk","--thinking","off"]);
    const draft=briefFrom(await proc.slash("レビューして、ファイルは編集しない"));
    assert.equal(arrivals.length,0);
    assert.match(draft,/Attractor everyday \| review/);assert.match(draft,/local\/desk/);
    await proc.request("prompt",{message:draft}); // simulates operator copying and sending, not extension send
    const until=Date.now()+15000;
    while(!proc.events.some(v=>v.type==="agent_settled") && Date.now()<until)await new Promise(r=>setTimeout(r,25));
    assert.equal(proc.events.filter(v=>v.type==="agent_settled").length,1);
    assert(!proc.events.some(v=>v.type==="tool_execution_start"));
    assert.equal(arrivals.length,1);
    const [w]=arrivals;assert.equal(w.method,"POST");assert.equal(w.path,"/v1/chat/completions");
    assert.equal(w.model,"desk");assert.equal(w.last.role,"user");assert.deepEqual(w.tools,[]);
    assert.equal(typeof w.last.content==="string"?w.last.content:w.last.content.map(x=>x.text).join(""),draft);
    const transcript=(await proc.request("get_messages")).data.messages;
    assert(transcript.some(m=>m.role==="assistant"&&m.content.some(x=>x.text==="FIXTURE_ACK")));
    await proc.close();proc=null;
  }finally{local.closeAllConnections();await new Promise(res=>local.close(res));}
  console.log("Everyday: goal → 1 non-mutating RPC brief / 0 JSON inputs; 0 requests until explicit send, 1 loopback Pi completion after; exact saved artifact, wrong SHA refusal, restart and private worksheet replay verified. No paid inference.");
  console.log("Pi 1.12.0 smoke: real local + pinned git source install, extension/skill discovery, slash help/status, role seal/open/view/submit/close/inspect, offline experiment verify/replay, actual capsule/trajectory/worldline safe summaries fresh offline pinned role-worker RPC→typed unsubmitted draft paired worker batch metadata and controller-built artifact import/inspect; slash operations produced no model or tool events.");
}finally{
  await proc?.close();
  await rm(temp,{recursive:true,force:true});
}
