import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";

test("workbench overrides a restored dark WDS theme without changing the saved preference", async () => {
  const index = await readFile(new URL("../index.html", import.meta.url), "utf8");
  const wds = index.indexOf('src="./wds/wds.js"');
  const theme = index.indexOf('src="./js/theme.mjs?');
  const main = index.indexOf('src="./js/main.js?');
  assert.ok(wds >= 0 && wds < theme && theme < main, "theme initialization must run after WDS and before the app");

  const previous = new Map();
  const install = (name, value) => {
    previous.set(name, Object.getOwnPropertyDescriptor(globalThis, name));
    Object.defineProperty(globalThis, name, { value, writable: true, configurable: true });
  };
  const changes = [];
  let saved = "dark";
  install("document", {
    documentElement: {
      setAttribute: (name, value) => changes.push([name, value]),
      getAttribute: () => "light",
    },
    createElement: () => ({}),
    addEventListener: () => {},
  });
  install("window", {});
  install("localStorage", {
    getItem: () => saved,
    setItem: (_, value) => { saved = value; },
    removeItem: () => { saved = null; },
  });
  install("CSSStyleSheet", class { replaceSync() {} });
  install("HTMLElement", class {});
  install("customElements", { define() {} });
  try {
    await import("./theme.mjs");
    assert.deepEqual(changes, [["data-wds-theme", "dark"], ["data-wds-theme", "light"]]);
    assert.equal(saved, "dark");
  } finally {
    for (const [name, descriptor] of previous) {
      if (descriptor) Object.defineProperty(globalThis, name, descriptor);
      else delete globalThis[name];
    }
  }
});
