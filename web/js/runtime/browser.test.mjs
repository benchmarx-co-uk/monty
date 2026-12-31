import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

import {
  BrowserRuntime,
  exportModel,
  importModel,
} from "./browser.js";

test("main bootstrap declares experiment inputs before first experiment read", { concurrency: true }, () => {
  const main = readFileSync(new URL("../main.js", import.meta.url), "utf8");
  const seedDeclaration = main.indexOf("const seedInput");
  const replicationDeclaration = main.indexOf("const replicationInput");
  const firstExperimentRead = main.indexOf("canvas.getModel(currentExperiment())");
  assert.ok(seedDeclaration >= 0 && replicationDeclaration >= 0);
  assert.ok(firstExperimentRead >= 0);
  assert.ok(seedDeclaration < firstExperimentRead);
  assert.ok(replicationDeclaration < firstExperimentRead);
});

test("model import/export round-trips canonical model JSON", { concurrency: true }, () => {
  const model = {
    formatVersion: "1",
    id: "test-model",
    name: "Test Model",
    nodes: [{
      id: "constant-1",
      componentType: "constant",
      componentVersion: "1",
      config: { value: 12 },
      position: { x: 20, y: 30 },
    }],
    connections: [],
    experiment: {
      seed: "42",
      replications: 100,
      outputs: ["constant-1/value"],
      timeUnit: "minutes",
      decimalPlaces: 0,
    },
  };

  const imported = importModel(JSON.stringify(model));
  assert.deepEqual(imported, model);
  assert.deepEqual(JSON.parse(exportModel(imported)), model);
});

test("model import rejects invalid decimal-place settings", () => {
  for (const decimalPlaces of [-1, 13, 1.5, "3"]) {
    assert.throws(() => importModel(JSON.stringify({
      formatVersion: "1", id: "bad", name: "Bad", nodes: [], connections: [],
      experiment: { seed: "1", replications: 1, outputs: [], decimalPlaces },
    })), /decimal places/i);
  }
});

test("model import rejects a non-string time unit", () => {
  assert.throws(() => importModel(JSON.stringify({
    formatVersion: "1",
    id: "bad-unit",
    name: "Bad unit",
    nodes: [],
    connections: [],
    experiment: { seed: "1", replications: 1, outputs: [], timeUnit: 3 },
  })), /invalid experiment configuration/);
});

test("model import rejects unsupported versions", { concurrency: true }, () => {
  assert.throws(
    () => importModel(JSON.stringify({
      formatVersion: "999",
      id: "bad",
      name: "Bad",
      nodes: [],
      connections: [],
      experiment: { seed: "1", replications: 1, outputs: [] },
    })),
    /unsupported formatVersion/,
  );
});

test("runtime loads canonical descriptors", { concurrency: true }, async () => {
  class DescriptorWorker {
    postMessage(message) {
      if (message.operation === "descriptors") {
        queueMicrotask(() => this.onmessage({ data: {
          protocolVersion: "1",
          requestId: message.requestId,
          operation: "descriptors",
          status: "ok",
          payload: { descriptors: [{
            type: "constant",
            version: "1",
            label: "Constant",
            description: "fixed",
            kind: "value",
            configSchema: { type: "object", properties: { value: { type: "number" } }, required: ["value"] },
            inputs: [],
            outputs: [{ name: "value", direction: "output", kind: "value", schema: { type: "number" }, cardinality: "one" }],
          }] },
        } }));
      }
    }
  }

  const runtime = new BrowserRuntime({
    workerFactory: () => new DescriptorWorker(),
    descriptorLoader: async () => [{
      type: "constant",
      version: "1",
      label: "Constant",
      description: "fixed",
      kind: "value",
      inputs: [],
      outputs: ["value"],
      inputSchemas: { value: { type: "number" } },
      outputSchemas: { value: { type: "number" } },
      configSchema: { type: "object", properties: { value: { type: "number" } }, required: ["value"] },
    }],
  });
  const descriptors = await runtime.loadDescriptors();
  assert.equal(descriptors.length, 1);
  assert.equal(descriptors[0].type, "constant");
  assert.equal(descriptors[0].label, "Constant");
});

