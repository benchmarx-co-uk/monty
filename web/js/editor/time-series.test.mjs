import test from "node:test";
import assert from "node:assert/strict";

import { createTimeSeriesSettings } from "./time-series.mjs";

function createInputs() {
  const enabled = {
    checked: false, listeners: {},
    addEventListener(name, callback) { this.listeners[name] = callback; },
  };
  const fields = Object.fromEntries(["start", "step", "horizon", "unit", "maxPaths", "maxPoints"]
    .map((name) => [name, { value: "" }]));
  const container = { hidden: false };
  let enabledDefaults = 0;
  const settings = createTimeSeriesSettings({
    enabled, fields, container, onAutoEnable: () => enabledDefaults++,
  });
  return { settings, enabled, fields, container, count: () => enabledDefaults };
}

test("grid is enabled for path outputs without affecting grid-free models", () => {
  const { settings, enabled, fields, container, count } = createInputs();
  assert.equal(settings.grid(), undefined);
  assert.equal(container.hidden, true);
  settings.ensureForPath();
  assert.equal(enabled.checked, true);
  assert.equal(container.hidden, false);
  assert.deepEqual(settings.grid(), {
    version: "1", start: 0, step: 1, horizon: 30,
    unit: "steps", maxPaths: 100, maxPoints: 1000,
  });
  fields.horizon.value = "60";
  fields.unit.value = "days";
  settings.ensureForPath();
  assert.equal(settings.grid().horizon, 60);
  assert.equal(settings.grid().unit, "days");
  assert.equal(count(), 1);
  enabled.checked = false;
  enabled.listeners.change();
  assert.equal(settings.grid(), undefined);
  assert.equal(container.hidden, true);
});

test("imported grids are retained, editable and validated rather than replaced", () => {
  const { settings, fields } = createInputs();
  const grid = {
    version: "1", start: 2, step: 0.25, horizon: 3,
    unit: "years", maxPaths: 7, maxPoints: 5,
  };
  settings.load(grid);
  settings.ensureForPath();
  assert.deepEqual(settings.grid(), grid);
  fields.step.value = "0";
  assert.throws(() => settings.grid(), /step.*positive/i);
  fields.step.value = "0.25";
  fields.maxPoints.value = "4";
  assert.throws(() => settings.grid(), /max.*points.*5/i);
  fields.maxPoints.value = "5";
  fields.unit.value = "";
  assert.throws(() => settings.grid(), /unit.*required/i);
  settings.load({ ...grid, version: "2" });
  assert.throws(() => settings.grid(), /version/i);
  assert.throws(() => settings.load({ ...grid, extra: 1 }), /unknown time-series field/i);
  assert.throws(() => settings.load({ ...grid, start: "2" }), /start.*finite number/i);
});
