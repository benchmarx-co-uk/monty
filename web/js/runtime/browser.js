"use strict";

import { validDecimalPlaces } from "../precision.mjs?v=display-precision-1";

export function importModel(text) {
  let model;
  try {
    model = JSON.parse(text);
  } catch (error) {
    throw new Error(`invalid model JSON: ${error.message}`);
  }
  if (!model || typeof model !== "object" || Array.isArray(model)) {
    throw new Error("model must be a JSON object");
  }
  if (model.formatVersion !== "1") {
    throw new Error(`unsupported formatVersion ${String(model.formatVersion)}`);
  }
  if (typeof model.id !== "string" || typeof model.name !== "string") {
    throw new Error("model id and name must be strings");
  }
  if (!Array.isArray(model.nodes) || !Array.isArray(model.connections)) {
    throw new Error("model nodes and connections must be arrays");
  }
  if (!model.experiment || typeof model.experiment !== "object") {
    throw new Error("model experiment is required");
  }
  if (model.experiment.decimalPlaces != null && !validDecimalPlaces(model.experiment.decimalPlaces)) {
    throw new Error("experiment decimal places must be an integer between 0 and 12");
  }
  if (typeof model.experiment.seed !== "string"
      || !/^\d+$/.test(model.experiment.seed)
      || !Number.isSafeInteger(model.experiment.replications)
      || model.experiment.replications <= 0
      || (model.experiment.timeUnit !== undefined && typeof model.experiment.timeUnit !== "string")
      || !Array.isArray(model.experiment.outputs)) {
    throw new Error("invalid experiment configuration");
  }
  return model;
}

export function exportModel(model) {
  return `${JSON.stringify(model, null, 2)}\n`;
}

export function normalizeDescriptors(descriptors) {
  return descriptors.map((descriptor) => ({
    type: descriptor.type,
    version: descriptor.version,
    label: descriptor.label,
    description: descriptor.description,
    category: descriptor.category,
    kind: descriptor.kind,
    inputs: (descriptor.inputs || []).map((port) => port.name),
    outputs: (descriptor.outputs || []).map((port) => port.name),
    inputSchemas: Object.fromEntries((descriptor.inputs || []).map((port) => [port.name, port.schema])),
    outputSchemas: Object.fromEntries((descriptor.outputs || []).map((port) => [port.name, port.schema])),
    configSchema: descriptor.configSchema,
  }));
}

export async function loadDescriptorsDirect() {
  const response = await fetch("../../assets/component-descriptors.json?v=statistical-power-1");
  if (!response.ok) {
    throw new Error(`failed to load component descriptors: ${response.status}`);
  }
  const payload = await response.json();
  return normalizeDescriptors(payload.descriptors || []);
}

export class BrowserRuntime {
  constructor(options = {}) {
    const workerFactory = options.workerFactory || ((url) => new Worker(url, { type: "classic" }));
    this.descriptorLoader = options.descriptorLoader || loadDescriptorsDirect;
    try {
      this.worker = workerFactory("./workers/monty-worker.js?v=display-precision-1");
    } catch (_) {
      this.worker = null;
      this.workerError = "Worker creation is unavailable";
    }
    this.requestId = null;
    this.onProgress = null;
    this.onTerminal = null;
    this.descriptorRequests = new Map();
    this.runtimeStateRequests = new Map();
    if (this.worker) {
      this.worker.onmessage = (event) => this.handleMessage(event.data);
    }
  }

  handleMessage(response) {
    if (response.operation === "runtimeState" && this.runtimeStateRequests.has(response.requestId)) {
      const pending = this.runtimeStateRequests.get(response.requestId);
      this.runtimeStateRequests.delete(response.requestId);
      if (response.status === "error") {
        pending.reject(new Error(response.error?.message || "runtime state loading failed"));
      } else {
        pending.resolve(response.payload || {});
      }
      return;
    }
    if (response.operation === "descriptors" && this.descriptorRequests.has(response.requestId)) {
      const pending = this.descriptorRequests.get(response.requestId);
      this.descriptorRequests.delete(response.requestId);
      clearTimeout(pending.timeout);
      if (response.status === "error") {
        pending.reject(new Error(response.error?.message || "descriptor loading failed"));
      } else {
        pending.resolve(normalizeDescriptors(response.payload?.descriptors || []));
      }
      return;
    }
    if (response.operation === "progress") {
      this.onProgress?.(response.progress || { completed: 0, total: 0 });
      return;
    }
    if (response.operation === "result" || response.operation === "cancel" || response.operation === "error") {
      this.onTerminal?.(response);
    }
  }

  loadDescriptors() {
    return Promise.resolve(this.descriptorLoader());
  }

  loadRuntimeState() {
    const requestId = globalThis.crypto?.randomUUID?.()
      || `monty-runtime-state-${Date.now()}-${Math.random().toString(16).slice(2)}`;
    if (!this.worker) {
      return Promise.reject(new Error("worker execution is unavailable"));
    }
    return new Promise((resolve, reject) => {
      this.runtimeStateRequests.set(requestId, { resolve, reject });
      this.worker.postMessage({
        protocolVersion: "1",
        requestId,
        operation: "runtimeState",
      });
    });
  }

  run(model) {
    this.requestId = globalThis.crypto?.randomUUID?.()
      || `monty-${Date.now()}-${Math.random().toString(16).slice(2)}`;
    if (!this.worker) {
      this.onTerminal?.({
        protocolVersion: "1",
        requestId: this.requestId,
        operation: "error",
        status: "error",
        error: {
          code: "WASM_ERROR",
          message: "worker execution is unavailable",
        },
      });
      return;
    }
    try {
      this.worker.postMessage({
        protocolVersion: "1",
        requestId: this.requestId,
        operation: "run",
        model,
      });
    } catch (error) {
      this.onTerminal?.({
        protocolVersion: "1",
        requestId: this.requestId,
        operation: "error",
        status: "error",
        error: {
          code: "WASM_ERROR",
          message: error instanceof Error ? error.message : "worker execution failed",
        },
      });
    }
  }

  cancel() {
    if (!this.worker) {
      this.onTerminal?.({
        protocolVersion: "1",
        requestId: this.requestId ? `cancel-${this.requestId}` : "cancel",
        operation: "cancel",
        status: "cancelled",
      });
      return;
    }
    if (!this.requestId) return;
    try {
      this.worker.postMessage({
        protocolVersion: "1",
        requestId: `cancel-${this.requestId}`,
        operation: "cancel",
        payload: { requestId: this.requestId },
      });
    } catch (error) {
      this.onTerminal?.({
        protocolVersion: "1",
        requestId: `cancel-${this.requestId}`,
        operation: "cancel",
        status: "cancelled",
      });
    }
  }
}
