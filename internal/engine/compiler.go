package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"

	"github.com/benchmarx-co-uk/monty/internal/components"
	"github.com/benchmarx-co-uk/monty/internal/model"
)

// Compiler validates a model against a component registry and builds an
// immutable numerical execution plan.
type Compiler struct {
	registry *components.Registry
}

// NodePlan is a compiled node in stable execution order.
type NodePlan struct {
	ID              string
	Descriptor      components.Descriptor
	Config          []byte
	Submodel        *Plan
	SubmodelInputs  []model.SubmodelPort
	SubmodelOutputs []model.SubmodelPort
}

// ConnectionPlan is a validated edge between two compiled nodes.
type ConnectionPlan struct {
	ID           string
	SourceNode   string
	SourcePort   string
	TargetNode   string
	TargetPort   string
	Selector     string
	SourceSchema *model.Schema
	TargetSchema *model.Schema
}

// Plan is the validated, stable numerical graph representation.
type Plan struct {
	Nodes        []NodePlan
	Connections  []ConnectionPlan
	Outputs      []string
	Correlations []model.Correlation
	TimeSeries   *model.TimeSeries
}

// DiscreteNodePlan is a validated node in a graph-based discrete-event model.
type DiscreteNodePlan struct {
	ID         string
	Descriptor components.Descriptor
	Config     []byte
}

// DiscreteConnectionPlan is a validated event edge.
type DiscreteConnectionPlan struct {
	ID           string
	SourceNode   string
	SourcePort   string
	TargetNode   string
	TargetPort   string
	SourceSchema *model.Schema
	TargetSchema *model.Schema
}

// DiscretePlan is the validated canonical graph-based discrete-event subset.
type DiscretePlan struct {
	Nodes       []DiscreteNodePlan
	Connections []DiscreteConnectionPlan
}

// NewCompiler creates a compiler using registry for component metadata.
func NewCompiler(registry *components.Registry) *Compiler {
	return &Compiler{registry: registry}
}

// Compile validates m and returns a stable topological execution plan.
func (c *Compiler) Compile(m model.Model) (*Plan, error) {
	if c == nil || c.registry == nil {
		return nil, fmt.Errorf("component registry is nil")
	}
	if err := model.ValidateModel(m); err != nil {
		return nil, fmt.Errorf("invalid model: %w", err)
	}
	for _, node := range m.Nodes {
		if node.ComponentType == "randomWalk" || node.ComponentType == "geometricBrownian" || node.ComponentType == "meanReverting" || node.ComponentType == "portfolio" || node.ComponentType == "inventory" {
			if m.TimeSeries == nil {
				return nil, fmt.Errorf("node %q: %s requires a valid timeSeries grid", node.ID, node.ComponentType)
			}
		}
	}
	plan, err := c.compileNodes(m.Nodes, m.Connections, m.Submodels, nil, nil, m.Experiment.Outputs, m.Correlations)
	if err != nil {
		return nil, err
	}
	plan.TimeSeries = m.TimeSeries
	return plan, nil
}

