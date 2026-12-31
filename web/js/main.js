import { CanvasEditor, componentDescriptors, componentHasPathOutput, requireTimeSeriesGrid, setComponentDescriptors } from "./editor/canvas.mjs?v=time-grid-1";
import { createTimeSeriesSettings } from "./editor/time-series.mjs?v=time-grid-1";
import { ConnectionInspector, ModelInspector, NodeInspector } from "./inspector/inspector.mjs?v=display-precision-1";
import { BrowserRuntime, exportModel, importModel, normalizeDescriptors } from "./runtime/browser.js?v=display-precision-1";
import { DesktopRuntime } from "./runtime/desktop.js";
import { downloadResult, renderResults } from "./results/results.mjs?v=display-precision-1";
import { createPrecisionSettings } from "./precision.mjs?v=display-precision-1";
import { descriptorPayload } from "../assets/component-descriptors.mjs";

const editorRoot = document.querySelector("[data-editor]");
const inspectorRoot = editorRoot.querySelector("[data-node-properties]");
const timeUnitInput = document.querySelector("[data-experiment-time-unit]");
const schemaDrawer = document.querySelector("[data-schema-viewer]");
const modelDrawer = document.querySelector("[data-model-viewer]");
const connectionDrawer = document.querySelector("[data-connection-viewer]");
const runtimeStatus = document.querySelector("[data-runtime-status]");
const seedInput = document.querySelector("[data-experiment-seed]");
const replicationInput = document.querySelector("[data-experiment-replications]");
const timeSeriesPanel = document.querySelector("[data-time-series-panel]");
const timeSeriesSettings = createTimeSeriesSettings({
  enabled: document.querySelector("[data-time-series-enabled]"),
  container: document.querySelector("[data-time-series-fields]"),
  fields: {
    start: document.querySelector("[data-time-series-start]"),
    step: document.querySelector("[data-time-series-step]"),
    horizon: document.querySelector("[data-time-series-horizon]"),
    unit: document.querySelector("[data-time-series-unit]"),
    maxPaths: document.querySelector("[data-time-series-max-paths]"),
    maxPoints: document.querySelector("[data-time-series-max-points]"),
  },
  onAutoEnable: () => {
    timeSeriesPanel.open = true;
    runtimeStatus.textContent = "Default time-series grid enabled. Adjust the grid settings if needed.";
  },
});
const resultsRoot = document.querySelector("[data-results]");
let latestResult = null;
let precisionWarning = "";
const precisionSettings = createPrecisionSettings({
  defaultInput: document.querySelector("[data-default-decimal-places]"),
  overrideInput: document.querySelector("[data-experiment-decimal-places]"),
  storage: () => globalThis.localStorage,
  onChange: () => {
    try {
      if (latestResult) renderResults(resultsRoot, latestResult, {
        decimalPlaces: precisionSettings.effective(), preserveControls: true,
      });
      runtimeStatus.textContent = "Display precision updated.";
    } catch (error) {
      runtimeStatus.textContent = error.message;
    }
  },
  onError: (message) => { precisionWarning = message; runtimeStatus.textContent = message; },
});
const desktopAppCandidate = globalThis.go?.desktop?.App;
const desktopApp = typeof desktopAppCandidate?.HandleRequest === "function"
  ? desktopAppCandidate
  : null;
const runtime = desktopApp ? new DesktopRuntime(desktopApp) : new BrowserRuntime();
const descriptors = normalizeDescriptors(descriptorPayload.descriptors || []);
setComponentDescriptors(descriptors);
if (!precisionWarning) runtimeStatus.textContent = `Loaded ${descriptors.length} canonical components.`;

