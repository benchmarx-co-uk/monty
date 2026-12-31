package protocol

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/benchmarx-co-uk/monty/internal/engine"
	"github.com/benchmarx-co-uk/monty/internal/model"
)

func TestHandleDescriptors(t *testing.T) {
	t.Parallel()

	request := Request{
		ProtocolVersion: ProtocolVersion,
		RequestID:       "descriptor-request",
		Operation:       OperationDescriptors,
	}
	response := Handle(context.Background(), request)
	if response.Status != StatusOK || response.Operation != OperationDescriptors {
		t.Fatalf("descriptor response = %#v", response)
	}

	var payload struct {
		Descriptors []struct {
			Type        string        `json:"type"`
			Version     string        `json:"version"`
			Label       string        `json:"label"`
			Category    string        `json:"category"`
			Description string        `json:"description"`
			Kind        string        `json:"kind"`
			Config      *model.Schema `json:"configSchema"`
			Inputs      []struct {
				Name   string        `json:"name"`
				Kind   string        `json:"kind"`
				Schema *model.Schema `json:"schema"`
			} `json:"inputs"`
			Outputs []struct {
				Name   string        `json:"name"`
				Kind   string        `json:"kind"`
				Schema *model.Schema `json:"schema"`
			} `json:"outputs"`
		} `json:"descriptors"`
	}
	if err := json.Unmarshal(response.Payload, &payload); err != nil {
		t.Fatalf("decode descriptor payload: %v", err)
	}
	if len(payload.Descriptors) != 29 {
		t.Fatalf("descriptor count = %d, want 29", len(payload.Descriptors))
	}

	foundConditional := false
	foundBernoulli := false
	foundBinomial := false
	foundPoisson := false
	foundExponential := false
	foundEmpirical := false
	foundBootstrap := false
	foundPowerAnalysis := false
	foundEuropeanOption := false
	for _, descriptor := range payload.Descriptors {
		if descriptor.Type == "conditional" {
			foundConditional = true
			if descriptor.Label != "Conditional" || descriptor.Kind != "value" {
				t.Fatalf("conditional descriptor = %#v", descriptor)
			}
			names := []string{}
			for _, input := range descriptor.Inputs {
				names = append(names, input.Name)
			}
			if strings.Join(names, ",") != "condition,trueValue,falseValue" {
				t.Fatalf("conditional inputs = %v", names)
			}
		}
		if descriptor.Type == "bernoulli" {
			foundBernoulli = true
			if descriptor.Kind != "value" || len(descriptor.Outputs) != 1 || descriptor.Outputs[0].Schema.Type != "integer" {
				t.Fatalf("bernoulli descriptor = %#v", descriptor)
			}
		}
		if descriptor.Type == "binomial" {
			foundBinomial = true
			if descriptor.Kind != "value" || len(descriptor.Outputs) != 1 || descriptor.Outputs[0].Schema.Type != "integer" {
				t.Fatalf("binomial descriptor = %#v", descriptor)
			}
		}
		if descriptor.Type == "poisson" {
			foundPoisson = true
			if descriptor.Kind != "value" || len(descriptor.Outputs) != 1 || descriptor.Outputs[0].Schema.Type != "integer" {
				t.Fatalf("poisson descriptor = %#v", descriptor)
			}
		}
		if descriptor.Type == "exponential" {
			foundExponential = true
			if descriptor.Kind != "value" || len(descriptor.Outputs) != 1 || descriptor.Outputs[0].Schema.Type != "number" {
				t.Fatalf("exponential descriptor = %#v", descriptor)
			}
		}
		if descriptor.Type == "empirical" {
			foundEmpirical = true
			if descriptor.Kind != "value" || len(descriptor.Outputs) != 1 || descriptor.Outputs[0].Schema.Type != "number" {
				t.Fatalf("empirical descriptor = %#v", descriptor)
			}
		}
		if descriptor.Type == "bootstrap" {
			foundBootstrap = true
			if descriptor.Kind != "value" || descriptor.Category != "probability-distributions" || len(descriptor.Outputs) != 1 || descriptor.Outputs[0].Schema.Type != "object" {
				t.Fatalf("bootstrap descriptor = %#v", descriptor)
			}
		}
		if descriptor.Type == "powerAnalysis" {
			foundPowerAnalysis = true
			if descriptor.Kind != "value" || descriptor.Category != "probability-distributions" || len(descriptor.Outputs) != 1 || descriptor.Outputs[0].Schema.Type != "object" {
				t.Fatalf("power analysis descriptor = %#v", descriptor)
			}
		}
		if descriptor.Type == "europeanOption" {
			foundEuropeanOption = true
			if descriptor.Kind != "value" || len(descriptor.Outputs) != 3 {
				t.Fatalf("European option descriptor = %#v", descriptor)
			}
		}
		if descriptor.Type == "portfolio" && descriptor.Category != "quantitative-finance" {
			t.Fatalf("portfolio category = %q, want quantitative-finance", descriptor.Category)
		}
		if descriptor.Type == "arrivalSource" && descriptor.Category != "discrete-event-modeling" {
			t.Fatalf("arrivalSource category = %q, want discrete-event-modeling", descriptor.Category)
		}
	}
	if !foundConditional {
		t.Fatal("conditional descriptor missing")
	}
	if !foundBernoulli || !foundBinomial || !foundPoisson || !foundExponential || !foundEmpirical {
		t.Fatalf("distribution descriptors missing: bernoulli=%t binomial=%t poisson=%t exponential=%t empirical=%t", foundBernoulli, foundBinomial, foundPoisson, foundExponential, foundEmpirical)
	}
	if !foundEuropeanOption {
		t.Fatal("European option descriptor missing")
	}
	if !foundBootstrap {
		t.Fatal("bootstrap descriptor missing")
	}
	if !foundPowerAnalysis {
		t.Fatal("power analysis descriptor missing")
	}
}

