import { compatibleSelectors, validateConnection } from "../inspector/inspector.mjs?v=display-precision-1";

export let componentDescriptors = [];

export function setComponentDescriptors(descriptors) {
  if (!Array.isArray(descriptors)) {
    throw new Error("component descriptors must be an array");
  }
  componentDescriptors = descriptors.map((descriptor) => ({
    ...descriptor,
    inputs: Array.isArray(descriptor.inputs) ? [...descriptor.inputs] : [],
    outputs: Array.isArray(descriptor.outputs) ? [...descriptor.outputs] : [],
    inputSchemas: { ...(descriptor.inputSchemas || {}) },
    outputSchemas: { ...(descriptor.outputSchemas || {}) },
  }));
}

function pathPorts(descriptor) {
  return (descriptor?.outputs || []).filter((port) =>
    descriptor.outputSchemas?.[port]?.type === "array"
      && descriptor.outputSchemas[port].items?.type === "number");
}

export function componentHasPathOutput(type) {
  return pathPorts(componentDescriptors.find((descriptor) => descriptor.type === type)).length > 0;
}

export function requireTimeSeriesGrid(model) {
  if (!model.timeSeries && model.nodes.some((node) => componentHasPathOutput(node.componentType))) {
    throw new Error("Enable the time-series grid for path-producing components.");
  }
}

export function addNode(state, node) {
  if (!node || !node.id) {
    throw new Error("missing node id");
  }
  if (state.nodes.some((item) => item.id === node.id)) {
    throw new Error("duplicate node id");
  }
  return {
    ...state,
    nodes: [...state.nodes, {
      ...node,
      position: {
        x: Number(node.position?.x || 0),
        y: Number(node.position?.y || 0),
      },
    }],
    selectedNodeId: node.id,
  };
}

export function moveNode(state, nodeId, x, y) {
  if (!state.nodes.some((node) => node.id === nodeId)) {
    throw new Error("missing node endpoint");
  }
  return {
    ...state,
    nodes: state.nodes.map((node) => node.id === nodeId
      ? { ...node, position: { x, y } }
      : node),
  };
}

export function deleteSelected(state) {
  if (!state.selectedNodeId) {
    return state;
  }
  const nodeId = state.selectedNodeId;
  return {
    ...state,
    nodes: state.nodes.filter((node) => node.id !== nodeId),
    connections: state.connections.filter((connection) =>
      connection.source.nodeId !== nodeId && connection.target.nodeId !== nodeId),
    selectedNodeId: null,
  };
}

export function connectPorts(state, connection) {
  const sourceExists = state.nodes.some((node) => node.id === connection.source?.nodeId);
  const targetExists = state.nodes.some((node) => node.id === connection.target?.nodeId);
  if (!sourceExists || !targetExists) {
    throw new Error("missing endpoint");
  }
  if (connection.source.nodeId === connection.target.nodeId) {
    throw new Error("a node cannot connect to itself");
  }
  if (state.connections.some((item) =>
    item.source.nodeId === connection.source.nodeId
    && item.source.port === connection.source.port
    && item.target.nodeId === connection.target.nodeId
    && item.target.port === connection.target.port)) {
    return state;
  }
  return {
    ...state,
    connections: [...state.connections, connection],
  };
}

export function screenToWorld(view, screenX, screenY) {
  return {
    x: (screenX - view.x) / view.scale,
    y: (screenY - view.y) / view.scale,
  };
}

export function zoomView(view, scale, screenX, screenY) {
  const world = screenToWorld(view, screenX, screenY);
  const nextScale = Math.max(0.25, Math.min(2.5, view.scale * scale));
  return {
    x: screenX - world.x * nextScale,
    y: screenY - world.y * nextScale,
    scale: nextScale,
  };
}