// CompileDiscreteGraph validates the supported graph-based discrete-event subset.
// It does not execute or alter the existing fixed-pipeline discrete runner.
func (c *Compiler) CompileDiscreteGraph(m model.Model) (*DiscretePlan, error) {
	if c == nil || c.registry == nil {
		return nil, fmt.Errorf("component registry is nil")
	}
	if err := model.ValidateModel(m); err != nil {
		return nil, fmt.Errorf("invalid model: %w", err)
	}
	if m.Experiment.Sweep != nil {
		return nil, fmt.Errorf("discrete-event graph sweeps are unsupported")
	}
	if len(m.Experiment.Outputs) > 0 {
		return nil, fmt.Errorf("discrete-event graph output selectors are unsupported")
	}

	counts := make(map[string]int)
	descriptors := make(map[string]components.Descriptor, len(m.Nodes))
	nodePlans := make(map[string]DiscreteNodePlan, len(m.Nodes))
	for _, node := range m.Nodes {
		switch node.ComponentType {
		case "arrivalSource", "queue", "resourcePool", "service":
		default:
			return nil, fmt.Errorf("mixed numerical or unsupported component %q at node %q", node.ComponentType, node.ID)
		}
		descriptor, err := c.registry.Lookup(node.ComponentType, node.ComponentVersion)
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", node.ID, err)
		}
		counts[node.ComponentType]++
		descriptors[node.ID] = descriptor
		nodePlans[node.ID] = DiscreteNodePlan{
			ID: node.ID, Descriptor: descriptor,
			Config: append([]byte(nil), node.Config...),
		}
	}
	for _, componentType := range []string{"arrivalSource", "queue", "resourcePool", "service"} {
		if counts[componentType] < 1 {
			return nil, fmt.Errorf("discrete-event graph requires at least one %s node", componentType)
		}
	}

	incoming := make(map[string]bool)
	outgoing := make(map[string][]string)
	planConnections := make([]DiscreteConnectionPlan, 0, len(m.Connections))

	adjacency := make(map[string][]string)
	for _, connection := range m.Connections {
		// Resource release is a completion ack, not event-feedback routing.
		// It intentionally points back to the pool and must not make the
		// canonical queue/resource/service graph look cyclic.
		if connection.Target.Port == "release" {
			continue
		}
		adjacency[connection.Source.NodeID] = append(adjacency[connection.Source.NodeID], connection.Target.NodeID)
	}
	color := make(map[string]uint8)
	var visit func(string) error
	visit = func(nodeID string) error {
		switch color[nodeID] {
		case 1:
			return fmt.Errorf("discrete-event graph contains a cycle involving node %q", nodeID)
		case 2:
			return nil
		}
		color[nodeID] = 1
		for _, target := range adjacency[nodeID] {
			if err := visit(target); err != nil {
				return err
			}
		}
		color[nodeID] = 2
		return nil
	}
	for _, nodeID := range sortedDiscreteNodeIDs(adjacency) {
		if err := visit(nodeID); err != nil {
			return nil, err
		}
	}

	for _, connection := range m.Connections {
		sourceDescriptor, exists := descriptors[connection.Source.NodeID]
		if !exists {
			return nil, fmt.Errorf("connection %q: unknown source node %q", connection.ID, connection.Source.NodeID)
		}
		targetDescriptor, exists := descriptors[connection.Target.NodeID]
		if !exists {
			return nil, fmt.Errorf("connection %q: unknown target node %q", connection.ID, connection.Target.NodeID)
		}
		sourcePort, err := findPort(sourceDescriptor.Outputs, connection.Source.Port)
		if err != nil {
			return nil, fmt.Errorf("connection %q: source %s: %w", connection.ID, connection.Source.NodeID, err)
		}
		targetPort, err := findPort(targetDescriptor.Inputs, connection.Target.Port)
		if err != nil {
			return nil, fmt.Errorf("connection %q: target %s: %w", connection.ID, connection.Target.NodeID, err)
		}
		if sourcePort.Kind != components.PortKindEvent || targetPort.Kind != components.PortKindEvent {
			return nil, fmt.Errorf("connection %q: numerical and event ports cannot mix", connection.ID)
		}
		targetKey := connection.Target.NodeID + "\x00" + connection.Target.Port
		if incoming[targetKey] {
			return nil, fmt.Errorf("connection %q: target input %s/%s already has a connection", connection.ID, connection.Target.NodeID, connection.Target.Port)
		}
		incoming[targetKey] = true
		if err := model.ValidateConnection(
			connection.Source.NodeID, connection.Source.Port, sourcePort.Schema,
			connection.Target.NodeID, connection.Target.Port, targetPort.Schema,
			connection.Selector,
		); err != nil {
			return nil, err
		}
		outgoing[connection.Source.NodeID] = append(outgoing[connection.Source.NodeID],
			connection.Target.NodeID)
		planConnections = append(planConnections, DiscreteConnectionPlan{
			ID: connection.ID, SourceNode: connection.Source.NodeID, SourcePort: connection.Source.Port,
			TargetNode: connection.Target.NodeID, TargetPort: connection.Target.Port,
			SourceSchema: cloneSchema(sourcePort.Schema), TargetSchema: cloneSchema(targetPort.Schema),
		})
	}

	// Every event node must belong to a route rooted at an arrival. This rejects
	// disconnected pools, queues and stages instead of silently ignoring them.
	reachable := make(map[string]bool)
	var reach func(string)
	reach = func(nodeID string) {
		if reachable[nodeID] {
			return
		}
		reachable[nodeID] = true
		for _, target := range adjacency[nodeID] {
			reach(target)
		}
	}
	for nodeID, descriptor := range descriptors {
		if descriptor.Type == "arrivalSource" {
			reach(nodeID)
		}
	}
	for nodeID := range nodePlans {
		if !reachable[nodeID] {
			return nil, fmt.Errorf("discrete-event graph node %q is unreachable from an arrivalSource", nodeID)
		}
	}

	// Validate stage shapes without fixing the graph to one component of each
	// type. Branching fan-out is allowed only from output ports.
	for nodeID, descriptor := range descriptors {
		switch descriptor.Type {
		case "arrivalSource":
			if outgoing[nodeID] == nil {
				return nil, fmt.Errorf("arrivalSource node %q has no entity route", nodeID)
			}
		case "queue":
			if !incoming[nodeID+"\x00entity"] {
				return nil, fmt.Errorf("queue node %q has no entity input", nodeID)
			}
			if outgoing[nodeID] == nil {
				return nil, fmt.Errorf("queue node %q has no entity route", nodeID)
			}
		case "resourcePool":
			if !incoming[nodeID+"\x00acquire"] {
				return nil, fmt.Errorf("resourcePool node %q has no acquire input", nodeID)
			}
			if !incoming[nodeID+"\x00release"] {
				return nil, fmt.Errorf("resourcePool node %q has no release input", nodeID)
			}
			if !outgoingHasPort(planConnections, nodeID, "acquired") {
				return nil, fmt.Errorf("resourcePool node %q has no acquired output route", nodeID)
			}
		case "service":
			if !incoming[nodeID+"\x00entity"] {
				return nil, fmt.Errorf("service node %q has no entity input", nodeID)
			}
			if !outgoingHasPort(planConnections, nodeID, "completed") {
				return nil, fmt.Errorf("service node %q has no completed output route", nodeID)
			}
		}
	}

	nodeIDs := make([]string, 0, len(nodePlans))
	for nodeID := range nodePlans {
		nodeIDs = append(nodeIDs, nodeID)
	}
	sort.Strings(nodeIDs)
	nodes := make([]DiscreteNodePlan, 0, len(nodeIDs))
	for _, nodeID := range nodeIDs {
		nodes = append(nodes, nodePlans[nodeID])
	}
	return &DiscretePlan{Nodes: nodes, Connections: planConnections}, nil
}

