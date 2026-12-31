import assert from "node:assert/strict";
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
class RPC {
 constructor() {
  this.pending=new Map();this.notifications=[];this.sequence=0;this.events=[];this.lines="";
  this.child=spawn(pi,["--mode","rpc","--no-session","--no-approve","--offline","--no-tools","--no-mcp","--no-context-files"],{cwd,env,stdio:["pipe","pipe","pipe"]});
  this.child.stderr.resume();
  this.child.stdout.on("data",chunk=>{
    this.lines+=chunk.toString("utf8");
    if(this.lines.length>(1<<20)){this.child.kill("SIGKILL");throw Error("RPC framing exceeded bound");}
    for(let i;(i=this.lines.indexOf("\n"))>=0;){
      const line=this.lines.slice(0,i);this.lines=this.lines.slice(i+1);
      const record=JSON.parse(line);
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
  assert((await proc.slash("run --allow-evaluator", "error")).includes("Unknown"));
  // Freeze a real small Git contract. No evaluator invocation (checker path
  // deliberately absent). The selected core CLI creates/verifies all roots.
  git("init","-q");git("config","user.name","Attractor fixture");git("config","user.email","attractor@example.invalid");git("config","commit.gpgSign","false");
  await writeFile(join(cwd,"data"),"baseline");git("add","data");git("commit","-qm","base");const base=git("rev-parse","HEAD");
  git("checkout","-qb","cache");await writeFile(join(cwd,"cache"),"cache");git("add","cache");git("commit","-qm","cache");const a=git("rev-parse","HEAD");
  git("checkout","-q","--detach",base);await writeFile(join(cwd,"retry"),"retry");git("add","retry");git("commit","-qm","retry");const b=git("rev-parse","HEAD");
  git("checkout","-q","--detach",base);
  const contract={schema:1,task:"Fixture no evaluator",base,oracle:{checker_sha256:"a".repeat(64),environment_sha256:"b".repeat(64),mode:"trusted-local"},budget:{timeout_seconds:5,max_executions:8},checks:[{id:"one",required:true,expected:true,description:"fixture"}],worlds:[{id:"cache",strategy:"cache",baseline:a},{id:"retry",strategy:"retry",baseline:b}],hypothesis:{id:"fixture",variable:"data",outcome_check:"one",from:"c".repeat(64),to:"d".repeat(64),control_path:"data",sham_path:"label",claim:"Fixture only",refutation:"Fixture only"}};
  const store=join(cwd,"private evidence");
  await writeFile(join(cwd,"contract.json"),JSON.stringify(contract));
  const getId=(text,key)=>{const m=text.match(new RegExp('"'+key+'":"([0-9a-f]{64})"'));assert(m,"Expected "+key);return m[1];};
  const exp=getId(await proc.slash("seal-experiment --store "+quote(store)+" --input contract.json"),"contract");
  const roles=["navigator","theorist","foresight","builder","verifier","adversary"];
  const plan={schema:1,task:"Smoke",scope:"contract:"+exp,base,experiment:exp,knowledge:[],assignments:roles.map(role=>({role,principal:"principal-"+role,context:"context-"+role,budget:{calls:1,tokens:100,seconds:5}}))};
  await writeFile(join(cwd,"plan.json"),JSON.stringify(plan));
  const p=getId(await proc.slash("new --store "+quote(store)+" --input plan.json"),"plan");
  const o=getId(await proc.slash("open --store "+quote(store)+" --id "+p),"open");
  const viewFile=join(cwd,"navigator view.json");
  const viewCommand="view --store "+quote(store)+" --id "+o+" --role navigator --out "+quote(viewFile);
  assert((await proc.slash(viewCommand)).includes("Saved selected"));
  const view=JSON.parse(await readFile(viewFile,"utf8"));
  assert.equal(view.assignment_view.assignment.role,"navigator");
  assert.equal(view.assignment_view.separation,"procedural-unverified");
  assert.equal((await stat(viewFile)).mode&0o777,0o600);
  await proc.slash(viewCommand,"error"); // no overwrite
  const submission={view:view.view,role:"navigator",principal:"principal-navigator",context:"context-navigator",reads:view.assignment_view.allowed,state:"submitted",kind:"frame",statement:"private marker should not appear in notification",commit:"",evidence:"",judgment:"",falsifier:"",horizon:"",usage:{calls:null,tokens:null,seconds:null}};
  await writeFile(join(cwd,"submission.json"),JSON.stringify(submission));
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
  assert(!proc.notifications.some(n=>n.message.includes(submission.statement)));
  // Offline replay of a genuine prior measured receipt through Pi. No
  // checker launch, only frozen typed evidence, no mutation of source.
  const archived=join(packageRoot,"dogfood/roles/retrospective/store");
  const result="28e7e21e97178d8ecc6769c17c8ae63de9378764d67941f3eeb7e3169ea4c10c";
  assert((await proc.slash("verify --store "+quote(archived)+" --id "+result)).includes("verified-saved-claims"));
  const out=join(cwd,"replay.json");
  await proc.slash("replay --store "+quote(archived)+" --id "+result+" --out "+quote(out));
  assert.deepEqual(JSON.parse(await readFile(out,"utf8")),cmd("experiment","replay","-store",archived,"-id",result));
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
  await cp(join(packageRoot,"pi/skills"),join(gitPkg,"pi/skills"),{recursive:true});
  const gp=(...args)=>run("git",args,{cwd:gitPkg}).trim();
  gp("init","-q");gp("config","user.name","Attractor fixture");gp("config","user.email","attractor@example.invalid");gp("config","commit.gpgSign","false");gp("add",".");gp("commit","-qm","fixture package");
  const gitRef=gp("rev-parse","HEAD");
  // Pi OFFLINE suppresses startup fetch, not explicit local install.
  // Use separate local profile after removing previous local package.
  run(pi,["remove",packageRoot]);
  const gitSource="https://attractor-pi.invalid/fixture/attractor.git";
  const localConfig=join(profile,".gitconfig");
  // URL mapping is scoped exclusively to this fixture process/environment.
  run("git",["config","--file",localConfig,"url.file://"+gitPkg+".insteadOf",gitSource]);
  const gitEnv={...env,GIT_CONFIG_GLOBAL:localConfig,GIT_ALLOW_PROTOCOL:"file:https",PI_OFFLINE:"0"};
  run(pi,["install","git:"+gitSource+"@"+gitRef],{env:gitEnv});
  assert(run(pi,["list"]).includes("attractor-pi.invalid"));
  proc=new RPC();response=await proc.request("get_commands");
  assert(response.data.commands.some(v=>v.name==="attractor"&&v.sourceInfo.origin==="package"));
  assert(response.data.commands.some(v=>v.name==="skill:attractor"));
  await proc.slash("status");
  assert.equal(proc.events.length,0);
  await proc.close();proc=null;
  console.log("Pi 1.12.0 smoke: real local + pinned git source install, extension/skill discovery, slash help/status, role seal/open/view/submit/close/inspect, offline experiment verify/replay; no model or tool events.");
}finally{
  await proc?.close();
  await rm(temp,{recursive:true,force:true});
}
