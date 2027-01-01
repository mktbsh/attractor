// Operator-invoked fixture only. No external provider, credentials, customer
// data, task execution, custom model path or general-purpose launcher.
import assert from "node:assert/strict";
import {createHash, randomUUID} from "node:crypto";
import {spawn, execFileSync} from "node:child_process";
import {createServer} from "node:http";
import {cp, mkdir, mkdtemp, readFile, readdir, realpath, rm, writeFile} from "node:fs/promises";
import {join, resolve, dirname} from "node:path";
import {fileURLToPath} from "node:url";
import {tmpdir} from "node:os";
import {performance} from "node:perf_hooks";

const codeRoot=resolve(dirname(fileURLToPath(import.meta.url)),"../..");
assert(process.argv.length===3||process.argv.length===4,"usage: node loopback.mjs ATTRACTOR_BINARY [NEW_REFERENCE_EVIDENCE_DIRECTORY]");
const archive=process.argv[3]?resolve(process.argv[3]):null;
const pi=await realpath(join(codeRoot,"pi/verify/node_modules/.bin/pi"));
const core=await realpath(process.argv[2]);
const root=await mkdtemp(join(tmpdir(),"attractor-loopback-"));
if(archive){try{await mkdir(archive,{mode:0o700})}catch(e){await rm(root,{recursive:true,force:true});throw e}}
const versions={pi:"1.12.0",fixture:"1"};
const model="fixture-local/palette-v1";
const task="Arrange the literal colors amber, blue, cyan alphabetically. Return exactly three lines, no prose.";
const artifact="amber\nblue\ncyan\n";
const frame="Keep the given colors, sort them ascending, and emit one color per line.";
const image="debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c";
const sha=val=>createHash("sha256").update(val).digest("hex");
const out=(p,v)=>writeFile(p,JSON.stringify(v),{flag:"wx",mode:0o600});
const toolenv={PATH:"/usr/local/bin:/usr/bin:/bin",HOME:root,LANG:"C.UTF-8",TERM:"dumb",
  GIT_CONFIG_NOSYSTEM:"1",GIT_CONFIG_GLOBAL:"/dev/null",GIT_TERMINAL_PROMPT:"0"};
const run=(command,args,cwd=root,ext={})=>execFileSync(command,args,{cwd,env:toolenv,encoding:"utf8",timeout:60_000,maxBuffer:1<<20,...ext});
const cli=(...args)=>JSON.parse(run(core,args));
const store=join(root,"evidence");
const grader=await realpath(join(dirname(fileURLToPath(import.meta.url)),"grade.sh"));
const scriptDigest=sha(await readFile(grader));
let server;
const startedRequests=[];let inFlight=null;let violations=0;
const packageCopy=join(root,"attractor-package");
let publicReport;

function serverError(res){
  violations++;
  res.writeHead(400,{"content-type":"application/json"});
  res.end(JSON.stringify({error:{message:"unexpected local fixture request",type:"fixture_error"}}));
}

