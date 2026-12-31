package protocol

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/benchmarx-co-uk/monty/internal/components"
	"github.com/benchmarx-co-uk/monty/internal/engine"
	"github.com/benchmarx-co-uk/monty/internal/model"
)

const ProtocolVersion = "1"

const (
	OperationValidate     = "validate"
	OperationCompile      = "compile"
	OperationRun          = "run"
	OperationCancel       = "cancel"
	OperationDescriptors  = "descriptors"
	OperationRuntimeState = "runtimeState"
	OperationProgress     = "progress"
	OperationResult       = "result"
	OperationError        = "error"
)

const (
	StatusOK        = "ok"
	StatusProgress  = "progress"
	StatusCancelled = "cancelled"
	StatusError     = "error"
)

type Request struct {
	ProtocolVersion string          `json:"protocolVersion"`
	RequestID       string          `json:"requestId"`
	Operation       string          `json:"operation"`
	Model           json.RawMessage `json:"model,omitempty"`
	Payload         json.RawMessage `json:"payload,omitempty"`
}

type ProtocolError struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Location string `json:"location,omitempty"`
}

type Progress struct {
	Completed uint64 `json:"completed"`
	Total     uint64 `json:"total"`
}

type DescriptorPort struct {
	Name        string        `json:"name"`
	Direction   string        `json:"direction"`
	Kind        string        `json:"kind"`
	Schema      *model.Schema `json:"schema"`
	Cardinality string        `json:"cardinality"`
}

type ComponentDescriptor struct {
	Type        string           `json:"type"`
	Version     string           `json:"version"`
	Label       string           `json:"label"`
	Description string           `json:"description"`
	Category    string           `json:"category"`
	Kind        string           `json:"kind"`
	Config      *model.Schema    `json:"configSchema"`
	Inputs      []DescriptorPort `json:"inputs"`
	Outputs     []DescriptorPort `json:"outputs"`
}

type DescriptorPayload struct {
	Descriptors []ComponentDescriptor `json:"descriptors"`
}

type RuntimeStateLimits struct {
	MaxReplications            int   `json:"maxReplications"`
	MaxSweepParameters         int   `json:"maxSweepParameters"`
	MaxSweepValues             int   `json:"maxSweepValues"`
	MaxSweepScenarios          int   `json:"maxSweepScenarios"`
	NumericalDefaultSamples    int   `json:"numericalDefaultSamples"`
	NumericalMaxSamples        int   `json:"numericalMaxSamples"`
	HistogramDefaultBins       int   `json:"histogramDefaultBins"`
	HistogramMaxBins           int   `json:"histogramMaxBins"`
	DiscreteMaxEvents          int   `json:"discreteMaxEvents"`
	DiscreteMaxSimulatedTime   int64 `json:"discreteMaxSimulatedTime"`
	DiscreteMaxZeroDelayEvents int   `json:"discreteMaxZeroDelayEvents"`
	DiscreteMaxWaitSamples     int   `json:"discreteMaxWaitSamples"`
	TimeSeriesMaxPaths         int   `json:"timeSeriesMaxPaths"`
	TimeSeriesMaxPoints        int   `json:"timeSeriesMaxPoints"`
}

type RuntimeStatePayload struct {
	Supported   []string           `json:"supported"`
	Unsupported []string           `json:"unsupported"`
	Limits      RuntimeStateLimits `json:"limits"`
}

type Response struct {
	ProtocolVersion string          `json:"protocolVersion"`
	RequestID       string          `json:"requestId"`
	Operation       string          `json:"operation"`
	Status          string          `json:"status"`
	Payload         json.RawMessage `json:"payload,omitempty"`
	Progress        *Progress       `json:"progress,omitempty"`
	Error           *ProtocolError  `json:"error,omitempty"`
}

func ParseRequest(data []byte) (Request, error) {
	var request Request
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		return Request{}, fmt.Errorf("invalid request JSON: %w", err)
	}
	if request.ProtocolVersion != ProtocolVersion {
		return Request{}, fmt.Errorf("unsupported protocol version %q", request.ProtocolVersion)
	}
	if request.RequestID == "" {
		return Request{}, fmt.Errorf("requestId is required")
	}
	switch request.Operation {
	case OperationValidate, OperationCompile, OperationRun, OperationCancel, OperationDescriptors, OperationRuntimeState:
	default:
		return Request{}, fmt.Errorf("unsupported operation %q", request.Operation)
	}
	return request, nil
}

func Handle(ctx context.Context, request Request) Response {
	return HandleWithProgress(ctx, request, nil)
}

