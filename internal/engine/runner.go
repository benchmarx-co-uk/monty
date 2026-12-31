package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/benchmarx-co-uk/monty/internal/components"
	"github.com/benchmarx-co-uk/monty/internal/model"
	"github.com/benchmarx-co-uk/monty/internal/stats"
)

const DefaultHistogramBins = 20

// MonteCarloResult contains bounded scalar samples and aggregate statistics.
type MonteCarloResult struct {
	Count             uint64                                   `json:"count"`
	Summaries         map[string]stats.Summary                 `json:"summaries"`
	Histograms        map[string]stats.Histogram               `json:"histograms"`
	Samples           map[string][]float64                     `json:"samples"`
	TimeSeries        map[string]*TimeSeriesPathResult         `json:"timeSeries,omitempty"`
	ValueAtRisk       map[string]stats.ValueAtRiskResult       `json:"valueAtRisk,omitempty"`
	ExpectedShortfall map[string]stats.ExpectedShortfallResult `json:"expectedShortfall,omitempty"`
}

type MonteCarloResults = MonteCarloResult
type RunResult = MonteCarloResult

// TimeSeriesPath is one bounded replication-level time-series sample.
type TimeSeriesPath struct {
	Replication uint64    `json:"replication"`
	Values      []float64 `json:"values"`
}

// TimeSeriesPathResult is the shared bounded path payload contract.
type TimeSeriesPathResult struct {
	Time     []float64        `json:"time"`
	Unit     string           `json:"unit,omitempty"`
	Count    uint64           `json:"count"`
	Retained int              `json:"retained"`
	Capped   bool             `json:"capped"`
	Paths    []TimeSeriesPath `json:"paths"`
}

type TimeSeriesResult = TimeSeriesPathResult
type PathResult = TimeSeriesPathResult
type Path = TimeSeriesPath

type SweepResult struct {
	Scenarios []SweepScenario `json:"scenarios"`
	Pairing   *SweepPairing   `json:"pairing,omitempty"`
}

type SweepPairing struct {
	Mode               string `json:"mode"`
	BaselineScenarioID string `json:"baselineScenarioId"`
	Seed               string `json:"seed"`
}

type SweepScenario struct {
	ID                string                                    `json:"id"`
	Seed              string                                    `json:"seed"`
	Parameters        map[string]json.RawMessage                `json:"parameters"`
	Result            *MonteCarloResult                         `json:"result"`
	PairedDifferences map[string]*stats.PairedDifferenceSummary `json:"pairedDifferences,omitempty"`
}

// BoundedRunner executes independent replications with explicit work and retention limits.
type BoundedRunner struct {
	MaxReplications int
	MaxSamples      int
	HistogramBins   int
}

func NewBoundedRunner(maxReplications, maxSamples, histogramBins int) (*BoundedRunner, error) {
	if maxReplications < 1 {
		return nil, fmt.Errorf("max replications must be positive")
	}
	if maxSamples < 1 {
		return nil, fmt.Errorf("sample cap must be positive")
	}
	if histogramBins < 1 {
		return nil, fmt.Errorf("histogram bins must be positive")
	}
	return &BoundedRunner{
		MaxReplications: maxReplications,
		MaxSamples:      maxSamples,
		HistogramBins:   histogramBins,
	}, nil
}

func DefaultBoundedRunner() *BoundedRunner {
	runner, err := NewBoundedRunner(model.MaxReplications, 1_000_000, DefaultHistogramBins)
	if err != nil {
		panic(err)
	}
	return runner
}

func (r *BoundedRunner) Run(ctx context.Context, plan *Plan, seed string, replications int) (*MonteCarloResult, error) {
	if r == nil {
		return nil, fmt.Errorf("bounded runner is nil")
	}
	return RunMonteCarlo(ctx, plan, seed, replications, r.MaxSamples, r.HistogramBins)
}

