// Actual paired deterministic worker invocation timings, not model
// performance. This does not call a provider or submit any declaration.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { mkdtemp, mkdir, cp, writeFile, readFile, readdir, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { performance } from "node:perf_hooks";

const [baseline,challenger,archive,retained]=process.argv.slice(2).map(p=>resolve(p));
const root=await mkdtemp(join(tmpdir(),"attractor-batch-measure-"));
const scope="five deterministic paired sleep-and-echo fixture measurements with exact archived stage-two views and worker hashes; no model, evaluator, or submitted role";
const sha=b=>createHash("sha256").update(b).digest("hex");
const call=(bin,store,...args)=>JSON.parse(execFileSync(bin,["role",...args,"-store",store],{encoding:"utf8",timeout:30_000,maxBuffer:1<<20}));
const median=xs=>[...xs].sort((a,b)=>a-b)[Math.floor(xs.length/2)];
try{
  const base=join(root,"source");await cp(archive,base,{recursive:true});
  const original=(await readdir(base)).sort();
  const open="8e565f724bab98185160fe8751a0914939401af6cf883580f5119c3773e7a13d";
  const grants=[],bindings=[],bytes=[];
  for(const role of ["theorist","foresight"]){
    const view=call(baseline,base,"view","-id",open,"-role",role);
    const c={schema:1,view:view.view,role,statement:"Public deterministic batch candidate: "+role+" "+view.view.slice(0,8),falsifier:role==="theorist"?"opposite observation":"check:"+view.checks[0].id+"=fail",horizon:role==="foresight"?"one trial":""};
    const content=JSON.stringify(c)+"\n";
    const script="#!/bin/sh\nset -eu\nsleep 0.4\ncat <<'CANDIDATE'\n"+content+"CANDIDATE\n";
    const path=join(root,role+"-worker");await writeFile(path,script,{mode:0o700});
    const grant=call(baseline,base,"worker-grant","-id",view.view,"-worker-sha256",sha(script),"-operator","public-fixture-operator","-timeout-seconds","5","-output-bytes","8192","-allow");
    grants.push(grant.grant);bindings.push({grant:grant.grant,path});bytes.push(sha(content));
  }
  const planPath=join(root,"plan.json"),pathInput=join(root,"input.json");
  // The measured improvement is process coordination, so common projection,
  // grant creation, batch sealing, and post-run inspection aren't timed.
  // One new batch seal is separately counted.
  await writeFile(planPath,JSON.stringify({schema:1,open,grants,parallelism:2,timeout_seconds:8}));
  await writeFile(pathInput,JSON.stringify({schema:1,workers:bindings}));
  const plan=call(challenger,base,"worker-batch-seal","-id",open,"-input",planPath).batch_plan;
  const before=(await readdir(base)).sort();
  const samples=[];
  for(let i=0;i<5;i++){
    const serial=join(root,"serial-"+i),parallel=join(root,"parallel-"+i);
    await cp(base,serial,{recursive:true});await cp(base,parallel,{recursive:true});
    let s,p,sm,pm;
    const runSerial=()=>{
      const t=performance.now();
      s=bindings.map(b=>call(baseline,serial,"worker-run","-id",b.grant,"-worker",b.path,"-allow"));
      sm=performance.now()-t;
    };
    const runParallel=()=>{
      const t=performance.now();
      p=call(challenger,parallel,"worker-batch-run","-id",plan,"-input",pathInput,"-allow");
      pm=performance.now()-t;
    };
    // Alternate order to avoid always warming the second route.
    if(i%2===0){runSerial();runParallel()}else{runParallel();runSerial()}
    assert.equal(p.completed,2);assert.equal(p.unknown,0);assert.equal(p.not_run,0);
    assert.equal(p.assessment,"not-submitted");assert.deepEqual(p.usage,{calls:null,tokens:null,seconds:null});
    assert.deepEqual(call(challenger,parallel,"worker-batch-inspect","-id",p.batch_result),p);
    assert.equal((await readdir(serial)).length,before.length+2);
    assert.equal((await readdir(parallel)).length,before.length+4);
    const rows=[];
    for(let j=0;j<2;j++){
      const rec=call(challenger,parallel,"worker-inspect","-id",p.rows[j].receipt);
      const old=s[j];assert.equal(old.status,"completed");assert.equal(old.grant,rec.grant);
      assert.equal(old.view,rec.view);assert.equal(old.worker_sha256,rec.worker_sha256);
      assert.equal(old.brief_sha256,rec.brief_sha256);assert.equal(rec.batch_attempt,p.batch_attempt);
      assert.equal(old.stdout_sha256,bytes[j]);assert.equal(rec.stdout_sha256,bytes[j]);
      rows.push({role:p.rows[j].role,grant:rec.grant,view:rec.view,output_sha256:rec.stdout_sha256,serial_receipt:old.receipt,batch_receipt:rec.receipt});
    }
    samples.push({order:i%2===0?"serial-first":"batch-first",serial_ms:Number(sm.toFixed(2)),batch_ms:Number(pm.toFixed(2)),batch_result:p.batch_result,batch_attempt:p.batch_attempt,same_outputs:true,rows});
    if(retained){
      await mkdir(retained,{mode:0o700,recursive:true});
      // Only the public fixture records; no existing private evidence.
      for(const dir of [serial,parallel])for(const f of (await readdir(dir)).sort()){
        if(original.includes(f))continue;
        const dest=join(retained,f);
        try{await writeFile(dest,await readFile(join(dir,f)),{flag:"wx",mode:0o600})}catch(e){if(e.code!=="EEXIST")throw e}
      }
    }
  }
  const medOld=median(samples.map(x=>x.serial_ms)),medBatch=median(samples.map(x=>x.batch_ms));
  console.log(JSON.stringify({schema:1,scope,plan,common_setup_excluded:true,serial_launch_calls:2,batch_launch_calls:1,batch_seal_extra_calls:1,samples,median_serial_ms:medOld,median_batch_ms:medBatch,paired_batch_faster:samples.filter(x=>x.batch_ms<x.serial_ms).length,all_outputs_identical:true,all_cohort_rows_retained:true,model_calls:0,usage:{calls:null,tokens:null,seconds:null}},null,2));
}finally{await rm(root,{recursive:true,force:true})}
