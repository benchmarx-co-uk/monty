import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { importModel } from "../runtime/browser.js";

import {
  CanvasEditor,
  addNode,
  componentDescriptors,
  connectPorts,
  deleteSelected,
  moveNode,
  requireTimeSeriesGrid,
  screenToWorld,
  zoomView,
  setComponentDescriptors,
} from "./canvas.mjs";

const canonicalPayload = JSON.parse(readFileSync(new URL("../../assets/component-descriptors.json", import.meta.url), "utf8"));
const canonicalDescriptors = canonicalPayload.descriptors.map((descriptor) => ({
  ...descriptor,
  inputs: descriptor.inputs.map((input) => input.name),
  outputs: descriptor.outputs.map((output) => output.name),
  inputSchemas: Object.fromEntries(descriptor.inputs.map((input) => [input.name, input.schema])),
  outputSchemas: Object.fromEntries(descriptor.outputs.map((output) => [output.name, output.schema])),
}));
setComponentDescriptors(canonicalDescriptors);

function paletteIcons() {
  const html = readFileSync(new URL("../../index.html", import.meta.url), "utf8");
  return new Map([...html.matchAll(/<button\b[^>]*data-component-type="([^"]+)"[^>]*>[\s\S]*?<wds-icon\b[^>]*name="([^"]+)"/g)]
    .map(([, type, icon]) => [type, icon]));
}

test("palette exposes every component and binds click and drag interactions", () => {
  const html = readFileSync(new URL("../../index.html", import.meta.url), "utf8");
  const buttons = [...html.matchAll(/<button\b[^>]*\bdraggable="true"[^>]*\bdata-component-type="([^"]+)"[^>]*>/g)]
    .map((match) => ({
      dataset: { componentType: match[1] },
      handlers: {},
      addEventListener(event, handler) { this.handlers[event] = handler; },
    }));
  assert.deepEqual(buttons.map((button) => button.dataset.componentType).sort(),
    componentDescriptors.map((descriptor) => descriptor.type).sort());

  const root = {
    ownerDocument: { querySelector: () => ({ addEventListener() {} }) },
    querySelectorAll: () => buttons,
  };
  const editor = Object.create(CanvasEditor.prototype);
  const clicked = [];
  Object.assign(editor, { root, canvas: { addEventListener() {} }, addAtCenter: (type) => clicked.push(type) });
  const previousDocument = globalThis.document;
  globalThis.document = { addEventListener() {} };
  try {
    editor.bind();
    for (const button of buttons) {
      button.handlers.click();
      let dragged;
      button.handlers.dragstart({ dataTransfer: { setData: (format, value) => { dragged = [format, value]; } } });
      assert.deepEqual(dragged, ["text/plain", button.dataset.componentType]);
    }
    assert.deepEqual(clicked, buttons.map((button) => button.dataset.componentType));
  } finally {
    globalThis.document = previousDocument;
  }
});

test("palette sections match registry component categories", () => {
  const html = readFileSync(new URL("../../index.html", import.meta.url), "utf8");
  const sections = [...html.matchAll(/<section\b[^>]*data-palette-category="([^"]+)"[^>]*>([\s\S]*?)<\/section>/g)];
  assert.deepEqual(sections.map(([, category]) => category).sort(), [
    "business-and-operations",
    "discrete-event-modeling",
    "numerical-basics",
    "probability-distributions",
    "quantitative-finance",
    "stochastic-processes",
  ].sort());

  for (const [, category, sectionHtml] of sections) {
    const types = [...sectionHtml.matchAll(/data-component-type="([^"]+)"/g)].map((match) => match[1]);
    for (const type of types) {
      const descriptor = componentDescriptors.find((item) => item.type === type);
      assert.equal(descriptor?.category, category, `${type} should belong to ${category}`);
    }
  }
});

test("node creation distinguishes descriptor loading from unknown components", () => {
  const descriptors = componentDescriptors.map((descriptor) => ({ ...descriptor }));
  const editor = Object.create(CanvasEditor.prototype);
  let status;
  Object.assign(editor, {
    state: { nodes: [], connections: [], selectedNodeId: null },
    sequence: 1,
    setStatus(message) { status = message; },
    render() {},
    notifySelection() {},
  });
  setComponentDescriptors([]);
  try {
    assert.equal(editor.addNode("constant", { x: 0, y: 0 }), undefined);
    assert.match(status, /loading|unavailable/i);
  } finally {
    setComponentDescriptors(descriptors);
  }
  status = undefined;
  assert.equal(editor.addNode("missing", { x: 0, y: 0 }), undefined);
  assert.match(status, /unknown/i);
});