func RunMonteCarlo(ctx context.Context, plan *Plan, seed string, replications, maxSamples, histogramBins int) (*MonteCarloResult, error) {
	return RunMonteCarloWithProgress(ctx, plan, seed, replications, maxSamples, histogramBins, nil)
}

func RunMonteCarloWithProgress(ctx context.Context, plan *Plan, seed string, replications, maxSamples, histogramBins int, progress func(completed, total uint64)) (*MonteCarloResult, error) {
	return RunMonteCarloWithProgressAndOptions(ctx, plan, seed, replications, maxSamples, histogramBins, progress, nil)
}

func RunMonteCarloWithOptions(ctx context.Context, plan *Plan, seed string, replications, maxSamples, histogramBins int, percentiles []float64) (*MonteCarloResult, error) {
	return RunMonteCarloWithProgressAndOptions(ctx, plan, seed, replications, maxSamples, histogramBins, nil, percentiles)
}

func RunMonteCarloWithProgressAndOptions(ctx context.Context, plan *Plan, seed string, replications, maxSamples, histogramBins int, progress func(completed, total uint64), percentiles []float64) (*MonteCarloResult, error) {
	return runMonteCarloWithProgressAndOptions(ctx, plan, seed, replications, maxSamples, histogramBins, progress, percentiles, nil)
}

func RunMonteCarloWithThresholds(ctx context.Context, plan *Plan, seed string, replications, maxSamples, histogramBins int, percentiles []float64, thresholds []model.Threshold) (*MonteCarloResult, error) {
	return runMonteCarloWithProgressAndOptions(ctx, plan, seed, replications, maxSamples, histogramBins, nil, percentiles, thresholds)
}

func RunMonteCarloWithProgressAndThresholds(ctx context.Context, plan *Plan, seed string, replications, maxSamples, histogramBins int, progress func(completed, total uint64), percentiles []float64, thresholds []model.Threshold) (*MonteCarloResult, error) {
	return runMonteCarloWithProgressAndOptions(ctx, plan, seed, replications, maxSamples, histogramBins, progress, percentiles, thresholds)
}

func RunMonteCarloWithValueAtRisk(ctx context.Context, plan *Plan, seed string, replications, maxSamples, histogramBins int, percentiles []float64, thresholds []model.Threshold, valueAtRisk []model.ValueAtRisk) (*MonteCarloResult, error) {
	return RunMonteCarloWithProgressAndValueAtRisk(ctx, plan, seed, replications, maxSamples, histogramBins, nil, percentiles, thresholds, valueAtRisk)
}

func RunMonteCarloWithProgressAndValueAtRisk(ctx context.Context, plan *Plan, seed string, replications, maxSamples, histogramBins int, progress func(completed, total uint64), percentiles []float64, thresholds []model.Threshold, valueAtRisk []model.ValueAtRisk) (*MonteCarloResult, error) {
	result, err := runMonteCarloWithProgressAndOptions(ctx, plan, seed, replications, maxSamples, histogramBins, progress, percentiles, thresholds)
	if err != nil {
		return nil, err
	}
	if err := addValueAtRiskResults(result, plan, valueAtRisk); err != nil {
		return nil, err
	}
	return result, nil
}

func RunMonteCarloWithExpectedShortfall(ctx context.Context, plan *Plan, seed string, replications, maxSamples, histogramBins int, percentiles []float64, thresholds []model.Threshold, valueAtRisk []model.ValueAtRisk, expectedShortfall []model.ExpectedShortfall) (*MonteCarloResult, error) {
	return RunMonteCarloWithProgressAndExpectedShortfall(ctx, plan, seed, replications, maxSamples, histogramBins, nil, percentiles, thresholds, valueAtRisk, expectedShortfall)
}

