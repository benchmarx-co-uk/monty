import { readFile } from "node:fs/promises";
import { webcrypto } from "node:crypto";

globalThis.crypto ??= webcrypto;
await import("../../web/assets/wasm_exec.js");

const modelPath = process.argv[2] || "../../examples/shop-revenue.json";
const modelUrl = modelPath.startsWith("../../")
  ? new URL(modelPath, import.meta.url)
  : new URL(`../../${modelPath}`, import.meta.url);
const model = JSON.parse(await readFile(modelUrl, "utf8"));
const bytes = await readFile(new URL("../../web/assets/monty.wasm", import.meta.url));
const go = new globalThis.Go();
const { instance } = await WebAssembly.instantiate(bytes, go.importObject);

const result = new Promise((resolve, reject) => {
  const timeout = setTimeout(() => reject(new Error("WASM run timed out")), 30000);
  globalThis.montyPostResponse = (message) => {
    const response = JSON.parse(message);
    if (response.status === "progress") return;
    clearTimeout(timeout);
    if (response.status !== "ok" || response.operation !== "result") {
      reject(new Error(`WASM run failed: ${JSON.stringify(response)}`));
      return;
    }
    resolve(response.payload);
  };
});

go.run(instance);
if (typeof globalThis.montyHandle !== "function") {
  throw new Error("monty.wasm did not export montyHandle");
}
globalThis.montyHandle(JSON.stringify({
  protocolVersion: "1",
  requestId: "shop-conformance",
  operation: "run",
  model,
}));
console.log(JSON.stringify(await result));
process.exit(0);
