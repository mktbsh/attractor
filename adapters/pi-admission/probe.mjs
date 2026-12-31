// Characterize public Pi extension hooks, not an authorization or policy guard.
// Each run is confined to a new synthetic profile with a local-only mock API.
import assert from "node:assert/strict";
import {createServer} from "node:http";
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
assert.equal(process.argv.length,2,"synthetic fixture takes no arguments");
const scenarios=[
  {id:"allow",action:"allow",budget:1,attempts:0,reason:"control"},
  {id:"zero-budget-throw",action:"throw",budget:0,attempts:0,reason:"call budget exhausted"},
  {id:"wrong-model-throw",action:"throw",budget:1,attempts:0,reason:"declared model mismatch"},
  {id:"wrong-prompt-throw",action:"throw",budget:1,attempts:0,reason:"prompt outside sealed policy"},
  {id:"zero-budget-abort",action:"abort",budget:0,attempts:0,reason:"call budget exhausted"},
  {id:"agent-retry",action:"allow",budget:3,attempts:0,reason:"first request rejected by synthetic 429",agentRetry:true},
  {id:"provider-retry",action:"allow",budget:3,attempts:0,reason:"first request rejected by synthetic 429",providerRetry:true},
];
let active=null, faults=0;
const server=createServer(async(req,res)=>{
  try {
    assert(active);
    active.arrivals=(active.arrivals??0)+1;
    let raw="";
    for await(const b of req){raw+=b.toString();assert(Buffer.byteLength(raw)<131072)}
    const j=JSON.parse(raw);
    assert.equal(req.url,"/v1/chat/completions");
    assert.equal(req.method,"POST");
    assert.equal(req.headers.authorization,"Bearer fixture-no-real-key");
    assert.equal(j.model,model);
    assert.equal(j.stream,true);
    assert(!j.tools?.length);
    active.attempts++;
    assert(active.attempts<=4,"unexpected extra attempt");
    if((active.agentRetry||active.providerRetry)&&active.attempts===1){
      res.writeHead(429,{"content-type":"application/json","retry-after":"0"});
      res.end(JSON.stringify({error:{message:"Fixture rate limit, retry once",type:"rate_limit_error",code:"rate_limit_exceeded"}}));return;
    }
    const chunk=(choices,usage)=>JSON.stringify({id:"fixture",object:"chat.completion.chunk",created:0,model,choices,...(usage?{usage}:{})});
    res.writeHead(200,{"content-type":"text/event-stream","connection":"close","cache-control":"no-cache"});
    for(const data of [
      chunk([{index:0,delta:{role:"assistant"},finish_reason:null}]),
      chunk([{index:0,delta:{content:"OK"},finish_reason:null}]),
      chunk([{index:0,delta:{},finish_reason:"stop"}]),
      chunk([],{prompt_tokens:5,completion_tokens:1,total_tokens:6}),
    ])res.write("data: "+data+"\n\n");
    res.end("data: [DONE]\n\n");
  }catch{
    faults++;
    if(!res.headersSent)res.writeHead(400,{"content-type":"application/json"});
    res.end(JSON.stringify({error:{message:"unexpected synthetic probe request"}}));
  }
});
async function one(s,url){
  const dir=join(tmp,s.id);
  const profile=join(dir,"profile"), agent=join(profile,".pi/agent"), cwd=join(dir,"work");
  await mkdir(agent,{recursive:true});await mkdir(cwd,{recursive:true});
  const put=(p,v)=>writeFile(p,JSON.stringify(v),{flag:"wx",mode:0o600});
  await put(join(agent,"models.json"),{providers:{fixture:{baseUrl:url,api:"openai-completions",
    apiKey:"fixture-no-real-key",models:[{id:model,name:"Probe",reasoning:false,input:["text"],
      maxTokens:256,contextWindow:32768,cost:{input:0,output:0,cacheRead:0,cacheWrite:0}}]}}});
  await put(join(agent,"settings.json"),{compaction:{enabled:false},
    retry:{enabled:!!s.agentRetry,maxRetries:1,baseDelayMs:10,provider:{maxRetries:s.providerRetry?1:0,timeoutMs:10000}}});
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
  active=s;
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
  }finally{active=null}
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
  assert.equal(s.arrivals??0,s.attempts,"invalid HTTP requests must not disappear from arrival counts");
  const h=before[0];
  if(s.id==="zero-budget-throw"||s.id==="zero-budget-abort")assert(h.budgetExceeded&&h.modelMatches&&h.promptMatches);
  else if(s.id==="wrong-model-throw")assert(!h.budgetExceeded&&!h.modelMatches&&h.promptMatches);
  else if(s.id==="wrong-prompt-throw")assert(!h.budgetExceeded&&h.modelMatches&&!h.promptMatches);
  else assert(!h.budgetExceeded&&h.modelMatches&&h.promptMatches);
  // Observe, do not infer zero requests from abort or a nonzero exit.
  if(s.id==="allow")assert(completed&&code===0&&s.attempts===1&&before.length===1&&!before[0].denied);
  if(s.action!=="allow")assert(before[0].denied,"negative did not reach intended admission check");
  if(s.agentRetry||s.providerRetry)assert(s.attempts>=1);
  return {id:s.id,reason:s.reason,logical_requests:before.length,denied_hook_events:before.filter(h=>h.denied).length,
    http_arrivals:s.arrivals??0,wire_attempts:s.attempts,http_response_hook_status:after.map(h=>h.status),completed,
    assistant_stop:final?.message?.stopReason??null,settled:events.filter(e=>e.type==="agent_settled").map(e=>e.aborted),
    exit_code:code,hook_decisions:before};
}
try{
  assert.equal(execFileSync(process.execPath,[pi,"--version"],{env,encoding:"utf8",timeout:20000}).trim(),version);
  await new Promise((resolve,reject)=>{server.once("error",reject);server.listen(0,"127.0.0.1",resolve)});
  const url="http://127.0.0.1:"+server.address().port+"/v1";
  const rows=[];
  for(const s of scenarios)rows.push(await one(s,url));
  assert.equal(faults,0,"unexpected fixture wire request");
  assert.equal(rows.reduce((n,r)=>n+r.http_arrivals,0),8,"unexpected total arrived requests");
  const thrown=rows.filter(x=>x.id.endsWith("-throw"));
  assert.equal(thrown.length,3);
  assert(thrown.every(r=>r.denied_hook_events===1&&r.logical_requests===1&&r.wire_attempts===1&&
    r.completed&&r.exit_code===0&&JSON.stringify(r.http_response_hook_status)==="[200]"),
    "Pi 1.12.0 characterization changed: re-evaluate policy; do not assume new behavior is safe");
  const abort=rows.find(r=>r.id==="zero-budget-abort");
  assert.equal(abort.denied_hook_events,1);assert.equal(abort.logical_requests,1);
  assert.equal(abort.wire_attempts,0);
  assert.equal(abort.assistant_stop,"aborted");assert.equal(abort.completed,false);
  assert.deepEqual(abort.settled,[true]);assert.equal(abort.exit_code,0);
  for(const [id,hooks] of [["agent-retry",2],["provider-retry",1]]){
    const r=rows.find(r=>r.id===id);
    assert.equal(r.logical_requests,hooks);assert.equal(r.wire_attempts,2);
    assert.deepEqual(r.http_response_hook_status,[429,200]);assert.equal(r.completed,true);
    assert.equal(r.denied_hook_events,0);assert.equal(r.exit_code,0);
  }
  const report={schema:1,scope:"same Pi hook characterization; synthetic local endpoint only",version,
    real_inference_calls:0,token_costs:"synthetic/unmeasured",
    rows,hard_admission_supported:false,
    throwing_hook_permitted_wire_attempt:thrown.some(r=>r.wire_attempts>0),
    paid_run_ready:false};
  // The fixture records negative evidence, not overrides a failed admission.
  console.log(JSON.stringify(report,null,2));
}finally{
  await new Promise(resolve=>server.close(resolve));
  await rm(tmp,{recursive:true,force:true});
}
