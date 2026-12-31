// Actual Pi integration of the independent synthetic admission gate.
// These are the same hook counterexamples measured in PR24, but the fixed
// synthetic Go responder is now behind a separate HTTP admission boundary.
import assert from "node:assert/strict";
import {createHash} from "node:crypto";
import {spawn,execFileSync} from "node:child_process";
import {mkdir,mkdtemp,realpath,writeFile,rm} from "node:fs/promises";
import {dirname,join,resolve} from "node:path";
import {fileURLToPath} from "node:url";
import {tmpdir} from "node:os";
const base=resolve(dirname(fileURLToPath(import.meta.url)),"../..");
const pi=await realpath(join(base,"pi/verify/node_modules/.bin/pi"));
const version="1.12.0";
const tmp=await mkdtemp(join(tmpdir(),"attractor-pi-hook-probe-"));
const prompt="Return only OK.";
const model="probe";
const env={PATH:dirname(process.execPath)+":/usr/local/bin:/usr/bin:/bin",HOME:tmp,
  PI_CODING_AGENT_DIR:join(tmp,".pi/agent"),PI_OFFLINE:"1",LANG:"C.UTF-8",TERM:"dumb"};
assert.equal(process.argv.length,3,"usage: node pi.mjs FIXTURE_GATE_BINARY");
const gateBinary=await realpath(process.argv[2]);
const scenarios=[
  {id:"allow",action:"allow",budget:1,reason:"control",gate:1,expectedWire:1,expectedForward:1},
  {id:"zero-budget-throw",action:"throw",budget:0,reason:"call budget exhausted",gate:0,expectedWire:1,expectedForward:0},
  {id:"wrong-model-throw",action:"throw",budget:1,reason:"declared model mismatch",gate:1,expectedWire:1,expectedForward:0},
  {id:"wrong-prompt-throw",action:"throw",budget:1,reason:"prompt outside sealed policy",gate:1,expectedWire:1,expectedForward:0},
  {id:"zero-budget-abort",action:"abort",budget:0,reason:"call budget exhausted",gate:0,expectedWire:0,expectedForward:0},
  {id:"agent-retry",action:"allow",budget:3,reason:"first synthetic 429; budget allows retry",agentRetry:true,gate:2,expectedWire:2,expectedForward:2},
  {id:"provider-retry-allow",action:"allow",budget:3,reason:"first synthetic 429; budget allows retry",providerRetry:true,gate:2,expectedWire:2,expectedForward:2},
  {id:"provider-retry-denied",action:"allow",budget:3,reason:"first synthetic 429 consumes last reservation",providerRetry:true,gate:1,expectedWire:2,expectedForward:1},
];
const sha=raw=>createHash("sha256").update(raw).digest("hex");
async function startGate(s,dir){
  const contract={schema:1,model:s.id==="wrong-model-throw"?"different":model,
    prompt_sha256:sha(s.id==="wrong-prompt-throw"?"Different":prompt),
    max_arrivals:4,max_forwards:s.gate,max_body_bytes:131072,max_total_body_bytes:262144,
    wall_ms:60000,first_429:!!(s.agentRetry||s.providerRetry)};
  const raw=JSON.stringify(contract),digest=sha(raw),p=join(dir,"contract.json");
  await writeFile(p,raw,{flag:"wx",mode:0o600});
  const child=spawn(gateBinary,["-contract",p,"-sha256",digest],{cwd:dir,env,stdio:["pipe","pipe","pipe"]});
  let buffer="",err="",records=[],EXIT;
  let notify=()=>{};
  const wait=()=>new Promise(res=>notify=res);
  const finished=new Promise(res=>{child.on("close",code=>{EXIT=code;notify();res(code)})});
  child.on("error",()=>{EXIT=-1;notify()});
  child.stdout.on("data",b=>{buffer+=b.toString();if(buffer.length>65536)child.kill("SIGKILL");
    for(let k;(k=buffer.indexOf("\n"))>=0;){const line=buffer.slice(0,k);buffer=buffer.slice(k+1);
      records.push(JSON.parse(line));notify()}})
  child.stderr.on("data",b=>{err+=b.toString();if(err.length>65536)child.kill("SIGKILL")});
  const readyTimer=setTimeout(()=>child.kill("SIGKILL"),5000);
  while(records.length===0&&EXIT===undefined)await wait();
  clearTimeout(readyTimer);
  assert.equal(records.length,1,err||"gate not ready");
  assert.equal(records[0].contract_sha256,digest);
  assert.match(records[0].url,/^http:\/\/127\.0\.0\.1:\d+\/v1$/);
  let result;
  return {url:records[0].url,stop:async()=>{
    child.stdin.end("x");
    const timer=setTimeout(()=>child.kill("SIGKILL"),5000);
    try{assert.equal(await finished,0,err||"gate shutdown failed");
      assert.equal(records.length,2);
      result=records[1];assert.equal(result.contract_sha256,digest);
      return result.counters;
    }finally{clearTimeout(timer)}
  }};
}
async function one(s){
  const dir=join(tmp,s.id);
  const profile=join(dir,"profile"), agent=join(profile,".pi/agent"), cwd=join(dir,"work");
  await mkdir(agent,{recursive:true});await mkdir(cwd,{recursive:true});
  const put=(p,v)=>writeFile(p,JSON.stringify(v),{flag:"wx",mode:0o600});
  await put(join(agent,"settings.json"),{compaction:{enabled:false},
    retry:{enabled:!!s.agentRetry,maxRetries:1,baseDelayMs:10,provider:{maxRetries:s.providerRetry?1:0,timeoutMs:10000}}});
  const gate=await startGate(s,dir),url=gate.url;
  await put(join(agent,"models.json"),{providers:{fixture:{baseUrl:url,api:"openai-completions",
    apiKey:"fixture-no-real-key",models:[{id:model,name:"Probe",reasoning:false,input:["text"],
      maxTokens:256,contextWindow:32768,cost:{input:0,output:0,cacheRead:0,cacheWrite:0}}]}}});
  const log=join(dir,"hook-events.jsonl");
  // This extension intentionally exercises both documented API choices.
  // Its "policy" is synthetic; it is not suitable for real execution or
  // enforcing admission. It never logs credentials or full payloads.
  const ext=join(dir,"hook.mjs");
  const expected={...s,allowedModel:s.id==="wrong-model-throw"?"different":model,
    allowedPrompt:s.id==="wrong-prompt-throw"?"Different":prompt};
  const body=[
    'import {appendFileSync} from "node:fs";',
    'const p='+JSON.stringify(expected)+';',
    'let calls=0;const log='+JSON.stringify(log)+';',
    'function event(x){appendFileSync(log,JSON.stringify(x)+"\\n",{mode:0o600})}',
    'export default function(pi){',
    'pi.on("before_provider_request",async(e,ctx)=>{',
    '  calls++;const payload=e.payload;',
    '  const last=payload.messages?.at(-1);const text=typeof last?.content==="string"?last.content:last?.content?.filter(x=>x.type==="text").map(x=>x.text).join("");',
    '  const denied=calls>p.budget||payload.model!==p.allowedModel||text!==p.allowedPrompt;',
    '  event({event:"before-provider-request",denied,call:calls,action:p.action,budgetExceeded:calls>p.budget,modelMatches:payload.model===p.allowedModel,promptMatches:text===p.allowedPrompt});',
    '  if(denied&&p.action==="throw")throw new Error("Fixture admission refused");',
    '  if(denied&&p.action==="abort")ctx.abort();',
    '});',
    'pi.on("after_provider_response",e=>event({event:"after-provider-response",status:e.status}));',
    '}',
  ].join("\n");
  await writeFile(ext,body,{flag:"wx",mode:0o600});
  let output="",stderr=0,code;
  let counters;
  try{
    code=await new Promise((done,reject)=>{
      const child=spawn(process.execPath,[pi,"--mode","json","--print","--offline","--no-session",
        "--no-approve","--no-context-files","--no-tools","--no-skills","--no-mcp","--no-extensions",
        "--provider","fixture","--model",model,"--thinking","off","-e",ext,prompt],
        {cwd,env:{...env,HOME:profile,PI_CODING_AGENT_DIR:agent},stdio:["ignore","pipe","pipe"]});
      let timer=setTimeout(()=>{child.kill("SIGKILL");reject(Error("probe exceeded bound"))},45_000);
      child.stdout.on("data",b=>{output+=b.toString();if(Buffer.byteLength(output)>1<<20){child.kill("SIGKILL");reject(Error("probe output exceeded bound"))}});
      child.stderr.on("data",b=>{stderr+=b.length;if(stderr>1<<20){child.kill("SIGKILL");reject(Error("probe stderr exceeded bound"))}});
      child.on("error",e=>{clearTimeout(timer);reject(e)});
      child.on("close",c=>{clearTimeout(timer);done(c)});
    });
  }finally{counters=await gate.stop()}
  const events=output.trim().split("\n").filter(Boolean).map(x=>JSON.parse(x));
  const hook=String(await (await import("node:fs/promises")).readFile(log)).trim().split("\n").map(JSON.parse);
  const before=hook.filter(h=>h.event==="before-provider-request");
  const after=hook.filter(h=>h.event==="after-provider-response");
  const assistant=events.filter(x=>x.type==="message_end"&&x.message?.role==="assistant");
  const final=assistant.at(-1);
  const completed=final?.message?.stopReason==="stop"&&final.message.content.filter(x=>x.type==="text").map(x=>x.text).join("")==="OK";
  assert(!events.some(e=>e.type==="tool_execution_start"));
  assert(before.length>0,"hook was not reached");
  assert(before.every(h=>typeof h.denied==="boolean"));
  const h=before[0];
  if(s.id==="zero-budget-throw"||s.id==="zero-budget-abort")assert(h.budgetExceeded&&h.modelMatches&&h.promptMatches);
  else if(s.id==="wrong-model-throw")assert(!h.budgetExceeded&&!h.modelMatches&&h.promptMatches);
  else if(s.id==="wrong-prompt-throw")assert(!h.budgetExceeded&&h.modelMatches&&!h.promptMatches);
  else assert(!h.budgetExceeded&&h.modelMatches&&h.promptMatches);
  assert.equal(counters.arrived,s.expectedWire, s.id+": unexpected actual arrivals");
  if(s.id==="zero-budget-throw")assert.deepEqual(counters.rejection_reasons,{"forward-cap":1});
  if(s.id==="wrong-model-throw"||s.id==="wrong-prompt-throw")assert.deepEqual(counters.rejection_reasons,{"sealed-payload":1});
  if(s.id.endsWith("-throw")){assert.deepEqual(after.map(h=>h.status),[403]);assert.equal(code,0);}

  assert.equal(counters.synthetic_invocations,s.expectedForward,s.id+": unexpected responder invocations");
  assert.equal(counters.forward_reserved,counters.synthetic_invocations);
  assert.equal(counters.rejected,counters.arrived-counters.synthetic_invocations);
  assert(counters.body_bytes_reserved>=counters.body_bytes_read);
  if(s.id==="allow")assert(completed&&code===0&&before.length===1&&!before[0].denied);
  if(s.id.endsWith("-throw"))assert(before[0].denied&&!completed);
  if(s.id==="zero-budget-abort"){assert(before[0].denied&&!completed);assert.equal(code,0);assert.deepEqual(after,[]);}
  if(s.id==="agent-retry"||s.id==="provider-retry-allow"){
    assert(completed&&code===0);assert.deepEqual(counters.synthetic_statuses,[429,200]);
    assert.equal(before.length,s.id==="agent-retry"?2:1);
    assert.deepEqual(after.map(h=>h.status),[429,200]);assert(before.every(h=>!h.denied));
  }
  if(s.id==="provider-retry-denied"){
    assert(!completed);assert.deepEqual(counters.synthetic_statuses,[429]);assert.equal(counters.rejection_reasons["forward-cap"],1);
    assert.equal(before.length,1);assert.deepEqual(after.map(h=>h.status),[429,403]);assert.equal(code,0);
  }
  return {id:s.id,reason:s.reason,logical_requests:before.length,denied_hook_events:before.filter(h=>h.denied).length,
    actual_http_arrivals:counters.arrived,synthetic_invocations:counters.synthetic_invocations,rejected:counters.rejected,
    rejection_reasons:counters.rejection_reasons,body_bytes_reserved:counters.body_bytes_reserved,
    http_response_hook_status:after.map(h=>h.status),synthetic_statuses:counters.synthetic_statuses,completed,
    assistant_stop:final?.message?.stopReason??null,settled:events.filter(e=>e.type==="agent_settled").map(e=>e.aborted),
    exit_code:code,hook_decisions:before};
}
try{
  assert.equal(execFileSync(process.execPath,[pi,"--version"],{env,encoding:"utf8",timeout:20000}).trim(),version);
  const rows=[];
  for(const s of scenarios)rows.push(await one(s));
  const report={schema:1,scope:"independent synthetic admission fixture only",version,
    real_inference_calls:0,token_costs:"synthetic/unmeasured",rows,paid_run_ready:false};
  console.log(JSON.stringify(report,null,2));
}finally{await rm(tmp,{recursive:true,force:true})}
