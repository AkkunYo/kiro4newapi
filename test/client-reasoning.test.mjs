import test from "node:test";
import assert from "node:assert/strict";
import * as plugin from "../src/plugin.js";
import { ctx, req, ev, setup, runStream } from "./helpers.mjs";

setup();
test("OpenAI none overrides thinking suffix in both client response modes", () => {
  for (const stream of [false, true]) {
    const request = req({ reasoning_effort: " NONE " }, stream);
    request.model = "gpt-5.6-sol-thinking";
    const context = { ...ctx, path: "/v1/chat/completions" };
    const first = plugin.convertRequest(context, request);
    assert.equal(
      first.body.additionalModelRequestFields.reasoning.effort,
      "none",
    );
    const output = runStream(plugin, context, request, [
      ev("reasoningContentEvent", {
        text: "hidden-test",
        signature: "secret-signature",
      }),
      ev("assistantResponseEvent", { content: "visible" }),
    ]);
    assert.ifError(output.error);
    const client = JSON.stringify(output.body || output.events);
    assert.match(client, /visible/);
    assert.doesNotMatch(
      client,
      /hidden-test|secret-signature|reasoning_content/,
    );
  }
});
