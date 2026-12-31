package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
)

const (
	FormatVersion1        = "1"
	MaxReplications       = 10_000_000
	MaxSweepParameters    = 32
	MaxSweepValues        = 100
	MaxSweepScenarios     = 10_000
	MaxResultSamples      = 10_000_000
	MaxPercentiles        = 100
	MaxThresholds         = 100
	MaxCorrelationGroups  = 32
	MaxCorrelationInputs  = 128
	MaxTimeSeriesPaths    = 10_000
	MaxTimeSeriesPoints   = 10_000
	MaxMaintenanceWindows = 100
)

type Model struct {
	FormatVersion string        `json:"formatVersion"`
	ID            string        `json:"id"`
	Name          string        `json:"name"`
	Submodels     []Submodel    `json:"submodels,omitempty"`
	Nodes         []Node        `json:"nodes"`
	Connections   []Connection  `json:"connections"`
	Experiment    Experiment    `json:"experiment"`
	Correlations  []Correlation `json:"correlations,omitempty"`
	TimeSeries    *TimeSeries   `json:"timeSeries,omitempty"`
}

type TimeSeries struct {
	Version   string  `json:"version"`
	Start     float64 `json:"start"`
	Step      float64 `json:"step"`
	Horizon   float64 `json:"horizon"`
	Unit      string  `json:"unit"`
	MaxPaths  int     `json:"maxPaths"`
	MaxPoints int     `json:"maxPoints"`
}

type TimeSeriesGrid = TimeSeries

type Correlation struct {
	Name    string      `json:"name"`
	Version string      `json:"version"`
	Inputs  []string    `json:"inputs"`
	Matrix  [][]float64 `json:"matrix"`
}

type Submodel struct {
	ID          string         `json:"id"`
	Version     string         `json:"version"`
	Inputs      []SubmodelPort `json:"inputs"`
	Outputs     []SubmodelPort `json:"outputs"`
	Nodes       []Node         `json:"nodes"`
	Connections []Connection   `json:"connections"`
}

type SubmodelPort struct {
	Name   string  `json:"name"`
	NodeID string  `json:"nodeId"`
	Port   string  `json:"port"`
	Schema *Schema `json:"schema"`
}

type Node struct {
	ID               string          `json:"id"`
	ComponentType    string          `json:"componentType"`
	ComponentVersion string          `json:"componentVersion"`
	Config           json.RawMessage `json:"config"`
	Position         *Position       `json:"position,omitempty"`
}

type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type Connection struct {
	ID       string   `json:"id"`
	Source   Endpoint `json:"source"`
	Target   Endpoint `json:"target"`
	Selector string   `json:"selector,omitempty"`
}

type Endpoint struct {
	NodeID string `json:"nodeId"`
	Port   string `json:"port"`
}

type Experiment struct {
	Seed                string              `json:"seed"`
	Replications        int                 `json:"replications"`
	Outputs             []string            `json:"outputs"`
	TimeUnit            string              `json:"timeUnit,omitempty"`
	DecimalPlaces       *int                `json:"decimalPlaces,omitempty"`
	Deadline            *int64              `json:"deadline,omitempty"`
	ObservationHorizon  *int64              `json:"observationHorizon,omitempty"`
	MaintenanceSchedule []MaintenanceWindow `json:"maintenanceSchedule,omitempty"`
	Sweep               *Sweep              `json:"sweep,omitempty"`
	Percentiles         []float64           `json:"percentiles,omitempty"`
	MaxSamples          *int                `json:"maxSamples,omitempty"`
	Thresholds          []Threshold         `json:"thresholds,omitempty"`
	ValueAtRisk         []ValueAtRisk       `json:"valueAtRisk,omitempty"`
	ExpectedShortfall   []ExpectedShortfall `json:"expectedShortfall,omitempty"`
}

type MaintenanceWindow struct {
	Start    int64 `json:"start"`
	Duration int64 `json:"duration"`
}

type Threshold struct {
	Output     string  `json:"output"`
	Value      float64 `json:"value"`
	Comparison string  `json:"comparison"`
}

type ValueAtRisk struct {
	Output     string  `json:"output"`
	Confidence float64 `json:"confidence"`
	Horizon    float64 `json:"horizon"`
}

type ExpectedShortfall struct {
	Output     string  `json:"output"`
	Confidence float64 `json:"confidence"`
	Horizon    float64 `json:"horizon"`
}

type Sweep struct {
	Parameters   []SweepParameter `json:"parameters"`
	CommonRandom bool             `json:"commonRandom,omitempty"`
}

type SweepParameter struct {
	Name   string            `json:"name"`
	NodeID string            `json:"nodeId"`
	Path   string            `json:"path"`
	Values []json.RawMessage `json:"values"`
}

type Schema struct {
	Type       string             `json:"type,omitempty"`
	Properties map[string]*Schema `json:"properties,omitempty"`
	Required   []string           `json:"required,omitempty"`
	Items      *Schema            `json:"items,omitempty"`
	Enum       []any              `json:"enum,omitempty"`
	Minimum    *float64           `json:"minimum,omitempty"`
	Maximum    *float64           `json:"maximum,omitempty"`
}

func (t *TimeSeries) UnmarshalJSON(data []byte) error {
	type timeSeriesAlias TimeSeries
	var aux timeSeriesAlias
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&aux); err != nil {
		return err
	}
	*t = TimeSeries(aux)
	return nil
}

func (t *TimeSeries) Grid() []float64 {
	if t == nil {
		return nil
	}
	points := make([]float64, 0, t.MaxPoints)
	for value := t.Start; value <= t.Horizon; value += t.Step {
		points = append(points, value)
		if len(points) >= t.MaxPoints {
			break
		}
	}
	return points
}