// NodeIDs returns node IDs in stable node-ID order.
func (p *DiscretePlan) NodeIDs() []string {
	if p == nil {
		return nil
	}
	ids := make([]string, len(p.Nodes))
	for i, node := range p.Nodes {
		ids[i] = node.ID
	}
	return ids
}

func sortedDiscreteNodeIDs(adjacency map[string][]string) []string {
	ids := make([]string, 0, len(adjacency))
	seen := make(map[string]bool)
	for nodeID, targets := range adjacency {
		if !seen[nodeID] {
			seen[nodeID] = true
			ids = append(ids, nodeID)
		}
		for _, target := range targets {
			if !seen[target] {
				seen[target] = true
				ids = append(ids, target)
			}
		}
	}
	sort.Strings(ids)
	return ids
}

func outgoingHasPort(connections []DiscreteConnectionPlan, nodeID, port string) bool {
	for _, connection := range connections {
		if connection.SourceNode == nodeID && connection.SourcePort == port {
			return true
		}
	}
	return false
}

func (c *Compiler) compileNodes(nodes []model.Node, connections []model.Connection, submodels []model.Submodel, stack []string, externalTargets map[string]map[string]bool, outputs []string, correlations []model.Correlation) (*Plan, error) {
	submodelByKey := make(map[string]model.Submodel, len(submodels))
	for _, submodel := range submodels {
		submodelByKey[submodel.ID+"\x00"+submodel.Version] = submodel
	}

	nodePlans := make(map[string]NodePlan, len(nodes))
	descriptors := make(map[string]components.Descriptor, len(nodes))
	for _, node := range nodes {
		var descriptor components.Descriptor
		var submodelPlan *Plan
		var submodelInputs []model.SubmodelPort
		var submodelOutputs []model.SubmodelPort
		if node.ComponentType == "submodel" {
			var config struct {
				SubmodelID      string `json:"submodelId"`
				SubmodelVersion string `json:"submodelVersion"`
			}
			decoder := json.NewDecoder(bytes.NewReader(node.Config))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&config); err != nil {
				return nil, fmt.Errorf("node %q: invalid submodel config: %w", node.ID, err)
			}
			if config.SubmodelID == "" || config.SubmodelVersion == "" {
				return nil, fmt.Errorf("node %q: submodelId and submodelVersion are required", node.ID)
			}
			key := config.SubmodelID + "\x00" + config.SubmodelVersion
			submodel, exists := submodelByKey[key]
			if !exists {
				return nil, fmt.Errorf("node %q: unknown submodel %q version %q", node.ID, config.SubmodelID, config.SubmodelVersion)
			}
			submodelInputs = submodel.Inputs
			submodelOutputs = submodel.Outputs
			for _, stackKey := range stack {
				if stackKey == key {
					return nil, fmt.Errorf("recursive submodel reference %q version %q", submodel.ID, submodel.Version)
				}
			}
			nextStack := append(append([]string(nil), stack...), key)

			targets := make(map[string]map[string]bool, len(submodel.Inputs))
			inputPorts := make([]components.PortDescriptor, 0, len(submodel.Inputs))
			for _, input := range submodel.Inputs {
				if err := model.ValidateSchema(*input.Schema); err != nil {
					return nil, fmt.Errorf("submodel %q input %q: invalid schema: %w", submodel.ID, input.Name, err)
				}
				inputPorts = append(inputPorts, components.PortDescriptor{
					Name: input.Name, Direction: components.PortDirectionInput,
					Kind: components.PortKindValue, Schema: cloneSchema(input.Schema),
					Cardinality: components.CardinalityOne,
				})
				if targets[input.NodeID] == nil {
					targets[input.NodeID] = make(map[string]bool)
				}
				targets[input.NodeID][input.Port] = true
			}
			outputPorts := make([]components.PortDescriptor, 0, len(submodel.Outputs))
			for _, output := range submodel.Outputs {
				if err := model.ValidateSchema(*output.Schema); err != nil {
					return nil, fmt.Errorf("submodel %q output %q: invalid schema: %w", submodel.ID, output.Name, err)
				}
				outputPorts = append(outputPorts, components.PortDescriptor{
					Name: output.Name, Direction: components.PortDirectionOutput,
					Kind: components.PortKindValue, Schema: cloneSchema(output.Schema),
					Cardinality: components.CardinalityOne,
				})
			}
			descriptor = components.Descriptor{
				Type: "submodel", Version: node.ComponentVersion,
				Description: "Reusable hierarchical submodel.",
				Inputs:      inputPorts, Outputs: outputPorts,
			}

			var err error
			submodelPlan, err = c.compileNodes(submodel.Nodes, submodel.Connections, submodels, nextStack, targets, nil, correlations)
			if err != nil {
				return nil, fmt.Errorf("node %q submodel %q: %w", node.ID, submodel.ID, err)
			}
			for _, input := range submodel.Inputs {
				found := false
				for _, internalNode := range submodelPlan.Nodes {
					if internalNode.ID == input.NodeID {
						if _, err := findPort(internalNode.Descriptor.Inputs, input.Port); err == nil {
							found = true
						}
					}
				}
				if !found {
					return nil, fmt.Errorf("submodel %q input %q: unknown input port %s/%s", submodel.ID, input.Name, input.NodeID, input.Port)
				}
			}
			for _, output := range submodel.Outputs {
				found := false
				for _, internalNode := range submodelPlan.Nodes {
					if internalNode.ID == output.NodeID {
						if _, err := findPort(internalNode.Descriptor.Outputs, output.Port); err == nil {
							found = true
						}
					}
				}
				if !found {
					return nil, fmt.Errorf("submodel %q output %q: unknown output port %s/%s", submodel.ID, output.Name, output.NodeID, output.Port)
				}
			}
		} else {
			var err error
			descriptor, err = c.registry.Lookup(node.ComponentType, node.ComponentVersion)
			if err != nil {
				return nil, fmt.Errorf("node %q: %w", node.ID, err)
			}
			if node.ComponentType == "correlatedNormal" {
				correlationName, err := configString(node.Config, "correlation")
				if err != nil {
					return nil, fmt.Errorf("node %q: %w", node.ID, err)
				}
				var correlation *model.Correlation
				for i := range correlations {
					if correlations[i].Name == correlationName {
						correlation = &correlations[i]
						break
					}
				}
				if correlation == nil {
					return nil, fmt.Errorf("node %q: unknown correlation %q", node.ID, correlationName)
				}
				means, err := configNumberArray(node.Config, "means", model.MaxCorrelationInputs)
				if err != nil {
					return nil, fmt.Errorf("node %q: %w", node.ID, err)
				}
				stddevs, err := configNumberArray(node.Config, "stddevs", model.MaxCorrelationInputs)
				if err != nil {
					return nil, fmt.Errorf("node %q: %w", node.ID, err)
				}
				if len(means) != len(correlation.Inputs) {
					return nil, fmt.Errorf("node %q: means length must match correlation %q input count %d", node.ID, correlationName, len(correlation.Inputs))
				}
				if len(stddevs) != len(correlation.Inputs) {
					return nil, fmt.Errorf("node %q: stddevs length must match correlation %q input count %d", node.ID, correlationName, len(correlation.Inputs))
				}
				properties := make(map[string]*model.Schema, len(correlation.Inputs))
				required := make([]string, 0, len(correlation.Inputs))
				for i, inputName := range correlation.Inputs {
					if math.IsNaN(means[i]) || math.IsInf(means[i], 0) {
						return nil, fmt.Errorf("node %q: mean %d must be finite", node.ID, i)
					}
					if stddevs[i] < 0 {
						return nil, fmt.Errorf("node %q: stddev %d must not be negative", node.ID, i)
					}
					properties[inputName] = &model.Schema{Type: "number"}
					required = append(required, inputName)
				}
				descriptor.Outputs[0].Schema = &model.Schema{Type: "object", Properties: properties, Required: required}
			}
			if node.ComponentType == "randomWalk" || node.ComponentType == "geometricBrownian" {
				initial, drift, volatility, err := configProcessParameters(node.Config)
				if err != nil {
					return nil, fmt.Errorf("node %q: %w", node.ID, err)
				}
				if math.IsNaN(initial) || math.IsInf(initial, 0) || math.Abs(initial) > 1_000_000_000_000 {
					return nil, fmt.Errorf("node %q: initial must be finite and bounded", node.ID)
				}
				if math.IsNaN(drift) || math.IsInf(drift, 0) || math.Abs(drift) > 1_000_000_000_000 {
					return nil, fmt.Errorf("node %q: drift must be finite and bounded", node.ID)
				}
				if math.IsNaN(volatility) || math.IsInf(volatility, 0) || volatility < 0 || volatility > 1_000_000 {
					return nil, fmt.Errorf("node %q: volatility must be finite, non-negative and bounded to 1000000", node.ID)
				}
				if node.ComponentType == "geometricBrownian" && initial <= 0 {
					return nil, fmt.Errorf("node %q: geometricBrownian initial must be positive", node.ID)
				}
			}
			if node.ComponentType == "meanReverting" {
				initial, speed, longRun, volatility, err := configMeanRevertingParameters(node.Config)
				if err != nil {
					return nil, fmt.Errorf("node %q: %w", node.ID, err)
				}
				if math.IsNaN(initial) || math.IsInf(initial, 0) || math.Abs(initial) > 1_000_000_000_000 {
					return nil, fmt.Errorf("node %q: initial must be finite and bounded", node.ID)
				}
				if math.IsNaN(speed) || math.IsInf(speed, 0) || speed < 0 || speed > 1_000_000 {
					return nil, fmt.Errorf("node %q: speed must be finite, non-negative and bounded to 1000000", node.ID)
				}
				if math.IsNaN(longRun) || math.IsInf(longRun, 0) || math.Abs(longRun) > 1_000_000_000_000 {
					return nil, fmt.Errorf("node %q: longRun must be finite and bounded", node.ID)
				}
				if math.IsNaN(volatility) || math.IsInf(volatility, 0) || volatility < 0 || volatility > 1_000_000 {
					return nil, fmt.Errorf("node %q: volatility must be finite, non-negative and bounded to 1000000", node.ID)
				}
			}
			if node.ComponentType == "europeanOption" {
				if _, err := configEuropeanOptionParameters(node.Config); err != nil {
					return nil, fmt.Errorf("node %q: %w", node.ID, err)
				}
			}
			if node.ComponentType == "inventory" {
				if _, err := configInventoryParameters(node.Config); err != nil {
					return nil, fmt.Errorf("node %q: %w", node.ID, err)
				}
			}
			if node.ComponentType == "portfolio" {
				params, err := configPortfolioParameters(node.Config)
				if err != nil {
					return nil, fmt.Errorf("node %q: %w", node.ID, err)
				}
				correlationName, err := configString(node.Config, "correlation")
				if err != nil {
					return nil, fmt.Errorf("node %q: %w", node.ID, err)
				}
				var correlation *model.Correlation
				for i := range correlations {
					if correlations[i].Name == correlationName {
						correlation = &correlations[i]
						break
					}
				}
				if correlation == nil {
					return nil, fmt.Errorf("node %q: unknown correlation %q", node.ID, correlationName)
				}
				n := len(correlation.Inputs)
				if len(params.Weights) != n {
					return nil, fmt.Errorf("node %q: weights length must match correlation %q input count %d", node.ID, correlationName, n)
				}
				if len(params.Initials) != n {
					return nil, fmt.Errorf("node %q: initials length must match correlation %q input count %d", node.ID, correlationName, n)
				}
				if len(params.Drifts) != n {
					return nil, fmt.Errorf("node %q: drifts length must match correlation %q input count %d", node.ID, correlationName, n)
				}
				if len(params.Volatilities) != n {
					return nil, fmt.Errorf("node %q: volatilities length must match correlation %q input count %d", node.ID, correlationName, n)
				}
			}
		}
		nodePlans[node.ID] = NodePlan{
			ID: node.ID, Descriptor: descriptor,
			Config: append([]byte(nil), node.Config...), Submodel: submodelPlan,
			SubmodelInputs: submodelInputs, SubmodelOutputs: submodelOutputs,
		}
		descriptors[node.ID] = descriptor
	}

	planConnections := make([]ConnectionPlan, 0, len(connections))
	incoming := make(map[string]map[string]struct{}, len(nodes))
	adjacency := make(map[string][]string, len(nodes))
	indegree := make(map[string]int, len(nodes))
	for _, node := range nodes {
		incoming[node.ID] = make(map[string]struct{})
		indegree[node.ID] = 0
	}
	for _, connection := range connections {
		sourceDescriptor := descriptors[connection.Source.NodeID]
		targetDescriptor := descriptors[connection.Target.NodeID]
		sourcePort, err := findPort(sourceDescriptor.Outputs, connection.Source.Port)
		if err != nil {
			return nil, fmt.Errorf("connection %q: source %s: %w", connection.ID, connection.Source.NodeID, err)
		}
		targetPort, err := findPort(targetDescriptor.Inputs, connection.Target.Port)
		if err != nil {
			return nil, fmt.Errorf("connection %q: target %s: %w", connection.ID, connection.Source.NodeID, err)
		}
		if sourcePort.Kind != components.PortKindValue || targetPort.Kind != components.PortKindValue {
			return nil, fmt.Errorf("connection %q: event ports are unsupported in numerical graphs", connection.ID)
		}
		if _, exists := incoming[connection.Target.NodeID][connection.Target.Port]; exists {
			return nil, fmt.Errorf("connection %q: target input %s/%s already has a connection", connection.ID, connection.Target.NodeID, connection.Target.Port)
		}
		if err := model.ValidateConnection(
			connection.Source.NodeID, connection.Source.Port, sourcePort.Schema,
			connection.Target.NodeID, connection.Target.Port, targetPort.Schema,
			connection.Selector,
		); err != nil {
			return nil, err
		}
		incoming[connection.Target.NodeID][connection.Target.Port] = struct{}{}
		adjacency[connection.Source.NodeID] = append(adjacency[connection.Source.NodeID], connection.Target.NodeID)
		indegree[connection.Target.NodeID]++
		planConnections = append(planConnections, ConnectionPlan{
			ID: connection.ID, SourceNode: connection.Source.NodeID, SourcePort: connection.Source.Port,
			TargetNode: connection.Target.NodeID, TargetPort: connection.Target.Port, Selector: connection.Selector,
			SourceSchema: cloneSchema(sourcePort.Schema), TargetSchema: cloneSchema(targetPort.Schema),
		})
	}

	for nodeID, descriptor := range descriptors {
		for _, input := range descriptor.Inputs {
			if input.Cardinality != components.CardinalityOne {
				return nil, fmt.Errorf("node %q: input %q has unsupported cardinality %q", nodeID, input.Name, input.Cardinality)
			}
			_, connected := incoming[nodeID][input.Name]
			if externalTargets != nil && externalTargets[nodeID] != nil && externalTargets[nodeID][input.Name] {
				connected = true
			}
			if _, exists := incoming[nodeID][input.Name]; exists {
				connected = true
			}
			if !connected {
				return nil, fmt.Errorf("node %q: required input %q is unconnected", nodeID, input.Name)
			}
		}
	}

	order, err := topologicalOrder(indegree, adjacency)
	if err != nil {
		return nil, err
	}
	plan := &Plan{
		Nodes:        make([]NodePlan, 0, len(order)),
		Connections:  planConnections,
		Outputs:      append([]string(nil), outputs...),
		Correlations: cloneCorrelations(correlations),
	}
	for _, nodeID := range order {
		plan.Nodes = append(plan.Nodes, nodePlans[nodeID])
	}
	return plan, nil
}