export class CanvasEditor {
  constructor(root, options = {}) {
    this.root = root;
    this.canvas = root.querySelector("[data-editor-canvas]");
    this.world = root.querySelector("[data-editor-world]");
    this.edgeLayer = root.querySelector("[data-edge-layer]");
    this.status = root.querySelector("[data-editor-status]");
    this.paletteIcons = new Map([...root.querySelectorAll("[data-component-type]")].map((button) => [
      button.dataset.componentType,
      button.querySelector("wds-icon")?.getAttribute("name"),
    ]));
    this.view = { x: 0, y: 0, scale: 1 };
    this.state = { nodes: [], connections: [], selectedNodeId: null };
    this.pendingSource = null;
    this.drag = null;
    this.sequence = 1;
    this.modelMetadata = {
      formatVersion: "1",
      id: "mimic-model",
      name: "MIMIC Model",
      submodels: [],
      experiment: null,
    };
    this.inspector = options.inspector || null;
    this.connectionInspector = options.connectionInspector || null;
    this.onPathNodeAdded = options.onPathNodeAdded || null;
    this.bind();
    this.render();
  }

  bind() {
    this.root.querySelectorAll("[data-component-type]").forEach((button) => {
      button.addEventListener("click", () => this.addAtCenter(button.dataset.componentType));
      button.addEventListener("dragstart", (event) => {
        event.dataTransfer.setData("text/plain", button.dataset.componentType);
      });
    });

    this.canvas.addEventListener("dragover", (event) => event.preventDefault());
    this.canvas.addEventListener("drop", (event) => {
      event.preventDefault();
      const type = event.dataTransfer.getData("text/plain");
      if (!type) return;
      const rect = this.canvas.getBoundingClientRect();
      const point = screenToWorld(this.view, event.clientX - rect.left, event.clientY - rect.top);
      this.addNode(type, point);
    });

    this.canvas.addEventListener("pointerdown", (event) => {
      if (event.target === this.canvas || event.target === this.world || event.target === this.edgeLayer) {
        this.state = { ...this.state, selectedNodeId: null };
        this.pendingSource = null;
        this.drag = {
          mode: "pan",
          pointerId: event.pointerId,
          startX: event.clientX,
          startY: event.clientY,
          viewX: this.view.x,
          viewY: this.view.y,
        };
        this.canvas.setPointerCapture(event.pointerId);
        this.render();
        this.notifySelection();
      }
    });

    this.canvas.addEventListener("pointermove", (event) => {
      if (!this.drag) return;
      if (this.drag.mode === "pan") {
        this.view.x = this.drag.viewX + event.clientX - this.drag.startX;
        this.view.y = this.drag.viewY + event.clientY - this.drag.startY;
        this.applyView();
      } else if (this.drag.mode === "node") {
        const rect = this.canvas.getBoundingClientRect();
        const point = screenToWorld(this.view, event.clientX - rect.left, event.clientY - rect.top);
        this.state = moveNode(this.state, this.drag.nodeId, point.x - this.drag.offsetX, point.y - this.drag.offsetY);
        this.renderNodes();
        this.renderEdges();
      }
    });

    const finishDrag = (event) => {
      if (this.drag?.pointerId === event.pointerId) {
        this.drag = null;
        this.canvas.releasePointerCapture(event.pointerId);
      }
    };
    this.canvas.addEventListener("pointerup", finishDrag);
    this.canvas.addEventListener("pointercancel", finishDrag);

    this.canvas.addEventListener("wheel", (event) => {
      event.preventDefault();
      const rect = this.canvas.getBoundingClientRect();
      const factor = event.deltaY < 0 ? 1.1 : 0.9;
      this.view = zoomView(this.view, factor, event.clientX - rect.left, event.clientY - rect.top);
      this.applyView();
    }, { passive: false });

    this.root.ownerDocument.querySelector("[data-delete-node]").addEventListener("click", () => {
      this.state = deleteSelected(this.state);
      this.pendingSource = null;
      this.render();
      this.notifySelection();
      this.setStatus("Node deleted.");
    });

    this.root.ownerDocument.querySelector("[data-reset-view]").addEventListener("click", () => {
      this.view = { x: 0, y: 0, scale: 1 };
      this.applyView();
    });

    document.addEventListener("keydown", (event) => {
      if ((event.key === "Delete" || event.key === "Backspace") && this.state.selectedNodeId) {
        if (event.target instanceof HTMLInputElement || event.target instanceof HTMLTextAreaElement) return;
        event.preventDefault();
        this.state = deleteSelected(this.state);
        this.pendingSource = null;
        this.render();
        this.notifySelection();
      }
    });
  }