test("each palette component has a visible label and an available WDS icon", () => {
  const html = readFileSync(new URL("../../index.html", import.meta.url), "utf8");
  const icons = readFileSync(new URL("../../wds/icons/wds-icon.js", import.meta.url), "utf8");
  const buttons = [...html.matchAll(/<button\b[^>]*data-component-type="([^"]+)"[^>]*>([\s\S]*?)<\/button>/g)];
  assert.equal(buttons.length, componentDescriptors.length);
  for (const [, type, content] of buttons) {
    const icon = content.match(/<wds-icon\b[^>]*name="([^"]+)"/)?.[1];
    assert.ok(icon && icons.includes(`"${icon}":`), `${type} must use an available WDS icon`);
    const label = content.match(/<span[^>]*>([^<]+)<\/span>/)?.[1];
    assert.equal(label, componentDescriptors.find((descriptor) => descriptor.type === type).label);
  }
});

test("conditional node exposes the engine's canonical port names", () => {
  const descriptor = componentDescriptors.find((item) => item.type === "conditional");
  assert.deepEqual(descriptor.inputs, ["condition", "trueValue", "falseValue"]);
  assert.deepEqual(Object.keys(descriptor.inputSchemas), descriptor.inputs);
});

test("new event components have valid numeric configuration defaults", () => {
  const editor = Object.create(CanvasEditor.prototype);
  Object.assign(editor, {
    state: { nodes: [], connections: [], selectedNodeId: null },
    sequence: 1,
    render() {},
    notifySelection() {},
    setStatus() {},
  });
  for (const descriptor of componentDescriptors.filter((item) => item.kind === "event")) {
    editor.addNode(descriptor.type, { x: 0, y: 0 });
    const config = editor.state.nodes.at(-1).config;
    for (const [name, schema] of Object.entries(descriptor.configSchema.properties)) {
      if (schema.type !== "integer") continue;
      assert.ok(Number.isInteger(config[name]), `${descriptor.type}.${name} must be an integer`);
      if (schema.minimum !== undefined) {
        assert.ok(config[name] >= schema.minimum, `${descriptor.type}.${name} is below its minimum`);
      }
    }
  }
});

test("new path nodes request a grid and random walks have nonzero volatility", () => {
  const editor = Object.create(CanvasEditor.prototype);
  let gridsRequested = 0;
  Object.assign(editor, {
    state: { nodes: [], connections: [], selectedNodeId: null },
    sequence: 1, render() {}, notifySelection() {}, setStatus() {},
    onPathNodeAdded() { gridsRequested++; },
  });
  editor.addNode("constant", { x: 0, y: 0 });
  assert.equal(gridsRequested, 0);
  editor.addNode("randomWalk", { x: 0, y: 0 });
  assert.equal(gridsRequested, 1);
  assert.equal(editor.state.nodes.at(-1).config.volatility, 1);
  editor.addNode("geometricBrownian", { x: 0, y: 0 });
  assert.equal(gridsRequested, 2);
  assert.ok(editor.state.nodes.at(-1).config.initial > 0);
  assert.throws(() => requireTimeSeriesGrid({ nodes: editor.state.nodes }), /enable the time-series grid/i);
  assert.doesNotThrow(() => requireTimeSeriesGrid({ nodes: editor.state.nodes, timeSeries: {} }));
  assert.doesNotThrow(() => requireTimeSeriesGrid({ nodes: [{ componentType: "constant" }] }));
});