func TestHandleRuntimeState(t *testing.T) {
	t.Parallel()

	request := Request{
		ProtocolVersion: ProtocolVersion,
		RequestID:       "runtime-state-request",
		Operation:       OperationRuntimeState,
	}
	response := Handle(context.Background(), request)
	if response.Status != StatusOK || response.Operation != OperationRuntimeState {
		t.Fatalf("runtime state response = %#v", response)
	}

	var payload RuntimeStatePayload
	if err := json.Unmarshal(response.Payload, &payload); err != nil {
		t.Fatalf("decode runtime state payload: %v", err)
	}
	if payload.Limits.MaxReplications != model.MaxReplications {
		t.Fatalf("max replications = %d, want %d", payload.Limits.MaxReplications, model.MaxReplications)
	}
	if payload.Limits.NumericalDefaultSamples != 1_000_000 {
		t.Fatalf("numerical default samples = %d, want 1000000", payload.Limits.NumericalDefaultSamples)
	}
	if payload.Limits.DiscreteMaxEvents != 1_000_000 {
		t.Fatalf("discrete max events = %d, want 1000000", payload.Limits.DiscreteMaxEvents)
	}
	if payload.Limits.TimeSeriesMaxPaths != model.MaxTimeSeriesPaths {
		t.Fatalf("time-series max paths = %d, want %d", payload.Limits.TimeSeriesMaxPaths, model.MaxTimeSeriesPaths)
	}
	if payload.Limits.TimeSeriesMaxPoints != model.MaxTimeSeriesPoints {
		t.Fatalf("time-series max points = %d, want %d", payload.Limits.TimeSeriesMaxPoints, model.MaxTimeSeriesPoints)
	}
	if len(payload.Supported) == 0 || len(payload.Unsupported) == 0 {
		t.Fatalf("runtime state categories must be explicit: %#v", payload)
	}
}

func TestRequestParseAndValidate(t *testing.T) {
	t.Parallel()

	modelJSON := []byte(`{"formatVersion":"1","id":"test","name":"Test","nodes":[],"connections":[],"experiment":{"seed":"1","replications":1,"outputs":[]}}`)

	tests := []struct {
		name      string
		request   []byte
		operation string
		wantErr   string
	}{
		{
			name:      "valid validate request",
			request:   []byte(`{"protocolVersion":"1","requestId":"req-1","operation":"validate","model":` + string(modelJSON) + `}`),
			operation: OperationValidate,
		},
		{
			name:      "valid runtime state request",
			request:   []byte(`{"protocolVersion":"1","requestId":"req-state","operation":"runtimeState"}`),
			operation: OperationRuntimeState,
		},
		{
			name:    "unsupported protocol",
			request: []byte(`{"protocolVersion":"2","requestId":"req-1","operation":"validate","model":{}}`),
			wantErr: "protocol version",
		},
		{
			name:    "missing request id",
			request: []byte(`{"protocolVersion":"1","operation":"validate","model":{}}`),
			wantErr: "requestId",
		},
		{
			name:    "unsupported operation",
			request: []byte(`{"protocolVersion":"1","requestId":"req-1","operation":"unknown","model":{}}`),
			wantErr: "operation",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			request, err := ParseRequest(tt.request)
			if tt.wantErr != "" {
				if err == nil || !contains(err.Error(), tt.wantErr) {
					t.Fatalf("ParseRequest() error = %v, want substring %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseRequest() error = %v", err)
			}
			if request.Operation != tt.operation {
				t.Fatalf("operation = %q, want %q", request.Operation, tt.operation)
			}
		})
	}
}

