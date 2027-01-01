import { spawn } from "node:child_process";
import { realpath, lstat, open } from "node:fs/promises";
import { isAbsolute, resolve } from "node:path";
import { createHash } from "node:crypto";

const MAX_OUTPUT = 1 << 20;
const MAX_UI = 3000;
const DEFAULT_TIMEOUT = 30_000;
const hex = /^[0-9a-f]{64}$/;
const validRole = new Set(["navigator","theorist","foresight","builder","verifier","adversary"]);
const commands = new Map([
  ["new", { core:["role","seal"], fields:["store","input"], repo:true }],
  ["open", { core:["role","open"], fields:["store","id"] }],
  ["view", { core:["role","view"], fields:["store","id","role","out"] }],
  ["draft", { core:["role","draft"], fields:["store","id","out"] }],
  ["observation", { core:["role","observation"], fields:["store","id","result","out"] }],
  ["artifact-inspect", { core:["role","artifact-inspect"], fields:["store","id"] }],
  ["submit", { core:["role","submit"], fields:["store","id","input"], repo:true }],
  ["close", { core:["role","close"], fields:["store","id","input"] }],
  ["advance", { core:["role","advance"], fields:["store","id","input"] }],
  ["progress", { core:["role","progress"], fields:["store","id"] }],
  ["worker-inspect", { core:["role","worker-inspect"], fields:["store","id"] }],
  ["worker-batch-inspect", { core:["role","worker-batch-inspect"], fields:["store","id"] }],
  ["worker-builder-inspect", { core:["role","worker-builder-inspect"], fields:["store","id"] }],
  ["worker-draft", { core:["role","worker-draft"], fields:["store","id","out"] }],
  ["inspect", { core:["role","inspect"], fields:["store","id"], optional:["out"] }],
  ["seal-experiment", { core:["experiment","seal"], fields:["store","input"], rename:{input:"contract"} }],
  ["verify", { core:["experiment","verify"], fields:["store","id"] }],
  ["replay", { core:["experiment","replay"], fields:["store","id"], optional:["out"] }],
  ["trajectory", { core:["trajectory","inspect"], fields:["store","id"], optional:["out"] }],
  ["concept", { core:["concept","resolve"], fields:["store","id"], optional:["out"] }],
  ["memory", { core:["memory","resolve"], fields:["store","id"], optional:["out"] }],
  ["propose-memory", { core:["memory","propose"], fields:["store","input"] }],
  ["capsule", { core:["capsule","inspect"], fields:["store","id"], optional:["out"] }],
  ["worldline-replay", { core:["replay"], fields:["receipt"], optional:["out"], repo:true }]
]);

export const help = [
  "Attractor: local explicit commands; no agent/evaluator launch or approval.",
  "/attractor <goal> (private everyday worksheet; prepares a Pi brief only)",
  "/attractor goal <literal goal> | /attractor daily",
  "/attractor auto [status|on|off|next ROUTE] (ordinary TUI prompts; manual worksheets stay separate)",
  "/attractor status",
  ...[...commands].map(([name,spec]) =>
    "/attractor "+name+" "+spec.fields.map(k=>`--${k} <${k}>`).join(" ")
      +(spec.optional?.length ? " "+spec.optional.map(k=>`[--${k} <${k}>]`).join(" ") : "")),
  "Paths may be double- or single-quoted. Set ATTRACTOR_BINARY to an absolute trusted installed binary.",
  "Evaluator execution, worldline fork, memory/concept approval, worker execution/export and model dispatch remain explicit terminal CLI operations. See README."
].join("\n");