test("editor binds header controls outside its root", () => {
  const handlers = new Map();
  const header = Object.fromEntries(["[data-delete-node]", "[data-reset-view]"].map((selector) => [
    selector,
    { addEventListener: (event, handler) => handlers.set(selector, handler) },
  ]));
  const canvas = {
    addEventListener() {},
  };
  const root = {
    ownerDocument: { querySelector: (selector) => header[selector] },
    querySelector: () => null,
    querySelectorAll: () => [],
  };
  const editor = Object.create(CanvasEditor.prototype);
  Object.assign(editor, { root, canvas });
  const previousDocument = globalThis.document;
  globalThis.document = { addEventListener() {} };
  try {
    editor.bind();
    assert.equal(typeof handlers.get("[data-delete-node]"), "function");
    assert.equal(typeof handlers.get("[data-reset-view]"), "function");
  } finally {
    globalThis.document = previousDocument;
  }
});

test("clearing selection updates the inspector and cancels pending connections", () => {
  const handlers = {};
  const canvas = {
    addEventListener: (event, handler) => { handlers[`canvas:${event}`] = handler; },
    setPointerCapture() {},
  };
  const root = {
    ownerDocument: {
      querySelector: (selector) => ({
        addEventListener: (event, handler) => { handlers[`${selector}:${event}`] = handler; },
      }),
    },
    querySelectorAll: () => [],
  };
  const editor = Object.create(CanvasEditor.prototype);
  const selections = [];
  Object.assign(editor, {
    root, canvas, world: {}, edgeLayer: {},
    state: { nodes: [{ id: "n" }], connections: [], selectedNodeId: "n" },
    pendingSource: { nodeId: "n", port: "value" },
    view: { x: 0, y: 0 },
    render() {},
    setStatus() {},
    notifySelection() { selections.push(this.state.selectedNodeId); },
  });
  const previousDocument = globalThis.document;
  const previousInput = globalThis.HTMLInputElement;
  const previousTextArea = globalThis.HTMLTextAreaElement;
  globalThis.document = { addEventListener: (event, handler) => { handlers[`document:${event}`] = handler; } };
  globalThis.HTMLInputElement = class {};
  globalThis.HTMLTextAreaElement = class {};
  try {
    editor.bind();
    handlers["[data-delete-node]:click"]();
    assert.equal(editor.pendingSource, null);
    assert.deepEqual(selections, [null]);

    editor.state = { nodes: [{ id: "n" }], connections: [], selectedNodeId: "n" };
    editor.pendingSource = { nodeId: "n", port: "value" };
    handlers["document:keydown"]({ key: "Delete", target: {}, preventDefault() {} });
    assert.equal(editor.pendingSource, null);
    assert.deepEqual(selections, [null, null]);

    editor.state = { nodes: [{ id: "n" }], connections: [], selectedNodeId: "n" };
    handlers["canvas:pointerdown"]({
      target: canvas, pointerId: 1, clientX: 0, clientY: 0,
    });
    assert.deepEqual(selections, [null, null, null]);
  } finally {
    globalThis.document = previousDocument;
    globalThis.HTMLInputElement = previousInput;
    globalThis.HTMLTextAreaElement = previousTextArea;
  }
});

test("node state operations add, move, select and delete nodes", { concurrency: true }, () => {
  let state = {
    nodes: [],
    connections: [],
    selectedNodeId: null,
  };

  state = addNode(state, {
    id: "node-1",
    componentType: "constant",
    componentVersion: "1",
    position: { x: 10, y: 20 },
  });
  assert.equal(state.nodes.length, 1);
  assert.equal(state.selectedNodeId, "node-1");

  state = moveNode(state, "node-1", 35, 45);
  assert.deepEqual(state.nodes[0].position, { x: 35, y: 45 });

  state = deleteSelected(state);
  assert.equal(state.nodes.length, 0);
  assert.equal(state.selectedNodeId, null);
});