func (c *Correlation) UnmarshalJSON(data []byte) error {
	aux := struct {
		Name    string              `json:"name"`
		Version string              `json:"version"`
		Inputs  []string            `json:"inputs"`
		Matrix  [][]json.RawMessage `json:"matrix"`
	}{}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&aux); err != nil {
		return err
	}

	matrix := make([][]float64, len(aux.Matrix))
	for i, row := range aux.Matrix {
		matrix[i] = make([]float64, len(row))
		for j, raw := range row {
			var number json.Number
			if err := json.Unmarshal(raw, &number); err != nil {
				return fmt.Errorf("correlation matrix value [%d][%d] must be finite", i, j)
			}
			value, err := number.Float64()
			if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
				return fmt.Errorf("correlation matrix value [%d][%d] must be finite", i, j)
			}
			matrix[i][j] = value
		}
	}

	*c = Correlation{
		Name:    aux.Name,
		Version: aux.Version,
		Inputs:  aux.Inputs,
		Matrix:  matrix,
	}
	return nil
}

func (m *Model) UnmarshalJSON(data []byte) error {
	type modelAlias Model
	aux := struct {
		FormatVersion json.RawMessage `json:"formatVersion"`
		ID            string          `json:"id"`
		Name          string          `json:"name"`
		Submodels     []Submodel      `json:"submodels,omitempty"`
		Nodes         []Node          `json:"nodes"`
		Connections   []Connection    `json:"connections"`
		Experiment    Experiment      `json:"experiment"`
		Correlations  []Correlation   `json:"correlations,omitempty"`
		TimeSeries    *TimeSeries     `json:"timeSeries,omitempty"`
	}{}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&aux); err != nil {
		return err
	}

	version, err := parseFormatVersion(aux.FormatVersion)
	if err != nil {
		return err
	}
	*m = Model{
		FormatVersion: version,
		ID:            aux.ID,
		Name:          aux.Name,
		Submodels:     aux.Submodels,
		Nodes:         aux.Nodes,
		Connections:   aux.Connections,
		Experiment:    aux.Experiment,
		Correlations:  aux.Correlations,
		TimeSeries:    aux.TimeSeries,
	}
	return nil
}

func parseFormatVersion(raw json.RawMessage) (string, error) {
	if len(raw) == 0 {
		return "", fmt.Errorf("formatVersion is required")
	}

	var stringVersion string
	if err := json.Unmarshal(raw, &stringVersion); err == nil {
		return stringVersion, nil
	}

	var numberVersion json.Number
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&numberVersion); err != nil {
		return "", fmt.Errorf("formatVersion must be a string or number")
	}
	return numberVersion.String(), nil
}

func Parse(data []byte) (*Model, error) {
	var model Model
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&model); err != nil {
		return nil, fmt.Errorf("invalid model JSON: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); err == nil {
		return nil, fmt.Errorf("invalid model JSON: multiple JSON values")
	}
	if err := ValidateModel(model); err != nil {
		return nil, err
	}
	return &model, nil
}

func ParseModel(data []byte) (*Model, error) {
	return Parse(data)
}

func Marshal(model *Model) ([]byte, error) {
	if model == nil {
		return nil, fmt.Errorf("model is nil")
	}
	if err := ValidateModel(*model); err != nil {
		return nil, err
	}
	return json.Marshal(model)
}

func MarshalModel(model *Model) ([]byte, error) {
	return Marshal(model)
}

func Validate(model Model) error {
	return ValidateModel(model)
}

