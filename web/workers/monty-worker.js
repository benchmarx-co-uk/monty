"use strict";

let wasmReady = null;

function loadWasm() {
  if (wasmReady) {
    return wasmReady;
  }

  wasmReady = (async () => {
    importScripts("../assets/wasm_exec.js");
    if (typeof Go !== "function") {
      throw new Error("Go WASM runtime helper did not load");
    }
    const go = new Go();
    const response = await fetch("../assets/monty.wasm?v=display-precision-1");
    if (!response.ok) {
      throw new Error(`failed to load monty.wasm: ${response.status}`);
    }
    let result;
    if (typeof WebAssembly.instantiateStreaming === "function") {
      try {
        result = await WebAssembly.instantiateStreaming(response, go.importObject);
      } catch (_) {
        const bytes = await response.arrayBuffer();
        result = await WebAssembly.instantiate(bytes, go.importObject);
      }
    } else {
      const bytes = await response.arrayBuffer();
      result = await WebAssembly.instantiate(bytes, go.importObject);
    }
    go.run(result.instance);
    await waitForFunction("montyHandle");
  })();

  return wasmReady;
}

function waitForFunction(name) {
  return new Promise((resolve, reject) => {
    let attempts = 0;
    const timer = setInterval(() => {
      if (typeof self[name] === "function") {
        clearInterval(timer);
        resolve();
      } else if (++attempts >= 100) {
        clearInterval(timer);
        reject(new Error(`${name} was not exported by monty.wasm`));
      }
    }, 10);
  });
}

self.montyPostResponse = (message) => {
  self.postMessage(JSON.parse(message));
};

self.onmessage = async (event) => {
  const request = event.data;
  try {
    await loadWasm();
    if (request.operation === "cancel") {
      const target = request.payload && request.payload.requestId;
      if (typeof target === "string") {
        self.montyCancel(target);
      }
      self.postMessage({
        protocolVersion: "1",
        requestId: request.requestId,
        operation: "cancel",
        status: "cancelled"
      });
      return;
    }
    self.montyHandle(JSON.stringify(request));
  } catch (error) {
    self.postMessage({
      protocolVersion: "1",
      requestId: request.requestId || "",
      operation: "error",
      status: "error",
      error: {
        code: "WASM_ERROR",
        message: error instanceof Error ? error.message : String(error)
      }
    });
  }
};