func RunMonteCarloWithProgressAndExpectedShortfall(ctx context.Context, plan *Plan, seed string, replications, maxSamples, histogramBins int, progress func(completed, total uint64), percentiles []float64, thresholds []model.Threshold, valueAtRisk []model.ValueAtRisk, expectedShortfall []model.ExpectedShortfall) (*MonteCarloResult, error) {
	result, err := RunMonteCarloWithProgressAndValueAtRisk(ctx, plan, seed, replications, maxSamples, histogramBins, progress, percentiles, thresholds, valueAtRisk)
	if err != nil {
		return nil, err
	}
	if err := addExpectedShortfallResults(result, plan, expectedShortfall); err != nil {
		return nil, err
	}
	return result, nil
}

func addValueAtRiskResults(result *MonteCarloResult, plan *Plan, valueAtRisk []model.ValueAtRisk) error {
	if len(valueAtRisk) == 0 {
		return nil
	}
	if plan == nil {
		return fmt.Errorf("execution plan is nil")
	}
	result.ValueAtRisk = make(map[string]stats.ValueAtRiskResult, len(valueAtRisk))
	for _, config := range valueAtRisk {
		if plan.TimeSeries == nil {
			return fmt.Errorf("value at risk horizon requires a timeSeries grid")
		}
		if config.Horizon != plan.TimeSeries.Horizon {
			return fmt.Errorf("value at risk horizon %v does not match timeSeries horizon %v", config.Horizon, plan.TimeSeries.Horizon)
		}
		samples, exists := result.Samples[config.Output]
		if !exists {
			return fmt.Errorf("value at risk output %q not found in retained scalar samples", config.Output)
		}
		risk, err := stats.EmpiricalValueAtRisk(samples, config.Confidence)
		if err != nil {
			return err
		}
		risk.Output = config.Output
		risk.Horizon = config.Horizon
		risk.HorizonUnit = plan.TimeSeries.Unit
		risk.QuantileBasis = "retained-samples-capped"
		if summary, ok := result.Summaries[config.Output]; ok {
			risk.ObservedSampleCount = summary.Count
			risk.RetainedSampleCount = summary.Retained
			risk.QuantileBasis = summary.QuantileBasis
		}
		key := fmt.Sprintf("%s@confidence-%g", config.Output, config.Confidence)
		result.ValueAtRisk[key] = risk
	}
	return nil
}

func addExpectedShortfallResults(result *MonteCarloResult, plan *Plan, expectedShortfall []model.ExpectedShortfall) error {
	if len(expectedShortfall) == 0 {
		return nil
	}
	if result == nil {
		return fmt.Errorf("execution result is nil")
	}
	if plan == nil {
		return fmt.Errorf("execution plan is nil")
	}
	result.ExpectedShortfall = make(map[string]stats.ExpectedShortfallResult, len(expectedShortfall))
	for _, config := range expectedShortfall {
		if plan.TimeSeries == nil {
			return fmt.Errorf("expected shortfall horizon requires a timeSeries grid")
		}
		if config.Horizon != plan.TimeSeries.Horizon {
			return fmt.Errorf("expected shortfall horizon %v does not match timeSeries horizon %v", config.Horizon, plan.TimeSeries.Horizon)
		}
		samples, exists := result.Samples[config.Output]
		if !exists {
			return fmt.Errorf("expected shortfall output %q not found in retained scalar samples", config.Output)
		}
		risk, err := stats.EmpiricalExpectedShortfall(samples, config.Confidence)
		if err != nil {
			return err
		}
		risk.Output = config.Output
		risk.Horizon = config.Horizon
		risk.HorizonUnit = plan.TimeSeries.Unit
		risk.QuantileBasis = "retained-samples-capped"
		if summary, ok := result.Summaries[config.Output]; ok {
			risk.ObservedSampleCount = summary.Count
			risk.RetainedSampleCount = summary.Retained
			risk.QuantileBasis = summary.QuantileBasis
		}
		key := fmt.Sprintf("%s@confidence-%g", config.Output, config.Confidence)
		result.ExpectedShortfall[key] = risk
	}
	return nil
}