func TestHandleValidateAndRun(t *testing.T) {
	t.Parallel()

	modelJSON := []byte(`{"formatVersion":"1","id":"constant-test","name":"Constant test","nodes":[{"id":"value","componentType":"constant","componentVersion":"1","config":{"value":7},"position":{"x":0,"y":0}},{"id":"measure","componentType":"measure","componentVersion":"1","config":{},"position":{"x":1,"y":0}}],"connections":[{"id":"value-to-measure","source":{"nodeId":"value","port":"value"},"target":{"nodeId":"measure","port":"value"}}],"experiment":{"seed":"42","replications":3,"outputs":["measure/value"],"thresholds":[{"output":"measure/value","value":7,"comparison":"greater-than"},{"output":"measure/value","value":7,"comparison":"greater-than-or-equal"}]}}`)

	tests := []struct {
		name      string
		operation string
		wantCount uint64
	}{
		{name: "validate", operation: OperationValidate},
		{name: "compile", operation: OperationCompile},
		{name: "run", operation: OperationRun, wantCount: 3},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			request := Request{
				ProtocolVersion: ProtocolVersion,
				RequestID:       "req-" + tt.operation,
				Operation:       tt.operation,
				Model:           modelJSON,
			}
			response := Handle(context.Background(), request)
			if response.Status != StatusOK {
				t.Fatalf("status = %q, want %q (error=%#v)", response.Status, StatusOK, response.Error)
			}
			if response.RequestID != request.RequestID {
				t.Fatalf("requestId = %q, want %q", response.RequestID, request.RequestID)
			}
			if tt.operation == OperationRun {
				var result engineResult
				if err := json.Unmarshal(response.Payload, &result); err != nil {
					t.Fatalf("decode run payload: %v", err)
				}
				if result.Count != tt.wantCount {
					t.Fatalf("count = %d, want %d", result.Count, tt.wantCount)
				}
				summary := result.Summaries["measure/value"]
				if len(summary.Thresholds) != 2 ||
					summary.Thresholds[0].Count != 0 ||
					summary.Thresholds[1].Count != 3 ||
					summary.Thresholds[1].Probability != 1 {
					t.Fatalf("threshold summary = %#v", summary.Thresholds)
				}
			}
		})
	}
}

func TestHandleShopFixtureWithProgressAndCancellation(t *testing.T) {
	t.Parallel()

	modelJSON, err := os.ReadFile("../../../examples/shop-revenue.json")
	if err != nil {
		t.Fatalf("ReadFile(shop fixture): %v", err)
	}

	request := Request{
		ProtocolVersion: ProtocolVersion,
		RequestID:       "shop-run",
		Operation:       OperationRun,
		Model:           modelJSON,
	}

	lastCompleted := uint64(0)
	response := HandleWithProgress(context.Background(), request, func(progress Progress) {
		lastCompleted = progress.Completed
		if progress.Total != 1000 {
			t.Errorf("progress total = %d, want 1000", progress.Total)
		}
	})
	if response.Status != StatusOK {
		t.Fatalf("status = %q, want %q (error=%#v)", response.Status, StatusOK, response.Error)
	}
	if lastCompleted != 1000 {
		t.Fatalf("last completed = %d, want 1000", lastCompleted)
	}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	cancelledResponse := Handle(cancelled, request)
	if cancelledResponse.Status != StatusCancelled {
		t.Fatalf("cancelled status = %q, want %q", cancelledResponse.Status, StatusCancelled)
	}
}

