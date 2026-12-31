"use strict";

const DEFAULT_GRID = {
  version: "1", start: 0, step: 1, horizon: 30,
  unit: "steps", maxPaths: 100, maxPoints: 1000,
};
const MAX_PATHS = 10000;
const MAX_POINTS = 10000;

export function createTimeSeriesSettings({ enabled, fields, container, onAutoEnable }) {
  let version = "1";
  const updateVisibility = () => { container.hidden = !enabled.checked; };
  enabled.addEventListener("change", updateVisibility);

  const load = (grid) => {
    if (grid != null && (typeof grid !== "object" || Array.isArray(grid))) {
      throw new Error("Time-series grid must be an object.");
    }
    if (grid != null) {
      for (const name of Object.keys(grid)) {
        if (!Object.hasOwn(DEFAULT_GRID, name)) throw new Error(`Unknown time-series field: ${name}.`);
      }
      for (const name of ["start", "step", "horizon", "maxPaths", "maxPoints"]) {
        if (typeof grid[name] !== "number" || !Number.isFinite(grid[name])) {
          throw new Error(`Time-series ${name} must be a finite number.`);
        }
      }
      if (typeof grid.unit !== "string") throw new Error("Time-series unit must be a string.");
    }
    const source = grid ?? DEFAULT_GRID;
    version = source.version;
    for (const [name, field] of Object.entries(fields)) field.value = String(source[name]);
    enabled.checked = grid != null;
    updateVisibility();
  };
  load();

  const grid = () => {
    if (!enabled.checked) return undefined;
    if (version !== "1") throw new Error("Time-series grid version must be 1.");
    const numeric = (name) => {
      const raw = fields[name].value.trim();
      const value = Number(raw);
      if (!raw || !Number.isFinite(value)) throw new Error(`Time-series ${name} must be a finite number.`);
      return value;
    };
    const start = numeric("start");
    const step = numeric("step");
    const horizon = numeric("horizon");
    const maxPaths = numeric("maxPaths");
    const maxPoints = numeric("maxPoints");
    const unit = fields.unit.value;
    if (step <= 0) throw new Error("Time-series step must be positive.");
    if (horizon < start || !Number.isFinite(horizon - start)) {
      throw new Error("Time-series horizon must be at or after start.");
    }
    if (!unit.trim()) throw new Error("Time-series unit is required.");
    if (new TextEncoder().encode(unit).length > 32) throw new Error("Time-series unit exceeds 32 bytes.");
    if (!Number.isInteger(maxPaths) || maxPaths < 1 || maxPaths > MAX_PATHS) {
      throw new Error(`Time-series maximum paths must be an integer between 1 and ${MAX_PATHS}.`);
    }
    if (!Number.isInteger(maxPoints) || maxPoints < 1 || maxPoints > MAX_POINTS) {
      throw new Error(`Time-series maximum points must be an integer between 1 and ${MAX_POINTS}.`);
    }
    const points = Math.floor((horizon - start) / step) + 1;
    if (!Number.isFinite(points) || points > MAX_POINTS) {
      throw new Error(`Time-series grid exceeds ${MAX_POINTS} points.`);
    }
    if (maxPoints < points) throw new Error(`Time-series maximum points must cover ${points} grid points.`);
    return { version, start, step, horizon, unit, maxPaths, maxPoints };
  };

  return {
    load,
    grid,
    ensureForPath() {
      if (enabled.checked) return;
      enabled.checked = true;
      updateVisibility();
      onAutoEnable();
    },
  };
}
