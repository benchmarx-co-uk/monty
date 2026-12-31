export function configFields(configSchema) {
  if (!configSchema?.properties) return [];
  const required = new Set(configSchema.required || []);
  return Object.entries(configSchema.properties).map(([name, schema]) => ({
    name,
    type: schema.type,
    required: required.has(name),
    minimum: schema.minimum,
    maximum: schema.maximum,
  }));
}

export function configFieldLabel(componentType, fieldName, timeUnit) {
  const isTime = (componentType === "arrivalSource" && fieldName === "interval")
    || (componentType === "service" && fieldName === "duration");
  return isTime ? `${fieldName} (${timeUnit || "time units"})` : fieldName;
}

export function schemasCompatible(source, target) {
  if (!source || !target) return false;
  if (source.type === "integer" && target.type === "number") return true;
  if (source.type !== target.type) return false;
  if (target.type === "object") {
    for (const name of target.required || []) {
      const sourceProperty = source.properties?.[name];
      const targetProperty = target.properties?.[name];
      if (!sourceProperty || !targetProperty || !schemasCompatible(sourceProperty, targetProperty)) {
        return false;
      }
    }
  }
  if (target.type === "array") {
    return schemasCompatible(source.items, target.items);
  }
  return true;
}

function escapePointerSegment(segment) {
  return String(segment).replace(/~/g, "~0").replace(/\//g, "~1");
}

export function compatibleSelectors(source, target) {
  if (source?.type !== "object" || !source.properties) return [];
  const selectors = [];
  const visit = (schema, prefix) => {
    for (const [name, property] of Object.entries(schema.properties || {})) {
      const selector = `${prefix}/${escapePointerSegment(name)}`;
      if (property.type === "object") {
        visit(property, selector);
      } else if (schemasCompatible(property, target)) {
        selectors.push({ selector, label: selector.slice(1).replaceAll("/", "/"), type: property.type });
      }
    }
  };
  visit(source, "");
  return selectors;
}

export function resolveSelector(source, selector) {
  if (!selector?.startsWith("/")) return null;
  let current = source;
  for (const encoded of selector.slice(1).split("/")) {
    const name = encoded.replace(/~1/g, "/").replace(/~0/g, "~");
    if (current?.type !== "object" || !current.properties?.[name]) return null;
    current = current.properties[name];
  }
  return current;
}

export class ConnectionInspector {
  constructor(root, descriptors, drawer) {
    this.root = root;
    this.descriptors = descriptors;
    this.drawer = drawer;
    this.connection = null;
    this.details = null;
  }

  setDescriptors(descriptors) {
    this.descriptors = descriptors;
  }

  render(connection, details) {
    this.connection = connection || null;
    this.details = details || null;
    this.root.replaceChildren();
    if (!connection) {
      this.root.appendChild(textElement("p", "Select a connection to inspect it."));
      return;
    }
    const inspect = textElement("button", "Inspect graph connection");
    inspect.type = "button";
    inspect.className = "wds-btn wds-btn--secondary wds-btn--sm";
    inspect.addEventListener("click", () => this.open());
    this.root.appendChild(inspect);
  }

  open() {
    if (!this.connection || !this.details) return;
    const content = this.drawer.querySelector("[data-connection-content]");
    content.replaceChildren();
    const { source, target, sourceSchema, targetSchema } = this.details;
    const panel = document.createElement("wds-resource-panel");
    panel.setAttribute("heading", `Connection ${this.connection.id}`);
    panel.setAttribute("no-edit", "");
    panel.setAttribute("no-delete", "");

    const endpointList = document.createElement("dl");
    endpointList.className = "wds-detail-list";
    for (const [label, value] of [
      ["Connection ID", this.connection.id],
      ["Source", `${source?.id || "unknown"} / ${this.connection.source.port}`],
      ["Target", `${target?.id || "unknown"} / ${this.connection.target.port}`],
      ["Selector", this.connection.selector || "none"],
    ]) {
      const row = document.createElement("div");
      row.className = "wds-detail-row";
      row.append(textElement("dt", label), textElement("dd", value));
      endpointList.appendChild(row);
    }
    panel.appendChild(endpointList);
    panel.appendChild(textElement("p", "This view is read-only. It does not alter node selection or pending port wiring."));

    const accordion = document.createElement("wds-accordion");
    accordion.setAttribute("multiple", "");
    accordion.appendChild(schemaSection("Source schema", sourceSchema));
    accordion.appendChild(schemaSection("Target schema", targetSchema));
    if (this.connection.selector) {
      const resolved = resolveSelector(sourceSchema, this.connection.selector);
      panel.appendChild(textElement("p", `Resolved: ${this.connection.selector} -> ${resolved?.type || "unresolved"}`));
      accordion.appendChild(schemaSection(
        `Resolved selector: ${this.connection.selector} (${resolved?.type || "unresolved"})`,
        resolved,
      ));
      if (!resolved) {
        panel.appendChild(textElement("p", "Warning: this selector does not resolve in the source schema."));
      }
    } else {
      const item = document.createElement("wds-accordion-item");
      item.setAttribute("heading", "Resolved selector");
      item.appendChild(textElement("p", "No selector is used for this connection."));
      accordion.appendChild(item);
    }
    panel.appendChild(accordion);
    content.appendChild(panel);
    this.drawer.shadowRoot.querySelector("dialog").setAttribute("aria-label", this.drawer.getAttribute("heading"));
    this.drawer.open();
  }
}

export class ModelInspector {
  constructor(root, drawer, onChange, getModel = null) {
    this.root = root;
    this.drawer = drawer;
    this.onChange = onChange;
    this.getModel = getModel;
    this.model = null;
  }

  setModel(model) {
    this.model = model ? JSON.parse(JSON.stringify(model)) : null;
  }

  render() {
    this.root.replaceChildren();
    const inspect = textElement("button", "Inspect model structure");
    inspect.type = "button";
    inspect.className = "wds-btn wds-btn--secondary wds-btn--sm";
    inspect.addEventListener("click", () => this.open());
    this.root.appendChild(inspect);
  }

  open() {
    const content = this.drawer.querySelector("[data-model-content]");
    content.replaceChildren();
    try {
      if (this.getModel) this.model = this.getModel();
    } catch (error) {
      content.appendChild(textElement("p", `Unable to inspect model: ${error.message}`));
      this.drawer.shadowRoot.querySelector("dialog").setAttribute("aria-label", this.drawer.getAttribute("heading"));
      this.drawer.open();
      return;
    }
    const model = this.model;
    if (!model) {
      content.appendChild(textElement("p", "No model is loaded."));
    } else {
      const panel = document.createElement("wds-resource-panel");
      panel.setAttribute("heading", "Model metadata");
      panel.setAttribute("no-edit", "");
      panel.setAttribute("no-delete", "");
      const identity = document.createElement("dl");
      identity.className = "wds-detail-list";
      for (const [label, value] of [
        ["formatVersion", model.formatVersion || "unspecified"],
        ["ID", model.id || "mimic-model"],
        ["Name", model.name || "MIMIC Model"],
        ["Nodes", String(model.nodes?.length || 0)],
        ["Connections", String(model.connections?.length || 0)],
      ]) {
        const row = document.createElement("div");
        row.className = "wds-detail-row";
        row.append(textElement("dt", label), textElement("dd", value));
        identity.appendChild(row);
      }
      panel.appendChild(identity);
      panel.appendChild(this.editField("model-id", "Model ID", model.id || "", "id"));
      panel.appendChild(this.editField("model-name", "Model name", model.name || "", "name"));

      const accordion = document.createElement("wds-accordion");
      accordion.setAttribute("multiple", "");
      const experiment = model.experiment || {};
      const experimentItem = document.createElement("wds-accordion-item");
      experimentItem.setAttribute("heading", "Experiment");
      const experimentRows = [
        ["Seed", experiment.seed || "unspecified"],
        ["Replications", String(experiment.replications ?? "unspecified")],
        ["Time unit", experiment.timeUnit || "generic time units"],
        ["Decimal places", experiment.decimalPlaces == null ? "application default" : String(experiment.decimalPlaces)],
        ["Outputs", experiment.outputs?.length ? experiment.outputs.join(", ") : "none"],
        ["Percentiles", experiment.percentiles?.length ? experiment.percentiles.join(", ") : "default P25, P50, P75, P95"],
        ["Maximum retained samples", experiment.maxSamples ? String(experiment.maxSamples) : "default 1,000,000"],
      ];
      for (const [label, value] of experimentRows) {
        experimentItem.append(textElement("p", `${label}: ${value}`));
      }
      if (experiment.sweep) {
        experimentItem.appendChild(textElement("p", "Sweep: inspectable parameter metadata; sweep editing is unsupported in the workbench."));
        experimentItem.appendChild(jsonBlock(experiment.sweep));
      } else {
        experimentItem.appendChild(textElement("p", "Sweep: none."));
      }
      accordion.appendChild(experimentItem);

      const submodels = model.submodels || [];
      if (submodels.length === 0) {
        const item = document.createElement("wds-accordion-item");
        item.setAttribute("heading", "Submodels");
        item.appendChild(textElement("p", "No submodel definitions are present."));
        accordion.appendChild(item);
      } else {
        for (const submodel of submodels) {
          const item = document.createElement("wds-accordion-item");
          item.setAttribute("heading", `Submodel: ${submodel.id} v${submodel.version}`);
          item.appendChild(textElement("p", `ID: ${submodel.id}; version: ${submodel.version}; nodes: ${submodel.nodes?.length || 0}; connections: ${submodel.connections?.length || 0}.`));
          item.appendChild(textElement("h4", "Inputs"));
          for (const input of submodel.inputs || []) {
            item.appendChild(textElement("p", `${input.name}: ${input.nodeId}/${input.port}; ${input.schema?.type || "unspecified"} schema.`));
            item.appendChild(jsonBlock(input.schema));
          }
          item.appendChild(textElement("h4", "Outputs"));
          for (const output of submodel.outputs || []) {
            item.appendChild(textElement("p", `${output.name}: ${output.nodeId}/${output.port}; ${output.schema?.type || "unspecified"} schema.`));
            item.appendChild(jsonBlock(output.schema));
          }
          item.appendChild(textElement("p", "Internal nodes and connections are retained and inspectable as raw JSON; separate navigation for nested submodel definitions is unsupported."));
          item.appendChild(jsonBlock({ nodes: submodel.nodes || [], connections: submodel.connections || [] }));
          accordion.appendChild(item);
        }
      }
      panel.appendChild(accordion);
      content.appendChild(panel);
    }
    this.drawer.shadowRoot.querySelector("dialog").setAttribute("aria-label", this.drawer.getAttribute("heading"));
    this.drawer.open();
  }

  editField(name, label, value, key) {
    const wrapper = document.createElement("label");
    wrapper.className = "inspector-field";
    wrapper.appendChild(textElement("span", label));
    const input = document.createElement("input");
    input.name = name;
    input.setAttribute("name", name);
    input.value = value;
    input.addEventListener("input", () => this.onChange({ [key]: input.value }));
    wrapper.appendChild(input);
    return wrapper;
  }
}

export function validateConnection(source, target, selector = "") {
  let resolved = source;
  if (source?.type === "object" && target?.type !== "object") {
    if (!selector) return { valid: false, message: "object-to-scalar connections require a field selector" };
    resolved = resolveSelector(source, selector);
    if (!resolved) return { valid: false, message: `selector ${selector} does not resolve` };
  }
  if (!schemasCompatible(resolved, target)) {
    return {
      valid: false,
      message: `incompatible schemas ${resolved?.type || "unknown"} -> ${target?.type || "unknown"}`,
    };
  }
  return { valid: true, resolvedType: resolved.type };
}

function textElement(tag, text) {
  const element = document.createElement(tag);
  element.textContent = text;
  return element;
}

function jsonBlock(value) {
  const pre = textElement("pre", JSON.stringify(value, null, 2));
  pre.className = "wds-schema-json";
  return pre;
}

function schemaSection(title, schema, { entity = false, timeUnit = "" } = {}) {
  const item = document.createElement("wds-accordion-item");
  item.setAttribute("heading", title);
  if (!schema) {
    item.appendChild(textElement("p", "Schema unavailable in the engine component descriptors."));
    return item;
  }
  item.appendChild(textElement("p", `Type: ${schema.type || "unspecified"}`));
  if (entity) {
    item.appendChild(textElement("p", "An entity is an item moving through the simulation, such as a customer in the checkout example."));
  }
  const fields = configFields(schema);
  if (schema.type === "object" && fields.length === 0) {
    item.appendChild(textElement("p", "No fields are defined in this schema."));
  } else if (fields.length) {
    const list = document.createElement("ul");
    for (const field of fields) {
      const constraints = [
        field.type || "type unspecified",
        field.required ? "required" : "optional",
        ...(field.minimum !== undefined ? [`minimum ${field.minimum}`] : []),
        ...(field.maximum !== undefined ? [`maximum ${field.maximum}`] : []),
      ];
      let description = "";
      if (entity && field.name === "id") description = " — identifies the entity within a replication.";
      if (entity && field.name === "arrivalTime") description = ` — simulated arrival time (${timeUnit || "time units"}).`;
      list.appendChild(textElement("li", `${field.name}: ${constraints.join(", ")}${description}`));
    }
    item.appendChild(list);
  }
  const details = document.createElement("details");
  details.append(textElement("summary", "JSON schema"), jsonBlock(schema));
  item.appendChild(details);
  if (entity) {
    item.append(textElement("p", "Illustrative payload (not a recorded result):"), jsonBlock({ id: 1, arrivalTime: 0 }));
  } else if (schema.type === "number") {
    item.append(textElement("p", "Illustrative value (not a recorded result):"), jsonBlock(0));
  }
  return item;
}

function renderSchemaViewer(root, node, descriptor, timeUnit) {
  const panel = document.createElement("wds-resource-panel");
  panel.setAttribute("heading", "Selected node");
  panel.setAttribute("no-edit", "");
  panel.setAttribute("no-delete", "");
  const identity = document.createElement("dl");
  identity.className = "wds-detail-list";
  for (const [label, value] of [["ID", node.id], ["Component", descriptor.label], ["Type", node.componentType], ["Version", node.componentVersion]]) {
    const row = document.createElement("div");
    row.className = "wds-detail-row";
    row.append(textElement("dt", label), textElement("dd", value));
    identity.appendChild(row);
  }
  panel.appendChild(identity);
  panel.appendChild(textElement("p", "Schemas below come from the engine component registry; the runtime is the authority."));
  panel.appendChild(textElement("h3", "Current configuration"));
  panel.appendChild(jsonBlock(node.config || {}));
  const accordion = document.createElement("wds-accordion");
  accordion.setAttribute("multiple", "");
  accordion.appendChild(schemaSection("Configuration schema", descriptor.configSchema));
  for (const [direction, ports, schemas] of [
    ["Input", descriptor.inputs, descriptor.inputSchemas],
    ["Output", descriptor.outputs, descriptor.outputSchemas],
  ]) {
    if (!ports.length) {
      panel.appendChild(textElement("p", `No ${direction.toLowerCase()} ports.`));
    }
    for (const port of ports) {
      accordion.appendChild(schemaSection(`${direction}: ${port}`, schemas?.[port], {
        entity: descriptor.kind === "event",
        timeUnit,
      }));
    }
  }
  panel.appendChild(accordion);
  root.replaceChildren(panel);
}

export class NodeInspector {
  constructor(root, descriptors, onConfigChange, getTimeUnit = () => "", schemaViewer = null) {
    this.root = root;
    this.descriptors = descriptors;
    this.onConfigChange = onConfigChange;
    this.getTimeUnit = getTimeUnit;
    this.schemaViewer = schemaViewer;
    this.selectedNode = null;
  }

  setDescriptors(descriptors) {
    this.descriptors = descriptors;
  }

  renderNode(node) {
    this.selectedNode = node || null;
    this.root.replaceChildren();
    if (!node) {
      const empty = document.createElement("p");
      empty.textContent = "Select a node to edit its typed config.";
      this.root.appendChild(empty);
      return;
    }
    const descriptor = this.descriptors.find((item) =>
      item.type === node.componentType && item.version === node.componentVersion);
    const heading = document.createElement("h2");
    heading.textContent = descriptor?.label || node.componentType;
    this.root.append(heading);

    if (!descriptor) {
      this.root.appendChild(textElement("p", "Component descriptor unavailable for this type and version."));
      return;
    }

    if (this.schemaViewer) {
      const inspect = textElement("button", "Inspect node and schemas");
      inspect.type = "button";
      inspect.className = "wds-btn wds-btn--secondary wds-btn--sm";
      inspect.addEventListener("click", () => {
        renderSchemaViewer(this.schemaViewer.querySelector("[data-schema-content]"), this.selectedNode, descriptor, this.getTimeUnit());
        // The WDS drawer does not currently name its internal dialog.
        this.schemaViewer.shadowRoot.querySelector("dialog").setAttribute("aria-label", this.schemaViewer.getAttribute("heading"));
        this.schemaViewer.open();
      });
      this.root.appendChild(inspect);
    }

    const form = document.createElement("form");
    form.addEventListener("submit", (event) => event.preventDefault());
    for (const field of configFields(descriptor?.configSchema)) {
      const label = document.createElement("label");
      label.className = "inspector-field";
      const name = document.createElement("span");
      name.textContent = configFieldLabel(node.componentType, field.name, this.getTimeUnit());
      label.appendChild(name);

      const input = document.createElement("input");
      input.name = field.name;
      input.required = field.required;
      if (field.type === "number" || field.type === "integer") {
        input.type = "number";
        input.step = field.type === "integer" ? "1" : "any";
        if (field.minimum !== undefined) input.min = String(field.minimum);
        if (field.maximum !== undefined) input.max = String(field.maximum);
      } else if (field.type === "boolean") {
        input.type = "checkbox";
      } else {
        input.type = "text";
      }
      if (field.type === "boolean") {
        input.checked = Boolean(node.config?.[field.name]);
      } else {
        input.value = node.config?.[field.name] ?? "";
      }
      input.addEventListener("input", () => {
        const next = { ...(this.selectedNode.config || {}) };
        if (field.type === "boolean") {
          next[field.name] = input.checked;
        } else if (field.type === "number" || field.type === "integer") {
          next[field.name] = input.value === "" ? "" : Number(input.value);
        } else {
          next[field.name] = input.value;
        }
        this.selectedNode = { ...this.selectedNode, config: next };
        this.onConfigChange(node.id, next);
      });
      label.appendChild(input);
      form.appendChild(label);
    }
    this.root.appendChild(form);
  }

  requestObjectConnection(connection, selectors, onConnect) {
    this.root.querySelector("[data-connection-selector]")?.remove();
    const section = document.createElement("section");
    section.dataset.connectionSelector = "";
    section.className = "inspector-connection";
    const label = document.createElement("label");
    label.textContent = "Compatible field";
    const select = document.createElement("select");
    for (const option of selectors) {
      const element = document.createElement("option");
      element.value = option.selector;
      element.textContent = `${option.label} (${option.type})`;
      select.appendChild(element);
    }
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = "Connect";
    button.addEventListener("click", () => onConnect(select.value));
    label.append(select);
    section.append(label, button);
    this.root.appendChild(section);
  }

  clearConnectionRequest() {
    this.root.querySelector("[data-connection-selector]")?.remove();
  }
}