// Only simple quoted tokens, no interpolation, escapes, substitutions, or
// option forwarding. Relative paths resolve against the Pi project cwd.
export function tokenize(text) {
  if (typeof text !== "string" || text.length > 16384 || /[\u0000-\u001f\u007f]/u.test(text)) {
    throw new Error("Invalid command text");
  }
  const tokens=[];
  let i=0;
  while(i<text.length){
    while(text[i]===" ")i++;
    if(i>=text.length)break;
    let token="";
    const quote=text[i]==="'" || text[i]==='"' ? text[i++] : "";
    if(quote){
      const end=text.indexOf(quote,i);
      if(end<0)throw new Error("Unclosed quote");
      token=text.slice(i,end);i=end+1;
      if(i<text.length && text[i]!==" ")throw new Error("Space required after quote");
    }else{
      let end=text.indexOf(" ",i);if(end<0)end=text.length;
      token=text.slice(i,end);i=end;
      if(/['"]/u.test(token))throw new Error("Quote a complete token");
    }
    if(!token || tokens.length>=32)throw new Error("Invalid token count or empty value");
    tokens.push(token);
  }
  return tokens;
}

export function everydayInput(text) {
  if(typeof text!=="string" || text.length>16384 || /[\p{Cc}\p{Cf}\p{Zl}\p{Zp}]/u.test(text))throw Error("Invalid command text");
  const value=text.trim();
  const word=value.split(" ",1)[0];
  if(word==="daily")return {args:tokenize(value).slice(1)};
  if(word==="goal")return {goal:value.slice(4).trim()};
  // Never absorb a misspelled flagged command as a development request.
  // Legacy operators retain their exact grammar; "goal" escapes collisions.
  if(!value||value.startsWith("'")||value.startsWith('"')||word==="help"||word==="status"||commands.has(word)||/(^| )-[a-z-]/iu.test(value))return null;
  return {goal:value};
}
export function parse(text) {
  const [name="help",...rest]=tokenize(text);
  if(name==="help"||name==="status"){
    if(rest.length)throw new Error("Unexpected arguments");
    return {name,options:new Map()};
  }
  const spec=commands.get(name);
  if(!spec)throw new Error("Unknown Attractor command; use /attractor help");
  const options=new Map();
  for(let i=0;i<rest.length;i+=2){
    const flag=rest[i], value=rest[i+1], key=flag.slice(2);
    if(!flag.startsWith("--")||value===undefined||value.startsWith("--")
       ||!spec.fields.concat(spec.optional??[]).includes(key)||options.has(key)){
      throw new Error("Unexpected, duplicate or missing option");
    }
    options.set(key,value);
  }
  for(const k of spec.fields)if(!options.has(k))throw new Error(`Missing --${k}`);
  for(const k of ["id","result"])if(options.has(k)&&!hex.test(options.get(k)))throw new Error(`--${k} needs lowercase SHA-256`);
  if(options.has("role")&&!validRole.has(options.get("role")))throw new Error("Unknown role");
  return {name,spec,options};
}

function childEnv(source) {
  // No provider credentials, shell startup, NODE_OPTIONS, Git overrides,
  // or Pi chat/session variables. PATH/HOME are needed by the trusted core
  // and its fixed Git plumbing; this is not an OS sandbox.
  return Object.fromEntries(["PATH","HOME","TMPDIR","SystemRoot"].filter(k=>typeof source[k]==="string").map(k=>[k,source[k]]));
}

async function binaryPath(env) {
  const bin=env.ATTRACTOR_BINARY;
  if(!bin||!isAbsolute(bin))throw new Error("Set ATTRACTOR_BINARY to an absolute path to a trusted Attractor CLI (see README).");
  let real,st;
  try {
    real=await realpath(bin);
    st=await lstat(real);
  } catch {
    throw new Error("Cannot access the configured Attractor binary; check ATTRACTOR_BINARY.");
  }
  if(!st.isFile())throw new Error("Attractor binary must be a regular file");
  return real;
}
async function regularInput(path) {
  const st=await lstat(path);
  if(!st.isFile()||st.size>MAX_OUTPUT)throw new Error("Input must be a bounded regular file (no symlink or FIFO)");
}
async function storePath(path) {
  try {
    const st=await lstat(path);
    if(!st.isDirectory())throw new Error("Store must be a real directory");
  } catch(e) {
    if(e?.code!=="ENOENT")throw e;
  }
  // Core creates missing stores only on explicit write commands.
}
async function writeNewFile(path, buffer) {
  let f;
  try {
    f=await open(path,"wx",0o600);
    await f.writeFile(buffer);
    await f.sync();
  } finally {
    await f?.close();
  }
}

export function execute(binary,args,cwd,env,timeout=DEFAULT_TIMEOUT) {
  return new Promise((resolvePromise,reject)=>{
    const child=spawn(binary,args,{cwd,env:childEnv(env),shell:false,stdio:["ignore","pipe","pipe"],windowsHide:true});
    let chunks=[], total=0, failed, timer, settled=false;
    const stop=(reason)=>{
      failed??=reason;
      child.kill("SIGKILL");
      // A trusted child might have inherited pipes open in another process.
      // Close our read ends and settle without waiting for pipe EOF.
      child.stdout.destroy();child.stderr.destroy();
      clearTimeout(timer);
      if(!settled){settled=true;reject(new Error(failed));}
    };
    const collect=(isStdout)=>(buf)=>{
      if(failed)return;
      total+=buf.length;
      if(total>MAX_OUTPUT){stop("Attractor output exceeded 1 MiB");return;}
      // stderr can include untrusted path names; do not put it in UI.
      if(isStdout)chunks.push(buf);
    };
    child.stdout.on("data",collect(true));child.stderr.on("data",collect(false));
    child.on("error",()=>{failed??="Failed to launch trusted Attractor binary";});
    child.on("close",(code,signal)=>{
      clearTimeout(timer);
      if(settled)return;
      settled=true;
      if(failed||code!==0)reject(new Error(failed??`Attractor exited ${code??signal}; use terminal CLI for diagnostics.`));
      else resolvePromise(Buffer.concat(chunks));
    });
    timer=setTimeout(()=>stop("Attractor command timed out"),timeout);
  });
}

function safeUI(value) {
  return String(value).replace(/[\u0000-\u001f\u007f-\u009f]/gu," ").slice(0,MAX_UI);
}

export async function inspectDailyArtifact(cwd,store,id) {
  const env=process.env, bin=await binaryPath(env), dir=resolve(cwd,store);
  await storePath(dir);
  if(!hex.test(id))throw Error("Invalid result digest");
  const out=await execute(bin,["role","artifact-inspect","-store",dir,"-id",id],cwd,env);
  return JSON.parse(out.toString("utf8"));
}

export async function runCommand(text,{cwd,env=process.env,executor=execute}={}) {
  const {name,spec,options}=parse(text);
  if(name==="help")return help;
  if(typeof cwd!=="string"||!isAbsolute(cwd))throw new Error("An absolute Pi working directory is required");
  const binary=await binaryPath(env);
  if(name==="status"){
    const stdout=await executor(binary,["help"],cwd,env);
    const output=stdout.toString("utf8");
    if(!output.includes("attractor")||!output.includes("role seal|open|view|draft|observation|submit|close|advance|progress|inspect"))throw new Error("Installed CLI lacks the required Role Protocol API (build the matching core revision).");
    return "Attractor CLI reachable; Role Protocol available. No evaluator or model was invoked.";
  }
  const args=[...spec.core];
  if(spec.repo)args.push("-repo",cwd);
  const resultPath=options.has("out")?resolve(cwd,options.get("out")):null;
  // Reject existing outputs before the core operation; wx rechecks atomic
  // exclusivity on the actual write. Destination is operator-selected.
  if(resultPath){
    try{await lstat(resultPath);throw new Error("Output already exists; choose a new file");}
    catch(e){if(e?.code!=="ENOENT")throw e;}
  }
  for(const [key,val] of options){
    if(key==="out")continue;
    const pathField=key==="store"||key==="input"||key==="receipt";
    const value=pathField?resolve(cwd,val):val;
    if(key==="input"||key==="receipt")await regularInput(value);
    if(key==="store")await storePath(value);
    args.push("-"+(spec.rename?.[key]??key),value);
  }
  if(name==="observation")args.push("-role","verifier");
  const stdout=await executor(binary,args,cwd,env);
  let data;
  try{data=JSON.parse(stdout.toString("utf8"));}
  catch{throw new Error("Attractor returned invalid JSON; inspect via terminal CLI");}
  if(!data||typeof data!=="object"||Array.isArray(data))throw new Error("Attractor expected a JSON object");
  if(resultPath){
    await writeNewFile(resultPath,stdout);
    const detail=name==="draft"||name==="worker-draft"?" Draft is unsubmitable: explicitly fill state, reads and actual role fields before submit.": "";
    const observationID=name==="observation"&&typeof data.result==="string"&&hex.test(data.result)?` Result digest: ${data.result}.`:"";
    const viewID=(name==="view"||name==="worker-draft")&&typeof data.view==="string"&&hex.test(data.view)?` View digest: ${data.view}.`:"";
    return `Saved selected Attractor output to ${safeUI(resultPath)} (SHA-256 ${createHash("sha256").update(stdout).digest("hex")}). Review before sharing; it is private evidence.${observationID}${viewID}${name==="worker-draft"?` Worker receipt: ${options.get("id")}.`:""}${detail}`;
  }
  // Compact, typed summaries only. Do not put raw role claims, model
  // text, memory contents or observation facts into the UI transcript.
  const summary=summarize(name,data,options);
  return `Attractor ${name}: ${JSON.stringify(summary)}. Recorded or inspected evidence, not automatic acceptance.`;
}

function summarize(name,data,options) {
  const out={};
  if(options.has("id"))out.selected=options.get("id");
  const digestFields=["plan","open","submission","close","contract","result","receipt","proposal","capsule","grant","view","batch_plan","batch_attempt","batch_result","builder_receipt","bundle_sha256","manifest_sha256","output_sha256","stdout_sha256","worker_sha256","brief_sha256","prior"];
  for(const k of digestFields) if(typeof data[k]==="string"&&hex.test(data[k]))out[k]=data[k];
  if(typeof data.id==="string"&&/^[a-z][a-z0-9-]{0,63}$/.test(data.id))out.id=data.id;
  if(typeof data.scope==="string"&&/^contract:[a-f0-9]{64}$/.test(data.scope))out.scope=data.scope;
  for(const k of ["version","nodes","executions","changed_observations","output_bytes","stdout_bytes","stderr_bytes","stage","closed_stages","next_stage","parallelism","timeout_seconds","completed","unknown","not_run","bundle_bytes","changed_files"]){
    if(Number.isSafeInteger(data[k])&&data[k]>=0)out[k]=data[k];
  }
  for(const k of ["roles","next_roles"])if(Array.isArray(data[k])&&data[k].every(r=>validRole.has(r))&&data[k].length<=6)out[k]=data[k];
  const enums={
    state:["ready-to-open","open","closed","complete","sealed","attempt-only"],
    decision:["stage-closed","eligible-for-human-review","inconclusive","blocked-by-observed-or-reported-failure"],
    integrity:["verified-saved-claims"],separation:["procedural-unverified"],
    status:["completed","unknown","candidate-recorded"],reason:["deadline-or-cancel","output-limit","process-error","setup-error"],isolation:["none-trusted-local","none-trusted-local-artifact"],
    convergence:["converged-at-terminal","converged-earlier","no-observed-convergence"]
  };
  for(const [k,allowed] of Object.entries(enums))if(allowed.includes(data[k]))out[k]=data[k];
  if(data.assessment==="not-submitted")out.assessment="not-submitted";
  if(["submitted","unavailable","contaminated","missing"].includes(data.assessment?.state))out.assessment=data.assessment.state;
  if(["within-declared-limit","over-budget","unknown"].includes(data.assessment?.budget))out.budget=data.assessment.budget;
  if(["supported","refuted","inconclusive"].includes(data.hypothesis_verdict?.status))out.hypothesis=data.hypothesis_verdict.status;
  if(name==="worldline-replay"&&Array.isArray(data.lines)){
    out.worldlines=data.lines.length;
    out.eligible=data.lines.filter(x=>x?.assessment==="eligible-for-human-review").length;
    out.failed=data.lines.filter(x=>x?.assessment==="failed").length;
    out.unknown=out.worldlines-out.eligible-out.failed;
  }
  if(name==="worldline-replay"){
    if(Array.isArray(data.attractor_candidates))out.attractor_candidates=data.attractor_candidates.length;
    if(Array.isArray(data.comparisons))out.comparisons=data.comparisons.length;
  }
  if(name==="artifact-inspect"){
    for(const k of ["request","builder_close","builder_submission"])if(typeof data[k]==="string"&&hex.test(data[k]))out[k]=data[k];
    for(const k of ["commit","tree"])if(typeof data[k]==="string"&&/^(?:[a-f0-9]{40}|[a-f0-9]{64})$/.test(data[k]))out[k]=data[k];
    if(["pass","fail","unknown"].includes(data.judgment))out.judgment=data.judgment;
    if(data.scope==="single-artifact")out.scope=data.scope;
    if(data.knowledge_relation==="bound-selected-review-stage")out.knowledge_relation=data.knowledge_relation;
  }
  if(name==="worker-builder-inspect"){
    for(const k of ["base","base_tree","candidate_commit","candidate_tree","parent"])if(typeof data[k]==="string"&&/^(?:[a-f0-9]{40}|[a-f0-9]{64})$/.test(data[k]))out[k]=data[k];
    if(["worker-process-error","worker-deadline-or-cancel","worker-output-limit","worker-setup-error","invalid-artifact","artifact-limit","artifact-limit-or-export-error","artifact-setup-error"].includes(data.reason))out.reason=data.reason;
    if(["completed","unknown"].includes(data.process_status))out.process_status=data.process_status;
    if(data.git_verification==="controller-created-saved-claim")out.git_verification=data.git_verification;
  }
  if(name==="worker-batch-inspect"){
    if(Array.isArray(data.grants)&&data.grants.length===2&&data.grants.every(g=>typeof g==="string"&&hex.test(g)))out.grants=data.grants;
    if(Array.isArray(data.rows)&&data.rows.length===2){
      const safe=data.rows.map(row=>{
        if(!row||!["theorist","foresight"].includes(row.role)||!hex.test(row.grant)||!["completed","unknown","not-run"].includes(row.status)||!(row.receipt===""||hex.test(row.receipt)))return null;
        return {role:row.role,grant:row.grant,receipt:row.receipt,status:row.status,...(["deadline-or-cancel","output-limit","process-error","setup-error"].includes(row.reason)?{reason:row.reason}:{})};
      });
      if(safe.every(Boolean))out.rows=safe;
    }
  }
  if(name==="trajectory"&&Array.isArray(data.tracks))out.tracks=data.tracks.length;
  if(name==="replay"&&Array.isArray(data.trials))out.trials=data.trials.length;
  if(name==="inspect"&&Array.isArray(data.stages))out.stages=data.stages.length;
  return out;
}