func ValidateModel(model Model) error {
	if model.FormatVersion != FormatVersion1 {
		return fmt.Errorf("unsupported formatVersion %q: expected %q", model.FormatVersion, FormatVersion1)
	}
	if model.ID == "" {
		return fmt.Errorf("model id is required")
	}
	if model.Name == "" {
		return fmt.Errorf("model name is required")
	}
	if model.Nodes == nil {
		return fmt.Errorf("nodes is required")
	}
	if model.Connections == nil {
		return fmt.Errorf("connections is required")
	}

	nodeIDs := make(map[string]struct{}, len(model.Nodes))
	for i := range model.Nodes {
		node := model.Nodes[i]
		if node.ID == "" {
			return fmt.Errorf("node %d: id is required", i)
		}
		if _, exists := nodeIDs[node.ID]; exists {
			return fmt.Errorf("duplicate node id %q", node.ID)
		}
		nodeIDs[node.ID] = struct{}{}
		if node.ComponentType == "" {
			return fmt.Errorf("node %q: componentType is required", node.ID)
		}
		if node.ComponentVersion == "" {
			return fmt.Errorf("node %q: componentVersion is required", node.ID)
		}
		if len(node.Config) == 0 {
			return fmt.Errorf("node %q: config is required", node.ID)
		}
		var config any
		if err := json.Unmarshal(node.Config, &config); err != nil {
			return fmt.Errorf("node %q: invalid config: %w", node.ID, err)
		}
		if config != nil {
			if _, ok := config.(map[string]any); !ok {
				return fmt.Errorf("node %q: config must be an object", node.ID)
			}
		}
		if node.Position != nil {
			if math.IsNaN(node.Position.X) || math.IsInf(node.Position.X, 0) ||
				math.IsNaN(node.Position.Y) || math.IsInf(node.Position.Y, 0) {
				return fmt.Errorf("node %q: position must contain finite coordinates", node.ID)
			}
		}
	}

	connectionIDs := make(map[string]struct{}, len(model.Connections))
	for i := range model.Connections {
		connection := model.Connections[i]
		if connection.ID == "" {
			return fmt.Errorf("connection %d: id is required", i)
		}
		if _, exists := connectionIDs[connection.ID]; exists {
			return fmt.Errorf("duplicate connection id %q", connection.ID)
		}
		connectionIDs[connection.ID] = struct{}{}
		if connection.Source.NodeID == "" || connection.Source.Port == "" {
			return fmt.Errorf("connection %q: source nodeId and port are required", connection.ID)
		}
		if connection.Target.NodeID == "" || connection.Target.Port == "" {
			return fmt.Errorf("connection %q: target nodeId and port are required", connection.ID)
		}
	}

	for i := range model.Connections {
		connection := model.Connections[i]
		if _, exists := nodeIDs[connection.Source.NodeID]; !exists {
			return fmt.Errorf("connection %q: unknown source node %q", connection.ID, connection.Source.NodeID)
		}
		if _, exists := nodeIDs[connection.Target.NodeID]; !exists {
			return fmt.Errorf("connection %q: unknown target node %q", connection.ID, connection.Target.NodeID)
		}
	}

	if err := validateSubmodels(model.Submodels); err != nil {
		return err
	}
	if err := validateCorrelations(model.Correlations); err != nil {
		return err
	}
	if err := validateTimeSeries(model.TimeSeries); err != nil {
		return err
	}
	if model.Experiment.Seed == "" {
		return fmt.Errorf("experiment seed is required")
	}
	if _, err := strconv.ParseUint(model.Experiment.Seed, 10, 64); err != nil {
		return fmt.Errorf("experiment seed must be an unsigned 64-bit decimal string")
	}
	if model.Experiment.Replications <= 0 {
		return fmt.Errorf("experiment replications must be positive")
	}
	if model.Experiment.Replications > MaxReplications {
		return fmt.Errorf("experiment replications exceeds limit %d", MaxReplications)
	}
	if model.Experiment.Outputs == nil {
		return fmt.Errorf("experiment outputs is required")
	}
	if model.Experiment.DecimalPlaces != nil && (*model.Experiment.DecimalPlaces < 0 || *model.Experiment.DecimalPlaces > 12) {
		return fmt.Errorf("experiment decimalPlaces must be between 0 and 12")
	}
	if len(model.Experiment.Percentiles) > MaxPercentiles {
		return fmt.Errorf("experiment percentiles exceeds limit %d", MaxPercentiles)
	}
	percentileValues := make(map[float64]struct{}, len(model.Experiment.Percentiles))
	for i, percentile := range model.Experiment.Percentiles {
		if math.IsNaN(percentile) || math.IsInf(percentile, 0) || percentile < 0 || percentile > 100 {
			return fmt.Errorf("experiment percentile %d must be between 0 and 100", i)
		}
		if _, exists := percentileValues[percentile]; exists {
			return fmt.Errorf("experiment percentiles contains duplicate percentile %v", percentile)
		}
		percentileValues[percentile] = struct{}{}
	}
	if model.Experiment.MaxSamples != nil && *model.Experiment.MaxSamples <= 0 {
		return fmt.Errorf("experiment maxSamples must be positive")
	}
	if model.Experiment.MaxSamples != nil && *model.Experiment.MaxSamples > MaxResultSamples {
		return fmt.Errorf("experiment maxSamples exceeds limit %d", MaxResultSamples)
	}
	if model.Experiment.Deadline != nil {
		if *model.Experiment.Deadline < 0 {
			return fmt.Errorf("experiment deadline must be non-negative")
		}
		if *model.Experiment.Deadline > 1_000_000_000 {
			return fmt.Errorf("experiment deadline exceeds limit 1000000000")
		}
	}
	if model.Experiment.ObservationHorizon != nil {
		if *model.Experiment.ObservationHorizon <= 0 {
			return fmt.Errorf("experiment observationHorizon must be positive")
		}
		if *model.Experiment.ObservationHorizon > 1_000_000_000 {
			return fmt.Errorf("experiment observationHorizon exceeds limit 1000000000")
		}
	}
	if len(model.Experiment.MaintenanceSchedule) > MaxMaintenanceWindows {
		return fmt.Errorf("experiment maintenanceSchedule exceeds limit %d", MaxMaintenanceWindows)
	}
	for i, window := range model.Experiment.MaintenanceSchedule {
		if window.Start < 0 {
			return fmt.Errorf("experiment maintenanceSchedule %d start must be non-negative", i)
		}
		if window.Start > 1_000_000_000 {
			return fmt.Errorf("experiment maintenanceSchedule %d start exceeds limit 1000000000", i)
		}
		if window.Duration <= 0 {
			return fmt.Errorf("experiment maintenanceSchedule %d duration must be positive", i)
		}
		if window.Duration > 1_000_000_000 {
			return fmt.Errorf("experiment maintenanceSchedule %d duration exceeds limit 1000000000", i)
		}
		if model.Experiment.ObservationHorizon != nil && window.Start >= *model.Experiment.ObservationHorizon {
			return fmt.Errorf("experiment maintenanceSchedule %d start must be before observationHorizon", i)
		}
	}
	if len(model.Experiment.Thresholds) > MaxThresholds {
		return fmt.Errorf("experiment thresholds exceeds limit %d", MaxThresholds)
	}
	for i, threshold := range model.Experiment.Thresholds {
		if threshold.Output == "" {
			return fmt.Errorf("experiment threshold %d output is required", i)
		}
		if len(model.Experiment.Outputs) > 0 {
			foundOutput := false
			for _, output := range model.Experiment.Outputs {
				if output == threshold.Output {
					foundOutput = true
					break
				}
			}
			if !foundOutput {
				return fmt.Errorf("experiment threshold %d output %q is not in experiment outputs", i, threshold.Output)
			}
		}
		if math.IsNaN(threshold.Value) || math.IsInf(threshold.Value, 0) {
			return fmt.Errorf("experiment threshold %d value must be finite", i)
		}
		if threshold.Comparison != "greater-than" && threshold.Comparison != "greater-than-or-equal" {
			return fmt.Errorf("experiment threshold %d comparison must be greater-than or greater-than-or-equal", i)
		}
	}
	if len(model.Experiment.ValueAtRisk) > MaxThresholds {
		return fmt.Errorf("experiment valueAtRisk exceeds limit %d", MaxThresholds)
	}
	for i, valueAtRisk := range model.Experiment.ValueAtRisk {
		if valueAtRisk.Output == "" {
			return fmt.Errorf("experiment valueAtRisk %d output is required", i)
		}
		if len(model.Experiment.Outputs) > 0 {
			foundOutput := false
			for _, output := range model.Experiment.Outputs {
				if output == valueAtRisk.Output {
					foundOutput = true
					break
				}
			}
			if !foundOutput {
				return fmt.Errorf("experiment valueAtRisk %d output %q is not in experiment outputs", i, valueAtRisk.Output)
			}
		}
		if math.IsNaN(valueAtRisk.Confidence) || math.IsInf(valueAtRisk.Confidence, 0) || valueAtRisk.Confidence <= 0 || valueAtRisk.Confidence > 100 {
			return fmt.Errorf("experiment valueAtRisk %d confidence must be greater than 0 and at most 100", i)
		}
		if math.IsNaN(valueAtRisk.Horizon) || math.IsInf(valueAtRisk.Horizon, 0) || valueAtRisk.Horizon <= 0 {
			return fmt.Errorf("experiment valueAtRisk %d horizon must be finite and positive", i)
		}
	}
	if len(model.Experiment.ExpectedShortfall) > MaxThresholds {
		return fmt.Errorf("experiment expectedShortfall exceeds limit %d", MaxThresholds)
	}
	for i, expectedShortfall := range model.Experiment.ExpectedShortfall {
		if expectedShortfall.Output == "" {
			return fmt.Errorf("experiment expectedShortfall %d output is required", i)
		}
		if len(model.Experiment.Outputs) > 0 {
			foundOutput := false
			for _, output := range model.Experiment.Outputs {
				if output == expectedShortfall.Output {
					foundOutput = true
					break
				}
			}
			if !foundOutput {
				return fmt.Errorf("experiment expectedShortfall %d output %q is not in experiment outputs", i, expectedShortfall.Output)
			}
		}
		if math.IsNaN(expectedShortfall.Confidence) || math.IsInf(expectedShortfall.Confidence, 0) || expectedShortfall.Confidence <= 0 || expectedShortfall.Confidence > 100 {
			return fmt.Errorf("experiment expectedShortfall %d confidence must be greater than 0 and at most 100", i)
		}
		if math.IsNaN(expectedShortfall.Horizon) || math.IsInf(expectedShortfall.Horizon, 0) || expectedShortfall.Horizon <= 0 {
			return fmt.Errorf("experiment expectedShortfall %d horizon must be finite and positive", i)
		}
	}
	if err := validateSweep(model.Experiment.Sweep, model.Nodes); err != nil {
		return err
	}
	return nil
}

