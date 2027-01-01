import { createDesk, recipes } from "./everyday.mjs";
import { everydayInput, inspectDailyArtifact, runCommand } from "./commands.mjs";

export default function (pi) {
  const daily=createDesk({inspect:inspectDailyArtifact});
  const auto = registerAuto(pi);
  let busy=false;
  pi.registerCommand("attractor", {
    description: "Operate the local Attractor evidence harness (no model or evaluator launch)",
    handler: async (args, ctx) => {
      // Strict operations and manual worksheets remain operator-only.
      if (!ctx.hasUI) return;
      if(busy){ctx.ui.notify("A local Attractor operation is still running.", "error");return;}
      busy=true;
      try {
        if (/^auto(?: |$)/u.test(args.trim())) {
          ctx.ui.notify(auto.control(args.trim().split(/ +/u).slice(1), ctx), "info");
          return;
        }
        const input=everydayInput(args);
        const message=input ? await daily(input,ctx) : await runCommand(args, { cwd: ctx.cwd });
        ctx.ui.notify(message, "info");
      } catch (error) {
        // Never allow a diagnostic to become a model prompt or shell input.
        const message = error instanceof Error ? error.message : "Command failed";
        ctx.ui.notify(message.replace(/[\u0000-\u001f\u007f-\u009f]/gu, " ").slice(0, 1600), "error");
      }finally{busy=false;}
    }
  });
}

// Deliberately narrower than classification of an explicit worksheet goal.
// False negatives are cheaper than silently steering an unrelated conversation.
const requests = [
  ["review", /^(?:please +)?(?:code[- ]review|review|audit)\b|(?:レビュー|査読)(?:を)?(?:して|お願い)/iu],
  ["perf", /^(?:please +)?(?:optimize|optimise|speed up|profile|benchmark)\b|(?:高速化|最適化|性能を計測|パフォーマンスを改善)(?:を)?して/iu],
  ["fix", /^(?:please +)?(?:fix|debug|reproduce)\b|(?:修正して|直して)(?:ほしい|ください)?[。！! ]*$/iu],
  ["feature", /^(?:please +)?(?:implement|add|refactor)\b|(?:実装|追加|リファクタリング)(?:を)?して/iu],
  ["investigate", /^(?:please +)?(?:investigate|trace|diagnose)\b|(?:調査|原因を特定)(?:を)?して/iu],
];
const label = "attractor_workflow";
const guard = "Advisory workflow only. Follow the user's actual scope and constraints, including read-only or planning requests, over these suggestions. No extra permission, spend, tools, workers or publication. Report observed checks or say not verified.";

function eligibleText(text) {
  return typeof text === "string" && text.length <= 1000 && !!text.trim() &&
    !/[\p{Cc}\p{Cf}\p{Zl}\p{Zp}]/u.test(text) && !/^\s*(?:[/!@<>`#]|Attractor everyday \|)/u.test(text);
}

export function autoRoute(text) {
  if (!eligibleText(text)) return null;
  const request = text.trim();
  if (/(?:仕方|方法|とは|教えて|しないで|せず)|\b(?:how to|do not|don't|without editing|plan only|explain)\b/iu.test(request)) return null;
  const normalized=request.replace(/^(?:could|can|would) you (?:please )?/iu,"");
  const route=requests.find(([,pattern])=>pattern.test(normalized))?.[0];
  if (!route) return null;
  // Generic verbs such as "add milk" and "review this movie" are not sufficient.
  if (!/\b(?:bug|parser|test|code|diff|repo(?:sitory)?|endpoint|handler|component|api|cli|function|method|module|page|button|interface|flag|pr|issue|performance|latency|render|cache|build|file|error|crash|regression|exception|input|output|implementation|query|database|failure|pull request)s?\b|--[a-z]|\b\w+\.(?:go|js|ts|py|rs)\b|バグ|不具合|テスト|コード|修正|実装|ファイル|関数|機能|描画|接続|エラー|画面|遅延|例外|パーサ|コマンド|差分/iu.test(normalized)) return null;
  return route;
}

// No model, file, command, tool, or second turn: a matched direct TUI input
// can contribute exactly one fixed recipe section to its own normal run.
export function registerAuto(pi, preset = process.env.ATTRACTOR_AUTO) {
  const defaultOn = preset === undefined || preset === "on";
  let enabled, next, pending, active, last;
  function reset() { enabled=defaultOn; next=null; pending=null; active=null; last=null; }
  reset();
  function badge(ctx, text) {
    if (ctx.mode==="tui" && ctx.hasUI) ctx.ui.setStatus("attractor-auto", "Attractor "+text+" · /attractor auto");
  }
  pi.on("session_start", (_e,ctx)=>{reset(); badge(ctx,enabled?"auto:on":"auto:off");});
  pi.on("session_shutdown", reset);
  pi.on("input", (e, ctx) => {
    pending=null;
    if (!enabled || ctx.mode!=="tui" || e.source!=="interactive" || e.streamingBehavior ||
        !ctx.isIdle() || ctx.hasPendingMessages() || e.images?.length || !eligibleText(e.text)) return;
    const route = next ?? autoRoute(e.text);
    if (route) pending={text:e.text,route,session:ctx.sessionManager.getSessionId()};
  });
  pi.on("before_agent_start", (e,ctx) => {
    const ticket=pending;
    pending=null; active=null;
    badge(ctx,enabled?"auto:on":"auto:off");
    if (!enabled || !ticket || ctx.mode!=="tui" || e.messageType!=="user" || e.images?.length ||
        e.prompt!==ticket.text || ctx.sessionManager.getSessionId()!==ticket.session) return;
    const options=e.systemPromptOptions;
    if (!options?.sections || options.forceSystemPrompt!==undefined || Object.hasOwn(options.sections,label)) return;
    // No user text, cwd, discovered commands, or project content in privileged context.
    options.sections[label]=[ticket.route+":",...recipes[ticket.route],guard].join(" ");
    next=null; active={route:ticket.route,tools:0}; last=null; badge(ctx,"auto:"+ticket.route);
  });
  pi.on("tool_execution_start",()=>{if(active)active.tools++;});
  pi.on("agent_settled",()=>{if(active){last=active;active=null;}});
  return {control(args,ctx) {
    if (!ctx.isIdle() || ctx.hasPendingMessages()) throw Error("Wait for Pi to become idle.");
    pending=null;
    if (args.length===1 && ["off","on"].includes(args[0])) {
      enabled=args[0]==="on"; next=null; badge(ctx,enabled?"auto:on":"auto:off");
    } else if (args.length===2 && args[0]==="next" && Object.hasOwn(recipes,args[1])) {
      if (!enabled || ctx.mode!=="tui") throw Error("Enable auto in interactive Pi first.");
      next=args[1];
    } else if (args.length && !(args.length===1 && args[0]==="status")) {
      throw Error("Use /attractor auto [status|on|off|next fix|feature|perf|review|investigate].");
    }
    return "Attractor auto: "+(enabled?"on":"off")+" (interactive TUI only). Next override: "+(next??"none")+
      ". Last routed turn: "+(last?last.route+"; observed tool starts: "+last.tools+"; result not verified":"none")+".";
  }};
}