func runMonteCarloWithProgressAndOptions(ctx context.Context, plan *Plan, seed string, replications, maxSamples, histogramBins int, progress func(completed, total uint64), percentiles []float64, thresholds []model.Threshold) (*MonteCarloResult, error) {
	if plan == nil {
		return nil, fmt.Errorf("execution plan is nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if replications <= 0 {
		return nil, fmt.Errorf("replications must be positive")
	}
	if replications > model.MaxReplications {
		return nil, fmt.Errorf("replications exceeds limit %d", model.MaxReplications)
	}
	if maxSamples <= 0 {
		return nil, fmt.Errorf("sample cap must be positive")
	}
	if maxSamples > 10_000_000 {
		return nil, fmt.Errorf("sample cap exceeds limit %d", 10_000_000)
	}
	if histogramBins <= 0 {
		return nil, fmt.Errorf("histogram bins must be positive")
	}
	if histogramBins > 10_000 {
		return nil, fmt.Errorf("histogram bins exceeds limit %d", 10_000)
	}

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	accumulators := make(map[string]*stats.Accumulator)
	pathRecords := make(map[string][]TimeSeriesPath)
	pathCapped := make(map[string]bool)
	var pathTime []float64
	var pathUnit string
	if plan.TimeSeries != nil {
		pathTime = plan.TimeSeries.Grid()
		pathUnit = plan.TimeSeries.Unit
	}
	for replication := uint64(0); replication < uint64(replications); replication++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
		execution, err := Execute(plan, seed, replication)
		if err != nil {
			return nil, err
		}
		for name, values := range execution.Paths {
			if len(plan.Outputs) > 0 && !containsScalarOutput(plan.Outputs, name) {
				continue
			}
			if plan.TimeSeries == nil {
				continue
			}
			if len(pathRecords[name]) < plan.TimeSeries.MaxPaths {
				pathRecords[name] = append(pathRecords[name], TimeSeriesPath{
					Replication: replication,
					Values:      append([]float64(nil), values...),
				})
			} else {
				pathCapped[name] = true
			}
		}
		for name, value := range execution.Scalars {
			if len(plan.Outputs) > 0 && !containsScalarOutput(plan.Outputs, name) {
				continue
			}
			if math.IsNaN(value) || math.IsInf(value, 0) {
				return nil, fmt.Errorf("replication %d: scalar %q is non-finite", replication, name)
			}
			accumulator := accumulators[name]
			if accumulator == nil {
				accumulator, err = stats.NewAccumulatorWithThresholds(maxSamples, percentiles, thresholdConfigsForOutput(thresholds, name))
				if err != nil {
					return nil, err
				}
				accumulators[name] = accumulator
			}
			if err := accumulator.Observe(value); err != nil {
				return nil, fmt.Errorf("replication %d: scalar %q: %w", replication, name, err)
			}
		}
		if progress != nil {
			progress(replication+1, uint64(replications))
		}
	}

	result := &MonteCarloResult{
		Count:      uint64(replications),
		Summaries:  make(map[string]stats.Summary, len(accumulators)),
		Histograms: make(map[string]stats.Histogram, len(accumulators)),
		Samples:    make(map[string][]float64, len(accumulators)),
	}
	if len(pathRecords) > 0 {
		result.TimeSeries = make(map[string]*TimeSeriesPathResult, len(pathRecords))
		for name, paths := range pathRecords {
			result.TimeSeries[name] = &TimeSeriesPathResult{
				Time: pathTime, Unit: pathUnit,
				Count: uint64(replications), Retained: len(paths),
				Capped: pathCapped[name] || uint64(len(paths)) < uint64(replications),
				Paths:  paths,
			}
		}
	}
	for name, accumulator := range accumulators {
		result.Summaries[name] = accumulator.Summary()
		result.Histograms[name] = accumulator.Histogram(histogramBins)
		result.Samples[name] = accumulator.Samples()
	}
	for _, threshold := range thresholds {
		if _, exists := result.Summaries[threshold.Output]; !exists {
			return nil, fmt.Errorf("threshold output %q not found in scalar outputs", threshold.Output)
		}
	}
	return result, nil
}