func validateTimeSeries(timeSeries *TimeSeries) error {
	if timeSeries == nil {
		return nil
	}
	if timeSeries.Version != "1" {
		return fmt.Errorf("timeSeries version must be %q", "1")
	}
	if math.IsNaN(timeSeries.Start) || math.IsInf(timeSeries.Start, 0) {
		return fmt.Errorf("timeSeries start must be finite")
	}
	if math.IsNaN(timeSeries.Step) || math.IsInf(timeSeries.Step, 0) || timeSeries.Step <= 0 {
		return fmt.Errorf("timeSeries step must be positive and finite")
	}
	if math.IsNaN(timeSeries.Horizon) || math.IsInf(timeSeries.Horizon, 0) {
		return fmt.Errorf("timeSeries horizon must be finite")
	}
	if timeSeries.Horizon < timeSeries.Start {
		return fmt.Errorf("timeSeries horizon must be greater than or equal to start")
	}
	if strings.TrimSpace(timeSeries.Unit) == "" {
		return fmt.Errorf("timeSeries unit is required")
	}
	if len(timeSeries.Unit) > 32 {
		return fmt.Errorf("timeSeries unit exceeds limit 32")
	}
	if timeSeries.MaxPaths <= 0 {
		return fmt.Errorf("timeSeries maxPaths must be positive")
	}
	if timeSeries.MaxPaths > MaxTimeSeriesPaths {
		return fmt.Errorf("timeSeries maxPaths exceeds limit %d", MaxTimeSeriesPaths)
	}
	if timeSeries.MaxPoints <= 0 {
		return fmt.Errorf("timeSeries maxPoints must be positive")
	}
	if timeSeries.MaxPoints > MaxTimeSeriesPoints {
		return fmt.Errorf("timeSeries maxPoints exceeds limit %d", MaxTimeSeriesPoints)
	}

	interval := timeSeries.Horizon - timeSeries.Start
	if math.IsInf(interval, 0) || interval < 0 {
		return fmt.Errorf("timeSeries horizon/start interval is invalid")
	}
	pointCount := int(math.Floor(interval/timeSeries.Step)) + 1
	if pointCount < 1 || pointCount > MaxTimeSeriesPoints {
		return fmt.Errorf("timeSeries grid exceeds limit %d points", MaxTimeSeriesPoints)
	}
	if timeSeries.MaxPoints < pointCount {
		return fmt.Errorf("timeSeries maxPoints must cover the grid point count %d", pointCount)
	}
	return nil
}

