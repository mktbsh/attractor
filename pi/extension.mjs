import { runCommand } from "./commands.mjs";

export default function (pi) {
  pi.registerCommand("attractor", {
    description: "Operate the local Attractor evidence harness (no model or evaluator launch)",
    handler: async (args, ctx) => {
      // No model messages, transcript entries, tools, startup hooks or
      // session state. The explicit slash invocation is the only entry.
      if (!ctx.hasUI) return;
      try {
        const message = await runCommand(args, { cwd: ctx.cwd });
        ctx.ui.notify(message, "info");
      } catch (error) {
        // Never allow a diagnostic to become a model prompt or shell input.
        const message = error instanceof Error ? error.message : "Command failed";
        ctx.ui.notify(message.replace(/[\u0000-\u001f\u007f-\u009f]/gu, " ").slice(0, 1600), "error");
      }
    }
  });
}