func thresholdConfigsForOutput(thresholds []model.Threshold, output string) []stats.ThresholdConfig {
	configs := make([]stats.ThresholdConfig, 0)
	for _, threshold := range thresholds {
		if threshold.Output == output {
			configs = append(configs, stats.ThresholdConfig{
				Value: threshold.Value, Comparison: threshold.Comparison,
			})
		}
	}
	return configs
}

func RunMonteCarloWithContext(ctx context.Context, plan *Plan, seed string, replications, maxSamples, histogramBins int) (*MonteCarloResult, error) {
	return RunMonteCarlo(ctx, plan, seed, replications, maxSamples, histogramBins)
}

func containsScalarOutput(outputs []string, name string) bool {
	for _, output := range outputs {
		if output == name {
			return true
		}
	}
	return false
}

// RunSweep executes the Cartesian product of experiment sweep parameter values.
// Scenario seeds are derived deterministically from the base seed and zero-based
// scenario index with SplitMix64, so changing a value does not change other
// scenarios and repeated runs produce identical JSON.
func RunSweep(ctx context.Context, m model.Model, maxSamples, histogramBins int) (*SweepResult, error) {
	return RunSweepWithOptions(ctx, m, maxSamples, histogramBins, nil)
}

func RunSweepWithOptions(ctx context.Context, m model.Model, maxSamples, histogramBins int, percentiles []float64) (*SweepResult, error) {
	return runSweepWithOptionsAndThresholds(ctx, m, maxSamples, histogramBins, percentiles, nil, nil)
}

func RunSweepWithThresholds(ctx context.Context, m model.Model, maxSamples, histogramBins int, percentiles []float64, thresholds []model.Threshold) (*SweepResult, error) {
	return runSweepWithOptionsAndThresholds(ctx, m, maxSamples, histogramBins, percentiles, thresholds, nil)
}

func RunSweepWithThresholdsAndValueAtRisk(ctx context.Context, m model.Model, maxSamples, histogramBins int, percentiles []float64, thresholds []model.Threshold, valueAtRisk []model.ValueAtRisk) (*SweepResult, error) {
	return runSweepWithOptionsAndThresholds(ctx, m, maxSamples, histogramBins, percentiles, thresholds, valueAtRisk)
}

func RunSweepWithThresholdsAndRiskMetrics(ctx context.Context, m model.Model, maxSamples, histogramBins int, percentiles []float64, thresholds []model.Threshold, valueAtRisk []model.ValueAtRisk, expectedShortfall []model.ExpectedShortfall) (*SweepResult, error) {
	return runSweepWithOptionsAndRiskMetrics(ctx, m, maxSamples, histogramBins, percentiles, thresholds, valueAtRisk, expectedShortfall)
}

func runSweepWithOptionsAndThresholds(ctx context.Context, m model.Model, maxSamples, histogramBins int, percentiles []float64, thresholds []model.Threshold, valueAtRisk ...[]model.ValueAtRisk) (*SweepResult, error) {
	var configs []model.ValueAtRisk
	if len(valueAtRisk) > 0 {
		configs = valueAtRisk[0]
	}
	return runSweepWithOptionsAndRiskMetrics(ctx, m, maxSamples, histogramBins, percentiles, thresholds, configs, nil)
}