test("rendered nodes use palette icons and preserve type and node ID", () => {
  class Element {
    constructor() {
      this.children = [];
      this.dataset = {};
      this.style = {};
      this.className = "";
      this.handlers = {};
      this.attributes = {};
    }
    appendChild(child) { this.children.push(child); }
    setAttribute(name, value) { this.attributes[name] = value; }
    addEventListener(type, handler) { this.handlers[type] = handler; }
    querySelectorAll() { return []; }
  }

  const previousDocument = globalThis.document;
  globalThis.document = { createElement: () => new Element(), addEventListener() {} };
  try {
    const editor = Object.create(CanvasEditor.prototype);
    editor.paletteIcons = paletteIcons();
    componentDescriptors.forEach((descriptor) => {
      const node = { id: `test-${descriptor.type}`, componentType: descriptor.type };
      const element = editor.createNodeElement({
        ...node,
        componentVersion: "1",
        position: { x: 40, y: 40 },
      });
      const header = element.children[0];
      assert.equal(header.className, "editor-node-header");
      assert.equal(header.children[0].attributes.name, editor.paletteIcons.get(descriptor.type));
      assert.equal(header.children[0].attributes["aria-hidden"], "true");
      assert.equal(header.children[1].children[0].textContent, descriptor.label);
      assert.equal(header.children[1].children[1].textContent, node.id);
      assert.equal(element.attributes["aria-label"], `${descriptor.label} node ${node.id}`);
    });
    const unknown = editor.createNodeElement({ id: "unknown-id", componentType: "unknown", componentVersion: "1" });
    assert.equal(unknown.children[0].children[0].children[0].textContent, "unknown");
    assert.equal(unknown.children[0].children[0].children[1].textContent, "unknown-id");
  } finally {
    globalThis.document = previousDocument;
  }
});

test("model metadata and submodels survive canvas import and export", () => {
  class Element {
    constructor() {
      this.children = [];
      this.dataset = {};
      this.style = {};
      this.attributes = {};
      this.className = "";
      this.classList = { toggle() {} };
    }
    appendChild(child) { this.children.push(child); }
    replaceChildren() { this.children = []; }
    setAttribute(name, value) { this.attributes[name] = value; }
    addEventListener() {}
    querySelectorAll() { return []; }
  }
  const previousDocument = globalThis.document;
  globalThis.document = {
    createElement: () => new Element(),
  };
  try {
    const model = {
      formatVersion: "1",
      id: "hierarchy",
      name: "Hierarchy",
      submodels: [{
        id: "double",
        version: "1",
        inputs: [{ name: "input", nodeId: "factor", port: "left", schema: { type: "number" } }],
        outputs: [{ name: "output", nodeId: "factor", port: "value", schema: { type: "number" } }],
        nodes: [{ id: "factor", componentType: "multiply", componentVersion: "1", config: {} }],
        connections: [],
      }],
      correlations: [{ name: "assets", version: "1", inputs: ["a"], matrix: [[1]] }],
      timeSeries: { version: "1", start: 0, step: 1, horizon: 2, unit: "days", maxPaths: 10, maxPoints: 3 },
      nodes: [{ id: "twice", componentType: "submodel", componentVersion: "1", config: { submodelId: "double", submodelVersion: "1" } }],
      connections: [],
      experiment: { seed: "42", replications: 1, outputs: [] },
    };
    const editor = Object.create(CanvasEditor.prototype);
    Object.assign(editor, { world: new Element(), edgeLayer: new Element(), paletteIcons: paletteIcons() });
    editor.loadModel(model);
    const exported = editor.getModel(model.experiment);
    assert.equal(exported.id, "hierarchy");
    assert.equal(exported.name, "Hierarchy");
    assert.deepEqual(exported.submodels, model.submodels);
    assert.deepEqual(exported.timeSeries, model.timeSeries);
    assert.deepEqual(exported.correlations, model.correlations);
    exported.timeSeries.unit = "changed";
    assert.equal(editor.getModel(model.experiment).timeSeries.unit, "days");
  } finally {
    globalThis.document = previousDocument;
  }
});

test("time-series model preserves selected outputs and includes path outputs", () => {
  const editor = Object.create(CanvasEditor.prototype);
  const model = importModel(readFileSync(new URL("../../../examples/inventory-stockout.json", import.meta.url), "utf8"));
  editor.modelMetadata = { timeSeries: model.timeSeries, experiment: model.experiment };
  editor.state = { nodes: model.nodes, connections: [] };
  setComponentDescriptors(canonicalDescriptors);
  const exported = editor.getModel({ seed: "42", replications: 3, outputs: [] });
  assert.ok(exported.experiment.outputs.includes("inventory/endingStock"));
  assert.ok(exported.experiment.outputs.includes("inventory/stockBalance"));
  editor.modelMetadata.experiment.outputs = [];
  assert.deepEqual(editor.getModel({ seed: "42", replications: 3, outputs: [] }).experiment.outputs, []);
  editor.modelMetadata.experiment.decimalPlaces = 6;
  assert.equal(editor.getModel({ decimalPlaces: 0 }).experiment.decimalPlaces, 0);
  const cleared = JSON.parse(JSON.stringify(editor.getModel({ decimalPlaces: undefined })));
  assert.equal(Object.hasOwn(cleared.experiment, "decimalPlaces"), false);
});

