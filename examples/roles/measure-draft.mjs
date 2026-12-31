// Operator-reproducible archived declaration workflow, not model work.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtemp, cp, writeFile, rm, readdir, readFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { performance } from "node:perf_hooks";
const [baseline,newCLI,archive,repo]=process.argv.slice(2).map(p=>resolve(p));
const temp=await mkdtemp(join(tmpdir(),"attractor-draft-measure-"));
const roles=["navigator","builder","verifier","adversary"];
const submissions=["9eabefac8a17407a5d57782146f3455d4de54f42137030a46a07eeb209e5e5b4","2c6db91c210cdc2403d4f0011764315bf811e0b7f3b254d61b28d64ca6318c96","c7789985d7d80b6c3aba2647dea58116de4268154f40687e758fb9b6e6a72626","b32c89c8681720cf4e0df5056d8760c693652ad2a1706d5dfa9c8b3e1352cf68"];
const samples=[];
try{
 for(let i=0;i<roles.length;i++){
  const sid=submissions[i];
  const sub=JSON.parse(await readFile(join(archive,sid+".json"),"utf8")).payload;
  const view=JSON.parse(await readFile(join(archive,sub.view+".json"),"utf8"));
  const open=view.parents[0];
  const store=join(temp,roles[i]);await cp(archive,store,{recursive:true});
  const input=join(temp,"submission.json");
  const call=(bin,...args)=>JSON.parse(execFileSync(bin,["role",...args,"-store",store],{maxBuffer:1<<20,timeout:30_000,encoding:"utf8"}));
  // Preserve typing across script construction; count actual top-level
  // field assignments (nested usage is one), not simulated human typing.
  const start=performance.now();
  const manual={};
  for(const [k,v] of Object.entries(sub))manual[k]=v;
  await writeFile(input,JSON.stringify(manual));
  const baselineResult=call(baseline,"submit","-id",open,"-input",input,"-repo",repo);
  const manualMs=performance.now()-start;
  assert.equal(baselineResult.submission,sid);
  const startDraft=performance.now();
  const draft=call(newCLI,"draft","-id",sub.view);
  assert.equal(draft.state,"draft");
  assert.equal(draft.reads,null);
  assert.deepEqual(draft.usage,{calls:null,tokens:null,seconds:null});
  const before=(await readdir(store)).length;
  await writeFile(input,JSON.stringify(draft));
  let rejected=false;
  try{call(newCLI,"submit","-id",open,"-input",input)}catch{rejected=true}
  assert(rejected);assert.equal((await readdir(store)).length,before);
  let edits=0;
  for(const [k,v] of Object.entries(sub)){
   if(JSON.stringify(draft[k])!==JSON.stringify(v)){draft[k]=v;edits++}
  }
  await writeFile(input,JSON.stringify(draft));
  const challengerResult=call(newCLI,"submit","-id",open,"-input",input,"-repo",repo);
  const draftMs=performance.now()-startDraft;
  assert.deepEqual(challengerResult,baselineResult);
  assert.equal(challengerResult.submission,sid);
  samples.push({role:roles[i],manual_field_assignments:Object.keys(manual).length,draft_field_edits:edits,manual_ms:Number(manualMs.toFixed(2)),draft_ms_including_rejected_attempt:Number(draftMs.toFixed(2)),same_submission:sid,untouched_rejected:true});
 }
 console.log(JSON.stringify({schema:1,scope:"four historical actual submissions; top-level field assignments by deterministic script (not human time); no model/evaluator, identical typed result",samples,identical: true,untouched_rejected:true},null,2));
}finally{await rm(temp,{recursive:true,force:true})}
