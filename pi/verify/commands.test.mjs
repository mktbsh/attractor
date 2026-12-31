import { test } from "node:test";
import assert from "node:assert/strict";
import { mkdtemp, readFile, writeFile, rm, mkdir, symlink, stat } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { parse, execute, runCommand } from "../commands.mjs";

const id="a".repeat(64);
test("parser is an allowlist, not shell or general CLI forwarding",()=>{
  assert.equal(parse("").name,"help");
  assert.equal(parse("status").name,"status");
  const p=parse(`view --store 'directory with space' --id ${id} --role navigator --out "new file.json"`);
  assert.equal(p.options.get("store"),"directory with space");
  assert.equal(p.options.get("out"),"new file.json");
  for(const x of [
    "provider --allow-provider true","evidence-export --store a --id "+id+" --out file", "evidence-restore --pack f --id "+id+" --out d","worker-grant --allow true","worker-batch-seal --input x","worker-batch-run --allow true","worker-builder-grant --allow true","worker-builder-run --allow true","worker-builder-export --out x","worker-builder-verify --repo x","worker-run --allow true","worker-export --out x","worker-draft --store a --id "+id,"worker-draft --store a --id "+id+" --out x --allow true","artifact-observe --allow-evaluator true","artifact-inspect --store a --id "+id+" --allow-evaluator true","run --allow-evaluator true","approve-memory --allow true","fork --out x",
    "help extra","status --evil x","verify --store a --store b --id "+id,
    "verify --store a --id deadbeef","verify --store --allow-evaluator --id "+id,
    "new --store a --input a --allow true","verify --store \"not closed",
    "view --store a --role outsider --id "+id+" --out x","\u0000",
    "view --store a --role navigator --id "+id,"replay --store a --id "+id+" --out ''",
  ])assert.throws(()=>parse(x),undefined,x);
});
test("no shell, no secret env, output bound and deadline on actual child",async()=>{
  const e={PATH:process.env.PATH,HOME:tmpdir(),ATTRACTOR_BINARY:"not forwarded",OPENAI_API_KEY:"dummy",NODE_OPTIONS:"--not-real-option",PI_CODING_AGENT_DIR:"private",GIT_DIR:"should not inherit"};
  const code="process.stdout.write(JSON.stringify({argv:process.argv.slice(1),env:process.env}))";
  const literal="; $(touch should-not-exist)";
  const stdout=await execute(process.execPath,["-e",code,literal],tmpdir(),e);
  const r=JSON.parse(stdout);
  assert.deepEqual(r.argv,[literal]);
  assert(!("OPENAI_API_KEY" in r.env));
  assert(!("NODE_OPTIONS" in r.env));
  assert(!("PI_CODING_AGENT_DIR" in r.env));
  assert(!("GIT_DIR" in r.env));
  assert(!("ATTRACTOR_BINARY" in r.env));
  await assert.rejects(execute(process.execPath,["-e","setInterval(()=>{},1000)"],tmpdir(),e,100),/timed out/);
  await assert.rejects(execute(process.execPath,["-e","process.stdout.write('x'.repeat(1048577))"],tmpdir(),e),/exceeded/);
  await assert.rejects(execute(process.execPath,["-e","console.error('PRIVATE_SECRET');process.exit(1)"],tmpdir(),e),error=>error.message.includes("exited 1")&&!error.message.includes("PRIVATE_SECRET"));
});
test("paths, write exclusivity, private output and trusted binary",async()=>{
 const d=await mkdtemp(join(tmpdir(),"attractor-pi-test-"));
 try{
  const bin=process.execPath;
  const e={ATTRACTOR_BINARY:bin};
  let calls=[];
  const executor=async(binary,args,cwd,env)=>{calls.push({binary,args,cwd,env});return Buffer.from(JSON.stringify({view:id,secret:"PRIVATE_RAW_CONTENT"}));};
  const command="view --store records --id "+id+" --role navigator --out 'my view.json'";
  const message=await runCommand(command,{cwd:d,env:e,executor});
  assert(message.includes("Saved selected"));assert(!message.includes("PRIVATE_RAW_CONTENT"));
  const out=join(d,"my view.json");assert.equal((await stat(out)).mode&0o777,0o600);
  assert.equal(JSON.parse(await readFile(out,"utf8")).secret,"PRIVATE_RAW_CONTENT");
  assert.deepEqual(calls[0].args,["role","view","-store",join(d,"records"),"-id",id,"-role","navigator"]);
  await assert.rejects(runCommand(command,{cwd:d,env:e,executor}),/already exists/);
  assert.equal(calls.length,1);
  await symlink(out,join(d,"linked.json"));
  await assert.rejects(runCommand("new --store records --input linked.json",{cwd:d,env:e,executor}),/bounded regular/);
  const bad=join(d,"store-file");await writeFile(bad,"not directory");
  await assert.rejects(runCommand("verify --store store-file --id "+id,{cwd:d,env:e,executor}),/real directory/);
  await assert.rejects(runCommand("status",{cwd:d,env:{ATTRACTOR_BINARY:"attractor"},executor}),/absolute path/);
  const status=await runCommand("status",{cwd:d,env:e,executor:async()=>Buffer.from("attractor\nrole seal|open|view|draft|observation|submit|close|advance|progress|inspect")});
  assert.match(status,/Role Protocol available/);
  const summary=await runCommand("inspect --store records --id "+id,{cwd:d,env:e,executor});
  assert(!summary.includes("PRIVATE_RAW_CONTENT"));
  await assert.rejects(runCommand("inspect --store records --id "+id,{cwd:d,env:e,executor:async()=>Buffer.from("bad json")}),/invalid JSON/);
  await assert.rejects(runCommand("inspect --store records --id "+id,{cwd:d,env:e,executor:async()=>Buffer.from("[1]")}),/JSON object/);
 }finally{await rm(d,{recursive:true,force:true})}
});