test("selecting a connection opens details without changing node or pending wiring state", () => {
  class Element {
    constructor() {
      this.children = [];
      this.dataset = {};
      this.attributes = {};
      this.className = "";
      this.handlers = {};
    }
    appendChild(child) { this.children.push(child); }
    replaceChildren() { this.children = []; }
    setAttribute(name, value) { this.attributes[name] = value; }
    addEventListener(name, handler) { this.handlers[name] = handler; }
  }

  const previousDocument = globalThis.document;
  globalThis.document = {
    createElementNS: () => new Element(),
  };
  try {
    const edgeLayer = new Element();
    const inspected = [];
    const editor = Object.create(CanvasEditor.prototype);
    Object.assign(editor, {
      state: {
        nodes: [{ id: "source", componentType: "constant" }, { id: "target", componentType: "multiply" }],
        connections: [{
          id: "edge-1",
          source: { nodeId: "source", port: "value" },
          target: { nodeId: "target", port: "left" },
        }],
        selectedNodeId: "target",
      },
      pendingSource: { nodeId: "source", port: "value" },
      edgeLayer,
      connectionInspector: { render(connection) { inspected.push(connection); } },
    });
    editor.getPortPosition = () => ({ x: 10, y: 20 });
    editor.renderEdges();

    const path = edgeLayer.children[0];
    assert.equal(path.dataset.connectionId, "edge-1");
    assert.equal(path.attributes.role, "button");
    path.handlers.click();
    assert.deepEqual(inspected, [editor.state.connections[0]]);
    assert.equal(editor.state.selectedNodeId, "target");
    assert.deepEqual(editor.pendingSource, { nodeId: "source", port: "value" });
  } finally {
    globalThis.document = previousDocument;
  }
});

test("checkout import renders saved event ports and connections without inventing edges", () => {
  class Element {
    constructor() {
      this.children = [];
      this.dataset = {};
      this.style = {};
      this.attributes = {};
      this.className = "";
      this.classList = {
        contains: (name) => this.className.split(" ").includes(name),
        toggle() {},
      };
    }
    appendChild(child) { this.children.push(child); }
    replaceChildren() { this.children = []; }
    setAttribute(name, value) { this.attributes[name] = value; }
    addEventListener() {}
    getBoundingClientRect() { return { left: 0, right: 100, top: 0, bottom: 20 }; }
    querySelectorAll(selector) {
      const descendants = this.children.flatMap((child) => [child, ...child.querySelectorAll(selector)]);
      return descendants.filter((child) => child.classList.contains(selector.slice(1)));
    }
  }

  const previousDocument = globalThis.document;
  globalThis.document = {
    createElement: () => new Element(),
    createElementNS: () => new Element(),
  };
  try {
    const model = importModel(readFileSync(new URL("../../../examples/checkout-queue.json", import.meta.url), "utf8"));
    const editor = Object.create(CanvasEditor.prototype);
    Object.assign(editor, { world: new Element(), edgeLayer: new Element(), paletteIcons: paletteIcons() });
    editor.loadModel(model);

    assert.deepEqual(model.connections.map(({ source, target }) => [source, target]), [
      [{ nodeId: "arrivals", port: "entity" }, { nodeId: "checkoutQueue", port: "entity" }],
      [{ nodeId: "checkoutQueue", port: "entity" }, { nodeId: "cashiers", port: "acquire" }],
      [{ nodeId: "cashiers", port: "acquired" }, { nodeId: "checkoutService", port: "entity" }],
      [{ nodeId: "checkoutService", port: "completed" }, { nodeId: "cashiers", port: "release" }],
    ]);
    assert.equal(editor.edgeLayer.children.length, model.connections.length);
    assert.equal(editor.world.querySelectorAll(".wds-node-icon").length, model.nodes.length);
    assert.equal(editor.world.querySelectorAll(".editor-port").length, 8);
    assert.deepEqual(editor.getModel(model.experiment).connections, model.connections);

    editor.loadModel({ ...model, connections: [] });
    assert.equal(editor.edgeLayer.children.length, 0);
    assert.deepEqual(editor.getModel(model.experiment).connections, []);
  } finally {
    globalThis.document = previousDocument;
  }
});