func runSweepWithOptionsAndRiskMetrics(ctx context.Context, m model.Model, maxSamples, histogramBins int, percentiles []float64, thresholds []model.Threshold, valueAtRiskConfigs []model.ValueAtRisk, expectedShortfallConfigs []model.ExpectedShortfall) (*SweepResult, error) {
	if err := model.ValidateModel(m); err != nil {
		return nil, fmt.Errorf("invalid model: %w", err)
	}
	if m.Experiment.Sweep == nil {
		return nil, fmt.Errorf("experiment sweep is required")
	}

	combinations := make([][]model.SweepParameter, 0)
	var build func(int, []model.SweepParameter)
	build = func(parameterIndex int, prefix []model.SweepParameter) {
		if parameterIndex == len(m.Experiment.Sweep.Parameters) {
			combinations = append(combinations, append([]model.SweepParameter(nil), prefix...))
			return
		}
		parameter := m.Experiment.Sweep.Parameters[parameterIndex]
		for _, value := range parameter.Values {
			build(parameterIndex+1, append(prefix, model.SweepParameter{
				Name: parameter.Name, NodeID: parameter.NodeID, Path: parameter.Path,
				Values: []json.RawMessage{append(json.RawMessage(nil), value...)},
			}))
		}
	}
	build(0, nil)

	result := &SweepResult{Scenarios: make([]SweepScenario, 0, len(combinations))}
	var baselinePlan *Plan
	if m.Experiment.Sweep.CommonRandom {
		compiledBaseline, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
		if err != nil {
			return nil, fmt.Errorf("paired baseline compile: %w", err)
		}
		baselinePlan = compiledBaseline
		result.Pairing = &SweepPairing{
			Mode:               "common-random-numbers",
			BaselineScenarioID: "scenario-0001",
			Seed:               m.Experiment.Seed,
		}
	}
	for index, combination := range combinations {
		scenarioModel := m
		scenarioModel.Nodes = cloneNodes(m.Nodes)
		parameters := make(map[string]json.RawMessage, len(combination))
		for _, parameter := range combination {
			value := parameter.Values[0]
			parameters[parameter.Name] = append(json.RawMessage(nil), value...)
			if err := patchSweepValue(&scenarioModel, parameter.NodeID, parameter.Path, value); err != nil {
				return nil, fmt.Errorf("scenario %d parameter %q: %w", index, parameter.Name, err)
			}
		}
		seed, err := deriveSweepSeed(m.Experiment.Seed, uint64(index))
		if m.Experiment.Sweep.CommonRandom {
			seed = m.Experiment.Seed
		}
		if err != nil {
			return nil, err
		}
		plan, err := NewCompiler(components.BuiltInRegistry()).Compile(scenarioModel)
		if err != nil {
			return nil, fmt.Errorf("scenario %d compile: %w", index, err)
		}
		pairedDifferences := map[string]*stats.PairedDifferenceSummary(nil)
		if m.Experiment.Sweep.CommonRandom {
			if err := validatePairedPlans(baselinePlan, plan); err != nil {
				return nil, fmt.Errorf("scenario %d incompatible with paired baseline: %w", index, err)
			}
			if index > 0 {
				pairedDifferences, err = RunPairedDifferences(ctx, baselinePlan, plan, m.Experiment.Seed, scenarioModel.Experiment.Replications)
				if err != nil {
					return nil, fmt.Errorf("scenario %d paired differences: %w", index, err)
				}
			}
		}
		scenarioResult, err := RunMonteCarloWithThresholds(ctx, plan, seed, scenarioModel.Experiment.Replications, maxSamples, histogramBins, percentiles, thresholds)
		if err != nil {
			return nil, fmt.Errorf("scenario %d run: %w", index, err)
		}
		if err := addValueAtRiskResults(scenarioResult, plan, valueAtRiskConfigs); err != nil {
			return nil, fmt.Errorf("scenario %d value at risk: %w", index, err)
		}
		if err := addExpectedShortfallResults(scenarioResult, plan, expectedShortfallConfigs); err != nil {
			return nil, fmt.Errorf("scenario %d expected shortfall: %w", index, err)
		}
		result.Scenarios = append(result.Scenarios, SweepScenario{
			ID:                fmt.Sprintf("scenario-%04d", index+1),
			Seed:              seed,
			Parameters:        parameters,
			Result:            scenarioResult,
			PairedDifferences: pairedDifferences,
		})
	}
	return result, nil
}