const canvas = new CanvasEditor(editorRoot, {
  onPathNodeAdded: () => timeSeriesSettings.ensureForPath(),
});
const inspector = new NodeInspector(inspectorRoot, componentDescriptors, (nodeId, config) => {
  canvas.updateNodeConfig(nodeId, config);
}, () => timeUnitInput.value.trim(), schemaDrawer);
canvas.inspector = inspector;
canvas.connectionInspector = new ConnectionInspector(
  document.querySelector("[data-connection-inspector]"),
  componentDescriptors,
  connectionDrawer,
);
const modelInspector = new ModelInspector(
  document.querySelector("[data-model-inspector]"),
  modelDrawer,
  (patch) => {
    canvas.setModelMetadata(patch);
    modelInspector.setModel(currentModel());
  },
  () => currentModel(),
);
modelInspector.setModel(currentModel());
modelInspector.render();
timeUnitInput.addEventListener("input", () => canvas.notifySelection());

const importButton = document.querySelector("[data-import-model]");
const exportButton = document.querySelector("[data-export-model]");
const runButton = document.querySelector("[data-run-model]");
const cancelButton = document.querySelector("[data-cancel-run]");
const fileInput = document.querySelector("[data-model-file]");
const progress = document.querySelector("[data-runtime-progress]");
const resultsPanel = document.querySelector("[data-results-panel]");
const downloadJSONButton = document.querySelector("[data-download-results-json]");
const downloadCSVButton = document.querySelector("[data-download-results-csv]");

runButton.disabled = true;
document.querySelectorAll("[data-component-type]").forEach((button) => {
  button.disabled = true;
});
inspector.setDescriptors(descriptors);
document.querySelectorAll("[data-component-type]").forEach((button) => {
  const descriptor = descriptors.find((item) => item.type === button.dataset.componentType);
  if (!descriptor) {
    button.disabled = true;
    button.title = `Unknown component descriptor: ${button.dataset.componentType}`;
    return;
  }
  button.disabled = false;
  button.querySelector("span")?.replaceChildren(document.createTextNode(descriptor.label));
  button.title = descriptor.description;
});
canvas.notifySelection();
runButton.disabled = false;

function importedStatus(model) {
  const hasEvents = model.nodes.some((node) =>
    componentDescriptors.some((descriptor) => descriptor.type === node.componentType && descriptor.kind === "event"));
  const hasGraphConnections = model.connections.some((connection) => {
    const sourceNode = model.nodes.find((node) => node.id === connection.source.nodeId);
    const targetNode = model.nodes.find((node) => node.id === connection.target.nodeId);
    return [sourceNode, targetNode].some((node) =>
      componentDescriptors.some((descriptor) => descriptor.type === node?.componentType && descriptor.kind === "event"));
  });
  return hasEvents
    ? hasGraphConnections
      ? `Imported ${model.name}. Event connections use graph-routed execution.`
      : `Imported ${model.name}. Event model uses fixed-pipeline compatibility execution.`
    : `Imported ${model.name}.`;
}

function loadImportedModel(model) {
  timeSeriesSettings.load(model.timeSeries);
  const defaultGrid = model.timeSeries == null && model.nodes.some((node) => componentHasPathOutput(node.componentType));
  if (defaultGrid) timeSeriesSettings.ensureForPath();
  timeUnitInput.value = model.experiment.timeUnit || "";
  precisionSettings.setOverride(model.experiment.decimalPlaces);
  canvas.loadModel(model);
  seedInput.value = model.experiment.seed;
  replicationInput.value = String(model.experiment.replications);
  modelInspector.setModel(currentModel());
  runtimeStatus.textContent = `${importedStatus(model)}${defaultGrid ? " Default time-series grid enabled; adjust it if needed." : ""}`;
}

if (runtime instanceof DesktopRuntime) {
  importButton.addEventListener("click", async () => {
    try {
      const text = await runtime.openModel();
      if (!text) return;
      const model = importModel(text);
      loadImportedModel(model);
    } catch (error) {
      runButton.disabled = false;
      cancelButton.disabled = true;
      progress.hidden = true;
      runtimeStatus.textContent = `Run failed: ${error.message}`;
    }
  });
} else {
  importButton.addEventListener("click", () => {
    try {
      fileInput.click();
    } catch (error) {
      runtimeStatus.textContent = `Import failed: ${error.message}`;
    }
  });
  fileInput.addEventListener("change", async () => {
    const file = fileInput.files?.[0];
    if (!file) return;
    try {
      const model = importModel(await file.text());
      loadImportedModel(model);
    } catch (error) {
      runtimeStatus.textContent = error.message;
    } finally {
      fileInput.value = "";
    }
  });
}