test("event connections are graph-routed and cannot connect to value ports", () => {
  const editor = Object.create(CanvasEditor.prototype);
  Object.assign(editor, {
    state: {
      nodes: [
        { id: "arrivals", componentType: "arrivalSource" },
        { id: "queue", componentType: "queue" },
        { id: "measure", componentType: "measure" },
        { id: "constant", componentType: "constant" },
      ],
      connections: [],
    },
    status: {},
    renderEdges() {},
  });
  editor.requestConnection({
    id: "event",
    source: { nodeId: "arrivals", port: "entity" },
    target: { nodeId: "queue", port: "entity" },
  });
  assert.equal(editor.state.connections.length, 1);
  assert.match(editor.status.textContent, /graph-routed/i);

  editor.requestConnection({
    id: "mixed",
    source: { nodeId: "arrivals", port: "entity" },
    target: { nodeId: "measure", port: "value" },
  });
  assert.equal(editor.state.connections.length, 1);
  assert.match(editor.status.textContent, /event.*value/i);

  editor.requestConnection({
    id: "mixed-reverse",
    source: { nodeId: "constant", port: "value" },
    target: { nodeId: "queue", port: "entity" },
  });
  assert.equal(editor.state.connections.length, 1);
  assert.match(editor.status.textContent, /event.*value/i);
});

test("port connections are stable and reject missing endpoints", { concurrency: true }, () => {
  let state = addNode({
    nodes: [],
    connections: [],
    selectedNodeId: null,
  }, {
    id: "source",
    componentType: "constant",
    componentVersion: "1",
    position: { x: 0, y: 0 },
  });
  state = addNode(state, {
    id: "target",
    componentType: "multiply",
    componentVersion: "1",
    position: { x: 100, y: 0 },
  });

  state = connectPorts(state, {
    id: "edge-1",
    source: { nodeId: "source", port: "value" },
    target: { nodeId: "target", port: "left" },
  });
  assert.equal(state.connections.length, 1);

  assert.throws(
    () => connectPorts(state, {
      id: "edge-2",
      source: { nodeId: "missing", port: "value" },
      target: { nodeId: "target", port: "left" },
    }),
    /missing endpoint/,
  );
});

test("one coordinate transform maps screen to world and zoom preserves a screen point", { concurrency: true }, () => {
  const view = { x: 100, y: -50, scale: 2 };
  assert.deepEqual(screenToWorld(view, 140, -10), { x: 20, y: 20 });

  const zoomed = zoomView(view, 0.5, 140, -10);
  assert.deepEqual(screenToWorld(zoomed, 140, -10), { x: 20, y: 20 });
  assert.equal(zoomed.scale, 1);
});

test("palette addition centers the entire rendered node at the current zoom", () => {
  const editor = Object.create(CanvasEditor.prototype);
  Object.assign(editor, {
    canvas: { getBoundingClientRect: () => ({ width: 208, height: 400 }) },
    world: {
      querySelectorAll: () => [{
        dataset: { nodeId: "constant-1" },
        getBoundingClientRect: () => ({ width: 300, height: 180 }),
      }],
    },
    view: { x: 10, y: 20, scale: 2 },
    state: { nodes: [], connections: [], selectedNodeId: null },
    addNode(type, position) {
      this.state = addNode(this.state, { id: "constant-1", componentType: type, position });
      return "constant-1";
    },
    renderNodes() {},
    renderEdges() {},
  });

  editor.addAtCenter("constant");
  assert.deepEqual(editor.state.nodes[0].position, { x: -28, y: 45 });
});