func cloneNodes(nodes []model.Node) []model.Node {
	cloned := make([]model.Node, len(nodes))
	for i, node := range nodes {
		cloned[i] = node
		cloned[i].Config = append(json.RawMessage(nil), node.Config...)
	}
	return cloned
}

func validatePairedPlans(baseline, scenario *Plan) error {
	if baseline == nil || scenario == nil {
		return fmt.Errorf("paired execution plan is nil")
	}
	if len(baseline.Nodes) != len(scenario.Nodes) {
		return fmt.Errorf("node structure differs")
	}
	for i := range baseline.Nodes {
		baseNode := baseline.Nodes[i]
		scenarioNode := scenario.Nodes[i]
		if baseNode.ID != scenarioNode.ID {
			return fmt.Errorf("node IDs differ at position %d", i)
		}
		if baseNode.Descriptor.Type != scenarioNode.Descriptor.Type || baseNode.Descriptor.Version != scenarioNode.Descriptor.Version {
			return fmt.Errorf("random stream node %q component differs", baseNode.ID)
		}
	}
	if len(baseline.Connections) != len(scenario.Connections) {
		return fmt.Errorf("connection structure differs")
	}
	for i := range baseline.Connections {
		baseConnection := baseline.Connections[i]
		scenarioConnection := scenario.Connections[i]
		if baseConnection.ID != scenarioConnection.ID ||
			baseConnection.SourceNode != scenarioConnection.SourceNode ||
			baseConnection.SourcePort != scenarioConnection.SourcePort ||
			baseConnection.TargetNode != scenarioConnection.TargetNode ||
			baseConnection.TargetPort != scenarioConnection.TargetPort ||
			baseConnection.Selector != scenarioConnection.Selector {
			return fmt.Errorf("connection structure differs at position %d", i)
		}
	}
	if len(baseline.Outputs) != len(scenario.Outputs) {
		return fmt.Errorf("scalar output structure differs")
	}
	for i := range baseline.Outputs {
		if baseline.Outputs[i] != scenario.Outputs[i] {
			return fmt.Errorf("scalar output structure differs")
		}
	}
	return nil
}

func RunPairedDifferences(ctx context.Context, baseline, scenario *Plan, seed string, replications int) (map[string]*stats.PairedDifferenceSummary, error) {
	if err := validatePairedPlans(baseline, scenario); err != nil {
		return nil, err
	}
	if replications <= 0 {
		return nil, fmt.Errorf("replications must be positive")
	}
	if replications > model.MaxReplications {
		return nil, fmt.Errorf("replications exceeds limit %d", model.MaxReplications)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	accumulators := make(map[string]*stats.PairedDifferenceAccumulator)
	outputNames := make([]string, 0)
	for _, name := range baseline.Outputs {
		outputNames = append(outputNames, name)
		accumulators[name] = stats.NewPairedDifferenceAccumulator()
	}
	if len(outputNames) == 0 {
		return nil, fmt.Errorf("paired differences require explicit scalar outputs")
	}
	for replication := uint64(0); replication < uint64(replications); replication++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
		baseExecution, err := Execute(baseline, seed, replication)
		if err != nil {
			return nil, fmt.Errorf("baseline replication %d: %w", replication, err)
		}
		scenarioExecution, err := Execute(scenario, seed, replication)
		if err != nil {
			return nil, fmt.Errorf("scenario replication %d: %w", replication, err)
		}
		for _, name := range outputNames {
			baseValue, baseExists := baseExecution.Scalars[name]
			scenarioValue, scenarioExists := scenarioExecution.Scalars[name]
			if !baseExists || !scenarioExists {
				return nil, fmt.Errorf("paired scalar output %q is missing", name)
			}
			if math.IsNaN(baseValue) || math.IsInf(baseValue, 0) || math.IsNaN(scenarioValue) || math.IsInf(scenarioValue, 0) {
				return nil, fmt.Errorf("replication %d: paired scalar %q is non-finite", replication, name)
			}
			if err := accumulators[name].Observe(scenarioValue - baseValue); err != nil {
				return nil, fmt.Errorf("replication %d: paired scalar %q: %w", replication, name, err)
			}
		}
	}
	result := make(map[string]*stats.PairedDifferenceSummary, len(accumulators))
	for name, accumulator := range accumulators {
		summary := accumulator.Summary()
		result[name] = &summary
	}
	return result, nil
}

