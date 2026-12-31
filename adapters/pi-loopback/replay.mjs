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
const nodes=new Map();
// Go evidence.Store.Put encodes a canonical Node and names the file by
// SHA-256 of those exact canonical bytes. Verify names separately from the
// independently supplied archive manifest; Verify/Inspect below also checks
// canonical form and typed DAG semantics.
for(const name of evidence){
  const digest=name.slice("evidence/".length,-".json".length);
  const raw=await read(name);
  assert.equal(sha(raw),digest,"evidence node digest mismatch: "+digest);
  const node=JSON.parse(raw);
  assert(Array.isArray(node.parents),"invalid node parents");
  nodes.set(digest,node);
}
for(const [id,node] of nodes){
  for(const parent of node.parents)assert(nodes.has(parent),"missing evidence parent: "+parent);
  assert(!node.parents.includes(id),"self-parent");
}
const coreRead=(...args)=>JSON.parse(execFileSync(core,args,{timeout:30000,maxBuffer:1<<20,encoding:"utf8",
  env:{PATH:"/usr/bin:/bin",LANG:"C.UTF-8"}}));
const plan=await parse("plan.json"), summary=await parse("summary.json"), saved=await parse("report.json");
assert.equal(plan.mode,"deterministic-fixture");
assert.equal(plan.model,"fixture-local/palette-v1");
assert.equal(plan.environment_sha256,sha(await read("environment.json")));
const sealedPlan=nodes.get(summary.plan);
assert.equal(sealedPlan?.kind,"benchmark-plan-v1");
assert.deepEqual(sealedPlan.payload,plan,"archive plan copy differs from sealed plan");

assert.equal(summary.scope,"real-pi-synthetic-loopback-and-separate-docker-grader");
assert.equal(summary.public_benchmark_trials,0);
assert.equal(summary.real_inference_calls,0);
assert.equal(summary.full_role_workflow,false);
assert.equal(summary.comparison_ready,false);
assert.equal(summary.grader_controls,2);
assert.equal(summary.separate_docker_candidate_grades,2);
assert.equal(summary.observed_slots,2);
assert.equal(summary.token_and_cost_measurement,"unknown/synthetic-provider");
assert.equal(summary.measures.length,2);
assert.deepEqual(summary.paired,saved.paired);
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
  if(direct){assert.equal(receipt.roleReceipt,null);assert.equal(receipt.roleClose,null);assert.equal(receipt.nextView,null)}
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
    assert.equal(nodes.get(receipt.roleReceipt)?.kind,"role-submission");
    assert.deepEqual(nodes.get(receipt.roleReceipt).payload,sub);
    const inspect=coreRead("role","inspect","-store",join(root,"evidence"),"-id",receipt.roleClose);
    assert.equal(inspect.close,receipt.roleClose);
    assert.equal(inspect.stages.length,1);
    const rolePlan=await parse("role-plan.json");
    assert.equal(nodes.get(inspect.plan)?.kind,"role-plan");
    assert.deepEqual(nodes.get(inspect.plan).payload,rolePlan,"role plan copy differs from sealed plan");
    const externalContract=await parse("role-contract.json");
    const contractNode=nodes.get(rolePlan.experiment);
    assert(contractNode,"role plan experiment absent");
    assert.deepEqual(contractNode.payload,externalContract,"experiment contract copy differs from sealed plan");
    const selected=inspect.stages[0].rows[0];
    assert.equal(selected.role,"navigator");
    assert.equal(selected.submission,receipt.roleReceipt);
    assert.equal(selected.assessment.state,"submitted");
    const view=nodes.get(receipt.nextView);
    assert.equal(view?.kind,"role-view");
    assert.equal(view.payload.assignment.role,"theorist");
    assert(view.payload.allowed.includes(receipt.roleReceipt));
    assert.equal(view.parents.length,1);
    const open=nodes.get(view.parents[0]);
    assert.equal(open?.kind,"role-open");
    assert(open.parents.includes(receipt.roleClose));
    assert.equal(receipt.requests[1].prompt_sha256,sha(JSON.stringify({task:"Arrange the literal colors amber, blue, cyan alphabetically. Return exactly three lines, no prose.",frame:sub.statement})));
  }
  const measure=summary.measures.find(m=>m.arm===arm);
  assert.deepEqual(measure,{arm,loopback_requests:receipt.requests.length,wall_ms:receipt.wall_ms,
    grade:receipt.grade,role_receipt:receipt.roleReceipt},"summary measure differs from exact observation");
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
