import test from "node:test";
import assert from "node:assert/strict";

import { DesktopRuntime } from "./desktop.js";

test("desktop runtime sends run requests and terminal responses through the native app", async () => {
  let handled;
  const app = {
    HandleRequest(request) {
      handled = request;
      return {
        protocolVersion: "1",
        requestId: request.requestId,
        operation: "result",
        status: "ok",
        payload: { count: 3 },
      };
    },
  };
  const runtime = new DesktopRuntime(app);
  let terminal;
  runtime.onTerminal = (response) => {
    terminal = response;
  };

  runtime.run({ id: "native-test" });
  await Promise.resolve();

  assert.equal(handled.operation, "run");
  assert.equal(handled.model.id, "native-test");
  assert.equal(terminal.status, "ok");
  assert.equal(terminal.payload.count, 3);
});

test("desktop runtime cancel sends a protocol cancel request", async () => {
  let handled;
  const app = {
    HandleRequest(request) {
      handled = request;
      return {
        protocolVersion: "1",
        requestId: request.requestId,
        operation: "cancel",
        status: "cancelled",
      };
    },
  };
  const runtime = new DesktopRuntime(app);
  runtime.run({ id: "cancel-test" });
  await Promise.resolve();

  runtime.cancel();
  await Promise.resolve();

  assert.equal(handled.operation, "cancel");
  assert.equal(handled.payload.requestId, runtime.requestId);
});

test("desktop runtime loads inspectable runtime state", async () => {
  const app = {
    HandleRequest(request) {
      assert.equal(request.operation, "runtimeState");
      return {
        protocolVersion: "1",
        requestId: request.requestId,
        operation: "runtimeState",
        status: "ok",
        payload: {
          supported: ["completedReplicationProgress"],
          unsupported: ["liveNodeOutputs"],
          limits: { maxReplications: 10000000 },
        },
      };
    },
  };
  const runtime = new DesktopRuntime(app);
  const state = await runtime.loadRuntimeState();
  assert.equal(state.limits.maxReplications, 10000000);
  assert.deepEqual(state.unsupported, ["liveNodeOutputs"]);
});
