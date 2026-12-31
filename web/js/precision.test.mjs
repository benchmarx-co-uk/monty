import test from "node:test";
import assert from "node:assert/strict";

import { createPrecisionSettings, formatDisplayedNumber } from "./precision.mjs";

class Input {
  constructor(value = "") { this.value = value; this.listeners = {}; }
  addEventListener(event, callback) { this.listeners[event] = callback; }
  change(value) { this.value = value; this.listeners.change(); }
}

test("simulation precision overrides the persisted device default and can be cleared", () => {
  const values = new Map();
  const storage = {
    getItem: (key) => values.get(key) ?? null,
    setItem: (key, value) => values.set(key, value),
  };
  const defaultInput = new Input();
  const overrideInput = new Input();
  const errors = [];
  let changes = 0;
  const settings = createPrecisionSettings({
    defaultInput, overrideInput, storage: () => storage,
    onChange: () => changes++, onError: (message) => errors.push(message),
  });
  assert.equal(settings.effective(), 3);
  defaultInput.change("5");
  assert.equal(settings.effective(), 5);
  settings.setOverride(0);
  assert.equal(settings.effective(), 0);
  overrideInput.change("");
  assert.equal(settings.override(), undefined);
  assert.equal(settings.effective(), 5);
  const restored = createPrecisionSettings({
    defaultInput: new Input(), overrideInput: new Input(), storage: () => storage,
    onChange() {}, onError: (message) => errors.push(message),
  });
  assert.equal(restored.effective(), 5);
  defaultInput.change("13");
  assert.equal(settings.effective(), 5);
  assert.match(errors[0], /between 0 and 12/);
  overrideInput.change("-1");
  assert.throws(() => settings.override(), /between 0 and 12/);
  assert.equal(changes, 2);
});

test("settings storage errors are visible and do not claim changes were saved", () => {
  const errors = [];
  const defaultInput = new Input();
  const settings = createPrecisionSettings({
    defaultInput, overrideInput: new Input(),
    storage: () => { throw new Error("storage denied"); },
    onChange() { assert.fail("unexpected change"); },
    onError: (message) => errors.push(message),
  });
  assert.equal(settings.effective(), 3);
  defaultInput.change("6");
  assert.equal(settings.effective(), 3);
  assert.equal(defaultInput.value, "3");
  assert.equal(errors.length, 2);
  assert.match(errors[1], /storage denied/);
});

test("display formatting preserves small nonzero values and integer counts", () => {
  assert.equal(formatDisplayedNumber(123.552533, 3), "123.553");
  assert.equal(formatDisplayedNumber(-4.632474, 3), "-4.632");
  assert.equal(formatDisplayedNumber(0.0000001234, 3), "1.234e-7");
  assert.equal(formatDisplayedNumber(42, 3), "42");
  assert.equal(formatDisplayedNumber(1.7, 0), "2");
});