func HandleWithProgress(ctx context.Context, request Request, progress func(Progress)) Response {
	if ctx == nil {
		ctx = context.Background()
	}
	if request.Operation == OperationDescriptors {
		descriptors := make([]ComponentDescriptor, 0)
		for _, descriptor := range components.BuiltInRegistry().List() {
			kind := "value"
			inputs := make([]DescriptorPort, 0, len(descriptor.Inputs))
			outputs := make([]DescriptorPort, 0, len(descriptor.Outputs))
			for _, port := range descriptor.Inputs {
				if port.Kind == components.PortKindEvent {
					kind = "event"
				}
				inputs = append(inputs, DescriptorPort{
					Name: port.Name, Direction: string(port.Direction), Kind: string(port.Kind),
					Schema: port.Schema, Cardinality: string(port.Cardinality),
				})
			}
			for _, port := range descriptor.Outputs {
				if port.Kind == components.PortKindEvent {
					kind = "event"
				}
				outputs = append(outputs, DescriptorPort{
					Name: port.Name, Direction: string(port.Direction), Kind: string(port.Kind),
					Schema: port.Schema, Cardinality: string(port.Cardinality),
				})
			}
			descriptors = append(descriptors, ComponentDescriptor{
				Type: descriptor.Type, Version: descriptor.Version, Label: descriptor.Label,
				Description: descriptor.Description, Category: descriptor.Category, Kind: kind, Config: descriptor.Config,
				Inputs: inputs, Outputs: outputs,
			})
		}
		return successResponse(request, OperationDescriptors, DescriptorPayload{Descriptors: descriptors})
	}
	if request.Operation == OperationRuntimeState {
		numericalRunner := engine.DefaultBoundedRunner()
		discreteRunner := engine.DefaultDiscreteEventRunner()
		payload := RuntimeStatePayload{
			Supported: []string{
				"completedReplicationProgress",
				"terminalNumericalAggregates",
				"terminalNumericalRetainedSamples",
				"terminalDiscreteReplicationWaits",
				"terminalDiscreteTraceEntries",
				"cancellationStatus",
				"timeSeriesGridValidation",
				"timeSeriesPathContract",
			},
			Unsupported: []string{
				"liveNodeOutputs",
				"liveInputPayloads",
				"liveRandomStreamState",
				"liveQueueContents",
				"liveResourceAvailability",
				"liveSchedulerEventQueue",
				"liveReplicationInternalState",
				"liveMemoryOrCpuMetrics",
				"timeSeriesPathGeneration",
			},
			Limits: RuntimeStateLimits{
				MaxReplications:            model.MaxReplications,
				MaxSweepParameters:         model.MaxSweepParameters,
				MaxSweepValues:             model.MaxSweepValues,
				MaxSweepScenarios:          model.MaxSweepScenarios,
				NumericalDefaultSamples:    numericalRunner.MaxSamples,
				NumericalMaxSamples:        10_000_000,
				HistogramDefaultBins:       numericalRunner.HistogramBins,
				HistogramMaxBins:           10_000,
				DiscreteMaxEvents:          discreteRunner.MaxEvents,
				DiscreteMaxSimulatedTime:   discreteRunner.MaxSimulatedTime,
				DiscreteMaxZeroDelayEvents: discreteRunner.MaxZeroDelayEvents,
				DiscreteMaxWaitSamples:     discreteRunner.MaxSamples,
				TimeSeriesMaxPaths:         model.MaxTimeSeriesPaths,
				TimeSeriesMaxPoints:        model.MaxTimeSeriesPoints,
			},
		}
		return successResponse(request, OperationRuntimeState, payload)
	}
	switch request.Operation {
	case OperationValidate, OperationCompile, OperationRun:
	default:
		return errorResponse(request, "INVALID_OPERATION", fmt.Sprintf("operation %q is not handled", request.Operation), "")
	}

	m, err := model.Parse(request.Model)
	if err != nil {
		return errorResponse(request, "INVALID_MODEL", err.Error(), "")
	}
	if engine.IsDiscreteModel(m) {
		if err := validateDiscreteRun(m); err != nil {
			code := "RUN_ERROR"
			if request.Operation == OperationValidate {
				code = "INVALID_MODEL"
			} else if request.Operation == OperationCompile {
				code = "COMPILE_ERROR"
			}
			return errorResponse(request, code, err.Error(), "")
		}
		if request.Operation == OperationValidate {
			return successResponse(request, OperationValidate, map[string]any{"valid": true, "modelId": m.ID})
		}
		if request.Operation == OperationCompile {
			return successResponse(request, OperationCompile, map[string]any{"valid": true, "modelId": m.ID})
		}
		result, err := engine.DefaultDiscreteEventRunner().Run(ctx, m)
		if err != nil {
			if ctx.Err() != nil {
				return Response{
					ProtocolVersion: ProtocolVersion,
					RequestID:       request.RequestID,
					Operation:       OperationCancel,
					Status:          StatusCancelled,
				}
			}
			return errorResponse(request, "RUN_ERROR", err.Error(), "")
		}
		return successResponse(request, OperationResult, result)
	}
	plan, err := engine.NewCompiler(components.BuiltInRegistry()).Compile(*m)
	if err != nil {
		return errorResponse(request, "COMPILE_ERROR", err.Error(), "")
	}
	if request.Operation == OperationValidate {
		return successResponse(request, OperationValidate, map[string]any{"valid": true, "modelId": m.ID})
	}
	if request.Operation == OperationCompile {
		return successResponse(request, OperationCompile, map[string]any{"valid": true, "modelId": m.ID})
	}

	var progressCallback func(uint64, uint64)
	if progress != nil {
		progressCallback = func(completed, total uint64) {
			progress(Progress{Completed: completed, Total: total})
		}
	}
	if m.Experiment.Sweep != nil {
		maxSamples := 1_000_000
		if m.Experiment.MaxSamples != nil {
			maxSamples = *m.Experiment.MaxSamples
		}
		sweep, err := engine.RunSweepWithThresholdsAndRiskMetrics(ctx, *m, maxSamples, engine.DefaultHistogramBins, m.Experiment.Percentiles, m.Experiment.Thresholds, m.Experiment.ValueAtRisk, m.Experiment.ExpectedShortfall)
		if err != nil {
			if ctx.Err() != nil {
				return Response{
					ProtocolVersion: ProtocolVersion,
					RequestID:       request.RequestID,
					Operation:       OperationCancel,
					Status:          StatusCancelled,
				}
			}
			return errorResponse(request, "RUN_ERROR", err.Error(), "")
		}
		return successResponse(request, OperationResult, sweep)
	}
	maxSamples := 1_000_000
	if m.Experiment.MaxSamples != nil {
		maxSamples = *m.Experiment.MaxSamples
	}
	result, err := engine.RunMonteCarloWithProgressAndExpectedShortfall(ctx, plan, m.Experiment.Seed, m.Experiment.Replications, maxSamples, engine.DefaultHistogramBins, progressCallback, m.Experiment.Percentiles, m.Experiment.Thresholds, m.Experiment.ValueAtRisk, m.Experiment.ExpectedShortfall)
	if err != nil {
		if ctx.Err() != nil {
			return Response{
				ProtocolVersion: ProtocolVersion,
				RequestID:       request.RequestID,
				Operation:       OperationCancel,
				Status:          StatusCancelled,
			}
		}
		return errorResponse(request, "RUN_ERROR", err.Error(), "")
	}
	return successResponse(request, OperationResult, result)
}

