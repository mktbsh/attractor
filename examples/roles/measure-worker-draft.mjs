// Actual CLI measurement of deterministic candidate transcription, not
// human typing, live model work, or role independence.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { mkdtemp, cp, writeFile, readFile, readdir, rm, stat } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { performance } from "node:perf_hooks";
const [baseline,newCLI,archive,out]=process.argv.slice(2).map(p=>resolve(p));
const root=await mkdtemp(join(tmpdir(),"attractor-worker-draft-measure-"));
const sha=b=>createHash("sha256").update(b).digest("hex");
const cohorts=[
  ["navigator","c3040dfa78cdfdd2460b835ca7bb2d2763eeb1778db3d192faf29dc2f3398379",""],
  ["theorist","8e565f724bab98185160fe8751a0914939401af6cf883580f5119c3773e7a13d","One observed counterexample."],
  ["foresight","8e565f724bab98185160fe8751a0914939401af6cf883580f5119c3773e7a13d","check:role-api-file=fail"],
];
const samples=[];
try{
  const source=join(root,"source");await cp(archive,source,{recursive:true});
  const initial=(await readdir(source)).sort();
  for(const [role,open,falsifier] of cohorts){
    const opts={maxBuffer:1<<20,timeout:30_000,encoding:"utf8"};
    const call=(bin,store,...args)=>JSON.parse(execFileSync(bin,["role",...args,"-store",store],opts));
    const brief=call(baseline,source,"view","-id",open,"-role",role);
    const candidate={schema:1,view:brief.view,role,statement:"Public deterministic candidate for "+role,falsifier,horizon:role==="foresight"?"One measured trial":""};
    const path=join(root,"worker-"+role);
    const script="#!/bin/sh\ncat <<'CANDIDATE'\n"+JSON.stringify(candidate)+"\nCANDIDATE\n";
    await writeFile(path,script,{mode:0o700});
    const grant=call(baseline,source,"worker-grant","-id",brief.view,"-worker-sha256",sha(script),"-operator","public-fixture-operator","-timeout-seconds","5","-output-bytes","8192","-allow");
    const receipt=call(baseline,source,"worker-run","-id",grant.grant,"-worker",path,"-allow");
    assert.equal(receipt.status,"completed");
    assert.equal(receipt.assessment,"not-submitted");
    // Same receipt DAG and identical worker bytes to both routes.
    const oldStore=join(root,role+"-old"),newStore=join(root,role+"-new");
    await cp(source,oldStore,{recursive:true});await cp(source,newStore,{recursive:true});
    const before=(await readdir(newStore)).sort();
    let oldCalls=0,newCalls=0;
    const old=(...args)=>{oldCalls++;return call(baseline,oldStore,...args)};
    const current=(...args)=>{newCalls++;return call(newCLI,newStore,...args)};
    const startOld=performance.now();
    const exported=join(root,role+"-output.json");
    old("worker-export","-id",receipt.receipt,"-out",exported);
    assert.equal((await stat(exported)).mode&0o777,0o600);
    const raw=JSON.parse(await readFile(exported,"utf8"));
    const manual=old("draft","-id",brief.view);
    let transcribed=0;
    for(const key of ["statement","falsifier","horizon"]){if(raw[key]!==manual[key]){manual[key]=raw[key];transcribed++}}
    manual.state="submitted";manual.reads=brief.assignment_view.allowed;
    const oldInput=join(root,role+"-manual.json");
    await writeFile(oldInput,JSON.stringify(manual),{mode:0o600});
    const oldResult=old("submit","-id",open,"-input",oldInput);
    const oldMs=performance.now()-startOld;
    const startNew=performance.now();
    const draft=current("worker-draft","-id",receipt.receipt);
    assert.equal(draft.state,"draft");assert.equal(draft.reads,null);
    assert.deepEqual(draft.usage,{calls:null,tokens:null,seconds:null});
    assert.deepEqual((await readdir(newStore)).sort(),before);
    // Intentional rejection is checked separately; do not count it in the
    // successful workflow measurements, or conceal its existence.
    const newInput=join(root,role+"-projected.json");
    await writeFile(newInput,JSON.stringify(draft),{mode:0o600});
    const projectionMs=performance.now()-startNew;
    let rejected=false;
    try{call(newCLI,newStore,"submit","-id",open,"-input",newInput)}catch{rejected=true}
    assert(rejected);assert.deepEqual((await readdir(newStore)).sort(),before);
    const startCompletion=performance.now();
    draft.state="submitted";draft.reads=brief.assignment_view.allowed;
    assert.deepEqual(draft,manual);
    await writeFile(newInput,JSON.stringify(draft),{mode:0o600});
    const newResult=current("submit","-id",open,"-input",newInput);
    const newMs=projectionMs+performance.now()-startCompletion;
    assert.deepEqual(newResult,oldResult);
    assert.equal(newResult.assessment.budget,"unknown");
    samples.push({role,view:brief.view,receipt:receipt.receipt,manual_text_transcriptions:transcribed,projected_text_transcriptions:0,manual_operator_fields:2,projected_operator_fields:2,manual_cli_invocations:oldCalls,projected_cli_invocations:newCalls,manual_ms:Number(oldMs.toFixed(2)),projected_ms_excluding_negative_probe:Number(newMs.toFixed(2)),same_submission:newResult.submission,unchanged_store_on_projection:true,untouched_rejected:true,usage:"unknown"});
  }
  // Actual negative worker output from an otherwise valid grant and
  // completed process. The new command must fail without modifying store.
  const brief=JSON.parse(execFileSync(baseline,["role","view","-store",source,"-id",cohorts[0][1],"-role","navigator"],{encoding:"utf8"}));
  const badScript="#!/bin/sh\ncat <<'BAD'\n"+JSON.stringify({schema:1,view:brief.view,role:"navigator",statement:"forbidden declaration",falsifier:"",horizon:"",state:"submitted"})+"\nBAD\n";
  const badPath=join(root,"bad");await writeFile(badPath,badScript,{mode:0o700});
  const call=(bin,...args)=>JSON.parse(execFileSync(bin,["role",...args,"-store",source],{encoding:"utf8",maxBuffer:1<<20,timeout:30_000}));
  const grant=call(baseline,"worker-grant","-id",brief.view,"-worker-sha256",sha(badScript),"-operator","public-fixture-operator","-timeout-seconds","5","-output-bytes","8192","-allow");
  const receipt=call(baseline,"worker-run","-id",grant.grant,"-worker",badPath,"-allow");
  assert.equal(receipt.status,"completed");
  const before=(await readdir(source)).sort();
  let reject=false;
  try{call(newCLI,"worker-draft","-id",receipt.receipt)}catch{reject=true}
  assert(reject);assert.deepEqual((await readdir(source)).sort(),before);
  if(out){
    const {mkdir}=await import("node:fs/promises");await mkdir(out,{mode:0o700});
    // Only public fixture data created here, not actual private work records.
    for(const f of before){if(!initial.includes(f))await writeFile(join(out,f),await readFile(join(source,f)),{flag:"wx",mode:0o600})}
  }
  console.log(JSON.stringify({schema:1,scope:"three real deterministic text-worker receipts against public archived stage roots; explicit operator-controlled field transfers counted by script, not human typing",samples,identical_submissions:true,untouched_rejected:true,forbidden_payload_rejected:true,negative_receipt:receipt.receipt,no_projection_store_writes:true,model_calls:0},null,2));
}finally{await rm(root,{recursive:true,force:true})}
