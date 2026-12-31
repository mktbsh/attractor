// Deterministic operator handoff comparison, not model or independent-agent work.
// The public archived Navigator view is the only worker input.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { mkdtemp, mkdir, cp, writeFile, readFile, readdir, rm, stat } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { performance } from "node:perf_hooks";

const [oldCLI,newCLI,archive,out]=process.argv.slice(2).map(p=>resolve(p));
const root=await mkdtemp(join(tmpdir(),"attractor-worker-measure-"));
const worker=join(root,"worker");
const script="#!/bin/sh\nset -eu\ncat\n";
const sha=b=>createHash("sha256").update(b).digest("hex");
const subID="9eabefac8a17407a5d57782146f3455d4de54f42137030a46a07eeb209e5e5b4";
const sample={};
const options={maxBuffer:1<<20,timeout:30_000};
try {
  const sub=JSON.parse(await readFile(join(archive,subID+".json"),"utf8")).payload;
  const view=JSON.parse(await readFile(join(archive,sub.view+".json"),"utf8"));
  const open=view.parents[0];
  const manualStore=join(root,"manual-store"), pinnedStore=join(root,"pinned-store");
  await cp(archive,manualStore,{recursive:true});await cp(archive,pinnedStore,{recursive:true});
  const original=(await readdir(archive)).sort();
  await writeFile(worker,script,{mode:0o700});
  const scratch=join(root,"manual-scratch");
  await mkdir(scratch,{mode:0o700});
  let manualInvocations=0;
  const beginManual=performance.now();
  // Old CLI's JSON Encoder appends a line terminator, not part of the
  // JSON body. Feed identical bytes to the same reviewed test script.
  manualInvocations++;
  const line=execFileSync(oldCLI,["role","view","-store",manualStore,"-id",open,"-role","navigator"],options);
  assert.equal(line.at(-1),10);
  const manualBrief=line.subarray(0,-1);
  assert.equal(JSON.parse(manualBrief).view,sub.view);
  manualInvocations++;
  const expected=execFileSync(worker,[],{...options,input:manualBrief,cwd:scratch,
    env:{PATH:"/usr/bin:/bin",HOME:scratch,TMPDIR:scratch,LC_ALL:"C",GIT_TERMINAL_PROMPT:"0",ATTRACTOR_ROLE_WORKER_PROTOCOL:"1"}});
  await writeFile(join(root,"manual-output"),expected,{flag:"wx",mode:0o600});
  const manualMs=performance.now()-beginManual;
  assert.deepEqual((await readdir(manualStore)).sort(),original);
  let pinnedInvocations=0;
  const call=(...args)=>{pinnedInvocations++;return JSON.parse(execFileSync(newCLI,["role",...args,"-store",pinnedStore],options))};
  const beginPinned=performance.now();
  const grant=call("worker-grant","-id",sub.view,"-worker-sha256",sha(script),"-operator","public-fixture-operator","-timeout-seconds","5","-output-bytes","8192","-allow");
  const result=call("worker-run","-id",grant.grant,"-worker",worker,"-allow");
  assert.equal(result.status,"completed"); assert.equal(result.assessment,"not-submitted");
  const checked=call("worker-inspect","-id",result.receipt);
  assert.deepEqual(checked,result);
  const exportPath=join(root,"private-output");
  const exported=call("worker-export","-id",result.receipt,"-out",exportPath);
  assert.deepEqual(exported,result);
  const pinnedMs=performance.now()-beginPinned;
  const actual=await readFile(exportPath);
  assert.deepEqual(actual,expected);
  assert.equal((await stat(exportPath)).mode&0o777,0o600);
  const added=(await readdir(pinnedStore)).filter(x=>!original.includes(x)).sort();
  assert.deepEqual(added,[grant.grant+".json",result.receipt+".json"].sort());
  const grantNode=JSON.parse(await readFile(join(pinnedStore,grant.grant+".json"),"utf8"));
  assert.equal(grantNode.kind,"role-worker-grant");
  assert.deepEqual(grantNode.parents,[sub.view]);
  assert.equal(grantNode.payload.brief_sha256,sha(manualBrief));
  assert.equal(grantNode.payload.worker_sha256,sha(script));
  const record=JSON.parse(await readFile(join(pinnedStore,result.receipt+".json"),"utf8"));
  assert.equal(record.kind,"role-worker-receipt");
  assert.deepEqual(record.parents,[grant.grant]);
  assert.equal(record.payload.view,sub.view);
  assert.equal(record.payload.worker_sha256,sha(script));
  assert.equal(record.payload.brief_sha256,sha(manualBrief));
  assert.equal(record.payload.stdout_sha256,sha(expected));
  assert.deepEqual(record.payload.usage,{calls:null,tokens:null,seconds:null});
  sample.manual={process_invocations:manualInvocations,elapsed_ms:Number(manualMs.toFixed(2)),output_sha256:sha(expected),output_bytes:expected.length,typed_worker_receipts:0,new_nodes:0};
  sample.pinned={process_invocations:pinnedInvocations,elapsed_ms:Number(pinnedMs.toFixed(2)),output_sha256:sha(actual),output_bytes:actual.length,typed_worker_receipts:1,new_nodes:added.length,receipt:result.receipt,grant:grant.grant,assessment:result.assessment};
  // Optional export is for these public synthetic worker outputs only.
  // Keep private real worker records local.
  if(out){
    await mkdir(out,{mode:0o700});
    for(const f of added)await writeFile(join(out,f),await readFile(join(pinnedStore,f)),{flag:"wx",mode:0o600});
  }
  console.log(JSON.stringify({schema:1,scope:"one real operator-scripted handoff against the same archived public Navigator view and deterministic cat worker; process counts exclude shared setup; no model or checker called by this script",view:sub.view,worker_sha256:sha(script),brief_sha256:sha(manualBrief),identical_output:true,private_export:true,verified_saved_provenance:true,no_submission:true,usage:{calls:null,tokens:null,seconds:null},sample},null,2));
} finally { await rm(root,{recursive:true,force:true}); }
