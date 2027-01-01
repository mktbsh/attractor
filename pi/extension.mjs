import { createDesk } from "./everyday.mjs";
import { everydayInput, inspectDailyArtifact, runCommand } from "./commands.mjs";

export default function (pi) {
  const daily=createDesk({inspect:inspectDailyArtifact});
  let busy=false;
  pi.registerCommand("attractor", {
    description: "Operate the local Attractor evidence harness (no model or evaluator launch)",
    handler: async (args, ctx) => {
      // Only explicit slash invocations; nothing on startup or in model context.
      if (!ctx.hasUI) return;
      if(busy){ctx.ui.notify("A local Attractor operation is still running.", "error");return;}
      busy=true;
      try {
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