  addAtCenter(type) {
    const rect = this.canvas.getBoundingClientRect();
    const point = screenToWorld(this.view, rect.width / 2, rect.height / 2);
    const nodeId = this.addNode(type, point);
    if (!nodeId) return;
    const element = [...this.world.querySelectorAll(".editor-node")]
      .find((node) => node.dataset.nodeId === nodeId);
    const nodeRect = element.getBoundingClientRect();
    this.state = moveNode(this.state, nodeId,
      point.x - nodeRect.width / (2 * this.view.scale),
      point.y - nodeRect.height / (2 * this.view.scale));
    this.renderNodes();
    this.renderEdges();
  }

  addNode(type, position) {
    const descriptor = componentDescriptors.find((item) => item.type === type);
    if (!descriptor) {
      this.setStatus(componentDescriptors.length === 0
        ? "Component descriptors are loading or unavailable."
        : `Unknown component: ${type}`);
      return;
    }
    const nodeId = `${type}-${this.sequence++}`;
    const config = {};
    for (const [name, schema] of Object.entries(descriptor.configSchema?.properties || {})) {
      if (schema.type === "number" || schema.type === "integer") {
        config[name] = Math.max(name === "maximum" ? 1 : 0, schema.minimum ?? -Infinity);
      } else if (schema.type === "string") {
        config[name] = schema.enum?.[0] || "eq";
      } else if (schema.type === "boolean") {
        config[name] = false;
      } else if (schema.type === "array") {
        config[name] = [0];
      }
    }
    if (config.stddev === 0) config.stddev = 1;
    if (type === "randomWalk") config.volatility = 1;
    if (type === "geometricBrownian") config.initial = 1;
    this.state = addNode(this.state, {
      id: nodeId,
      componentType: descriptor.type,
      componentVersion: descriptor.version,
      config,
      position,
    });
    this.render();
    this.notifySelection();
    this.setStatus(`${descriptor.label} added.`);
    if (pathPorts(descriptor).length) this.onPathNodeAdded?.();
    return nodeId;
  }

  updateNodeConfig(nodeId, config) {
    this.state = {
      ...this.state,
      nodes: this.state.nodes.map((node) => node.id === nodeId ? { ...node, config } : node),
    };
  }

  loadModel(model) {
    this.sequence = 1;
    this.view = { x: 0, y: 0, scale: 1 };
    this.pendingSource = null;
    this.drag = null;
    this.modelMetadata = {
      formatVersion: model.formatVersion || "1",
      id: model.id || "mimic-model",
      name: model.name || "MIMIC Model",
      submodels: JSON.parse(JSON.stringify(model.submodels || [])),
      experiment: JSON.parse(JSON.stringify(model.experiment || {})),
      ...(model.timeSeries !== undefined ? { timeSeries: JSON.parse(JSON.stringify(model.timeSeries)) } : {}),
      ...(model.correlations !== undefined ? { correlations: JSON.parse(JSON.stringify(model.correlations)) } : {}),
    };
    this.state = {
      nodes: model.nodes.map((node) => ({
        id: node.id,
        componentType: node.componentType,
        componentVersion: node.componentVersion,
        config: JSON.parse(JSON.stringify(node.config || {})),
        position: {
          x: Number(node.position?.x || 0),
          y: Number(node.position?.y || 0),
        },
      })),
      connections: model.connections.map((connection) => ({
        id: connection.id,
        source: { nodeId: connection.source.nodeId, port: connection.source.port },
        target: { nodeId: connection.target.nodeId, port: connection.target.port },
        ...(connection.selector ? { selector: connection.selector } : {}),
      })),
      selectedNodeId: null,
    };
    model.nodes.forEach((node) => {
      const match = node.id.match(/-(\d+)$/);
      if (match) this.sequence = Math.max(this.sequence, Number(match[1]) + 1);
    });
    this.applyView();
    this.render();
    this.notifySelection();
  }

