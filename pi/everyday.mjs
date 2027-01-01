// A local operator's worksheet, not an experiment plan, grant or evidence.
import { constants } from "node:fs";
import { lstat, open, realpath, unlink } from "node:fs/promises";
import { resolve, join } from "node:path";
import { randomUUID } from "node:crypto";

export const recipes = {
  fix: ["Reproduce the reported failure through the user's entry point.", "Make the smallest causal fix.", "Repeat the reproduction and a nearby regression case."],
  feature: ["Define one observable acceptance case and one boundary case.", "Implement the smallest usable path.", "Exercise the real entry point against both cases."],
  perf: ["Record a baseline with fixed inputs and quality checks.", "Change one suspected bottleneck.", "Repeat matched runs; report variability and unchanged output."],
  review: ["Read the proposed diff and its intended contract; do not edit.", "Check a concrete failure case independently.", "Report substantiated findings with reproduction, or state what was not checked."],
  investigate: ["Frame a question that an observation can settle.", "Investigate without modifying the project.", "Separate observed facts, hypotheses, and remaining unknowns."],
};
const rules = [
  ["review", /レビュー|コードを査読|\b(review|audit)\b/iu],
  ["perf", /高速化|遅[いく]|パフォーマンス|\b(performance|slow|speed up|optimi[sz]e|latency)\b/iu],
  ["fix", /修正|直し|直す|不具合|バグ|失敗|\b(fix|bug|broken|fails?|failing|regression)\b/iu],
  ["feature", /追加|実装|作って|対応して|\b(add|implement|build|support|introduce)\b/iu],
];
const markers = { go: ["go.mod", "go test ./..."], make: ["Makefile", "inspect Makefile for a verification target"], mise: ["mise.toml", "inspect mise.toml for a verification task"], npm: ["package.json", "inspect the package manager and test script"] };
const budgets = ["light", "standard", "deep"];
const clean = s => typeof s === "string" && s.trim() === s && s.length > 0 && s.length <= 1000 && !/[\p{Cc}\p{Cf}\p{Zl}\p{Zp}]/u.test(s);
const enumKey = (set, key) => typeof key === "string" && Object.hasOwn(set, key);
const id = /^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/;
const sha = /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/;
const hash = /^[a-f0-9]{64}$/;
const limits = { light: "One focused path; no speculative alternatives.", standard: "One implementation and separate verification when warranted.", deep: "Compare justified alternatives before recommending one." };
const invalid = () => { throw Error("Invalid everyday arguments; see /attractor help."); };
export function classify(goal) { return rules.find(([,re]) => re.test(goal))?.[0] ?? "investigate"; }
async function discover(cwd) {
  const found=[];
  for (const [name,[file]] of Object.entries(markers)) {
    try { if ((await lstat(join(cwd,file))).isFile()) found.push(name); }
    catch(e) { if (e.code !== "ENOENT") throw e; }
  }
  return found; // only fixed root marker names, never file contents or executable commands
}
const checkpointBytes = 8192;
const baseFields = ["schema","id","cwd","goal","recipe","budget","check","note"];
function valid(v) {
  return v && typeof v === "object" && Object.keys(v).length === baseFields.length && baseFields.every(k=>Object.hasOwn(v,k)) &&
    v.schema===1 && typeof v.id === "string" && id.test(v.id) && typeof v.cwd==="string" && clean(v.goal) && enumKey(recipes,v.recipe) &&
    (v.note===null||clean(v.note)) && budgets.includes(v.budget) && (v.check===null || enumKey(markers,v.check));
}
async function saveNew(path, data) {
  const body=Buffer.from(JSON.stringify(data)+"\n","utf8");
  if(body.length>checkpointBytes)throw Error("Checkpoint is too large; shorten the note (or use a shorter goal or project path).");
  const file=await open(path,"wx",0o600);
  try { await file.writeFile(body); await file.sync(); }
  catch(e) { await file.close(); await unlink(path); throw e; }
  await file.close();
}
async function restore(path,cwd) {
  const f=await open(path,constants.O_NOFOLLOW|constants.O_NONBLOCK|constants.O_RDONLY);
  try {
    const st=await f.stat();
    if (!st.isFile() || st.size>checkpointBytes || (st.mode&0o077)!==0) throw Error("Checkpoint must be a private bounded regular file.");
    const b=Buffer.alloc(checkpointBytes+1); let n=0;
    while (n<b.length) {const r=await f.read(b,n,b.length-n,null);if(!r.bytesRead)break;n+=r.bytesRead;}
    if(n>checkpointBytes) throw Error("Oversized checkpoint.");
    let v;
    try { v=JSON.parse(b.toString("utf8",0,n)); } catch { throw Error("Invalid checkpoint JSON."); }
    if(!valid(v)||v.cwd!==cwd)throw Error("Invalid checkpoint or different project.");
    return v;
  } finally { await f.close(); }
}
function promptFor(v, model, found, kind, evidence) {
  const plan=recipes[v.recipe].map((line,i)=>(i+1)+". "+line).join("\n");
  const check=found.includes(v.check)?markers[v.check][1]:"No selected available check. Identify and review one before claiming success.";
  const prefix=["Attractor everyday | "+v.recipe, "Goal: "+v.goal, "Effort preference: "+v.budget+". "+limits[v.budget], "Current Pi model (not a pin): "+model, "Verification lead (not executed): "+check];
  if(v.note)prefix.push("Operator checkpoint (unverified): "+v.note);
  if(kind==="work")return [...prefix,plan,"Respect project approvals. Do not spawn helpers, spend extra budget, publish a PR, merge, or adopt memory merely because this brief mentions them.","Report the exact check, result and limits. If the check cannot run, mark it unknown."].join("\n");
  const proof=evidence?("Operator-selected prior artifact result "+evidence.result+" for commit "+evidence.commit+": "+evidence.judgment+". This checks saved claims, not fresh execution or coverage of this goal."):"No independently checked artifact result selected. Verification unknown.";
  return [...prefix,proof,kind==="pr"?"Draft a PR description only: scope, diff, exact test evidence, known gaps and reviewer decisions. Do not publish or merge.":"Draft one scoped learning hypothesis, supporting observation, counterexample and fresh holdout check. Do not store or adopt it as memory."].join("\n");
}
function notice(v, found) {
  return "Everyday: "+v.recipe+" | effort: "+v.budget+" (preference, not a limit) | leads: "+(found.join(", ")||"none")+" | selected: "+(v.check||"none")+
    ". /attractor daily for controls. No model or check launched.";
}
// Pi 1.12.0 RPC cannot observe the client's composer: getEditorText()
// always returns "". Never send a destructive set_editor_text in that mode.
function handoff(ctx,body,message) {
  if(ctx.mode==="rpc")return message+" Review and copy the draft below into a new message yourself; the composer is unchanged.\n\n"+body;
  if(ctx.mode!=="tui")throw Error("Cannot safely prepare a brief in this Pi mode.");
  if(ctx.ui.getEditorText())throw Error("Editor is not empty; preserve your draft and retry.");
  ctx.ui.setEditorText(body);
  return message+" Review the draft in your editor, then send as an ordinary Pi message if desired.";
}
const usage="Daily: route fix|feature|perf|review|investigate · budget light|standard|deep · check go|make|mise|npm|none · brief · note TEXT · observe --store STORE --id RESULT --commit SHA · pr · lesson · pause NEW_PRIVATE_FILE · resume FILE · discard. Use Pi /model to choose the actual model. Begin with /attractor <goal>, or /attractor goal <literal goal>.";
export function createDesk({inspect}) {
  let ticket, observation, session;
  return async function handle(input,ctx) {
    if(!ctx.isIdle()||ctx.hasPendingMessages())throw Error("Wait for Pi to become idle before editing a work brief.");
    const cwd=await realpath(ctx.cwd);
    const key=JSON.stringify([ctx.sessionManager.getSessionId(),cwd]);
    if(key!==session){session=key;ticket=null;observation=null;}
    const found=await discover(cwd);
    const model=[ctx.model?.provider,ctx.model?.id].filter(s=>typeof s==="string"&&/^[a-zA-Z0-9._:/-]{1,160}$/.test(s)).join("/")||"unknown";
    if(input.goal!==undefined) {
      if(ticket)throw Error("A task is active: pause or discard it before starting another.");
      if(!clean(input.goal))invalid();
      const v={schema:1,id:randomUUID(),cwd,goal:input.goal,recipe:classify(input.goal),budget:"light",check:null,note:null};
      const message=handoff(ctx,promptFor(v,model,found,"work"),notice(v,found));ticket=v;
      return message;
    }
    const a=input.args, [op,val]=a;
    if(a.length===0)return (ticket?"Active: "+ticket.recipe+"; selected lead: "+(ticket.check||"none")+"; effort: "+ticket.budget+". ":"No active task. ")+usage;
    if(op==="resume"&&a.length===2) {
      if(ticket)throw Error("A task is active: pause or discard it first.");
      const v=await restore(resolve(cwd,val),cwd);
      const message=handoff(ctx,promptFor(v,model,found,"work"),"Resumed worksheet only; reselect evidence. "+notice(v,found));ticket=v;observation=null;
      return message;
    }
    if(!ticket)throw Error("No active task. Start /attractor <goal> or daily resume FILE.");
    if(op==="discard"&&a.length===1) {ticket=null;observation=null;return "Cleared active worksheet; no files or evidence were deleted.";}
    if(op==="pause"&&a.length===2) {await saveNew(resolve(cwd,val),ticket);ticket=null;observation=null;return "Saved a private worksheet (not evidence). Resume this file in the same project.";}
    if(op==="note"&&a.length===2&&clean(val)){ticket.note=val;observation=null;return "Recorded operator note, not verification. Pause to retain it across sessions."; }
    if(op==="observe") observation=null;
    if(op==="observe"&&a.length===7&&a[1]==="--store"&&a[3]==="--id"&&a[5]==="--commit"&&hash.test(a[4])&&sha.test(a[6])){
      const x=await inspect(cwd,a[2],a[4]);
      if(x.result!==a[4]||x.commit!==a[6]||x.scope!=="single-artifact"||x.integrity!=="verified-saved-claims"||!["pass","fail","unknown"].includes(x.judgment))throw Error("Result does not match selected artifact and commit.");
      observation={result:x.result,commit:x.commit,judgment:x.judgment};
      return "Prior exact artifact ("+x.commit+"): "+x.judgment+". Saved observation only; no new check or approval.";
    }
    if(["brief","pr","lesson"].includes(op)&&a.length===1){
      return handoff(ctx,promptFor(ticket,model,found,op==="brief"?"work":op,observation),"Prepared "+op+" draft, not sent. No execution, publication, merge or memory update.");
    }
    if(a.length===2){
      if(op==="route"&&enumKey(recipes,val))ticket.recipe=val;
      else if(op==="budget"&&budgets.includes(val))ticket.budget=val;
      else if(op==="check"&&(val==="none"||found.includes(val)))ticket.check=val==="none"?null:val;
      else invalid();
      observation=null;
      return "Updated local worksheet. Run /attractor daily brief to prepare its new draft. No execution.";
    }
    invalid();
  };
}
