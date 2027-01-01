import assert from "node:assert/strict";
import {test} from "node:test";
import {autoRoute,registerAuto} from "../extension.mjs";
function host(preset){
  const hooks={},badge=[];
  const ctx={mode:"tui",hasUI:true,isIdle:()=>true,hasPendingMessages:()=>false,sessionManager:{getSessionId:()=>"one"},ui:{setStatus:(_key,text)=>badge.push(text)}};
  const api=registerAuto({on:(id,fn)=>{hooks[id]=fn;}},preset);
  const input=(text,other={})=>hooks.input({source:"interactive",text,...other},ctx);
  let ts=0;
  const user=text=>({role:"user",content:[{type:"text",text}],timestamp:++ts});
  const delivery=message=>hooks.message_start({message},ctx);
  const project=messages=>hooks.context_with_system({messages},ctx)?.messages??messages;
  const system={role:"system",content:"native",sections:{other:"preserve"},toolsAdded:[{name:"read"}]};
  const start=(prompt,options={sections:{}},other={})=>{
    hooks.before_agent_start({prompt,messageType:"user",systemPromptOptions:options,...other},ctx);
    const origin=user(prompt);delivery(origin);
    const messages=[system,origin];
    return {options,messages,projected:project(messages)};
  };
  return {hooks,ctx,input,start,user,delivery,project,system,control:(...args)=>api.control(args,ctx),badge,settle:()=>hooks.agent_settled({},ctx)};
}
const has=messages=>messages[0].sections?.attractor_workflow;
test("conservative engineering routes and real GitHub URL signal",()=>{
 for(const [text,route] of [
  ["このバグを直して","fix"],["Review PR 42","review"],["描画を高速化して","perf"],["Implement --json","feature"],["接続失敗を調査して","investigate"],
  ["Can you fix the parser?","fix"],["APIのエラーを修正してください","fix"],["関数を追加して","feature"],
  ["Review https://github.com/foo/bar/pull/34","review"],["https://github.com/foo/bar/pull/34 をレビューして","review"],["Review [change](https://github.com/foo/bar/pull/34)","review"],
  ["https://github.com/foo/bar/pull/34",null],["Review https://github.com.evil/foo/bar/pull/34",null],["Review https://github.com/foo/bar/pull/no",null],
  ["bonjour",null],["Review this movie",null],["Add milk to my shopping list",null],["What is a bug?",null],["/skill:fix hi",null],["!fix a",null],["Do not fix the tests",null],["Attractor everyday | fix",null],
  ["このメールの敬語を修正してください",null],["履歴書の誤字を修正して",null],["Fix the typos in this file",null],["文章を修正して",null],["修正して",null],["Fix the button on my shirt",null]
 ])assert.equal(autoRoute(text),route,text);
});
test("fixed request-time recipe; retain native transcript, tools and exact user text",()=>{
 const h=host("on"), text="fix the bug SECRET";
 h.hooks.session_start({},h.ctx);assert.match(h.badge.at(-1),/auto:on/);
 h.input(text);const {options,messages,projected}=h.start(text,{sections:{other:"preserve"},selectedTools:["read"]});
 assert.deepEqual(options,{sections:{other:"preserve"},selectedTools:["read"]});
 assert(!has(messages));assert.match(has(projected),/^<attractor_workflow>\nfix:/);assert(!has(projected).includes("SECRET"));
 assert.equal(projected[0].content,h.system.content);assert.deepEqual(projected[0].toolsAdded,h.system.toolsAdded);
 assert.equal(projected[0].sections.other,"preserve");assert.equal(projected[1],messages[1]);
 h.hooks.tool_execution_start();assert.equal(has(h.project([...messages,{role:"assistant",content:[]}])),has(projected));
 h.settle();
 assert.match(h.control(),/fix; observed tool starts before later input delivery: 1; result not verified/);
 assert(!has(h.project(messages)));
});
test("queued messages, including identical text, end guidance and separate tool attribution",()=>{
 for(const [queuedRole,queuedText] of [["user","Tell me a joke"],["user","fix the bug"],["custom","other extension"],["user","fix another bug"]]){
  const h=host("on"),t="fix the bug";
  h.input(t);const {messages,projected}=h.start(t);assert(has(projected));
  h.hooks.tool_execution_start();
  const queued={...h.user(queuedText),role:queuedRole};
  h.input(queuedText,{streamingBehavior:"steer"});
  h.delivery(queued);
  assert.deepEqual(h.project([...messages,queued]),[...messages,queued]);
  h.hooks.tool_execution_start();h.settle();
  assert.match(h.control(),/fix; observed tool starts before later input delivery: 1; result not verified/);
 }
});
test("request-time mismatch, missing native prompt, or conflicting section is fail-closed",()=>{
 const cases=[
  (h,m)=>[...m,h.user("another prompt")],
  (h,m)=>[m[0],{...m[1],timestamp:99}],
  (h,m)=>[m[0],{...m[1],content:[{type:"text",text:"rewritten"}]}],
  (h,m)=>[m[1]],
  (h,m)=>[m[0],m[1],{role:"system",sections:{attractor_workflow:"other extension"}}],
 ];
 for(const change of cases){
   const h=host("on"),t="fix the bug";
   h.input(t);const {messages,projected}=h.start(t);assert(has(projected));
   const changed=change(h,messages);assert.deepEqual(h.project(changed),changed);
   assert(!has(h.project(messages)));
 }
});
test("a later before_agent_start opaque override vetoes projection",()=>{
 for(const order of ["before","after"]){
   const h=host("on"),t="fix the bug",options={sections:{}};
   h.control("next","review");
   if(order==="before")options.forceSystemPrompt="FORCED_NATIVE_PROMPT";
   h.input(t);
   h.hooks.before_agent_start({prompt:t,messageType:"user",systemPromptOptions:options},h.ctx);
   if(order==="after")options.forceSystemPrompt="FORCED_NATIVE_PROMPT";
   const origin=h.user(t);h.delivery(origin);
   assert(!has(h.project([h.system,origin])));
   h.hooks.tool_execution_start();h.settle();
   assert.match(h.control(),/Next override: review.*Last projected route: none/);
   // Vetoed requests are not the next eligible projected turn. The override
   // remains available, then clears only at the first successful projection.
   h.input("Read this change");
   const {messages,projected}=h.start("Read this change");
   assert.match(has(projected),/\nreview:/);
   assert.equal(has(h.project([...messages,{role:"assistant",content:[]} ])),has(projected));
   h.settle();assert.match(h.control(),/Next override: none.*Last projected route: review/);
 }
});
test("session settings and ingress vetoes cannot leak into unrelated or queued turns",()=>{
 const h=host("off"),t="fix failure",no=()=>assert(!has(h.start(t).projected));
 h.input(t);no();h.control("on");
 for(const other of [{source:"extension"},{source:"rpc"},{images:[{}]},{streamingBehavior:"steer"},{streamingBehavior:"followUp"}]){h.input(t,other);no();}
 h.ctx.hasPendingMessages=()=>true;h.input(t);no();h.ctx.hasPendingMessages=()=>false;
 for(const m of ["rpc","print","json"]){h.ctx.mode=m;h.input(t);no();}
 h.ctx.mode="tui";h.input(t);assert(!has(h.start(t,undefined,{messageType:"custom"}).projected));no();
 h.input(t);assert(!has(h.start("transformed").projected));no();
 h.input(t);h.ctx.sessionManager.getSessionId=()=>"two";no();
 h.input(t);h.hooks.session_start({},h.ctx);no();
 h.control("on");h.control("next","review");h.input("/help");assert(!has(h.start("/help").projected));
 h.input("Read this change");assert.match(has(h.start("Read this change").projected),/\nreview:/);
 h.input("Read this change");assert(!has(h.start("Read this change").projected));
 h.input(t);assert.deepEqual(h.start(t,{sections:{attractor_workflow:"existing"}}).options.sections,{attractor_workflow:"existing"});
 h.input(t);assert(!has(h.start(t,{forceSystemPrompt:"private",sections:{}}).projected));
 h.input(t);h.control("off");no();assert.match(h.badge.at(-1),/auto:off/);
});