async function listen(){
  server=createServer(async(req,res)=>{
    try{
      let total=0,parts=[];
      for await(const chunk of req){
        total+=chunk.length;
        if(total>131072){req.destroy();violations++;return;}
        parts.push(chunk);
      }
      const j=JSON.parse(Buffer.concat(parts));
      // Require an actual model request to the known local API. No forwarding,
      // model substitution, hidden tool calls, opaque messages or paid API.
      if(!inFlight||req.method!=="POST"||req.url!=="/v1/chat/completions"||
         req.headers.authorization!=="Bearer local-fixture-not-a-secret"||
         j.model!=="palette-v1"||j.stream!==true||j.tools?.length){
        serverError(res);return;
      }
      const allowedRoles=["system","developer","user"];
      if(!Array.isArray(j.messages)||j.messages.length<1||j.messages.length>4||
         j.messages.some((m,i)=>!allowedRoles.includes(m.role)||
           (i===j.messages.length-1)!==(m.role==="user") || m.tool_calls || m.tool_call_id ||
           !(typeof m.content==="string"||Array.isArray(m.content)&&m.content.length>0&&
             m.content.every(x=>x.type==="text"&&typeof x.text==="string")))){
        serverError(res);return;
      }
      const contentString=m=>typeof m.content==="string"?m.content:m.content.map(x=>x.text).join("");
      const last=j.messages.at(-1);
      const content=contentString(last);
      const wire={method:"POST",path:req.url,model:j.model,stream:true,tools:0,
        message_metadata:j.messages.map(m=>({role:m.role,bytes:Buffer.byteLength(contentString(m)),sha256:sha(contentString(m))}))};
      if(last?.role!=="user"||content!==inFlight.prompt||inFlight.requests){
        serverError(res);return;
      }
      inFlight.requests++;
      const kind=inFlight.kind;
      let answer;
      if(kind==="frame") {
        // Observe the real selected view ID sent through Pi. No role or ID
        // is guessed from fixture constants alone.
        const data=JSON.parse(content);
        if(data.task!==task||data.assignment_view?.assignment?.role!=="navigator"||!/^[a-f0-9]{64}$/.test(data.view)){
          serverError(res);return;
        }
        answer=JSON.stringify({view:data.view,role:data.assignment_view.assignment.role,statement:frame});
      } else {
        const data=JSON.parse(content);
        if(data.task!==task||data.frame!==(kind==="answer-treatment"?frame:null)){
          serverError(res);return;
        }
        answer=artifact;
      }
      startedRequests.push({kind,prompt_sha256:sha(content),response_sha256:sha(answer),wire});
      const chunk=(choices,usage)=>JSON.stringify({id:"fixture",object:"chat.completion.chunk",
        created:0,model:"palette-v1",choices,...(usage?{usage}:{})});
      res.writeHead(200,{"content-type":"text/event-stream","cache-control":"no-cache","connection":"close"});
      for(const data of [
        chunk([{index:0,delta:{role:"assistant"},finish_reason:null}]),
        chunk([{index:0,delta:{content:answer},finish_reason:null}]),
        chunk([{index:0,delta:{},finish_reason:"stop"}]),
        // These are intentionally synthetic accounting fields, not measured
        // provider tokenization or billing. Do not project them into the report.
        chunk([], {prompt_tokens:11,completion_tokens:3,total_tokens:14}),
      ])res.write("data: "+data+"\n\n");
      res.end("data: [DONE]\n\n");
    }catch{serverError(res)}
  });
  await new Promise((res,rej)=>{server.once("error",rej);server.listen(0,"127.0.0.1",res)});
  return "http://127.0.0.1:"+server.address().port+"/v1";
}

async function piTurn(kind, prompt, url, candidate=false){
  const dir=join(root,kind);
  const profile=join(dir,"profile");
  const agent=join(profile,".pi/agent");
  const repo=join(dir,"project");
  await mkdir(agent,{recursive:true});await mkdir(repo,{recursive:true});
  await out(join(agent,"models.json"),{providers:{"fixture-local":{
    baseUrl:url,api:"openai-completions",apiKey:"local-fixture-not-a-secret",
    models:[{id:"palette-v1",name:"Palette synthetic fixture",reasoning:false,input:["text"],
      contextWindow:32768,maxTokens:256,cost:{input:0,output:0,cacheRead:0,cacheWrite:0}}]}}});
  // PATH includes only the pinned Node installation and system programs.
  // No OPENAI_/ANTHROPIC_ tokens, proxy vars, network/billing credentials,
  // parent HOME, or user-selected profile. Offline prevents catalog refresh.
  const env={...toolenv,PATH:dirname(process.execPath)+":"+toolenv.PATH,HOME:profile,
    PI_CODING_AGENT_DIR:agent,PI_OFFLINE:"1",ATTRACTOR_BINARY:core};
  const args=["--mode","json","--print","--no-session","--no-approve","--offline",
    "--no-tools","--no-skills","--no-mcp","--no-context-files","--no-extensions",
    "--provider","fixture-local","--model","palette-v1","--thinking","off"];
  if(candidate)args.push("-e",join(packageCopy,"pi/extension.mjs"));
  args.push(prompt);
  assert.equal(inFlight,null);
  inFlight={kind,prompt,requests:0};
  let stdout="",stderr=0,exit;
  try{
    // Nonblocking child execution: parent is the loopback server too.
    exit=await new Promise((done,reject)=>{
      const child=spawn(process.execPath,[pi,...args],{cwd:repo,env,stdio:["ignore","pipe","pipe"]});
      const timer=setTimeout(()=>{child.kill("SIGKILL");reject(Error("Pi fixture deadline"))},30_000);
      child.stdout.on("data",b=>{stdout+=b.toString();if(Buffer.byteLength(stdout)>1<<20){child.kill("SIGKILL");reject(Error("Pi output bound"))}});
      child.stderr.on("data",b=>{stderr+=b.length;if(stderr>1<<20){child.kill("SIGKILL");reject(Error("Pi stderr bound"))}});
      child.on("error",e=>{clearTimeout(timer);reject(e)});
      child.on("close",code=>{clearTimeout(timer);done(code)});
    });
    assert.equal(exit,0,"actual Pi process failed");
    assert.equal(inFlight.requests,1,"one real loopback model request required");
  }finally{inFlight=null}
  const events=stdout.trim().split("\n").map(l=>JSON.parse(l));
  const ends=events.filter(e=>e.type==="message_end"&&e.message?.role==="assistant");
  assert.equal(ends.length,1,"exactly one assistant result");
  assert.equal(ends[0].message.stopReason,"stop");
  assert.equal(ends[0].message.provider,"fixture-local");
  assert.equal(ends[0].message.model,"palette-v1");
  assert(!events.some(e=>e.type==="tool_execution_start"));
  const settled=events.filter(e=>e.type==="agent_settled");
  assert.equal(settled.length,1);
  assert.equal(settled[0].aborted,false);
  const text=ends[0].message.content.filter(x=>x.type==="text").map(x=>x.text).join("");
  assert(text.length>0);
  return {text,events_sha256:sha(stdout),assistant_messages:ends.length};
}