func validateSweep(sweep *Sweep, nodes []Node) error {
	if sweep == nil {
		return nil
	}
	if len(sweep.Parameters) == 0 {
		return fmt.Errorf("experiment sweep parameters is required")
	}
	if len(sweep.Parameters) > MaxSweepParameters {
		return fmt.Errorf("experiment sweep parameters exceeds limit %d", MaxSweepParameters)
	}

	nodeIDs := make(map[string]struct{}, len(nodes))
	for _, node := range nodes {
		nodeIDs[node.ID] = struct{}{}
	}
	names := make(map[string]struct{}, len(sweep.Parameters))
	scenarioCount := 1
	for i, parameter := range sweep.Parameters {
		if parameter.Name == "" {
			return fmt.Errorf("experiment sweep parameter %d: name is required", i)
		}
		if _, exists := names[parameter.Name]; exists {
			return fmt.Errorf("experiment sweep: duplicate parameter name %q", parameter.Name)
		}
		names[parameter.Name] = struct{}{}
		if parameter.NodeID == "" {
			return fmt.Errorf("experiment sweep parameter %q: nodeId is required", parameter.Name)
		}
		if _, exists := nodeIDs[parameter.NodeID]; !exists {
			return fmt.Errorf("experiment sweep parameter %q: unknown sweep node %q", parameter.Name, parameter.NodeID)
		}
		if parameter.Path == "" || !strings.HasPrefix(parameter.Path, "#/") {
			return fmt.Errorf("experiment sweep parameter %q: path must be a JSON Pointer", parameter.Name)
		}
		if len(parameter.Values) == 0 {
			return fmt.Errorf("experiment sweep parameter %q: values is required", parameter.Name)
		}
		if len(parameter.Values) > MaxSweepValues {
			return fmt.Errorf("experiment sweep parameter %q: values exceeds limit %d", parameter.Name, MaxSweepValues)
		}
		for valueIndex, raw := range parameter.Values {
			if len(raw) == 0 {
				return fmt.Errorf("experiment sweep parameter %q value %d is empty", parameter.Name, valueIndex)
			}
			var value any
			decoder := json.NewDecoder(bytes.NewReader(raw))
			decoder.UseNumber()
			if err := decoder.Decode(&value); err != nil {
				return fmt.Errorf("experiment sweep parameter %q value %d is invalid JSON: %w", parameter.Name, valueIndex, err)
			}
			if _, err := numericIfFinite(value); err != nil {
				return fmt.Errorf("experiment sweep parameter %q value %d: %w", parameter.Name, valueIndex, err)
			}
		}
		if scenarioCount > MaxSweepScenarios/len(parameter.Values) {
			return fmt.Errorf("experiment sweep exceeds limit %d scenarios", MaxSweepScenarios)
		}
		scenarioCount *= len(parameter.Values)
	}
	return nil
}

func numericIfFinite(value any) (float64, error) {
	number, ok := value.(json.Number)
	if !ok {
		return 0, nil
	}
	parsed, err := number.Float64()
	if err != nil {
		return 0, err
	}
	if math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return 0, fmt.Errorf("number must be finite")
	}
	return parsed, nil
}

func validateCorrelations(correlations []Correlation) error {
	if len(correlations) > MaxCorrelationGroups {
		return fmt.Errorf("correlations exceeds limit %d", MaxCorrelationGroups)
	}

	names := make(map[string]struct{}, len(correlations))
	for groupIndex, correlation := range correlations {
		if correlation.Name == "" {
			return fmt.Errorf("correlation group %d: name is required", groupIndex)
		}
		if _, exists := names[correlation.Name]; exists {
			return fmt.Errorf("correlation: duplicate group name %q", correlation.Name)
		}
		names[correlation.Name] = struct{}{}
		if correlation.Version != "1" {
			return fmt.Errorf("correlation %q: unsupported version %q: expected \"1\"", correlation.Name, correlation.Version)
		}
		if len(correlation.Inputs) == 0 {
			return fmt.Errorf("correlation %q: inputs is required", correlation.Name)
		}
		if len(correlation.Inputs) > MaxCorrelationInputs {
			return fmt.Errorf("correlation %q: inputs exceeds limit %d", correlation.Name, MaxCorrelationInputs)
		}

		inputNames := make(map[string]struct{}, len(correlation.Inputs))
		for inputIndex, inputName := range correlation.Inputs {
			if inputName == "" {
				return fmt.Errorf("correlation %q: input %d name is required", correlation.Name, inputIndex)
			}
			if _, exists := inputNames[inputName]; exists {
				return fmt.Errorf("correlation %q: duplicate input name %q", correlation.Name, inputName)
			}
			inputNames[inputName] = struct{}{}
		}

		n := len(correlation.Inputs)
		if len(correlation.Matrix) != n {
			return fmt.Errorf("correlation %q: matrix dimensions must match %d inputs", correlation.Name, n)
		}
		const symmetryTolerance = 1e-12
		for i := range correlation.Matrix {
			if len(correlation.Matrix[i]) != n {
				return fmt.Errorf("correlation %q: matrix dimensions must match %d inputs", correlation.Name, n)
			}
			for j := range correlation.Matrix[i] {
				value := correlation.Matrix[i][j]
				if math.IsNaN(value) || math.IsInf(value, 0) {
					return fmt.Errorf("correlation %q: matrix value [%d][%d] must be finite", correlation.Name, i, j)
				}
			}
			if math.Abs(correlation.Matrix[i][i]-1) > symmetryTolerance {
				return fmt.Errorf("correlation %q: diagonal value [%d][%d] must equal 1", correlation.Name, i, i)
			}
			for j := i + 1; j < n; j++ {
				if math.Abs(correlation.Matrix[i][j]-correlation.Matrix[j][i]) > symmetryTolerance {
					return fmt.Errorf("correlation %q: matrix must be symmetric at [%d][%d]", correlation.Name, i, j)
				}
			}
		}

		if !isPositiveSemidefinite(correlation.Matrix) {
			return fmt.Errorf("correlation %q: matrix must be positive semidefinite", correlation.Name)
		}
	}
	return nil
}