func patchSweepValue(m *model.Model, nodeID, pointer string, value json.RawMessage) error {
	for i := range m.Nodes {
		if m.Nodes[i].ID != nodeID {
			continue
		}
		var config map[string]any
		decoder := json.NewDecoder(strings.NewReader(string(m.Nodes[i].Config)))
		decoder.UseNumber()
		if err := decoder.Decode(&config); err != nil {
			return fmt.Errorf("decode node config: %w", err)
		}
		var replacement any
		decoder = json.NewDecoder(strings.NewReader(string(value)))
		decoder.UseNumber()
		if err := decoder.Decode(&replacement); err != nil {
			return fmt.Errorf("decode value: %w", err)
		}
		if err := setJSONPointer(config, pointer, replacement); err != nil {
			return err
		}
		encoded, err := json.Marshal(config)
		if err != nil {
			return fmt.Errorf("encode node config: %w", err)
		}
		m.Nodes[i].Config = encoded
		return nil
	}
	return fmt.Errorf("unknown sweep node %q", nodeID)
}

func setJSONPointer(config map[string]any, pointer string, value any) error {
	if !strings.HasPrefix(pointer, "#/") {
		return fmt.Errorf("path must be a JSON Pointer")
	}
	segments := strings.Split(strings.TrimPrefix(pointer, "#/"), "/")
	current := config
	for i, encoded := range segments {
		name, err := decodeSweepSegment(encoded)
		if err != nil {
			return err
		}
		if i == len(segments)-1 {
			if _, exists := current[name]; !exists {
				return fmt.Errorf("path %q references missing config field %q", pointer, name)
			}
			current[name] = value
			return nil
		}
		next, exists := current[name].(map[string]any)
		if !exists {
			return fmt.Errorf("path %q traverses missing object field %q", pointer, name)
		}
		current = next
	}
	return nil
}

func decodeSweepSegment(segment string) (string, error) {
	var decoded strings.Builder
	for i := 0; i < len(segment); i++ {
		if segment[i] != '~' {
			decoded.WriteByte(segment[i])
			continue
		}
		if i+1 >= len(segment) {
			return "", fmt.Errorf("invalid JSON Pointer escape")
		}
		i++
		switch segment[i] {
		case '0':
			decoded.WriteByte('~')
		case '1':
			decoded.WriteByte('/')
		default:
			return "", fmt.Errorf("invalid JSON Pointer escape ~%c", segment[i])
		}
	}
	return decoded.String(), nil
}

func deriveSweepSeed(base string, scenarioIndex uint64) (string, error) {
	seed, err := strconv.ParseUint(base, 10, 64)
	if err != nil {
		return "", fmt.Errorf("experiment seed must be an unsigned 64-bit decimal string")
	}
	mixed := seed ^ ((scenarioIndex + 1) * 0x9e3779b97f4a7c15)
	mixed = (mixed ^ (mixed >> 30)) * 0xbf58476d1ce4e5b9
	mixed = (mixed ^ (mixed >> 27)) * 0x94d049bb133111eb
	mixed ^= mixed >> 31
	return strconv.FormatUint(mixed, 10), nil
}
