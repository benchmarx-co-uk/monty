import test from "node:test";
import assert from "node:assert/strict";

import {
  ConnectionInspector,
  ModelInspector,
  NodeInspector,
  compatibleSelectors,
  configFields,
  configFieldLabel,
  resolveSelector,
  schemasCompatible,
  validateConnection,
} from "./inspector.mjs";
import { componentDescriptors, setComponentDescriptors } from "../editor/canvas.mjs";

const numberSchema = { type: "number" };
const entitySchema = {
  type: "object",
  properties: { id: { type: "integer", minimum: 0 }, arrivalTime: { type: "integer", minimum: 0 } },
  required: ["id", "arrivalTime"],
};
setComponentDescriptors([
  { type: "arrivalSource", version: "1", label: "Arrival source", kind: "event", inputs: [], outputs: ["entity"], configSchema: { type: "object", properties: { count: { type: "integer", minimum: 1 }, interval: { type: "integer", minimum: 0 } }, required: ["count", "interval"] }, inputSchemas: {}, outputSchemas: { entity: entitySchema } },
  { type: "queue", version: "1", label: "Queue", kind: "event", inputs: ["entity"], outputs: ["entity"], configSchema: { type: "object", properties: { capacity: { type: "integer", minimum: 0 } } }, inputSchemas: { entity: entitySchema }, outputSchemas: { entity: entitySchema } },
  { type: "constant", version: "1", label: "Constant", kind: "value", inputs: [], outputs: ["value"], configSchema: { type: "object", properties: { value: numberSchema }, required: ["value"] }, inputSchemas: {}, outputSchemas: { value: numberSchema } },
]);

class TestElement {
  constructor(tagName) {
    this.tagName = tagName;
    this.name = "";
    this.children = [];
    this.dataset = {};
    this.attributes = {};
    this.handlers = {};
    this._text = "";
  }
  set textContent(value) { this._text = String(value); this.children = []; }
  get textContent() { return this._text + this.children.map((child) => child.textContent).join(""); }
  appendChild(child) { this.children.push(child); return child; }
  append(...children) { children.forEach((child) => this.appendChild(child)); }
  replaceChildren(...children) { this.children = []; this._text = ""; this.append(...children); }
  setAttribute(name, value) { this.attributes[name] = String(value); }
  addEventListener(name, handler) { this.handlers[name] = handler; }
  querySelector() { return null; }
}

function descendants(element) {
  return [element, ...element.children.flatMap(descendants)];
}

test("viewer shows the current node, editor schemas, entity fields and illustrative payload", () => {
  const previousDocument = globalThis.document;
  globalThis.document = { createElement: (tag) => new TestElement(tag) };
  try {
    const root = new TestElement("div");
    const content = new TestElement("div");
    const dialog = new TestElement("dialog");
    const drawer = {
      querySelector: () => content,
      shadowRoot: { querySelector: () => dialog },
      getAttribute: () => "Node and schemas",
      open() { this.opened = true; },
    };
    const changes = [];
    const inspector = new NodeInspector(root, componentDescriptors, (id, config) => changes.push([id, config]), () => "minutes", drawer);
    inspector.renderNode({
      id: "<customer-source>", componentType: "arrivalSource", componentVersion: "1",
      config: { count: 4, interval: 3 },
    });
    const inputs = descendants(root).filter((item) => item.tagName === "input");
    inputs[0].value = "6";
    inputs[0].handlers.input();
    inputs[1].value = "5";
    inputs[1].handlers.input();
    assert.deepEqual(changes.at(-1), ["<customer-source>", { count: 6, interval: 5 }]);
    descendants(root).find((item) => item.tagName === "button" && item.textContent === "Inspect node and schemas").handlers.click();
    assert.equal(drawer.opened, true);
    assert.equal(dialog.attributes["aria-label"], "Node and schemas");
    assert.match(content.textContent, /<customer-source>/);
    assert.match(content.textContent, /engine component registry/i);
    assert.match(content.textContent, /customer/i);
    assert.match(content.textContent, /arrivalTime.*integer.*required.*minimum 0/i);
    assert.match(content.textContent, /"interval": 5/);
    assert.match(content.textContent, /"arrivalTime": 0/);
    assert.ok(descendants(content).some((item) => item.attributes.heading === "Output: entity"));
    assert.ok(descendants(content).some((item) => item.tagName === "summary" && item.textContent === "JSON schema"));
  } finally {
    globalThis.document = previousDocument;
  }
});