func isPositiveSemidefinite(matrix [][]float64) bool {
	n := len(matrix)
	if n == 0 {
		return true
	}
	a := make([][]float64, n)
	scale := 0.0
	for i := range n {
		a[i] = append([]float64(nil), matrix[i]...)
		for j := range n {
			scale = math.Max(scale, math.Abs(a[i][j]))
		}
	}

	for iteration := 0; iteration < 100*n*n; iteration++ {
		p, q, largest := 0, 0, 0.0
		for i := 0; i < n; i++ {
			for j := i + 1; j < n; j++ {
				if math.Abs(a[i][j]) > largest {
					largest = math.Abs(a[i][j])
					p, q = i, j
				}
			}
		}
		if largest <= 1e-14*math.Max(1, scale) {
			break
		}

		app := a[p][p]
		aqq := a[q][q]
		apq := a[p][q]
		phi := 0.5 * math.Atan2(2*apq, aqq-app)
		c := math.Cos(phi)
		s := math.Sin(phi)
		for k := 0; k < n; k++ {
			if k == p || k == q {
				continue
			}
			akp := a[k][p]
			akq := a[k][q]
			a[k][p] = c*akp - s*akq
			a[p][k] = a[k][p]
			a[k][q] = s*akp + c*akq
			a[q][k] = a[k][q]
		}
		a[p][p] = c*c*app - 2*s*c*apq + s*s*aqq
		a[q][q] = s*s*app + 2*s*c*apq + c*c*aqq
		a[p][q] = 0
		a[q][p] = 0
	}

	minimumEigenvalue := a[0][0]
	for i := 1; i < n; i++ {
		minimumEigenvalue = math.Min(minimumEigenvalue, a[i][i])
	}
	tolerance := 1e-10 * math.Max(1, scale)
	return minimumEigenvalue >= -tolerance
}

func validateSubmodels(submodels []Submodel) error {
	keys := make(map[string]struct{}, len(submodels))
	for i := range submodels {
		submodel := submodels[i]
		if submodel.ID == "" {
			return fmt.Errorf("submodel %d: id is required", i)
		}
		if submodel.Version == "" {
			return fmt.Errorf("submodel %q: version is required", submodel.ID)
		}
		key := submodel.ID + "\x00" + submodel.Version
		if _, exists := keys[key]; exists {
			return fmt.Errorf("duplicate submodel id %q version %q", submodel.ID, submodel.Version)
		}
		keys[key] = struct{}{}
		if submodel.Inputs == nil {
			return fmt.Errorf("submodel %q: inputs is required", submodel.ID)
		}
		if submodel.Outputs == nil {
			return fmt.Errorf("submodel %q: outputs is required", submodel.ID)
		}
		if submodel.Nodes == nil {
			return fmt.Errorf("submodel %q: nodes is required", submodel.ID)
		}
		if submodel.Connections == nil {
			return fmt.Errorf("submodel %q: connections is required", submodel.ID)
		}

		nodeIDs := make(map[string]struct{}, len(submodel.Nodes))
		for j := range submodel.Nodes {
			node := submodel.Nodes[j]
			if node.ID == "" {
				return fmt.Errorf("submodel %q node %d: id is required", submodel.ID, j)
			}
			if _, exists := nodeIDs[node.ID]; exists {
				return fmt.Errorf("submodel %q: duplicate node id %q", submodel.ID, node.ID)
			}
			nodeIDs[node.ID] = struct{}{}
			if node.ComponentType == "" || node.ComponentVersion == "" {
				return fmt.Errorf("submodel %q node %q: component type and version are required", submodel.ID, node.ID)
			}
			if len(node.Config) == 0 {
				return fmt.Errorf("submodel %q node %q: config is required", submodel.ID, node.ID)
			}
		}

		connectionIDs := make(map[string]struct{}, len(submodel.Connections))
		for j := range submodel.Connections {
			connection := submodel.Connections[j]
			if connection.ID == "" {
				return fmt.Errorf("submodel %q connection %d: id is required", submodel.ID, j)
			}
			if _, exists := connectionIDs[connection.ID]; exists {
				return fmt.Errorf("submodel %q: duplicate connection id %q", submodel.ID, connection.ID)
			}
			connectionIDs[connection.ID] = struct{}{}
			if _, exists := nodeIDs[connection.Source.NodeID]; !exists {
				return fmt.Errorf("submodel %q connection %q: unknown source node %q", submodel.ID, connection.ID, connection.Source.NodeID)
			}
			if _, exists := nodeIDs[connection.Target.NodeID]; !exists {
				return fmt.Errorf("submodel %q connection %q: unknown target node %q", submodel.ID, connection.ID, connection.Target.NodeID)
			}
		}

		inputNames := make(map[string]struct{}, len(submodel.Inputs))
		for j := range submodel.Inputs {
			port := submodel.Inputs[j]
			if port.Name == "" || port.NodeID == "" || port.Port == "" {
				return fmt.Errorf("submodel %q: input %d requires name, nodeId and port", submodel.ID, j)
			}
			if _, exists := inputNames[port.Name]; exists {
				return fmt.Errorf("submodel %q: duplicate input name %q", submodel.ID, port.Name)
			}
			inputNames[port.Name] = struct{}{}
			if port.Schema == nil {
				return fmt.Errorf("submodel %q input %q: schema is required", submodel.ID, port.Name)
			}
			if err := ValidateSchema(*port.Schema); err != nil {
				return fmt.Errorf("submodel %q input %q: invalid schema: %w", submodel.ID, port.Name, err)
			}
			if _, exists := nodeIDs[port.NodeID]; !exists {
				return fmt.Errorf("submodel %q input %q: unknown node %q", submodel.ID, port.Name, port.NodeID)
			}
		}

		outputNames := make(map[string]struct{}, len(submodel.Outputs))
		for j := range submodel.Outputs {
			port := submodel.Outputs[j]
			if port.Name == "" || port.NodeID == "" || port.Port == "" {
				return fmt.Errorf("submodel %q: output %d requires name, nodeId and port", submodel.ID, j)
			}
			if _, exists := outputNames[port.Name]; exists {
				return fmt.Errorf("submodel %q: duplicate output name %q", submodel.ID, port.Name)
			}
			outputNames[port.Name] = struct{}{}
			if port.Schema == nil {
				return fmt.Errorf("submodel %q output %q: schema is required", submodel.ID, port.Name)
			}
			if err := ValidateSchema(*port.Schema); err != nil {
				return fmt.Errorf("submodel %q output %q: invalid schema: %w", submodel.ID, port.Name, err)
			}
			if _, exists := nodeIDs[port.NodeID]; !exists {
				return fmt.Errorf("submodel %q output %q: unknown node %q", submodel.ID, port.Name, port.NodeID)
			}
		}
	}
	return nil
}