// CompileModel is an explicit alias for Compile.
func (c *Compiler) CompileModel(m model.Model) (*Plan, error) {
	return c.Compile(m)
}

// CompileAndExecute validates and executes one seeded replication.
func (c *Compiler) CompileAndExecute(m model.Model) (*ExecutionResult, error) {
	plan, err := c.Compile(m)
	if err != nil {
		return nil, err
	}
	return plan.Execute(m.Experiment.Seed, 0)
}

// Execute is an alias for CompileAndExecute.
func (c *Compiler) Execute(m model.Model) (*ExecutionResult, error) {
	return c.CompileAndExecute(m)
}

// Run is an alias for CompileAndExecute.
func (c *Compiler) Run(m model.Model) (*ExecutionResult, error) {
	return c.CompileAndExecute(m)
}

// NodeIDs returns node IDs in execution order.
func (p *Plan) NodeIDs() []string {
	if p == nil {
		return nil
	}
	ids := make([]string, len(p.Nodes))
	for i, node := range p.Nodes {
		ids[i] = node.ID
	}
	return ids
}

func findPort(ports []components.PortDescriptor, name string) (components.PortDescriptor, error) {
	for _, port := range ports {
		if port.Name == name {
			return port, nil
		}
	}
	return components.PortDescriptor{}, fmt.Errorf("unknown port %q", name)
}