test("unknown nodes report unavailable descriptors instead of invented schemas", () => {
  const previousDocument = globalThis.document;
  globalThis.document = { createElement: (tag) => new TestElement(tag) };
  try {
    const root = new TestElement("div");
    const inspector = new NodeInspector(root, componentDescriptors, () => {}, () => "", { content: new TestElement("div"), open() {} });
    inspector.renderNode({ id: "unknown", componentType: "missing", componentVersion: "2", config: {} });
    assert.match(root.textContent, /descriptor.*unavailable/i);
    assert.equal(descendants(root).some((item) => item.tagName === "button"), false);
  } finally {
    globalThis.document = previousDocument;
  }
});

test("model inspector shows metadata, experiment fields and navigable submodels", () => {
  const previousDocument = globalThis.document;
  globalThis.document = { createElement: (tag) => new TestElement(tag) };
  try {
    const root = new TestElement("div");
    const content = new TestElement("div");
    const dialog = new TestElement("dialog");
    const drawer = {
      querySelector: () => content,
      shadowRoot: { querySelector: () => dialog },
      getAttribute: () => "Model structure",
      open() { this.opened = true; },
    };
    const changes = [];
    const inspector = new ModelInspector(root, drawer, (patch) => changes.push(patch));
    inspector.setModel({
      formatVersion: "1",
      id: "hierarchy",
      name: "Hierarchy",
      nodes: [{ id: "twice", componentType: "submodel", componentVersion: "1", config: {} }],
      connections: [],
      submodels: [{
        id: "double",
        version: "1",
        inputs: [{ name: "input", nodeId: "factor", port: "left", schema: { type: "number" } }],
        outputs: [{ name: "output", nodeId: "factor", port: "value", schema: { type: "number" } }],
        nodes: [{ id: "factor", componentType: "multiply", componentVersion: "1", config: {} }],
        connections: [],
      }],
      experiment: {
        seed: "42",
        replications: 100,
        outputs: ["twice/output"],
        timeUnit: "minutes",
        decimalPlaces: 0,
        sweep: { parameters: [{ nodeId: "factor", path: "/value", name: "factor", values: [1, 2] }] },
      },
    });
    inspector.render();

    descendants(root).find((item) => item.tagName === "button" && item.textContent === "Inspect model structure").handlers.click();
    assert.equal(drawer.opened, true);
    assert.equal(dialog.attributes["aria-label"], "Model structure");
    assert.match(content.textContent, /Hierarchy/);
    assert.match(content.textContent, /formatVersion.*1/i);
    assert.match(content.textContent, /seed.*42/i);
    assert.match(content.textContent, /replications.*100/i);
    assert.match(content.textContent, /time unit.*minutes/i);
    assert.match(content.textContent, /decimal places.*0/i);
    assert.match(content.textContent, /twice\/output/);
    assert.match(content.textContent, /sweep/i);
    assert.match(content.textContent, /double/);
    assert.match(content.textContent, /input.*left.*number/i);
    assert.match(content.textContent, /output.*value.*number/i);

    const idInput = descendants(content).find((item) => item.tagName === "input" && item.attributes.name === "model-id");
    idInput.value = "renamed";
    idInput.handlers.input();
    assert.deepEqual(changes.at(-1), { id: "renamed" });

    const invalid = new ModelInspector(root, drawer, () => {}, () => {
      throw new Error("Decimal places must be an integer between 0 and 12.");
    });
    invalid.open();
    assert.match(content.textContent, /Unable to inspect model.*decimal places/i);
  } finally {
    globalThis.document = previousDocument;
  }
});

