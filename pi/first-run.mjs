// A small, public, no-model tutorial through the actual installed Pi package.
// It deliberately generates fixture declarations instead of an AI answer.
import assert from "node:assert/strict";
import {createHash} from "node:crypto";
import {spawn,execFileSync} from "node:child_process";
import {mkdir,mkdtemp,readFile,writeFile,stat,readdir,realpath,rm} from "node:fs/promises";
import {dirname,join,resolve} from "node:path";
import {fileURLToPath} from "node:url";
import {tmpdir} from "node:os";

if(process.argv.length!==4)throw Error("usage: node pi/first-run.mjs ABSOLUTE_CORE ABSOLUTE_PI");
const packageRoot=resolve(dirname(fileURLToPath(import.meta.url)),"..");
assert(process.argv[2].startsWith("/")&&process.argv[3].startsWith("/"),"pass absolute trusted executables");
const core=await realpath(process.argv[2]);
const pi=await realpath(process.argv[3]);
const host=await mkdtemp(join(tmpdir(),"attractor-first-run-"));
const cwd=join(host,"fixture repository");
const home=join(host,"fresh home");
const agent=join(home,".pi/agent");
const store=join(host,"private evidence");
const outputDir=join(host,"exports");
const privateTmp=join(host,"tmp");
const env={PATH:dirname(process.execPath)+":/usr/local/bin:/usr/bin:/bin",HOME:home,PI_CODING_AGENT_DIR:agent,
  PI_OFFLINE:"1",ATTRACTOR_BINARY:core,TMPDIR:privateTmp,NODE_DISABLE_COMPILE_CACHE:"1",GIT_CONFIG_NOSYSTEM:"1",GIT_CONFIG_GLOBAL:"/dev/null",
  GIT_TERMINAL_PROMPT:"0",LANG:"C.UTF-8",TERM:"dumb"};