func validateDiscreteRun(m *model.Model) error {
	if m.Experiment.Sweep != nil {
		return fmt.Errorf("discrete-event sweeps are unsupported")
	}
	if len(m.Experiment.Outputs) > 0 {
		return fmt.Errorf("discrete-event output selectors are unsupported")
	}
	if len(m.Connections) > 0 {
		if _, err := engine.NewCompiler(components.BuiltInRegistry()).CompileDiscreteGraph(*m); err != nil {
			return err
		}
		return nil
	}
	counts := make(map[string]int)
	registry := components.BuiltInRegistry()
	for _, node := range m.Nodes {
		switch node.ComponentType {
		case "arrivalSource", "queue", "resourcePool", "service":
		default:
			return fmt.Errorf("mixed or unsupported discrete-event component %q at node %q", node.ComponentType, node.ID)
		}
		if _, err := registry.Lookup(node.ComponentType, node.ComponentVersion); err != nil {
			return fmt.Errorf("node %q: %w", node.ID, err)
		}
		counts[node.ComponentType]++
		if counts[node.ComponentType] > 1 {
			return fmt.Errorf("multiple %s nodes are unsupported outside the canonical graph subset", node.ComponentType)
		}
	}
	return nil
}

func successResponse(request Request, operation string, payload any) Response {
	data, err := json.Marshal(payload)
	if err != nil {
		return errorResponse(request, "ENCODE_ERROR", err.Error(), "")
	}
	return Response{
		ProtocolVersion: ProtocolVersion,
		RequestID:       request.RequestID,
		Operation:       operation,
		Status:          StatusOK,
		Payload:         data,
	}
}

func errorResponse(request Request, code, message, location string) Response {
	return Response{
		ProtocolVersion: ProtocolVersion,
		RequestID:       request.RequestID,
		Operation:       OperationError,
		Status:          StatusError,
		Error: &ProtocolError{
			Code:     code,
			Message:  message,
			Location: location,
		},
	}
}