test("only event time settings use the model time unit", () => {
  assert.equal(configFieldLabel("arrivalSource", "interval", "minutes"), "interval (minutes)");
  assert.equal(configFieldLabel("service", "duration", ""), "duration (time units)");
  assert.equal(configFieldLabel("queue", "capacity", "minutes"), "capacity");
  assert.equal(configFieldLabel("constant", "value", "minutes"), "value");
});

test("typed config fields describe required properties", { concurrency: true }, () => {
  const fields = configFields({
    type: "object",
    properties: {
      value: { type: "number", minimum: 0 },
      enabled: { type: "boolean" },
    },
    required: ["value"],
  });

  assert.deepEqual(fields, [
    { name: "value", type: "number", required: true, minimum: 0, maximum: undefined },
    { name: "enabled", type: "boolean", required: false, minimum: undefined, maximum: undefined },
  ]);
});

test("object-to-scalar wiring offers only compatible field selectors", { concurrency: true }, () => {
  const source = {
    type: "object",
    properties: {
      amount: { type: "integer" },
      label: { type: "string" },
      nested: { type: "object", properties: { value: { type: "number" } } },
    },
  };
  const target = { type: "number" };

  assert.deepEqual(compatibleSelectors(source, target), [
    { selector: "/amount", label: "amount", type: "integer" },
    { selector: "/nested/value", label: "nested/value", type: "number" },
  ]);
  assert.deepEqual(
    validateConnection(source, target, "/amount"),
    { valid: true, resolvedType: "integer" },
  );
  assert.equal(validateConnection(source, target, "/label").valid, false);
  assert.equal(validateConnection(source, target, "").valid, false);
});

test("schema compatibility follows integer-number and structural rules", { concurrency: true }, () => {
  assert.equal(schemasCompatible({ type: "integer" }, { type: "number" }), true);
  assert.equal(schemasCompatible({ type: "number" }, { type: "integer" }), false);
  assert.equal(schemasCompatible({ type: "string" }, { type: "number" }), false);
  assert.equal(schemasCompatible(
    { type: "object", properties: { extra: { type: "string" }, value: { type: "integer" } } },
    { type: "object", properties: { value: { type: "number" } }, required: ["value"] },
  ), true);
});

test("connection inspector resolves scalar selectors and shows both endpoints", () => {
  const previousDocument = globalThis.document;
  globalThis.document = { createElement: (tag) => new TestElement(tag) };
  try {
    const sourceSchema = {
      type: "object",
      properties: { amount: { type: "integer" }, nested: { type: "object", properties: { value: { type: "number" } } } },
    };
    const targetSchema = { type: "number" };
    assert.deepEqual(resolveSelector(sourceSchema, "/nested/value"), {
      type: "number",
    });

    const root = new TestElement("div");
    const content = new TestElement("div");
    const dialog = new TestElement("dialog");
    const drawer = {
      querySelector: () => content,
      shadowRoot: { querySelector: () => dialog },
      getAttribute: () => "Graph connection",
      open() { this.opened = true; },
    };
    const inspector = new ConnectionInspector(root, componentDescriptors, drawer);
    inspector.render({
      id: "edge-1",
      source: { nodeId: "source", port: "payload" },
      target: { nodeId: "target", port: "value" },
      selector: "/nested/value",
    }, {
      source: { id: "source", componentType: "basket", componentVersion: "1" },
      target: { id: "target", componentType: "multiply", componentVersion: "1" },
      sourceSchema,
      targetSchema,
    });

    assert.match(root.textContent, /inspect graph connection/i);
    descendants(root).find((item) => item.tagName === "button" && item.textContent === "Inspect graph connection").handlers.click();
    assert.equal(drawer.opened, true);
    assert.equal(dialog.attributes["aria-label"], "Graph connection");
    assert.match(content.textContent, /edge-1/);
    assert.match(content.textContent, /source.*payload/i);
    assert.match(content.textContent, /target.*value/i);
    assert.match(content.textContent, /\/nested\/value/);
    assert.match(content.textContent, /resolved.*number/i);
  } finally {
    globalThis.document = previousDocument;
  }
});