let client;
let slashCount=0,summary;
const sha=raw=>createHash("sha256").update(raw).digest("hex");
const put=(p,v)=>writeFile(p,JSON.stringify(v),{flag:"wx",mode:0o600});
const parse=p=>readFile(p,"utf8").then(JSON.parse);
const tool=(program,args)=>execFileSync(program,args,{cwd,env,encoding:"utf8",timeout:45_000,maxBuffer:1<<20});
const git=(...args)=>tool("git",args).trim();
const cli=(...args)=>JSON.parse(tool(core,args));
const hostPi=(...args)=>tool(pi,args).trim();
function quote(p){
  assert(!p.includes('"')&&!p.includes("\n")&&!p.includes("\r"),"fixture path cannot be safely quoted");
  return '"'+p+'"';
}
function value(notice,k){
  const m=notice.match(new RegExp('"'+k+'":"([a-f0-9]{64})"'));
  assert(m,"missing displayed "+k+" digest");return m[1];
}
class Client {
  constructor(){
    this.child=spawn(pi,["--mode","rpc","--no-session","--no-approve","--offline","--no-tools","--no-mcp","--no-context-files"],
      {cwd,env,stdio:["pipe","pipe","pipe"]});
    this.child.stderr.resume();
    this.child.stdin.on("error",()=>{});
    this.lines="";this.events=[];this.notifications=[];this.requests=new Map();this.seq=0;this.error=null;
    const fail=e=>{
      this.error=e;
      for(const {reject,timer} of this.requests.values()){clearTimeout(timer);reject(e)}
      this.requests.clear();
    };
    this.child.on("error",fail);
    this.child.on("close",code=>fail(Error("Pi exited: "+code)));
    this.child.stdout.on("data",chunk=>{
      try{
        this.lines+=chunk.toString("utf8");
        assert(this.lines.length<=1<<20,"RPC framing exceeded bound");
        for(let i;(i=this.lines.indexOf("\n"))>=0;){
          const line=this.lines.slice(0,i);this.lines=this.lines.slice(i+1);
          const e=JSON.parse(line);
          if(e.type==="extension_ui_request"&&e.method==="notify")this.notifications.push(e);
          if(["agent_start","agent_end","agent_settled","message_start","tool_execution_start"].includes(e.type))
            this.events.push(e.type);
          if(e.type==="response"&&this.requests.has(e.id)){
            const {resolve,reject,timer}=this.requests.get(e.id);clearTimeout(timer);this.requests.delete(e.id);
            if(e.success)resolve(e);
            else reject(Error("Pi RPC command failed"));
          }
        }
      }catch(e){fail(e);this.child.kill("SIGKILL")}
    });
  }
  request(type,more={}){
    if(this.error)return Promise.reject(this.error);
    const id=String(++this.seq);
    return new Promise((resolve,reject)=>{
      const timer=setTimeout(()=>{this.requests.delete(id);reject(Error("Pi RPC response deadline"));this.child.kill("SIGKILL")},15_000);
      this.requests.set(id,{resolve,reject,timer});
      this.child.stdin.write(JSON.stringify({id,type,...more})+"\n");
    });
  }
  async slash(message,expected="info"){
    const before=this.notifications.length;
    slashCount++;
    console.log("> /attractor "+message);
    const r=await this.request("prompt",{message:"/attractor "+message});
    assert.equal(r.data.disposition,"handled","slash command must not start a model");
    assert.equal(this.events.length,0,"unexpected model/tool event");
    const current=this.notifications.slice(before);
    assert.equal(current.length,1);
    if(current[0].notifyType!==expected&&this.diagnostic){
      // Only this generated, synthetic tutorial path. The production Pi UI
      // intentionally does not show arbitrary core stderr; CLI run below
      // prints a bounded diagnostic without requiring the operator to recreate files.
      try{this.diagnostic()}catch(e){console.error("Fixture terminal diagnostic:",String(e.stderr||e.message).slice(0,1200))}
    }
    assert.equal(current[0].notifyType,expected,current[0].message);
    console.log(current[0].message);
    return current[0].message;
  }
  async close(){
    this.child.stdin.end();
    if(this.child.exitCode!==null||this.child.signalCode!==null)return;
    let timeout;
    await new Promise(res=>{this.child.once("close",res);timeout=setTimeout(()=>this.child.kill("SIGKILL"),2000)});
    clearTimeout(timeout);
  }
}
try{
  await mkdir(cwd,{recursive:true});await mkdir(agent,{recursive:true});await mkdir(outputDir,{mode:0o700});await mkdir(privateTmp,{mode:0o700});
  assert.equal(hostPi("--version"),"1.12.0","use the tested Pi release");
  console.log("Fresh no-model Pi profile; no existing profile or project will be changed.");
  hostPi("install",packageRoot);
  assert(hostPi("list").includes(packageRoot));
  git("init","-q");git("config","user.name","Attractor first-run fixture");
  git("config","user.email","fixture@example.invalid");git("config","commit.gpgSign","false");
  await writeFile(join(cwd,"port.txt"),"8080");await writeFile(join(cwd,"label.txt"),"baseline");
  git("add",".");git("commit","-qm","Fixture base");const base=git("rev-parse","HEAD");
  const worlds=[];
  for(const id of ["cache","retry"]){
    git("checkout","-q","--detach",base);await writeFile(join(cwd,"label.txt"),id);git("commit","-qam",id);
    worlds.push({id,strategy:id,baseline:git("rev-parse","HEAD")});
  }
  git("checkout","-q","--detach",base);
  const task="Fixture: decide whether a later intervention should use port 443.";
  // This is only a role setup demonstration. No actual checker is present.
  // The explicit missing evaluator prevents a reviewer pass claim.
  const contract={schema:1,task,base,oracle:{checker_sha256:sha("not-dispatched-fixture"),
    environment_sha256:sha("tutorial-only"),mode:"trusted-local"},
    budget:{timeout_seconds:30,max_executions:8},
    checks:[{id:"port",required:true,expected:true,description:"Later evaluate port value."}],
    worlds,hypothesis:{id:"port-effect",variable:"port",outcome_check:"port",from:sha("8080"),to:sha("443"),
      control_path:"port.txt",sham_path:"label.txt",claim:"Changing to 443 should satisfy fixture check",refutation:"A later verified failure"}};
  await put(join(outputDir,"contract.json"),contract);
  assert(!(await readdir(host)).includes("private evidence"),"install must not create the store");
  client=new Client();
  const advertised=await client.request("get_commands");
  for(const name of ["attractor","skill:attractor"])assert(advertised.data.commands.some(c=>c.name===name&&c.sourceInfo.origin==="package"));
  await client.slash("status");
  const storeArg=" --store "+quote(store);
  const exp=value(await client.slash("seal-experiment"+storeArg+" --input "+quote(join(outputDir,"contract.json"))),"contract");
  const assignments=["navigator","theorist","foresight","builder","verifier","adversary"].map(role=>({
    role,principal:"principal-"+role,context:"context-"+role,budget:{calls:1,tokens:1000,seconds:30}}));
  await put(join(outputDir,"role-plan.json"),{schema:1,task,scope:"contract:"+exp,base,experiment:exp,knowledge:[],assignments});
  client.diagnostic=()=>cli("role","seal","-repo",cwd,"-store",store,"-input",join(outputDir,"role-plan.json"));
  const plan=value(await client.slash("new"+storeArg+" --input "+quote(join(outputDir,"role-plan.json"))),"plan");
  client.diagnostic=null;
  const open=value(await client.slash("open"+storeArg+" --id "+plan),"open");
  const viewFile=join(outputDir,"navigator-view.json"),draftFile=join(outputDir,"navigator-draft.json");
  const notice=await client.slash("view"+storeArg+" --id "+open+" --role navigator --out "+quote(viewFile));
  const view=await parse(viewFile);
  assert(notice.includes(view.view),"displayed view identity must match exported view");
  await client.slash("draft"+storeArg+" --id "+view.view+" --out "+quote(draftFile));
  assert.equal((await stat(draftFile)).mode&0o777,0o600);
  const draft=await parse(draftFile);assert.equal(draft.state,"draft");assert.equal(draft.reads,null);
  const initial=(await readdir(store)).sort();
  await client.slash("submit"+storeArg+" --id "+open+" --input "+quote(draftFile),"error");
  assert.deepEqual((await readdir(store)).sort(),initial,"invalid draft must not create evidence");
  // Demonstration only: the operator fixture records exactly the known
  // content it supplied. This is not an AI-generated role or checker result.
  const submission=join(outputDir,"navigator-submission.json");
  await put(submission,{...draft,state:"submitted",reads:view.assignment_view.allowed,
    statement:"Tutorial frame: check the port in a later independently evaluated experiment."});
  const sid=value(await client.slash("submit"+storeArg+" --id "+open+" --input "+quote(submission)),"submission");
  const selection=join(outputDir,"submissions.json");await put(selection,{submissions:[sid]});
  const advanced=await client.slash("advance"+storeArg+" --id "+open+" --input "+quote(selection));
  const close=value(advanced,"close"),next=value(advanced,"open");
  await client.slash("progress"+storeArg+" --id "+next);
  const reportPath=join(outputDir,"report.json");
  await client.slash("inspect"+storeArg+" --id "+close+" --out "+quote(reportPath));
  const report=await parse(reportPath);
  assert.equal(report.close,close);assert.equal(report.stages.length,1);
  assert.equal(report.stages[0].rows[0].submission,sid);
  assert.equal(report.stages[0].rows[0].assessment.state,"submitted");
  assert.equal(report.stages[0].rows[0].assessment.budget,"unknown");
  assert.equal(report.decision,"stage-closed");
  assert.equal(report.separation,"procedural-unverified");
  const nextState=cli("role","progress","-store",store,"-id",next);
  assert.equal(nextState.stage,2);assert.deepEqual(nextState.roles,["theorist","foresight"]);
  assert.equal(client.events.length,0);
  assert.equal(git("status","--porcelain"),"","operator's fixture repository must not receive evidence/config");
  summary={scope:"first-use tutorial; deterministic operator declarations",
    pi_version:hostPi("--version"),attractor_package_version:(await parse(join(packageRoot,"package.json"))).version,
    slash_commands:slashCount,input_files_generated:4,
    navigator_submission:"recorded",next_stage:2,next_roles:nextState.roles,
    model_calls:0,evaluator_calls:0,existing_profile_edited:false,decision:"stage-closed"};
}finally{
  try{await client?.close()}finally{await rm(host,{recursive:true,force:true})}
}
let absent=false;
try{await stat(host)}catch(e){if(e.code==="ENOENT")absent=true;else throw e}
assert(absent,"fixture root cleanup did not complete");
console.log(JSON.stringify({...summary,fixture_deleted_on_exit:absent},null,2));