test("repeated node drags move the node without moving its ports independently", () => {
  class Element {
    constructor() {
      this.children = [];
      this.dataset = {};
      this.style = {};
      this.handlers = {};
      this.classList = {
        contains: (name) => this.className?.split(" ").includes(name),
        toggle() {},
      };
    }

    appendChild(child) { this.children.push(child); }
    setAttribute() {}
    addEventListener(type, handler) { this.handlers[type] = handler; }
    querySelectorAll(selector) {
      const descendants = this.children.flatMap((child) => [child, ...child.querySelectorAll(selector)]);
      if (selector === "[data-node-id]") return descendants.filter((child) => child.dataset.nodeId);
      if (selector === ".editor-node") return descendants.filter((child) => child.classList.contains("editor-node"));
      return [];
    }
  }

  const previousDocument = globalThis.document;
  globalThis.document = { createElement: () => new Element(), addEventListener() {} };
  try {
    const world = new Element();
    const canvas = new Element();
    canvas.getBoundingClientRect = () => ({ left: 0, top: 0 });
    canvas.setPointerCapture = () => {};
    canvas.releasePointerCapture = () => {};
    const root = {
      ownerDocument: { querySelector: () => new Element() },
      querySelectorAll: () => [],
    };
    const editor = Object.create(CanvasEditor.prototype);
    Object.assign(editor, {
      root, canvas, world, paletteIcons: paletteIcons(),
      edgeLayer: { replaceChildren() {} },
      view: { x: 10, y: 20, scale: 2 },
      state: {
        nodes: [{ id: "n", componentType: "constant", position: { x: 30, y: 40 } }],
        connections: [],
        selectedNodeId: null,
      },
    });
    editor.bind();
    editor.render();
    const node = world.children[0];
    const port = node.children[1].children[0];
    const drag = (startX, startY, endX, endY) => {
      node.handlers.pointerdown({
        target: node, pointerId: 1, clientX: startX, clientY: startY, stopPropagation() {},
      });
      canvas.handlers.pointermove({ pointerId: 1, clientX: endX, clientY: endY });
      canvas.handlers.pointerup({ pointerId: 1 });
    };

    drag(80, 110, 120, 130);
    assert.deepEqual(editor.state.nodes[0].position, { x: 50, y: 50 });
    assert.equal(node.style.transform, "translate(50px, 50px)");
    assert.equal(port.style.transform, undefined);
    drag(120, 130, 140, 150);
    assert.deepEqual(editor.state.nodes[0].position, { x: 60, y: 60 });
    assert.equal(node.style.transform, "translate(60px, 60px)");
    assert.equal(port.style.transform, undefined);
  } finally {
    globalThis.document = previousDocument;
  }
});

test("wire endpoints follow rendered port bounds in world coordinates", () => {
  const ports = [
    { dataset: { nodeId: "source", portName: "value", portDirection: "source" },
      getBoundingClientRect: () => ({ left: 260, right: 300, top: 160, bottom: 180 }) },
    { dataset: { nodeId: "target", portName: "left", portDirection: "target" },
      getBoundingClientRect: () => ({ left: 500, right: 540, top: 240, bottom: 260 }) },
  ];
  const editor = Object.create(CanvasEditor.prototype);
  editor.world = {
    querySelectorAll: () => ports,
    getBoundingClientRect: () => ({ left: 100, top: 60 }),
  };
  editor.view = { x: 30, y: -20, scale: 2 };
  editor.state = {
    nodes: [
      { id: "source", componentType: "constant", position: { x: 0, y: 0 } },
      { id: "target", componentType: "multiply", position: { x: 200, y: 100 } },
    ],
  };

  assert.deepEqual(editor.getPortPosition("source", "value", "source"), { x: 100, y: 55 });
  assert.deepEqual(editor.getPortPosition("target", "left", "target"), { x: 200, y: 95 });
  assert.equal(editor.getPortPosition("target", "missing", "target"), null);
});

test("connection layer is above nodes without intercepting pointer interactions", () => {
  const css = readFileSync(new URL("../../css/app.css", import.meta.url), "utf8");
  const edgeLayer = css.match(/\.edge-layer\s*\{([^}]*)\}/)?.[1];
  assert.ok(edgeLayer);
  assert.match(edgeLayer, /position:\s*absolute\s*;/);
  assert.match(edgeLayer, /z-index:\s*1\s*;/);
  assert.match(edgeLayer, /pointer-events:\s*none\s*;/);
});