  getModel(experiment) {
    const timeSeries = this.modelMetadata?.timeSeries;
    const pathOutputs = timeSeries ? this.state.nodes.flatMap((node) => {
      const descriptor = componentDescriptors.find((item) => item.type === node.componentType);
      return pathPorts(descriptor)
        .map((port) => `${node.id}/${port}`);
    }) : [];
    const selectedOutputs = [...new Set([...(this.modelMetadata?.experiment?.outputs || []), ...(experiment?.outputs || [])])];
    const outputs = timeSeries
      ? selectedOutputs.length ? [...new Set([...selectedOutputs, ...pathOutputs])] : []
      : experiment?.outputs;
    return {
      formatVersion: this.modelMetadata?.formatVersion || "1",
      id: this.modelMetadata?.id || "mimic-model",
      name: this.modelMetadata?.name || "MIMIC Model",
      ...(this.modelMetadata?.submodels?.length ? {
        submodels: JSON.parse(JSON.stringify(this.modelMetadata.submodels)),
      } : {}),
      ...(timeSeries !== undefined ? { timeSeries: JSON.parse(JSON.stringify(timeSeries)) } : {}),
      ...(this.modelMetadata?.correlations !== undefined ? {
        correlations: JSON.parse(JSON.stringify(this.modelMetadata.correlations)),
      } : {}),
      nodes: this.state.nodes.map((node) => ({
        id: node.id,
        componentType: node.componentType,
        componentVersion: node.componentVersion,
        config: JSON.parse(JSON.stringify(node.config || {})),
        position: { x: node.position.x, y: node.position.y },
      })),
      connections: this.state.connections.map((connection) => ({
        id: connection.id,
        source: { nodeId: connection.source.nodeId, port: connection.source.port },
        target: { nodeId: connection.target.nodeId, port: connection.target.port },
        ...(connection.selector ? { selector: connection.selector } : {}),
      })),
      experiment: {
        ...(this.modelMetadata?.experiment || {}),
        ...experiment,
        ...(outputs !== undefined ? { outputs } : {}),
      },
    };
  }

  setModelMetadata(patch) {
    this.modelMetadata = {
      ...(this.modelMetadata || {}),
      ...patch,
    };
  }

  notifySelection() {
    const node = this.state.nodes.find((item) => item.id === this.state.selectedNodeId);
    this.inspector?.renderNode(node || null);
  }

  applyView() {
    this.world.style.transform = `translate(${this.view.x}px, ${this.view.y}px) scale(${this.view.scale})`;
  }

  setStatus(message) {
    this.status.textContent = message;
  }

  render() {
    this.applyView();
    this.renderNodes();
    this.renderEdges();
  }

  renderNodes() {
    const existing = new Map([...this.world.querySelectorAll(".editor-node")].map((element) => [element.dataset.nodeId, element]));
    const retained = new Set();

    this.state.nodes.forEach((node) => {
      let element = existing.get(node.id);
      if (!element) {
        element = this.createNodeElement(node);
        this.world.appendChild(element);
      }
      retained.add(node.id);
      element.style.transform = `translate(${node.position.x}px, ${node.position.y}px)`;
      element.classList.toggle("is-selected", node.id === this.state.selectedNodeId);
      element.setAttribute("aria-selected", String(node.id === this.state.selectedNodeId));
    });

    existing.forEach((element, nodeId) => {
      if (!retained.has(nodeId)) element.remove();
    });
  }