func (s *Schema) UnmarshalJSON(data []byte) error {
	type schemaAlias Schema
	var decoded schemaAlias
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decoded); err != nil {
		return err
	}
	*s = Schema(decoded)
	return nil
}

func UnmarshalSchemaStrict(data []byte, schema *Schema) error {
	if schema == nil {
		return fmt.Errorf("schema is nil")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(schema); err != nil {
		return fmt.Errorf("invalid schema JSON: %w", err)
	}
	return ValidateSchema(*schema)
}

func ValidateSchema(schema Schema) error {
	allowed := map[string]bool{
		"null": true, "boolean": true, "integer": true,
		"number": true, "string": true, "object": true, "array": true,
	}
	if !allowed[schema.Type] {
		return fmt.Errorf("unsupported schema type %q", schema.Type)
	}

	if (schema.Minimum != nil || schema.Maximum != nil) && schema.Type != "integer" && schema.Type != "number" {
		return fmt.Errorf("minimum and maximum are only supported for integer and number schemas")
	}
	if schema.Minimum != nil {
		if math.IsNaN(*schema.Minimum) || math.IsInf(*schema.Minimum, 0) {
			return fmt.Errorf("minimum must be finite")
		}
	}
	if schema.Maximum != nil {
		if math.IsNaN(*schema.Maximum) || math.IsInf(*schema.Maximum, 0) {
			return fmt.Errorf("maximum must be finite")
		}
	}
	if schema.Minimum != nil && schema.Maximum != nil && *schema.Minimum > *schema.Maximum {
		return fmt.Errorf("minimum exceeds maximum")
	}

	switch schema.Type {
	case "object":
		for name, property := range schema.Properties {
			if property == nil {
				return fmt.Errorf("object property %q has a nil schema", name)
			}
			if err := ValidateSchema(*property); err != nil {
				return fmt.Errorf("invalid object property %q: %w", name, err)
			}
		}
		required := make(map[string]struct{}, len(schema.Required))
		for _, name := range schema.Required {
			if _, exists := schema.Properties[name]; !exists {
				return fmt.Errorf("required property %q is not defined", name)
			}
			if _, duplicate := required[name]; duplicate {
				return fmt.Errorf("duplicate required property %q", name)
			}
			required[name] = struct{}{}
		}
	case "array":
		if schema.Items == nil {
			return fmt.Errorf("array schema requires items")
		}
		if err := ValidateSchema(*schema.Items); err != nil {
			return fmt.Errorf("invalid array items: %w", err)
		}
	}

	for i, value := range schema.Enum {
		if err := enumMatchesType(schema.Type, value); err != nil {
			return fmt.Errorf("enum value %d: %w", i, err)
		}
	}
	return nil
}

func enumMatchesType(schemaType string, value any) error {
	switch schemaType {
	case "null":
		if value != nil {
			return fmt.Errorf("expected null")
		}
	case "boolean":
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("expected boolean")
		}
	case "integer":
		number, ok := numericValue(value)
		if !ok || math.Trunc(number) != number {
			return fmt.Errorf("expected integer")
		}
	case "number":
		number, ok := numericValue(value)
		if !ok {
			return fmt.Errorf("expected number")
		}
		if math.IsNaN(number) || math.IsInf(number, 0) {
			return fmt.Errorf("expected finite number")
		}
	case "string":
		if _, ok := value.(string); !ok {
			return fmt.Errorf("expected string")
		}
	case "object":
		if _, ok := value.(map[string]any); !ok {
			return fmt.Errorf("expected object")
		}
	case "array":
		if _, ok := value.([]any); !ok {
			return fmt.Errorf("expected array")
		}
	}
	return nil
}

