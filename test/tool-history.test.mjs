import assert from "node:assert/strict";
import test from "node:test";
import { createHash } from "node:crypto";
import { convertRequest } from "../src/request.js";
import { ctx, req, setup } from "./helpers.mjs";
setup();

const call = (id, name = "ToolSearch") => ({
  type: "tool_use",
  id,
  name,
  input: {},
});
const result = (id, content) => ({
  type: "tool_result",
  tool_use_id: id,
  content,
});
const user = (content) => ({ role: "user", content });
const assistant = (content) => ({ role: "assistant", content });
const convert = (messages, tools = []) =>
  convertRequest(ctx, req({ messages, tools })).body.conversationState;
const current = (s) => s.currentMessage.userInputMessage;

test("current and unloaded historical ToolSearch references retain order and the wire name", () => {
  const long = "mcp__search__" + "Z".repeat(70);
  const mixed = [
    { type: "text", text: "before" },
    { type: "tool_reference", tool_name: long },
    { type: "image", source: { media_type: "image/png", data: "YQ==" } },
    { type: "text", text: "after" },
  ];
  const messages = [
    user("search"),
    assistant([call("q")]),
    user([result("q", mixed)]),
  ];
  const live = current(convert(messages, [{ name: long }]));
  const wire = live.userInputMessageContext.tools[0].toolSpecification.name;
  assert.notEqual(wire, long);
  const expected = [
    { text: "before" },
    { type: "tool_reference", tool_name: wire },
    { text: "[image #1 attached to this message]\nafter" },
  ];
  assert.deepEqual(
    live.userInputMessageContext.toolResults[0].content,
    expected,
  );
  const old = convert([...messages, assistant("loaded"), user("continue")])
    .history[2].userInputMessage;
  assert.deepEqual(
    old.userInputMessageContext.toolResults[0].content,
    expected,
  );
  assert.equal(old.images[0].source.bytes, "YQ==");
});

test("current tool references require the exact surviving schema, history always requires a name", () => {
  const referenced = (name) => [
    user("start"),
    assistant([call("q")]),
    user([result("q", [{ type: "tool_reference", tool_name: name }])]),
  ];
  const duplicate = [{ name: "KEEP" }, { name: "keep" }];
  const tools = current(convert(referenced("KEEP"), duplicate))
    .userInputMessageContext.tools;
  assert.deepEqual(
    tools.map((t) => t.toolSpecification.name),
    ["KEEP", "ToolSearch"],
  );
  assert.throws(
    () => convert(referenced("keep"), duplicate),
    /active tool definition/,
  );
  assert.throws(
    () => convert(referenced("ToolSearch")),
    /active tool definition/,
  );
  assert.throws(
    () => convert([...referenced(""), assistant("done"), user("go")]),
    /tool_name/,
  );
});

test("client tool IDs use the upstream canonical form for both sides of a pair", () => {
  for (const id of [
    "xy_Z-7",
    "x".repeat(64),
    "",
    ".",
    "id\n",
    "aa:bb/cc",
    "🔍",
    "z".repeat(65),
  ]) {
    const s = convert([
      user("start"),
      assistant([call(id)]),
      user([result(id, "answer")]),
    ]);
    const expected =
      id && id.length <= 64 && !/[^A-Za-z0-9_-]/.test(id)
        ? id
        : "toolu_" + createHash("sha256").update(id).digest("hex").slice(0, 58);
    assert.equal(
      s.history[1].assistantResponseMessage.toolUses[0].toolUseId,
      expected,
    );
    assert.equal(
      current(s).userInputMessageContext.toolResults[0].toolUseId,
      expected,
    );
  }
});

test("only adjacent first results survive, including their images and references", () => {
  const invalidContent = [{ type: "tool_reference" }, { type: "image" }];
  const state = convert([
    user("start"),
    assistant([call("late"), call("ok")]),
    user([result("ok", "answer"), result("ok", invalidContent)]),
    assistant("next"),
    user([result("late", invalidContent), { type: "text", text: "continue" }]),
  ]);
  assert.deepEqual(
    state.history[1].assistantResponseMessage.toolUses.map((t) => t.toolUseId),
    ["ok"],
  );
  assert.deepEqual(
    state.history[2].userInputMessage.userInputMessageContext.toolResults.map(
      (t) => t.content,
    ),
    [[{ text: "answer" }]],
  );
  assert.equal(current(state).userInputMessageContext.toolResults, undefined);
  assert.equal(current(state).images, undefined);
  assert.equal(current(state).content, "continue");
});