function docker(args,extra={}){return run("docker",args,root,{env:{...toolenv,DOCKER_HOST:"unix:///var/run/docker.sock"},...extra})}
async function grade(label, bytes){
  // Every submission and the known bad/good controls use a different
  // new process/container. The grader is the same precommitted script,
  // image and immutable submitted file; no agent working tree or provider.
  const dir=join(root,"grade-"+label);await mkdir(dir,{mode:0o700});
  const file=join(dir,"answer.txt");
  await writeFile(file,bytes,{flag:"wx",mode:0o400});
  const before=sha(await readFile(file));
  assert.equal(sha(await readFile(grader)),scriptDigest);
  const frozen=await readFile(file);
  assert.equal(sha(frozen),before);
  const reward=docker(["run","--rm","-i","--network","none","--read-only","--memory","128m",
    "--cpus","1","--pids-limit","32","--cap-drop","ALL","--security-opt","no-new-privileges",
    "--mount","type=bind,src="+grader+",dst=/grade.sh,readonly",image,"/bin/sh","/grade.sh"],
    {input:frozen}).trim();
  assert(["pass","fail"].includes(reward),"unexpected grader protocol");
  assert.equal(sha(await readFile(file)),before,"submitted bytes changed");
  return {reward,artifact_sha256:before};
}

async function selectedNavigator(){
  const repo=join(root,"role-repo");await mkdir(repo);
  const git=(...a)=>run("git",a,repo).trim();
  git("init","-q");git("config","user.email","fixture@example.invalid");git("config","user.name","Fixture");
  git("config","commit.gpgSign","false");
  await writeFile(join(repo,"palette.txt"),"");await writeFile(join(repo,"label.txt"),"initial");
  git("add",".");git("commit","-qm","initial");const base=git("rev-parse","HEAD");
  const worlds=[];
  for(const id of ["one","two"]){
    git("checkout","-q","--detach",base);
    await writeFile(join(repo,"label.txt"),id);git("commit","-qam",id);
    worlds.push({id,strategy:id,baseline:git("rev-parse","HEAD")});
  }
  git("checkout","-q","--detach",base);
  const ec={schema:1,task,base,
    oracle:{checker_sha256:scriptDigest,environment_sha256:sha(image),mode:"trusted-local"},
    budget:{timeout_seconds:30,max_executions:8},checks:[{id:"palette",required:true,expected:true,description:"fixture bytes"}],
    worlds,hypothesis:{id:"frame",variable:"palette",outcome_check:"palette",from:sha(""),to:sha(artifact),
      control_path:"palette.txt",sham_path:"label.txt",claim:"sort the palette",refutation:"incorrect output"}};
  await out(join(root,"role-contract.json"),ec);
  const exp=cli("experiment","seal","-store",store,"-contract",join(root,"role-contract.json")).contract;
  const assignments=["navigator","theorist","foresight","builder","verifier","adversary"].map(role=>({
    role,principal:"fixture-"+role,context:"fixture-context-"+role,budget:{calls:1,tokens:1000,seconds:30}}));
  await out(join(root,"role-plan.json"),{schema:1,task,scope:"contract:"+exp,base,experiment:exp,knowledge:[],assignments});
  const role=(...a)=>cli("role",...a,"-store",store);
  const plan=role("seal","-repo",repo,"-input",join(root,"role-plan.json")).plan;
  const open=role("open","-id",plan).open;
  const view=role("view","-id",open,"-role","navigator");
  const who=view.assignment_view.assignment;
  assert.equal(view.task,task);
  assert.equal(who.role,"navigator");
  const prompt=JSON.stringify(view);
  return {repo,role,plan,open,view,prompt};
}

