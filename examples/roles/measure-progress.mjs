// Compare transition-only process count/time on identical saved evidence
// using two actual CLI binaries. This is not a model performance benchmark.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtemp, cp, writeFile, rm, readdir } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { performance } from "node:perf_hooks";
const [baseline,challenger,archive]=process.argv.slice(2).map(p=>resolve(p));
const source=archive;
const plan="68a8b61326d0fd2fd9b7e14303bb949b0d013b000f15615a83e57fd0c2449c20";
const roles=[["9eabefac8a17407a5d57782146f3455d4de54f42137030a46a07eeb209e5e5b4"],[],["2c6db91c210cdc2403d4f0011764315bf811e0b7f3b254d61b28d64ca6318c96"],["c7789985d7d80b6c3aba2647dea58116de4268154f40687e758fb9b6e6a72626","b32c89c8681720cf4e0df5056d8760c693652ad2a1706d5dfa9c8b3e1352cf68"]];
const expected="f18efea6afba68e0d3462308e8820fbaee410a065f54cd32c431c1c31756e063";
const trials=10;
const temp=await mkdtemp(join(tmpdir(),"attractor-progress-bench-"));
try{
 // Existing evidence contains all opens/closes. Copy only the sources and
 // delete historical closes/open2+? The submission views depend on these
 // opens, so immutable idempotent re-use is intentional. Both paths
 // reconstruct same historical selected roots; no checker run.
 const samples={baseline:[],challenger:[]};let sameReport=true;
 async function run(binary,mode,round){
  const store=join(temp,mode+"-"+round);await cp(source,store,{recursive:true});
  const file=join(temp,mode+"-"+round+".json");
  let commands=0;const call=(...args)=>{commands++;return JSON.parse(execFileSync(binary,["role",...args,"-store",store],{encoding:"utf8",timeout:30000,maxBuffer:1<<20}))};
  let current=call("open","-id",plan).open;
  const before=fileCount(await readdir(store));
  const started=performance.now();let close;
  const startCommands=commands;
  for(let i=0;i<roles.length;i++){
   await writeFile(file,JSON.stringify({submissions:roles[i]}));
   if(mode==="baseline"){
    close=call("close","-id",current,"-input",file).close;
    if(i<roles.length-1)current=call("open","-id",close).open;
   }else{
    const a=call("advance","-id",current,"-input",file);close=a.close;current=a.open;
    assert.equal(current==="",i===roles.length-1);
   }
  }
  const ms=performance.now()-started;
  const transitionCommands=commands-startCommands;
  assert.equal(close,expected);
  const report=call("inspect","-id",close);
  assert.equal(report.decision,"blocked-by-observed-or-reported-failure");
  assert.equal(fileCount(await readdir(store)),before);
  return {commands:transitionCommands,ms:Number(ms.toFixed(2)),report};
 }
 function fileCount(xs){return xs.filter(x=>x.endsWith(".json")).length}
 for(let i=0;i<trials;i++){
  // Alternate order to reduce systematic cache/order effects.
  let a,b;if(i%2===0){a=await run(baseline,"baseline",i);b=await run(challenger,"challenger",i)}
  else{b=await run(challenger,"challenger",i);a=await run(baseline,"baseline",i)}
  sameReport&&=JSON.stringify(a.report)===JSON.stringify(b.report);
  assert(sameReport);
  const {report:ar,...aa}=a;const {report:br,...bb}=b;
  samples.baseline.push(aa);samples.challenger.push(bb);
 }
 const median=xs=>{xs=xs.map(x=>x.ms).sort((a,b)=>a-b);return Number(((xs[4]+xs[5])/2).toFixed(2))};
 console.log(JSON.stringify({schema:1,task:"Replay four transitions over one archived selected role cohort",trials,scope:"transition commands only, including file write; process startup and local reads; no agents, no checker, no model cost; warm filesystem; not fresh submissions",baseline:{...samples.baseline[0],median_ms:median(samples.baseline),samples:samples.baseline},challenger:{...samples.challenger[0],median_ms:median(samples.challenger),samples:samples.challenger},same_final_digest:expected,identical_report:sameReport,checker_invocations:0,model_calls:0},null,2))
}finally{await rm(temp,{recursive:true,force:true})}