func topologicalOrder(indegree map[string]int, adjacency map[string][]string) ([]string, error) {
	ready := make([]string, 0)
	for nodeID, degree := range indegree {
		if degree == 0 {
			ready = append(ready, nodeID)
		}
	}
	sort.Strings(ready)
	order := make([]string, 0, len(indegree))
	for len(ready) > 0 {
		nodeID := ready[0]
		ready = ready[1:]
		order = append(order, nodeID)

		children := append([]string(nil), adjacency[nodeID]...)
		sort.Strings(children)
		for _, child := range children {
			indegree[child]--
			if indegree[child] == 0 {
				ready = append(ready, child)
			}
		}
		sort.Strings(ready)
	}
	if len(order) != len(indegree) {
		return nil, fmt.Errorf("numerical graph contains a cycle")
	}
	return order, nil
}

func cloneCorrelations(correlations []model.Correlation) []model.Correlation {
	cloned := make([]model.Correlation, len(correlations))
	for i := range correlations {
		cloned[i] = model.Correlation{
			Name: correlations[i].Name, Version: correlations[i].Version,
			Inputs: append([]string(nil), correlations[i].Inputs...),
			Matrix: make([][]float64, len(correlations[i].Matrix)),
		}
		for j := range correlations[i].Matrix {
			cloned[i].Matrix[j] = append([]float64(nil), correlations[i].Matrix[j]...)
		}
	}
	return cloned
}

func cloneSchema(schema *model.Schema) *model.Schema {
	if schema == nil {
		return nil
	}
	cloned := *schema
	cloned.Required = append([]string(nil), schema.Required...)
	cloned.Enum = append([]any(nil), schema.Enum...)
	if schema.Properties != nil {
		cloned.Properties = make(map[string]*model.Schema, len(schema.Properties))
		for name, property := range schema.Properties {
			cloned.Properties[name] = cloneSchema(property)
		}
	}
	cloned.Items = cloneSchema(schema.Items)
	if schema.Minimum != nil {
		value := *schema.Minimum
		cloned.Minimum = &value
	}
	if schema.Maximum != nil {
		value := *schema.Maximum
		cloned.Maximum = &value
	}
	return &cloned
}