try{
  assert.equal(run(process.execPath,[pi,"--version"],root,{env:{...toolenv,PATH:dirname(process.execPath)+":"+toolenv.PATH,PI_OFFLINE:"1"}}).trim(),versions.pi);
  await mkdir(packageCopy);
  for(const p of ["pi/commands.mjs","pi/everyday.mjs","pi/extension.mjs"]){
    await mkdir(dirname(join(packageCopy,p)),{recursive:true});
    await cp(join(codeRoot,p),join(packageCopy,p));
  }
  const url=await listen();
  assert(docker(["info","--format","{{.ServerVersion}}"]).trim());
  docker(["pull",image]);
  // All inputs and planned slots are frozen before any actual Pi prompt.
  const treatment="navigator-only: actual selected role view -> frame -> distinct answer prompt; human fixture protocol only";
  const envRecord={schema:1,scope:"synthetic-provider-navigator-handoff",versions,model,task,treatment,frame,
    grader_sha256:scriptDigest,image,provider_script_sha256:sha(await readFile(fileURLToPath(import.meta.url))),
    baseline_calls:1,treatment_calls:2,max_slot_calls:2,wall_cap_ms:120000,fixture_token_cost_not_measured:true};
  const envBytes=JSON.stringify(envRecord);await writeFile(join(root,"environment.json"),envBytes,{mode:0o600,flag:"wx"});
  const p={schema:1,dataset:"attractor-loopback-palette",revision:"v1",mode:"deterministic-fixture",
    model,effort:"off",environment_sha256:sha(envBytes),cost_basis:"unavailable",
    wall_ms:120000,token_cap:0,repetitions:1,
    baseline:{id:"pi",revision:versions.pi},candidate:{id:"pi-attractor-navigator",revision:versions.pi},
    tasks:[{id:"palette",input_sha256:sha(task),grader_sha256:sha(image+"\0"+scriptDigest)}]};
  await out(join(root,"plan.json"),p);
  const bench=(...a)=>cli("benchmark",...a,"-store",store);
  const pid=bench("seal","-input",join(root,"plan.json")).plan;
  assert.equal((await grade("known-good",artifact)).reward,"pass");
  assert.equal((await grade("known-bad","wrong\n")).reward,"fail");
  const rows=[];
  const measures=[];
  for(const arm of ["pi","pi-attractor-navigator"]){
    const started=performance.now(),requestStart=startedRequests.length;
    let extra=null,roleReceipt=null,roleClose=null,nextView=null,decision=null,frameObservation=null;
    const candidate=arm!=="pi";
    if(candidate){
      const stage=await selectedNavigator();
      const frameResult=await piTurn("frame",stage.prompt,url,true);
      frameObservation=frameResult.events_sha256;
      const proposal=JSON.parse(frameResult.text);
      assert.equal(proposal.view,stage.view.view);assert.equal(proposal.role,"navigator");
      assert.equal(typeof proposal.statement,"string");assert(proposal.statement.length>0);
      assert.deepEqual(Object.keys(proposal).sort(),["role","statement","view"]);
      const draft=stage.role("draft","-id",stage.view.view);
      assert.equal(draft.state,"draft");assert.equal(draft.reads,null);
      // Explicit trusted operator fixture supplies the actual read declaration.
      // No accepted benchmark result is inferred from submitting a role.
      const sub={...draft,state:"submitted",reads:stage.view.assignment_view.allowed,
        statement:proposal.statement,usage:{calls:1,tokens:null,seconds:null}};
      await out(join(root,"navigator.json"),sub);
      const record=stage.role("submit","-id",stage.open,"-repo",stage.repo,"-input",join(root,"navigator.json"));
      assert.equal(record.assessment.state,"submitted");
      roleReceipt=record.submission;
      await out(join(root,"close.json"),{submissions:[roleReceipt]});
      const close=stage.role("close","-id",stage.open,"-input",join(root,"close.json")).close;roleClose=close;
      const inspected=stage.role("inspect","-id",close);
      const selected=inspected.stages[0].rows[0];
      assert.equal(selected.assessment.state,"submitted");
      // Verify the next tactic genuinely reads the previous sealed frame via
      // an authorized projection, rather than independently minting a prompt.
      const next=stage.role("open","-id",close).open;
      const theory=stage.role("view","-id",next,"-role","theorist");nextView=theory.view;
      assert(theory.assignment_view.allowed.includes(roleReceipt));
      const item=theory.knowledge.find(x=>x.id===roleReceipt);
      assert(item,"frame missing from selected next projection");
      // Project exact frame text from the authorized next stage. Do not
      // recreate a frame or deliver the underlying evidence store.
      extra=item.content.statement;
      assert.equal(extra,proposal.statement);
      decision="navigator-submitted-and-projected-to-next-stage";
    }
    const answer=await piTurn(candidate?"answer-treatment":"answer-baseline",JSON.stringify({task,frame:extra}),url,candidate);
    const submissionBytes=answer.text.endsWith("\n")?answer.text:answer.text+"\n";
    const g=await grade(candidate?"treatment":"baseline",submissionBytes);
    assert.equal(g.reward,"pass");
    const wall=Math.ceil(performance.now()-started);
    const calls=startedRequests.length-requestStart;
    assert.equal(calls,candidate?2:1);
    const receipt={schema:1,scope:"synthetic-provider-local",arm,plan:pid,task:"palette",
      requests:startedRequests.slice(requestStart),frame_events_sha256:frameObservation,answer_events_sha256:answer.events_sha256,
      artifact_sha256:g.artifact_sha256,grade:g.reward,roleReceipt,roleClose,nextView,decision,wall_ms:wall};
    const raw=JSON.stringify(receipt);
    await writeFile(join(root,arm+"-receipt.json"),raw,{flag:"wx",mode:0o600});
    rows.push({plan:pid,task:"palette",repeat:1,arm,run_id:randomUUID(),source_sha256:sha(raw),outcome:g.reward,wall_ms:wall});
    measures.push({arm,loopback_requests:calls,wall_ms:wall,grade:g.reward,role_receipt:roleReceipt});
  }
  assert.equal(violations,0);assert.equal(startedRequests.length,3);
  assert.equal(rows.length,2);
  const file=join(root,"rows.jsonl");await writeFile(file,rows.map(r=>JSON.stringify(r)).join("\n")+"\n");
  const report=bench("report","-id",pid,"-trials",file);
  assert.equal(report.baseline.passed,1);assert.equal(report.candidate.passed,1);
  assert.equal(report.paired.both_pass,1);assert.equal(report.paired.delta_low,0);
  assert.equal(report.baseline.tokens.known_slots,0);assert.equal(report.candidate.tokens.known_slots,0);
  assert.equal(report.baseline.cost_micro_usd.known_slots,0);assert.equal(report.candidate.cost_micro_usd.known_slots,0);
  publicReport={scope:"real-pi-synthetic-loopback-and-separate-docker-grader",plan:pid,actual_loopback_requests:3,
    real_inference_calls:0,public_benchmark_trials:0,token_and_cost_measurement:"unknown/synthetic-provider",
    grader_controls:2,separate_docker_candidate_grades:2,observed_slots:rows.length,measures,paired:report.paired,
    full_role_workflow:false,comparison_ready:false};
  if(archive){
    const evidenceFiles=["environment.json","plan.json","rows.jsonl","role-contract.json","role-plan.json","navigator.json","close.json",
      "pi-receipt.json","pi-attractor-navigator-receipt.json"];
    for(const label of ["known-good","known-bad","baseline","treatment"])evidenceFiles.push("grade-"+label+"/answer.txt");
    const roleFiles=await readdir(store);
    assert(roleFiles.length<=128,"bounded evidence node set");
    for(const f of roleFiles){assert(/^[a-f0-9]{64}\.json$/.test(f),"unexpected evidence file name");evidenceFiles.push("evidence/"+f)}
    // This fixture has no external task, input, prompt, credential, or user
    // repo. Explicit file allowlist excludes profiles/configs, environment
    // secrets, raw transcripts, stderr, actual host paths and general logs.
    const manifest={};
    for(const f of evidenceFiles){
      const bytes=await readFile(join(root,f));assert(bytes.length<=131072,"fixture evidence file exceeds bound");
      await mkdir(dirname(join(archive,f)),{recursive:true});
      await writeFile(join(archive,f),bytes,{flag:"wx",mode:0o600});manifest[f]=sha(bytes);
    }
    await out(join(archive,"report.json"),report);
    await out(join(archive,"summary.json"),publicReport);
    manifest["report.json"]=sha(await readFile(join(archive,"report.json")));
    manifest["summary.json"]=sha(await readFile(join(archive,"summary.json")));
    await out(join(archive,"manifest.json"),manifest);
  }
  console.log(JSON.stringify(publicReport,null,2));
} finally {
  if(server)await new Promise(r=>server.close(r));
  await rm(root,{recursive:true,force:true});
}