func TestHandleCheckoutFixture(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile("../../../examples/checkout-queue.json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := model.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	want, err := engine.DefaultDiscreteEventRunner().Run(context.Background(), m)
	if err != nil {
		t.Fatal(err)
	}

	request := Request{ProtocolVersion: ProtocolVersion, RequestID: "checkout", Operation: OperationRun, Model: data}
	response := Handle(context.Background(), request)
	if response.Status != StatusOK || response.Operation != OperationResult {
		t.Fatalf("checkout response: %#v", response)
	}
	var got engine.DiscreteEventResult
	if err := json.Unmarshal(response.Payload, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(&got, want) || got.Count != 400 || math.Abs(got.Summary.Mean-4.5) > 1e-12 {
		t.Fatalf("checkout result differs from native runner: count=%d mean=%v", got.Count, got.Summary.Mean)
	}
	nodes := map[string]bool{}
	for _, entry := range got.Trace {
		nodes[entry.NodeID] = true
		if entry.Event == "queue" || entry.Event == "serviceStart" || entry.Event == "acquired" || entry.Event == "release" {
			// Graph-routed trace entries must identify their route node.
			if entry.NodeID == "" {
				t.Fatalf("graph trace entry lacks node ID: %#v", entry)
			}
		}
	}
	for _, nodeID := range []string{"arrivals", "checkoutQueue", "cashiers", "checkoutService"} {
		if !nodes[nodeID] {
			t.Fatalf("checkout graph trace missing route node %q", nodeID)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if response := Handle(ctx, request); response.Status != StatusCancelled {
		t.Fatalf("cancelled checkout response: %#v", response)
	}
}

func TestHandleCheckoutGraphValidationAndCompilation(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile("../../../examples/checkout-queue.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, operation := range []string{OperationValidate, OperationCompile} {
		operation := operation
		t.Run(operation, func(t *testing.T) {
			t.Parallel()
			response := Handle(context.Background(), Request{
				ProtocolVersion: ProtocolVersion,
				RequestID:       "checkout-" + operation,
				Operation:       operation,
				Model:           data,
			})
			if response.Status != StatusOK || response.Operation != operation {
				t.Fatalf("%s response = %#v", operation, response)
			}
		})
	}
}

func TestHandleRejectsUnsupportedDiscreteModels(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile("../../../examples/checkout-queue.json")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		change func(*model.Model)
		want   string
	}{
		{
			name: "mixed numerical node",
			change: func(m *model.Model) {
				m.Nodes = append(m.Nodes, model.Node{ID: "extra", ComponentType: "constant", ComponentVersion: "1", Config: json.RawMessage(`{"value":1}`)})
			},
			want: "mixed",
		},
		{
			name: "sweep",
			change: func(m *model.Model) {
				m.Experiment.Sweep = &model.Sweep{Parameters: []model.SweepParameter{{Name: "duration", NodeID: "checkoutService", Path: "#/duration", Values: []json.RawMessage{json.RawMessage(`8`)}}}}
			},
			want: "sweep",
		},
		{
			name: "multiple queues",
			change: func(m *model.Model) {
				m.Nodes = append(m.Nodes, model.Node{ID: "another-queue", ComponentType: "queue", ComponentVersion: "1", Config: json.RawMessage(`{"capacity":10}`)})
			},
			want: "unreachable",
		},
		{
			name: "unknown component version",
			change: func(m *model.Model) {
				m.Nodes[1].ComponentVersion = "999"
			},
			want: "unsupported component version",
		},
		{
			name: "missing graph route",
			change: func(m *model.Model) {
				m.Connections = m.Connections[:len(m.Connections)-1]
			},
			want: "node",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			m, err := model.Parse(data)
			if err != nil {
				t.Fatal(err)
			}
			tt.change(m)
			modified, err := json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			response := Handle(context.Background(), Request{ProtocolVersion: ProtocolVersion, RequestID: "unsupported", Operation: OperationRun, Model: modified})
			if response.Status != StatusError || response.Error == nil || !strings.Contains(response.Error.Message, tt.want) {
				t.Fatalf("response = %#v, error = %q, want error containing %q", response, func() string {
					if response.Error == nil {
						return ""
					}
					return response.Error.Message
				}(), tt.want)
			}
		})
	}
}

type engineResult struct {
	Count     uint64                  `json:"count"`
	Summaries map[string]statsSummary `json:"summaries"`
}

type statsSummary struct {
	Thresholds []thresholdResult `json:"thresholds"`
}

type thresholdResult struct {
	Count       uint64  `json:"count"`
	Probability float64 `json:"probability"`
}

func contains(value, substring string) bool {
	for i := 0; i+len(substring) <= len(value); i++ {
		if value[i:i+len(substring)] == substring {
			return true
		}
	}
	return false
}
