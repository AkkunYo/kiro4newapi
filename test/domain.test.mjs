import test from "node:test";
import assert from "node:assert/strict";
import * as plugin from "../src/plugin.js";
import { ctx, req, setup } from "./helpers.mjs";
setup();

test("default base pairs management with runtime", () => {
  assert.equal(plugin.meta.baseUrl, "https://management.us-east-1.kiro.dev");
  const context = { ...ctx, baseUrl: undefined };
  assert.equal(
    plugin.convertRequest(context, req()).url,
    "https://runtime.us-east-1.kiro.dev/generateAssistantResponse",
  );
  assert.equal(
    new URL(plugin.buildBalanceRequest(context).url).host,
    "management.us-east-1.kiro.dev",
  );
});

test("new and legacy domains keep region, profile, pagination and retries together", () => {
  for (const domain of ["kiro", "amazonaws"])
    for (const region of ["us-east-1", "eu-central-1"]) {
      const host = (r) =>
        domain === "kiro" ? `management.${r}.kiro.dev` : `q.${r}.amazonaws.com`;
      const runtime =
        domain === "kiro" ? `runtime.${region}.kiro.dev` : host(region);
      const profileArn = `arn:aws:codewhisperer:${region}:123456789012:profile/keep`;
      const context = {
        ...ctx,
        baseUrl: `https://${host(region)}`,
        config: { profileArn },
      };
      const request = req({
        messages: [
          { role: "user", content: "hi" },
          {
            role: "assistant",
            content: [
              { type: "thinking", thinking: "plan", signature: "sig" },
              { type: "text", text: "answer" },
            ],
          },
          { role: "user", content: "next" },
        ],
      });
      const initial = plugin.convertRequest(context, request);
      assert.equal(initial.url, `https://${runtime}/generateAssistantResponse`);
      assert.equal(initial.body.profileArn, profileArn);
      const retry = plugin.convertResponse(
        { ...context, state: initial.state },
        { status: 400, body: '{"reason":"THINKING_SIGNATURE_INVALID"}' },
      );
      assert.equal(retry.next.url, initial.url);
      assert.equal(retry.next.body.profileArn, profileArn);
      assert.equal(
        new URL(plugin.buildBalanceRequest(context).url).host,
        host(region),
      );
      const modelsCtx = { ...context, path: "/v1/models" };
      let state;
      const alternate = region === "us-east-1" ? "eu-central-1" : "us-east-1";
      for (const [r, arn] of [
        [region, profileArn],
        [alternate, ""],
        [alternate, profileArn],
      ]) {
        const next = plugin.convertResponse(
          { ...modelsCtx, state },
          { status: 403, body: "Forbidden" },
        );
        const url = new URL(next.next.url);
        assert.equal(url.host, host(r));
        assert.equal(url.searchParams.get("profileArn") || "", arn);
        assert.ok(plugin.meta.allowedHosts.includes(url.host));
        state = next.state;
      }
      const page = plugin.convertResponse(
        { ...modelsCtx, state },
        {
          status: 200,
          body: JSON.stringify({ models: null, nextToken: "p/2" }),
        },
      );
      const url = new URL(page.next.url);
      assert.equal(url.host, host(alternate));
      assert.equal(url.searchParams.get("nextToken"), "p/2");
      assert.equal(url.searchParams.get("profileArn"), profileArn);
      const done = plugin.convertResponse(
        { ...modelsCtx, state: page.state },
        {
          status: 200,
          body: '{"models":[{"modelId":"auto"}]}',
        },
      );
      assert.equal(done.body.data[0].id, "auto");
      assert.ok(
        plugin.convertResponse(
          { ...modelsCtx, state },
          { status: 403, body: "Forbidden" },
        ).error,
      );
      const tokenError = plugin.convertResponse(modelsCtx, {
        status: 403,
        body: "The bearer token included in the request is invalid",
      });
      assert.equal(tokenError.error.status, 401);
      assert.equal(tokenError.next, undefined);
    }
});

test("runtime or untrusted channel bases fail before signing or requesting", () => {
  for (const baseUrl of [
    "https://runtime.us-east-1.kiro.dev",
    "http://management.us-east-1.kiro.dev",
    "https://management.us-east-1.kiro.dev.evil.example",
    "https://management.us-east-1.kiro.dev@evil.example",
    "https://management.us-east-1.kiro.dev/v1",
    "https://management.us-east-1.kiro.dev?x=1",
    "https://management.us-east-1.kiro.dev#x",
    "https://management.us-east-1.kiro.dev:8443",
    "https://management.us-west-2.kiro.dev",
  ]) {
    const context = {
      ...ctx,
      baseUrl,
      config: { credentialType: "api_key" },
      apiKey: "fixture",
    };
    assert.throws(() => plugin.signRequest(context), /Base URL/, baseUrl);
    assert.throws(
      () => plugin.convertRequest(context, req()),
      /Base URL/,
      baseUrl,
    );
    assert.throws(
      () => plugin.buildBalanceRequest(context),
      /Base URL/,
      baseUrl,
    );
  }
});

test("null model collections allow pagination but not invalid collections or empty final lists", () => {
  const context = { ...ctx, path: "/v1/models" };
  for (const models of [null, undefined]) {
    assert.ok(
      plugin.convertResponse(context, {
        status: 200,
        body: JSON.stringify({ models, nextToken: "next" }),
      }).next,
    );
    assert.ok(
      plugin.convertResponse(context, {
        status: 200,
        body: JSON.stringify({ models }),
      }).error,
    );
  }
  for (const models of [false, 0, "", {}])
    assert.ok(
      plugin.convertResponse(context, {
        status: 200,
        body: JSON.stringify({ models, nextToken: "next" }),
      }).error,
    );
});