  createNodeElement(node) {
    const descriptor = componentDescriptors.find((item) => item.type === node.componentType);
    const element = document.createElement("section");
    element.className = "editor-node";
    element.dataset.nodeId = node.id;
    element.tabIndex = 0;
    element.setAttribute("role", "button");
    element.setAttribute("aria-label", `${descriptor?.label || node.componentType} node ${node.id}`);

    const header = document.createElement("header");
    header.className = "editor-node-header";

    const iconName = this.paletteIcons.get(node.componentType);
    if (iconName) {
      const icon = document.createElement("wds-icon");
      icon.className = descriptor?.kind === "event" ? "wds-node-icon wds-node-icon--event" : "wds-node-icon";
      icon.setAttribute("name", iconName);
      icon.setAttribute("size", "18");
      icon.setAttribute("aria-hidden", "true");
      header.appendChild(icon);
    } else if (descriptor) {
      console.warn(`Palette icon unavailable for component ${node.componentType}`);
    }

    const heading = document.createElement("span");
    heading.className = "wds-node-heading";
    const typeLabel = document.createElement("span");
    typeLabel.className = "editor-node-type";
    typeLabel.textContent = descriptor?.label || node.componentType;
    heading.appendChild(typeLabel);

    const idLabel = document.createElement("span");
    idLabel.className = "editor-node-id";
    idLabel.textContent = node.id;
    heading.appendChild(idLabel);
    header.appendChild(heading);
    element.appendChild(header);

    const ports = document.createElement("div");
    ports.className = "editor-node-ports";

    (descriptor?.inputs || []).forEach((port) => {
      ports.appendChild(this.createPortElement("target", node.id, port));
    });
    (descriptor?.outputs || []).forEach((port) => {
      ports.appendChild(this.createPortElement("source", node.id, port));
    });
    element.appendChild(ports);

    element.addEventListener("pointerdown", (event) => {
      if (event.target.classList.contains("editor-port")) return;
      event.stopPropagation();
      const rect = this.canvas.getBoundingClientRect();
      const point = screenToWorld(this.view, event.clientX - rect.left, event.clientY - rect.top);
      const currentNode = this.state.nodes.find((item) => item.id === node.id);
      this.state = { ...this.state, selectedNodeId: node.id };
      this.drag = {
        mode: "node",
        pointerId: event.pointerId,
        nodeId: node.id,
        offsetX: point.x - currentNode.position.x,
        offsetY: point.y - currentNode.position.y,
      };
      this.canvas.setPointerCapture(event.pointerId);
      this.render();
      this.notifySelection();
    });

    element.addEventListener("keydown", (event) => {
      if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        this.state = { ...this.state, selectedNodeId: node.id };
        this.render();
        this.notifySelection();
      }
    });