exportButton.addEventListener("click", () => {
  try {
    const model = currentModel();
    const text = exportModel(model);
    if (runtime instanceof DesktopRuntime) {
      runtime.saveModel(text)
        .then((path) => {
          runtimeStatus.textContent = path ? `Model exported to ${path}.` : "Model export cancelled.";
        })
        .catch((error) => {
          runtimeStatus.textContent = `Export failed: ${error.message}`;
        });
    } else {
      const blob = new Blob([text], { type: "application/json" });
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = `${model.id || "mimic-model"}.json`;
      document.body.appendChild(link);
      link.click();
      link.remove();
      URL.revokeObjectURL(url);
      runtimeStatus.textContent = "Model exported.";
    }
  } catch (error) {
    runtimeStatus.textContent = `Export failed: ${error.message}`;
  }
});

function currentExperiment() {
  const replications = Number(replicationInput.value);
  return {
    seed: seedInput.value.trim(),
    replications,
    ...(timeUnitInput.value.trim() ? { timeUnit: timeUnitInput.value.trim() } : {}),
    decimalPlaces: precisionSettings.override(),
    outputs: canvas.state.nodes
      .filter((node) => node.componentType === "measure")
      .map((node) => `${node.id}/value`),
  };
}

function currentModel() {
  canvas.setModelMetadata({ timeSeries: timeSeriesSettings.grid() });
  return canvas.getModel(currentExperiment());
}

runButton.addEventListener("click", () => {
  try {
    if (!/^\d+$/.test(seedInput.value.trim())) throw new Error("seed must be an unsigned decimal integer");
    const replications = Number(replicationInput.value);
    if (!Number.isSafeInteger(replications) || replications <= 0) {
      throw new Error("replications must be a positive integer");
    }
    const model = currentModel();
    requireTimeSeriesGrid(model);
    runtime.run(model);
    runButton.disabled = true;
    cancelButton.disabled = false;
    progress.hidden = false;
    progress.value = 0;
    progress.max = replications;
    runtimeStatus.textContent = "Running...";
  } catch (error) {
    runtimeStatus.textContent = error.message;
  }
});

cancelButton.addEventListener("click", () => {
  try {
    runtime.cancel();
  } catch (error) {
    runtimeStatus.textContent = `Cancel failed: ${error.message}`;
  }
});

runtime.onProgress = (update) => {
  progress.value = update.completed;
  progress.max = update.total || 1;
  runtimeStatus.textContent = `Running: ${update.completed}/${update.total}`;
};

runtime.onTerminal = (response) => {
  runButton.disabled = false;
  cancelButton.disabled = true;
  progress.hidden = true;
  if (response.status === "cancelled") {
    runtimeStatus.textContent = "Run cancelled.";
  } else if (response.status === "error") {
    runtimeStatus.textContent = `Run failed: ${response.error?.message || "unknown error"}`;
  } else {
    latestResult = response.payload ? JSON.parse(JSON.stringify(response.payload)) : null;
    runtimeStatus.textContent = latestResult?.summary && Array.isArray(latestResult.waitTimes)
      ? `Run complete. ${canvas.state.connections.length > 0 ? "Event connections used graph-routed execution." : "Event model used fixed-pipeline compatibility execution."}`
      : "Run complete.";
    if (latestResult) {
      resultsPanel.open = true;
      try {
        renderResults(resultsRoot, latestResult, { decimalPlaces: precisionSettings.effective() });
      } catch (error) {
        runtimeStatus.textContent = `Results could not be displayed: ${error.message}`;
      }
    }
  }
};

downloadJSONButton.addEventListener("click", () => {
  if (latestResult) downloadResult(latestResult, "json");
});

downloadCSVButton.addEventListener("click", () => {
  if (latestResult) downloadResult(latestResult, "csv");
});