func numericValue(value any) (float64, bool) {
	if value == nil {
		return 0, false
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(reflected.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return float64(reflected.Uint()), true
	case reflect.Float32, reflect.Float64:
		return reflected.Float(), true
	default:
		return 0, false
	}
}

// SchemasCompatible reports whether source payloads can be passed to a target
// port without implicit coercion.
func SchemasCompatible(source, target *Schema) bool {
	if source == nil || target == nil {
		return false
	}
	if source.Type == target.Type {
		switch source.Type {
		case "object":
			required := make(map[string]struct{}, len(target.Required))
			for _, name := range target.Required {
				required[name] = struct{}{}
			}
			for name, targetProperty := range target.Properties {
				sourceProperty, exists := source.Properties[name]
				if _, isRequired := required[name]; isRequired && !exists {
					return false
				}
				if exists && !SchemasCompatible(sourceProperty, targetProperty) {
					return false
				}
			}
			return true
		case "array":
			if source.Items == nil || target.Items == nil {
				return false
			}
			return SchemasCompatible(source.Items, target.Items)
		default:
			return true
		}
	}
	return source.Type == "integer" && target.Type == "number"
}

// ResolveSelector resolves a restricted JSON Pointer against an object schema.
func ResolveSelector(source *Schema, selector string) (*Schema, error) {
	if source == nil {
		return nil, fmt.Errorf("source schema is nil")
	}
	if selector == "" || selector == "#" {
		return source, nil
	}
	if !strings.HasPrefix(selector, "#/") {
		return nil, fmt.Errorf("selector %q is not a valid JSON Pointer", selector)
	}

	current := source
	segments := strings.Split(strings.TrimPrefix(selector, "#/"), "/")
	for _, encoded := range segments {
		if encoded == "" {
			return nil, fmt.Errorf("selector %q contains an empty JSON Pointer segment", selector)
		}
		name, err := decodeJSONPointerSegment(encoded)
		if err != nil {
			return nil, fmt.Errorf("selector %q: %w", selector, err)
		}
		if current.Type != "object" {
			return nil, fmt.Errorf("selector %q traverses through non-object schema %q", selector, current.Type)
		}
		property, exists := current.Properties[name]
		if !exists {
			return nil, fmt.Errorf("selector %q references missing field %q", selector, name)
		}
		if property == nil {
			return nil, fmt.Errorf("selector %q references nil field %q", selector, name)
		}
		current = property
	}
	return current, nil
}

func decodeJSONPointerSegment(segment string) (string, error) {
	var decoded strings.Builder
	for i := 0; i < len(segment); i++ {
		if segment[i] != '~' {
			decoded.WriteByte(segment[i])
			continue
		}
		if i+1 >= len(segment) {
			return "", fmt.Errorf("invalid JSON Pointer escape in segment %q", segment)
		}
		i++
		switch segment[i] {
		case '0':
			decoded.WriteByte('~')
		case '1':
			decoded.WriteByte('/')
		default:
			return "", fmt.Errorf("invalid JSON Pointer escape ~%c in segment %q", segment[i], segment)
		}
	}
	return decoded.String(), nil
}

// ResolveJSONPointer is an explicit JSON Pointer alias for ResolveSelector.
func ResolveJSONPointer(source *Schema, selector string) (*Schema, error) {
	return ResolveSelector(source, selector)
}

// CompatibleSchemas is an alias for SchemasCompatible.
func CompatibleSchemas(source, target *Schema) bool {
	return SchemasCompatible(source, target)
}

// ValidateConnection checks a typed connection and includes both endpoints in
// every error.
func ValidateConnection(
	sourceNode, sourcePort string, sourceSchema *Schema,
	targetNode, targetPort string, targetSchema *Schema,
	selector string,
) error {
	sourceEndpoint := fmt.Sprintf("%s/%s", sourceNode, sourcePort)
	targetEndpoint := fmt.Sprintf("%s/%s", targetNode, targetPort)
	if sourceSchema == nil {
		return fmt.Errorf("connection %s -> %s: source schema is nil", sourceEndpoint, targetEndpoint)
	}
	if targetSchema == nil {
		return fmt.Errorf("connection %s -> %s: target schema is nil", sourceEndpoint, targetEndpoint)
	}

	resolvedSource := sourceSchema
	if sourceSchema.Type == "object" && targetSchema.Type != "object" {
		if selector == "" {
			return fmt.Errorf("connection %s -> %s: object-to-scalar connection requires a selector", sourceEndpoint, targetEndpoint)
		}
		var err error
		resolvedSource, err = ResolveSelector(sourceSchema, selector)
		if err != nil {
			return fmt.Errorf("connection %s -> %s selector %q: %w", sourceEndpoint, targetEndpoint, selector, err)
		}
	} else if selector != "" {
		return fmt.Errorf("connection %s -> %s: selector %q is only valid for object-to-scalar connections", sourceEndpoint, targetEndpoint, selector)
	}

	if !SchemasCompatible(resolvedSource, targetSchema) {
		return fmt.Errorf(
			"connection %s -> %s: incompatible schemas %q -> %q",
			sourceEndpoint,
			targetEndpoint,
			resolvedSource.Type,
			targetSchema.Type,
		)
	}
	return nil
}
