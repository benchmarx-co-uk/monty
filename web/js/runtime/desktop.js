"use strict";

import { normalizeDescriptors } from "./browser.js";

export class DesktopRuntime {
  constructor(app) {
    if (!app) {
      throw new Error("desktop app binding is required");
    }
    this.app = app;
    this.requestId = null;
    this.onProgress = null;
    this.onTerminal = null;
  }

  loadDescriptors() {
    const requestId = globalThis.crypto?.randomUUID?.()
      || `monty-descriptors-${Date.now()}-${Math.random().toString(16).slice(2)}`;
    const request = {
      protocolVersion: "1",
      requestId,
      operation: "descriptors",
    };
    return Promise.resolve(this.app.HandleRequest(request))
      .then((response) => {
        if (response.status === "error") {
          throw new Error(response.error?.message || "descriptor loading failed");
        }
        return normalizeDescriptors(response.payload?.descriptors || []);
      });
  }

  loadRuntimeState() {
    const requestId = globalThis.crypto?.randomUUID?.()
      || `monty-runtime-state-${Date.now()}-${Math.random().toString(16).slice(2)}`;
    const request = {
      protocolVersion: "1",
      requestId,
      operation: "runtimeState",
    };
    return Promise.resolve(this.app.HandleRequest(request))
      .then((response) => {
        if (response.status === "error") {
          throw new Error(response.error?.message || "runtime state loading failed");
        }
        return response.payload || {};
      });
  }

  run(model) {
    this.requestId = globalThis.crypto?.randomUUID?.()
      || `monty-${Date.now()}-${Math.random().toString(16).slice(2)}`;
    const request = {
      protocolVersion: "1",
      requestId: this.requestId,
      operation: "run",
      model,
    };
    Promise.resolve(this.app.HandleRequest(request))
      .then((response) => this.onTerminal?.(response))
      .catch((error) => this.onTerminal?.({
        protocolVersion: "1",
        requestId: this.requestId,
        operation: "error",
        status: "error",
        error: { code: "DESKTOP_ERROR", message: error.message || String(error) },
      }));
  }

  cancel() {
    if (!this.requestId) return;
    const request = {
      protocolVersion: "1",
      requestId: `cancel-${this.requestId}`,
      operation: "cancel",
      payload: { requestId: this.requestId },
    };
    Promise.resolve(this.app.HandleRequest(request))
      .then((response) => this.onTerminal?.(response))
      .catch((error) => this.onTerminal?.({
        protocolVersion: "1",
        requestId: request.requestId,
        operation: "error",
        status: "error",
        error: { code: "DESKTOP_ERROR", message: error.message || String(error) },
      }));
  }

  openModel() {
    return Promise.resolve(this.app.OpenModel());
  }

  saveModel(text) {
    return Promise.resolve(this.app.SaveModel(text));
  }
}
