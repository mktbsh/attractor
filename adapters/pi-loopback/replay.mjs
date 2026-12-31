// Read-only inspection of the bounded PUBLIC SYNTHETIC fixture archive.
// No model, Docker, provider login or original task worktree.
import assert from "node:assert/strict";
import {createHash} from "node:crypto";
import {execFileSync} from "node:child_process";
import {lstat, readdir, readFile, realpath} from "node:fs/promises";
import {join, resolve} from "node:path";

assert.equal(process.argv.length,4,"usage: node replay.mjs ATTRACTOR_BINARY SYNTHETIC_ARCHIVE");
const core=await realpath(process.argv[2]);
const root=resolve(process.argv[3]);
const sha=bytes=>createHash("sha256").update(bytes).digest("hex");
assert((await lstat(root)).isDirectory(),"expected a static evidence directory");
async function read(relative){
  // A fixed record set is expected. Never follow symlinks from an archive.
  for(const seg of relative.split("/"))assert(seg&&seg!==".."&&seg!==".");
  let dir=root;
  for(const segment of relative.split("/")){
    dir=join(dir,segment);const st=await lstat(dir);
    assert(!st.isSymbolicLink(),"unexpected archive link");
  }
  const st=await lstat(dir);assert(st.isFile()&&st.size<=131072,"unexpected archive file or size");
  return readFile(dir);
}
const parse=async f=>JSON.parse((await read(f)).toString());
const manifest=await parse("manifest.json");
const mandatory=["environment.json","plan.json","rows.jsonl","role-contract.json","role-plan.json","navigator.json",
  "close.json","pi-receipt.json","pi-attractor-navigator-receipt.json","report.json","summary.json",
  ...["known-good","known-bad","baseline","treatment"].map(label=>"grade-"+label+"/answer.txt")];
const evidence=(await readdir(join(root,"evidence"))).map(f=>{
  assert(/^[a-f0-9]{64}\.json$/.test(f),"invalid evidence file name");
  return "evidence/"+f;
});
assert(evidence.length<=128);
assert.deepEqual(Object.keys(manifest).sort(),[...mandatory,...evidence].sort(),"manifest file set differs");
assert.deepEqual((await readdir(root)).sort(),
  [...new Set(["manifest.json",...Object.keys(manifest).map(x=>x.split("/")[0])])].sort(),
  "unexpected root entries");
for(const name of ["known-good","known-bad","baseline","treatment"]){
  assert.deepEqual(await readdir(join(root,"grade-"+name)),["answer.txt"]);
}
for(const [name,expected] of Object.entries(manifest)){
  assert.equal(sha(await read(name)),expected,"manifest hash mismatch: "+name);
}
const plan=await parse("plan.json"), summary=await parse("summary.json"), saved=await parse("report.json");
assert.equal(plan.mode,"deterministic-fixture");
assert.equal(plan.model,"fixture-local/palette-v1");
assert.equal(plan.environment_sha256,sha(await read("environment.json")));
assert.equal(summary.scope,"real-pi-synthetic-loopback-and-separate-docker-grader");
assert.equal(summary.public_benchmark_trials,0);
assert.equal(summary.real_inference_calls,0);
assert.equal(summary.full_role_workflow,false);
assert.equal(summary.comparison_ready,false);
const good=await read("grade-known-good/answer.txt");
const bad=await read("grade-known-bad/answer.txt");
assert.equal(good.toString(),"amber\nblue\ncyan\n");
assert.notEqual(sha(good),sha(bad));
const rows=(await read("rows.jsonl")).toString().trim().split("\n").map(JSON.parse);
assert.equal(rows.length,2);assert.equal(new Set(rows.map(r=>r.arm)).size,2);
let observedRequests=0;
for(const arm of ["pi","pi-attractor-navigator"]){
  const r=rows.find(x=>x.arm===arm), receipt=await parse(arm+"-receipt.json");
  assert.equal(r.source_sha256,sha(await read(arm+"-receipt.json")));
  assert.equal(r.plan,summary.plan);
  assert.equal(r.wall_ms,receipt.wall_ms);
  assert.equal(r.outcome,"pass");
  assert.equal(r.outcome,receipt.grade);
  assert.equal(r.arm,receipt.arm);
  assert.equal(r.task,receipt.task);
  assert.equal(r.plan,receipt.plan);
  assert(!("tokens" in r)&&!("cost_micro_usd" in r));
  const direct=arm==="pi", bytes=await read("grade-"+(direct?"baseline":"treatment")+"/answer.txt");
  assert.equal(sha(bytes),receipt.artifact_sha256,"candidate artifact hash differs from receipt");
  assert.equal(sha(bytes),sha(good),"artifact evidence differs from known-good");
  assert.deepEqual(receipt.requests.map(x=>x.kind),direct?["answer-baseline"]:["frame","answer-treatment"]);
  for(const request of receipt.requests){
    const wire=request.wire;
    assert.equal(wire.path,"/v1/chat/completions");
    assert.equal(wire.model,"palette-v1");
    assert.equal(wire.stream,true);
    assert.equal(wire.tools,0);
    const last=wire.message_metadata.at(-1);
    assert.equal(last.role,"user");
    assert.equal(last.sha256,request.prompt_sha256);
  }
  if(direct){assert.equal(receipt.roleReceipt,null)}
  else{
    assert(/^[a-f0-9]{64}$/.test(receipt.roleReceipt));
    assert(evidence.includes("evidence/"+receipt.roleReceipt+".json"));
    const sub=await parse("navigator.json");
    assert.equal(sub.role,"navigator");
    assert.equal(sub.state,"submitted");
    assert.equal(sub.usage.calls,1);
    assert.equal(sub.usage.tokens,null);
    assert.equal(sub.statement,"Keep the given colors, sort them ascending, and emit one color per line.");
    assert.deepEqual((await parse("close.json")).submissions,[receipt.roleReceipt]);
  }
  observedRequests+=receipt.requests.length;
}
assert.equal(observedRequests,summary.actual_loopback_requests);
assert.equal(observedRequests,3);
const report=JSON.parse(execFileSync(core,["benchmark","report","-store",join(root,"evidence"),
  "-id",summary.plan,"-trials",join(root,"rows.jsonl")],{timeout:30000,maxBuffer:1<<20,encoding:"utf8",
  env:{PATH:"/usr/bin:/bin",LANG:"C.UTF-8"}}));
assert.deepEqual(report,saved);
console.log(JSON.stringify({scope:"synthetic-reference-offline-replay",verified_files:Object.keys(manifest).length,
  observedRequests,gradedSlots:2,model_calls_started:0,report_matches:true}));