    return element;
  }

  createPortElement(direction, nodeId, port) {
    const element = document.createElement("button");
    element.type = "button";
    element.className = `editor-port editor-port-${direction}`;
    element.dataset.portDirection = direction;
    element.dataset.nodeId = nodeId;
    element.dataset.portName = port;
    element.textContent = port;
    element.setAttribute("aria-label", `${direction} port ${port}`);
    element.addEventListener("click", (event) => {
      event.stopPropagation();
      if (direction === "source") {
        this.pendingSource = { nodeId, port };
        this.setStatus("Source selected. Choose an input port.");
      } else if (this.pendingSource) {
        const connection = {
          id: `connection-${this.state.connections.length + 1}`,
          source: this.pendingSource,
          target: { nodeId, port },
        };
        this.requestConnection(connection);
      } else {
        this.setStatus("Choose an output port first.");
      }
    });
    return element;
  }

  requestConnection(connection) {
    const sourceNode = this.state.nodes.find((node) => node.id === connection.source.nodeId);
    const targetNode = this.state.nodes.find((node) => node.id === connection.target.nodeId);
    const sourceDescriptor = componentDescriptors.find((item) => item.type === sourceNode?.componentType);
    const targetDescriptor = componentDescriptors.find((item) => item.type === targetNode?.componentType);
    const sourceSchema = sourceDescriptor?.outputSchemas?.[connection.source.port];
    const targetSchema = targetDescriptor?.inputSchemas?.[connection.target.port];

    if ((sourceDescriptor?.kind === "event") !== (targetDescriptor?.kind === "event")) {
      this.setStatus("Event ports cannot connect to value ports.");
      this.pendingSource = null;
      this.inspector?.clearConnectionRequest();
      return;
    }

    const connect = (selector = "") => {
      const validated = validateConnection(sourceSchema, targetSchema, selector);
      if (!validated.valid) {
        this.setStatus(validated.message);
        this.pendingSource = null;
        this.inspector?.clearConnectionRequest();
        return;
      }
      if (selector) connection.selector = selector;
      try {
        this.state = connectPorts(this.state, connection);
        this.setStatus(sourceDescriptor?.kind === "event"
          ? "Event connections use graph-routed execution."
          : selector ? `Ports connected with ${selector}.` : "Ports connected.");
      } catch (error) {
        this.setStatus(error.message);
      }
      this.pendingSource = null;
      this.inspector?.clearConnectionRequest();
      this.renderEdges();
    };

    if (sourceSchema?.type === "object" && targetSchema?.type !== "object") {
      const selectors = compatibleSelectors(sourceSchema, targetSchema);
      if (selectors.length === 0) {
        this.setStatus(`No compatible fields for ${connection.source.port} -> ${connection.target.port}.`);
        this.pendingSource = null;
        return;
      }
      this.inspector?.requestObjectConnection(connection, selectors, connect);
      this.setStatus("Choose a compatible object field in the inspector.");
      return;
    }

    connect();
  }

  renderEdges() {
    this.edgeLayer.replaceChildren();
    this.state.connections.forEach((connection) => {
      const source = this.getPortPosition(connection.source.nodeId, connection.source.port, "source");
      const target = this.getPortPosition(connection.target.nodeId, connection.target.port, "target");
      if (!source || !target) return;
      const dx = Math.max(40, Math.abs(target.x - source.x) * 0.45);
      const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
      path.setAttribute("d", `M ${source.x} ${source.y} C ${source.x + dx} ${source.y}, ${target.x - dx} ${target.y}, ${target.x} ${target.y}`);
      path.setAttribute("class", "editor-edge");
      path.dataset.connectionId = connection.id;
      path.setAttribute("role", "button");
      path.setAttribute("tabindex", "0");
      path.setAttribute("aria-label", `Connection ${connection.id} from ${connection.source.nodeId}/${connection.source.port} to ${connection.target.nodeId}/${connection.target.port}`);
      const inspect = () => this.inspectConnection(connection);
      path.addEventListener("click", inspect);
      path.addEventListener("keydown", (event) => {
        if (event.key === "Enter" || event.key === " ") {
          event.preventDefault();
          inspect();
        }
      });
      this.edgeLayer.appendChild(path);
    });
  }

  inspectConnection(connection) {
    if (!this.connectionInspector) return;
    const sourceNode = this.state.nodes.find((node) => node.id === connection.source.nodeId);
    const targetNode = this.state.nodes.find((node) => node.id === connection.target.nodeId);
    const sourceDescriptor = componentDescriptors.find((item) => item.type === sourceNode?.componentType);
    const targetDescriptor = componentDescriptors.find((item) => item.type === targetNode?.componentType);
    this.connectionInspector.render(connection, {
      source: sourceNode,
      target: targetNode,
      sourceSchema: sourceDescriptor?.outputSchemas?.[connection.source.port],
      targetSchema: targetDescriptor?.inputSchemas?.[connection.target.port],
    });
  }

  getPortPosition(nodeId, portName, direction) {
    const port = [...this.world.querySelectorAll(".editor-port")].find((element) =>
      element.dataset.nodeId === nodeId
      && element.dataset.portName === portName
      && element.dataset.portDirection === direction);
    if (!port) return null;
    const rect = port.getBoundingClientRect();
    const worldRect = this.world.getBoundingClientRect();
    return {
      x: ((direction === "source" ? rect.right : rect.left) - worldRect.left) / this.view.scale,
      y: ((rect.top + rect.bottom) / 2 - worldRect.top) / this.view.scale,
    };
  }
}
