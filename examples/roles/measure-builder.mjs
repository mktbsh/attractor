// Deterministic source/worker fixture comparison using actual Git and CLI.
// No model, evaluator, or submitted role. The source is a synthetic Git repo.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { mkdtemp, mkdir, writeFile, readFile, readdir, cp, rm, stat } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { performance } from "node:perf_hooks";
const [baseline,challenger,retained]=process.argv.slice(2).map(p=>resolve(p));
const root=await mkdtemp(join(tmpdir(),"attractor-builder-measure-"));
const sha=b=>createHash("sha256").update(b).digest("hex");
const env={PATH:process.env.PATH,HOME:root,GIT_CONFIG_NOSYSTEM:"1",GIT_CONFIG_GLOBAL:"/dev/null",GIT_AUTHOR_NAME:"Attractor",GIT_AUTHOR_EMAIL:"attractor@example.invalid",GIT_COMMITTER_NAME:"Attractor",GIT_COMMITTER_EMAIL:"attractor@example.invalid",GIT_AUTHOR_DATE:"2000-01-01T00:00:00Z",GIT_COMMITTER_DATE:"2000-01-01T00:00:00Z"};
const args={encoding:"utf8",timeout:30_000,maxBuffer:1<<20,env};
const git=(repo,...argv)=>execFileSync("/usr/bin/git",["-C",repo,"-c","core.hooksPath=/dev/null",...argv],args).trim();
const call=(cli,...argv)=>JSON.parse(execFileSync(cli,argv,args));
try{
  const source=join(root,"source");await mkdir(source);
  git(source,"init","-q","--template=");
  await writeFile(join(source,"data"),"old history\n");
  git(source,"add","data");git(source,"commit","-qm","previous");
  const prior=git(source,"rev-parse","HEAD");
  await writeFile(join(source,"data"),"approved\n");await writeFile(join(source,"other"),"unchanged\n");
  git(source,"add","data","other");git(source,"commit","-qm","base");
  const base=git(source,"rev-parse","HEAD"),tree=git(source,"rev-parse","HEAD^{tree}");
  git(source,"checkout","-qb","first");await writeFile(join(source,"first"),"first");git(source,"add","first");git(source,"commit","-qm","first");
  const first=git(source,"rev-parse","HEAD");
  git(source,"checkout","-q","--detach",base);await writeFile(join(source,"second"),"second");git(source,"add","second");git(source,"commit","-qm","second");
  const second=git(source,"rev-parse","HEAD");
  git(source,"checkout","-q","--detach",base);
  // A public tiny Git fixture with unrelated history that must not reach
  // the worker, source config, and dirty working tree.
  git(source,"config","fixture.private","dummy-private-config");
  git(source,"remote","add","origin","https://example.invalid/private");
  await writeFile(join(source,"data"),"uncommitted source\n");
  const store=join(root,"records");
  const contract={schema:1,task:"Synthetic Builder artifact",base,oracle:{checker_sha256:"a".repeat(64),environment_sha256:"b".repeat(64),mode:"trusted-local"},budget:{timeout_seconds:5,max_executions:8},checks:[{id:"one",required:true,expected:true,description:"fixture only"}],worlds:[{id:"first",strategy:"first",baseline:first},{id:"second",strategy:"second",baseline:second}],hypothesis:{id:"fixture",variable:"data",outcome_check:"one",from:"c".repeat(64),to:"d".repeat(64),control_path:"data",sham_path:"label",claim:"deterministic fixture",refutation:"different output"}};
  const config=join(root,"contract.json");await writeFile(config,JSON.stringify(contract));
  const exp=call(baseline,"experiment","seal","-repo",source,"-store",store,"-contract",config).contract;
  const roles=["navigator","theorist","foresight","builder","verifier","adversary"];
  const p={schema:1,task:"Synthetic Builder artifact",scope:"contract:"+exp,base,experiment:exp,knowledge:[],assignments:roles.map(role=>({role,principal:"fixture-"+role,context:"context-"+role,budget:{calls:1,tokens:100,seconds:30}}))};
  const planPath=join(root,"role.json");await writeFile(planPath,JSON.stringify(p));
  const roleCall=(bin,command,...argv)=>call(bin,"role",command,"-store",store,...argv);
  const plan=roleCall(baseline,"seal","-repo",source,"-input",planPath).plan;
  let open=roleCall(baseline,"open","-id",plan).open;
  const empty=join(root,"empty.json");await writeFile(empty,JSON.stringify({submissions:[]}));
  for(let i=0;i<2;i++)open=roleCall(baseline,"advance","-id",open,"-input",empty).open;
  const view=roleCall(baseline,"view","-id",open,"-role","builder");
  const initial=(await readdir(store)).sort();
  // Both paths use same intended output. Manual route creates a detached
  // candidate in a separate disposable fixture clone. Pinned route creates
  // one with a new private repo and controller-owned output tree.
  const manual=join(root,"manual");
  execFileSync("/usr/bin/git",["clone","-q","--no-local",source,manual],args);
  git(manual,"checkout","-q","--detach",base);
  const started=performance.now();
  await writeFile(join(manual,"data"),"candidate\n");
  git(manual,"add","data");
  const manualTree=git(manual,"write-tree");
  git(manual,"commit","-qm","Attractor candidate (unreviewed)");
  const manualCommit=git(manual,"rev-parse","HEAD");
  const manualMs=performance.now()-started;
  const worker=join(root,"worker");
  const script="#!/bin/sh\nset -eu\ntest \"$(cat data)\" = approved\ntest \"$(git rev-list --count HEAD)\" = 1\n! git cat-file -e "+base+" 2>/dev/null\n! git cat-file -e "+prior+" 2>/dev/null\ntest \"$(git rev-parse HEAD^{tree})\" = "+tree+"\ntest -z \"$(git remote)\"\n! git config --get fixture.private\nprintf 'candidate\\n' > data\nprintf 'private synthetic diagnostic'\n";
  await writeFile(worker,script,{mode:0o700});
  const paths=join(root,"paths.json");await writeFile(paths,JSON.stringify({paths:["data"]}));
  const t=performance.now();
  const grant=roleCall(challenger,"worker-builder-grant","-id",view.view,"-repo",source,"-input",paths,"-worker-sha256",sha(script),"-operator","public-fixture-operator","-timeout-seconds","5","-output-bytes","8192","-allow");
  const r=roleCall(challenger,"worker-builder-run","-id",grant.grant,"-repo",source,"-worker",worker,"-allow");
  const elapsed=performance.now()-t;
  assert.equal(r.status,"candidate-recorded");assert.equal(r.parent,base);assert.equal(r.candidate_tree,manualTree);
  assert.equal(r.assessment,"not-submitted");
  assert.equal(await readFile(join(source,"data"),"utf8"),"uncommitted source\n");assert.equal(git(source,"rev-parse","HEAD"),base);
  assert.equal((await readdir(store)).length,initial.length+2);
  const stored=await readFile(join(store,r.builder_receipt+".json"),"utf8");assert(!stored.includes("private synthetic diagnostic"));
  const inspect=roleCall(challenger,"worker-builder-inspect","-id",r.builder_receipt);assert.deepEqual(inspect,r);
  const bundle=join(root,"candidate.bundle");
  roleCall(challenger,"worker-builder-export","-id",r.builder_receipt,"-out",bundle);
  assert.equal((await stat(bundle)).mode&0o777,0o600);
  const destination=join(root,"import");
  execFileSync("/usr/bin/git",["clone","-q","--no-local",source,destination],args);
  git(destination,"bundle","verify",bundle);
  git(destination,"fetch",bundle,"refs/heads/attractor-candidate:refs/heads/review-candidate");
  const imported=roleCall(challenger,"worker-builder-verify","-id",r.builder_receipt,"-repo",destination);
  assert.equal(imported.git_verification,"verified-imported-candidate");
  assert.equal(git(destination,"rev-parse",r.candidate_commit+"^"),base);assert.equal(git(destination,"show",r.candidate_commit+":data"),"candidate");
  assert.equal(git(manual,"rev-parse",manualCommit+"^"),base);
  assert.equal(roleCall(challenger,"progress","-id",open).state,"open");
  if(retained){
    await mkdir(retained,{mode:0o700});
    for(const f of await readdir(store))await cp(join(store,f),join(retained,f),{force:false,errorOnExist:true});
    // A fixture bundle gives a reviewer the approved base objects. Do not
    // retain user source history or credentials; this is entirely synthetic.
    git(destination,"branch","fixture-base",base);
    git(destination,"bundle","create",join(retained,"fixture-base.bundle"),"refs/heads/fixture-base");
  }
  console.log(JSON.stringify({schema:1,scope:"one deterministic synthetic Builder fixture; no model, checker or role submission",base,base_tree:tree,view:view.view,manual:{commit:manualCommit,tree:manualTree,parent:base,artifact_provenance_receipts:0,wall_ms:Number(manualMs.toFixed(2))},controller:{commit:r.candidate_commit,tree:r.candidate_tree,parent:r.parent,grant:grant.grant,receipt:r.builder_receipt,bundle_bytes:r.bundle_bytes,bundle_sha256:r.bundle_sha256,artifact_provenance_receipts:1,grant_and_run_ms:Number(elapsed.toFixed(2))},identical_tree:true,source_unchanged:true,private_bundle:true,manual_import_verified:true,no_role_submission:true,raw_stdout_retained:false,model_calls:0,usage:r.usage},null,2));
}finally{await rm(root,{recursive:true,force:true})}