test("runtime falls back to direct descriptor loading when worker creation fails", { concurrency: true }, async () => {
  const runtime = new BrowserRuntime({
    workerFactory: () => {
      throw new Error("worker creation blocked");
    },
    descriptorLoader: async () => [{
      type: "constant",
      version: "1",
      label: "Constant",
      description: "fixed",
      kind: "value",
      inputs: [],
      outputs: ["value"],
      inputSchemas: { value: { type: "number" } },
      outputSchemas: { value: { type: "number" } },
      configSchema: { type: "object", properties: { value: { type: "number" } }, required: ["value"] },
    }],
  });

  const descriptors = await runtime.loadDescriptors();
  assert.equal(descriptors.length, 1);
  assert.equal(descriptors[0].type, "constant");
});

test("runtime loads inspectable runtime state", { concurrency: true }, async () => {
  class StateWorker {
    postMessage(message) {
      if (message.operation === "runtimeState") {
        queueMicrotask(() => this.onmessage({ data: {
          protocolVersion: "1",
          requestId: message.requestId,
          operation: "runtimeState",
          status: "ok",
          payload: {
            supported: ["completedReplicationProgress", "terminalNumericalAggregates"],
            unsupported: ["liveNodeOutputs"],
            limits: { maxReplications: 10000000 },
          },
        } }));
      }
    }
  }

  const runtime = new BrowserRuntime({ workerFactory: () => new StateWorker() });
  const state = await runtime.loadRuntimeState();
  assert.equal(state.limits.maxReplications, 10000000);
  assert.deepEqual(state.unsupported, ["liveNodeOutputs"]);
});

test("runtime reports progress and terminal cancellation", { concurrency: true }, async () => {
  class FakeWorker {
    constructor() {
      FakeWorker.instance = this;
    }
    postMessage(message) {
      this.lastMessage = message;
      if (message.operation === "run") {
        queueMicrotask(() => this.onmessage({ data: {
          protocolVersion: "1",
          requestId: message.requestId,
          operation: "progress",
          status: "progress",
          progress: { completed: 2, total: 10 },
        } }));
      }
    }
  }

  const runtime = new BrowserRuntime({ workerFactory: (url) => new FakeWorker(url) });
  const updates = [];
  runtime.onProgress = (progress) => updates.push(progress);
  runtime.onTerminal = (response) => updates.push(response);

  runtime.run({
    formatVersion: "1",
    id: "cancel-model",
    name: "Cancel Model",
    nodes: [],
    connections: [],
    experiment: { seed: "1", replications: 10, outputs: [] },
  });
  runtime.cancel();

  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.equal(updates[0].completed, 2);
  assert.equal(FakeWorker.instance.lastMessage.operation, "cancel");
  assert.equal(runtime.requestId, FakeWorker.instance.lastMessage.payload.requestId);

  FakeWorker.instance.onmessage({ data: {
    protocolVersion: "1",
    requestId: runtime.requestId,
    operation: "cancel",
    status: "cancelled",
  } });
  assert.equal(updates.at(-1).status, "cancelled");
});

test("runtime reports terminal errors when worker execution is unavailable", { concurrency: true }, () => {
  const runtime = new BrowserRuntime({
    workerFactory: () => {
      throw new Error("worker creation blocked");
    },
  });
  const terminals = [];
  runtime.onTerminal = (response) => terminals.push(response);

  runtime.run({
    formatVersion: "1",
    id: "no-worker",
    name: "No Worker",
    nodes: [],
    connections: [],
    experiment: { seed: "1", replications: 1, outputs: [] },
  });
  runtime.cancel();

  assert.equal(terminals.length, 2);
  assert.equal(terminals[0].status, "error");
  assert.match(terminals[0].error.message, /worker/i);
  assert.equal(terminals[1].status, "cancelled");
});
