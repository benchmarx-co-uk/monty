package model

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestExperimentDecimalPlaces(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		field     string
		want      *int
		wantError bool
	}{
		{name: "omitted uses application default"},
		{name: "zero is a valid override", field: `,"decimalPlaces":0`, want: new(int)},
		{name: "upper bound is valid", field: `,"decimalPlaces":12`, want: func() *int { n := 12; return &n }()},
		{name: "rejects negative values", field: `,"decimalPlaces":-1`, wantError: true},
		{name: "rejects excessive values", field: `,"decimalPlaces":13`, wantError: true},
		{name: "rejects fractions", field: `,"decimalPlaces":1.5`, wantError: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			input := `{"formatVersion":"1","id":"precision","name":"Precision","nodes":[],"connections":[],"experiment":{"seed":"42","replications":1,"outputs":[]` + tt.field + `}}`
			model, err := Parse([]byte(input))
			if tt.wantError {
				if err == nil {
					t.Fatal("Parse() succeeded, want an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}
			if !reflect.DeepEqual(model.Experiment.DecimalPlaces, tt.want) {
				t.Fatalf("decimalPlaces = %v, want %v", model.Experiment.DecimalPlaces, tt.want)
			}
			data, err := Marshal(model)
			if err != nil {
				t.Fatalf("Marshal() error = %v", err)
			}
			roundTrip, err := Parse(data)
			if err != nil || !reflect.DeepEqual(roundTrip.Experiment.DecimalPlaces, tt.want) {
				t.Fatalf("round-trip decimalPlaces failed: %v", err)
			}
		})
	}
}

func TestValidateObservationHorizon(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		horizon   int64
		wantError string
	}{
		{name: "accepts positive bounded horizon", horizon: 200},
		{name: "rejects zero horizon", horizon: 0, wantError: "observationHorizon"},
		{name: "rejects negative horizon", horizon: -1, wantError: "observationHorizon"},
		{name: "rejects excessive horizon", horizon: 1_000_000_001, wantError: "observationHorizon"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := Model{
				FormatVersion: FormatVersion1,
				ID:            "reliability",
				Name:          "Reliability",
				Nodes:         []Node{},
				Connections:   []Connection{},
				Experiment: Experiment{
					Seed:               "42",
					Replications:       1,
					Outputs:            []string{},
					ObservationHorizon: &tt.horizon,
				},
			}
			err := ValidateModel(m)
			if tt.wantError == "" {
				if err != nil {
					t.Fatalf("ValidateModel() error = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("ValidateModel() error = %v, want containing %q", err, tt.wantError)
			}
		})
	}
}

func TestValidateMaintenanceSchedule(t *testing.T) {
	t.Parallel()

	horizon := int64(200)
	tests := []struct {
		name      string
		schedule  []MaintenanceWindow
		wantError string
	}{
		{
			name: "accepts bounded explicit windows",
			schedule: []MaintenanceWindow{
				{Start: 50, Duration: 10},
				{Start: 75, Duration: 20},
			},
		},
		{
			name:      "rejects too many windows",
			schedule:  make([]MaintenanceWindow, MaxMaintenanceWindows+1),
			wantError: "maintenanceSchedule",
		},
		{
			name:      "rejects negative start",
			schedule:  []MaintenanceWindow{{Start: -1, Duration: 10}},
			wantError: "start",
		},
		{
			name:      "rejects zero duration",
			schedule:  []MaintenanceWindow{{Start: 50, Duration: 0}},
			wantError: "duration",
		},
		{
			name:      "rejects start outside horizon",
			schedule:  []MaintenanceWindow{{Start: 200, Duration: 10}},
			wantError: "observationHorizon",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := Model{
				FormatVersion: FormatVersion1,
				ID:            "reliability",
				Name:          "Reliability",
				Nodes:         []Node{},
				Connections:   []Connection{},
				Experiment: Experiment{
					Seed:                "42",
					Replications:        1,
					Outputs:             []string{},
					ObservationHorizon:  &horizon,
					MaintenanceSchedule: tt.schedule,
				},
			}
			err := ValidateModel(m)
			if tt.wantError == "" {
				if err != nil {
					t.Fatalf("ValidateModel() error = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("ValidateModel() error = %v, want containing %q", err, tt.wantError)
			}
		})
	}
}

func TestParseAndMarshalTimeSeriesGrid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		grid      string
		wantError string
	}{
		{
			name: "accepts bounded time grid",
			grid: `"timeSeries":{"version":"1","start":0,"step":0.25,"horizon":1,"unit":"days","maxPaths":100,"maxPoints":5}`,
		},
		{
			name:      "rejects missing version",
			grid:      `"timeSeries":{"start":0,"step":1,"horizon":10,"unit":"days","maxPaths":100,"maxPoints":11}`,
			wantError: "timeSeries version",
		},
		{
			name:      "rejects negative step",
			grid:      `"timeSeries":{"version":"1","start":0,"step":-1,"horizon":10,"unit":"days","maxPaths":100,"maxPoints":11}`,
			wantError: "step",
		},
		{
			name:      "rejects horizon before start",
			grid:      `"timeSeries":{"version":"1","start":10,"step":1,"horizon":9,"unit":"days","maxPaths":100,"maxPoints":1}`,
			wantError: "horizon",
		},
		{
			name:      "rejects missing unit",
			grid:      `"timeSeries":{"version":"1","start":0,"step":1,"horizon":10,"maxPaths":100,"maxPoints":11}`,
			wantError: "unit",
		},
		{
			name:      "rejects oversized retention",
			grid:      `"timeSeries":{"version":"1","start":0,"step":1,"horizon":10,"unit":"days","maxPaths":10001,"maxPoints":11}`,
			wantError: "maxPaths",
		},
		{
			name:      "rejects too many points",
			grid:      `"timeSeries":{"version":"1","start":0,"step":0.0001,"horizon":10,"unit":"days","maxPaths":100,"maxPoints":100001}`,
			wantError: "maxPoints",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			input := []byte(`{"formatVersion":"1","id":"paths","name":"Paths","nodes":[],"connections":[],"experiment":{"seed":"42","replications":10,"outputs":[]},` + tt.grid + `}`)
			parsed, err := Parse(input)
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("Parse() error = %v, want %q", err, tt.wantError)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}
			encoded, err := Marshal(parsed)
			if err != nil {
				t.Fatalf("Marshal() error = %v", err)
			}
			if !strings.Contains(string(encoded), `"timeSeries"`) {
				t.Fatalf("Marshal() omitted timeSeries: %s", encoded)
			}
		})
	}
}

func TestParseAndMarshalCorrelationMatrices(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		correlation string
		wantError   string
	}{
		{
			name:        "accepts valid positive definite matrix",
			correlation: `"correlations":[{"name":"portfolio","version":"1","inputs":["equity","rates"],"matrix":[[1,0.25],[0.25,1]]}]`,
		},
		{
			name:        "accepts valid singular matrix",
			correlation: `"correlations":[{"name":"paths","version":"1","inputs":["a","b"],"matrix":[[1,1],[1,1]]}]`,
		},
		{
			name:        "rejects missing version",
			correlation: `"correlations":[{"name":"paths","inputs":["a","b"],"matrix":[[1,0],[0,1]]}]`,
			wantError:   "version",
		},
		{
			name:        "rejects mismatched dimensions",
			correlation: `"correlations":[{"name":"paths","version":"1","inputs":["a","b"],"matrix":[[1,0],[0]]}]`,
			wantError:   "matrix dimensions",
		},
		{
			name:        "rejects input count mismatch",
			correlation: `"correlations":[{"name":"paths","version":"1","inputs":["a"],"matrix":[[1,0],[0,1]]}]`,
			wantError:   "inputs",
		},
		{
			name:        "rejects duplicate input names",
			correlation: `"correlations":[{"name":"paths","version":"1","inputs":["a","a"],"matrix":[[1,0],[0,1]]}]`,
			wantError:   "duplicate",
		},
		{
			name:        "rejects non-finite matrix value",
			correlation: `"correlations":[{"name":"paths","version":"1","inputs":["a","b"],"matrix":[[1,1e400],[1e400,1]]}]`,
			wantError:   "finite",
		},
		{
			name:        "rejects asymmetric matrix",
			correlation: `"correlations":[{"name":"paths","version":"1","inputs":["a","b"],"matrix":[[1,0.2],[0.3,1]]}]`,
			wantError:   "symmetric",
		},
		{
			name:        "rejects diagonal not equal to one",
			correlation: `"correlations":[{"name":"paths","version":"1","inputs":["a","b"],"matrix":[[0.9,0],[0,1]]}]`,
			wantError:   "diagonal",
		},
		{
			name:        "rejects not positive semidefinite",
			correlation: `"correlations":[{"name":"paths","version":"1","inputs":["a","b"],"matrix":[[1,1.1],[1.1,1]]}]`,
			wantError:   "positive semidefinite",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			input := []byte(`{"formatVersion":"1","id":"correlations","name":"Correlations","nodes":[],"connections":[],"experiment":{"seed":"42","replications":10,"outputs":[]},` + tt.correlation + `}`)
			parsed, err := Parse(input)
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("Parse() error = %v, want %q", err, tt.wantError)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}
			encoded, err := Marshal(parsed)
			if err != nil {
				t.Fatalf("Marshal() error = %v", err)
			}
			var roundTrip map[string]any
			if err := json.Unmarshal(encoded, &roundTrip); err != nil {
				t.Fatalf("decode round trip: %v", err)
			}
			if len(parsed.Correlations) != 1 {
				t.Fatalf("Correlations = %#v, want one group", parsed.Correlations)
			}
			if !strings.Contains(string(encoded), `"correlations"`) {
				t.Fatalf("Marshal() omitted correlations: %s", encoded)
			}
		})
	}
}

func TestValidateCorrelationBounds(t *testing.T) {
	t.Parallel()

	t.Run("rejects too many groups", func(t *testing.T) {
		t.Parallel()
		correlations := make([]Correlation, MaxCorrelationGroups+1)
		for i := range correlations {
			correlations[i] = Correlation{
				Name:    fmt.Sprintf("group-%d", i),
				Version: "1",
				Inputs:  []string{"a"},
				Matrix:  [][]float64{{1}},
			}
		}
		err := ValidateModel(Model{
			FormatVersion: FormatVersion1,
			ID:            "bounds",
			Name:          "Bounds",
			Nodes:         []Node{},
			Connections:   []Connection{},
			Experiment:    Experiment{Seed: "42", Replications: 10, Outputs: []string{}},
			Correlations:  correlations,
		})
		if err == nil || !strings.Contains(err.Error(), "correlations exceeds limit") {
			t.Fatalf("ValidateModel() error = %v, want correlations limit", err)
		}
	})

	t.Run("rejects too many inputs", func(t *testing.T) {
		t.Parallel()
		inputs := make([]string, MaxCorrelationInputs+1)
		matrix := make([][]float64, len(inputs))
		for i := range inputs {
			inputs[i] = fmt.Sprintf("input-%d", i)
			matrix[i] = make([]float64, len(inputs))
			matrix[i][i] = 1
		}
		err := ValidateModel(Model{
			FormatVersion: FormatVersion1,
			ID:            "bounds",
			Name:          "Bounds",
			Nodes:         []Node{},
			Connections:   []Connection{},
			Experiment:    Experiment{Seed: "42", Replications: 10, Outputs: []string{}},
			Correlations: []Correlation{{
				Name: "too-many", Version: "1", Inputs: inputs, Matrix: matrix,
			}},
		})
		if err == nil || !strings.Contains(err.Error(), "inputs exceeds limit") {
			t.Fatalf("ValidateModel() error = %v, want inputs limit", err)
		}
	})
}

func TestParseAndMarshalRoundTrip(t *testing.T) {
	t.Parallel()

	input := []byte(`{
		"formatVersion":"1",
		"id":"shop-revenue",
		"name":"Shop Revenue",
		"nodes":[
			{"id":"price","componentType":"constant","componentVersion":"1","config":{"value":12.5},"position":{"x":10,"y":20}},
			{"id":"quantity","componentType":"constant","componentVersion":"1","config":{"value":3}}
		],
		"connections":[
			{"id":"to-total","source":{"nodeId":"price","port":"value"},"target":{"nodeId":"quantity","port":"value"},"selector":"#/amount"}
		],
		"experiment":{"seed":"42","replications":100,"outputs":["total"],"timeUnit":"minutes"}
	}`)

	model, err := Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	encoded, err := Marshal(model)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	var first map[string]any
	if err := json.Unmarshal(input, &first); err != nil {
		t.Fatalf("decode input: %v", err)
	}
	var second map[string]any
	if err := json.Unmarshal(encoded, &second); err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if !jsonSemanticallyEqual(first, second) {
		t.Fatalf("round trip changed model JSON:\ninput: %s\noutput: %s", input, encoded)
	}
}

func TestParseAndMarshalConfiguredPercentilesAndRetention(t *testing.T) {
	t.Parallel()

	input := []byte(`{
		"formatVersion":"1","id":"percentiles","name":"Percentiles",
		"nodes":[],"connections":[],
		"experiment":{"seed":"42","replications":100,"outputs":[],"percentiles":[0,25.5,50,100],"maxSamples":250}
	}`)
	parsed, err := Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if !reflect.DeepEqual(parsed.Experiment.Percentiles, []float64{0, 25.5, 50, 100}) {
		t.Fatalf("percentiles = %#v", parsed.Experiment.Percentiles)
	}
	if parsed.Experiment.MaxSamples == nil || *parsed.Experiment.MaxSamples != 250 {
		t.Fatalf("maxSamples = %#v, want 250", parsed.Experiment.MaxSamples)
	}
	encoded, err := Marshal(parsed)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"percentiles":[0,25.5,50,100]`) ||
		!strings.Contains(string(encoded), `"maxSamples":250`) {
		t.Fatalf("Marshal() omitted percentile retention settings: %s", encoded)
	}
}

func TestParseRejectsInvalidPercentilesAndRetention(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		fields    string
		wantError string
	}{
		{name: "negative percentile", fields: `"percentiles":[-1]`, wantError: "percentile"},
		{name: "above 100 percentile", fields: `"percentiles":[101]`, wantError: "percentile"},
		{name: "duplicate percentile", fields: `"percentiles":[50,50]`, wantError: "duplicate"},
		{name: "too many percentiles", fields: `"percentiles":[0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23,24,25,26,27,28,29,30,31,32,33,34,35,36,37,38,39,40,41,42,43,44,45,46,47,48,49,50,51,52,53,54,55,56,57,58,59,60,61,62,63,64,65,66,67,68,69,70,71,72,73,74,75,76,77,78,79,80,81,82,83,84,85,86,87,88,89,90,91,92,93,94,95,96,97,98,99,100,100.1]`, wantError: "percentile"},
		{name: "zero retention", fields: `"maxSamples":0`, wantError: "maxSamples"},
		{name: "excessive retention", fields: `"maxSamples":10000001`, wantError: "maxSamples"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			input := []byte(`{"formatVersion":"1","id":"m","name":"M","nodes":[],"connections":[],"experiment":{"seed":"42","replications":10,"outputs":[],` + tt.fields + `}}`)
			_, err := Parse(input)
			if err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("Parse() error = %v, want %q", err, tt.wantError)
			}
		})
	}
}

func TestParseAndMarshalSupplyChainDeadline(t *testing.T) {
	t.Parallel()

	data := []byte(`{
		"formatVersion":"1","id":"deadline","name":"Deadline",
		"nodes":[
			{"id":"arrival","componentType":"arrivalSource","componentVersion":"1","config":{"count":1,"interval":1}},
			{"id":"pool","componentType":"resourcePool","componentVersion":"1","config":{"capacity":1}},
			{"id":"service","componentType":"service","componentVersion":"1","config":{"duration":5}}
		],
		"connections":[],
		"experiment":{"seed":"42","replications":1,"outputs":[],"timeUnit":"days","deadline":10}
	}`)
	parsed, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if parsed.Experiment.Deadline == nil || *parsed.Experiment.Deadline != 10 {
		t.Fatalf("deadline = %#v, want 10", parsed.Experiment.Deadline)
	}
	for _, invalid := range []string{
		`{"seed":"42","replications":1,"outputs":[],"deadline":-1}`,
		`{"seed":"42","replications":1,"outputs":[],"deadline":1000000001}`,
	} {
		invalidData := []byte(`{"formatVersion":"1","id":"deadline","name":"Deadline","nodes":[],"connections":[],"experiment":` + invalid + `}`)
		if _, err := Parse(invalidData); err == nil {
			t.Fatalf("Parse(%s) succeeded, want deadline validation error", invalid)
		}
	}
}

func TestParseAndMarshalConfiguredThresholds(t *testing.T) {
	t.Parallel()

	input := []byte(`{
		"formatVersion":"1","id":"thresholds","name":"Thresholds",
		"nodes":[],"connections":[],
		"experiment":{"seed":"42","replications":100,"outputs":["measure/value"],"thresholds":[
			{"output":"measure/value","value":3,"comparison":"greater-than"},
			{"output":"measure/value","value":3,"comparison":"greater-than-or-equal"}
		]}
	}`)
	parsed, err := Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if len(parsed.Experiment.Thresholds) != 2 {
		t.Fatalf("thresholds = %#v, want 2", parsed.Experiment.Thresholds)
	}
	encoded, err := Marshal(parsed)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"thresholds"`) ||
		!strings.Contains(string(encoded), `"comparison":"greater-than"`) ||
		!strings.Contains(string(encoded), `"comparison":"greater-than-or-equal"`) {
		t.Fatalf("Marshal() omitted threshold settings: %s", encoded)
	}
}

func TestParseRejectsInvalidThresholds(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		threshold string
		wantError string
	}{
		{name: "empty output", threshold: `{"output":"","value":1,"comparison":"greater-than"}`, wantError: "output"},
		{name: "non-finite threshold", threshold: `{"output":"measure/value","value":1e400,"comparison":"greater-than"}`, wantError: "value"},
		{name: "unknown comparison", threshold: `{"output":"measure/value","value":1,"comparison":"equal"}`, wantError: "comparison"},
		{name: "output not selected", threshold: `{"output":"other/value","value":1,"comparison":"greater-than"}`, wantError: "not in experiment outputs"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			input := []byte(`{"formatVersion":"1","id":"m","name":"M","nodes":[],"connections":[],"experiment":{"seed":"42","replications":10,"outputs":["measure/value"],"thresholds":[` + tt.threshold + `]}}`)
			_, err := Parse(input)
			if err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("Parse() error = %v, want %q", err, tt.wantError)
			}
		})
	}
}

func TestParseAndMarshalConfiguredValueAtRisk(t *testing.T) {
	t.Parallel()

	input := []byte(`{
		"formatVersion":"1","id":"var","name":"VaR",
		"nodes":[],"connections":[],"experiment":{
			"seed":"42","replications":100,"outputs":["portfolio/loss"],
			"valueAtRisk":[{"output":"portfolio/loss","confidence":95,"horizon":2}]
		}
	}`)
	parsed, err := Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if len(parsed.Experiment.ValueAtRisk) != 1 {
		t.Fatalf("valueAtRisk = %#v, want 1", parsed.Experiment.ValueAtRisk)
	}
	config := parsed.Experiment.ValueAtRisk[0]
	if config.Output != "portfolio/loss" || config.Confidence != 95 || config.Horizon != 2 {
		t.Fatalf("valueAtRisk config = %#v", config)
	}
	encoded, err := Marshal(parsed)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"valueAtRisk"`) ||
		!strings.Contains(string(encoded), `"confidence":95`) ||
		!strings.Contains(string(encoded), `"horizon":2`) {
		t.Fatalf("Marshal() omitted VaR settings: %s", encoded)
	}
}

func TestParseRejectsInvalidValueAtRisk(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		config    string
		wantError string
	}{
		{name: "zero confidence", config: `{"output":"portfolio/loss","confidence":0,"horizon":2}`, wantError: "confidence"},
		{name: "above 100 confidence", config: `{"output":"portfolio/loss","confidence":100.1,"horizon":2}`, wantError: "confidence"},
		{name: "zero horizon", config: `{"output":"portfolio/loss","confidence":95,"horizon":0}`, wantError: "horizon"},
		{name: "empty output", config: `{"output":"","confidence":95,"horizon":2}`, wantError: "output"},
		{name: "output not selected", config: `{"output":"other/loss","confidence":95,"horizon":2}`, wantError: "not in experiment outputs"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			input := []byte(`{"formatVersion":"1","id":"m","name":"M","nodes":[],"connections":[],"experiment":{"seed":"42","replications":10,"outputs":["portfolio/loss"],"valueAtRisk":[` + tt.config + `]}}`)
			_, err := Parse(input)
			if err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("Parse() error = %v, want %q", err, tt.wantError)
			}
		})
	}
}

func TestParseAndMarshalConfiguredExpectedShortfall(t *testing.T) {
	t.Parallel()

	input := []byte(`{
		"formatVersion":"1","id":"es","name":"ES",
		"nodes":[],"connections":[],"experiment":{
			"seed":"42","replications":100,"outputs":["portfolio/loss"],
			"expectedShortfall":[{"output":"portfolio/loss","confidence":95,"horizon":2}]
		}
	}`)
	parsed, err := Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if len(parsed.Experiment.ExpectedShortfall) != 1 {
		t.Fatalf("expectedShortfall = %#v, want 1", parsed.Experiment.ExpectedShortfall)
	}
	config := parsed.Experiment.ExpectedShortfall[0]
	if config.Output != "portfolio/loss" || config.Confidence != 95 || config.Horizon != 2 {
		t.Fatalf("expectedShortfall config = %#v", config)
	}
	encoded, err := Marshal(parsed)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"expectedShortfall"`) ||
		!strings.Contains(string(encoded), `"confidence":95`) ||
		!strings.Contains(string(encoded), `"horizon":2`) {
		t.Fatalf("Marshal() omitted expected shortfall settings: %s", encoded)
	}
}

func TestParseRejectsInvalidExpectedShortfall(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		config    string
		wantError string
	}{
		{name: "zero confidence", config: `{"output":"portfolio/loss","confidence":0,"horizon":2}`, wantError: "confidence"},
		{name: "above 100 confidence", config: `{"output":"portfolio/loss","confidence":100.1,"horizon":2}`, wantError: "confidence"},
		{name: "zero horizon", config: `{"output":"portfolio/loss","confidence":95,"horizon":0}`, wantError: "horizon"},
		{name: "empty output", config: `{"output":"","confidence":95,"horizon":2}`, wantError: "output"},
		{name: "output not selected", config: `{"output":"other/loss","confidence":95,"horizon":2}`, wantError: "not in experiment outputs"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			input := []byte(`{"formatVersion":"1","id":"m","name":"M","nodes":[],"connections":[],"experiment":{"seed":"42","replications":10,"outputs":["portfolio/loss"],"expectedShortfall":[` + tt.config + `]}}`)
			_, err := Parse(input)
			if err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("Parse() error = %v, want %q", err, tt.wantError)
			}
		})
	}
}

func TestEmpiricalObservationsRoundTrip(t *testing.T) {
	t.Parallel()

	input := []byte(`{
		"formatVersion":"1",
		"id":"empirical",
		"name":"Empirical",
		"nodes":[
			{"id":"sample","componentType":"empirical","componentVersion":"1","config":{"observations":[1,2.5,-3]}},
			{"id":"measurement","componentType":"measure","componentVersion":"1","config":{}}
		],
		"connections":[
			{"id":"sample-to-measure","source":{"nodeId":"sample","port":"value"},"target":{"nodeId":"measurement","port":"value"}}
		],
		"experiment":{"seed":"42","replications":10,"outputs":["measurement/value"]}
	}`)

	parsed, err := Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	encoded, err := Marshal(parsed)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	var first, second map[string]any
	if err := json.Unmarshal(input, &first); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(encoded, &second); err != nil {
		t.Fatal(err)
	}
	if !jsonSemanticallyEqual(first, second) {
		t.Fatalf("empirical round trip changed model JSON:\ninput: %s\noutput: %s", input, encoded)
	}
}

func TestParseAndValidateSubmodels(t *testing.T) {
	t.Parallel()

	input := []byte(`{
		"formatVersion":"1",
		"id":"hierarchy",
		"name":"Hierarchy",
		"submodels":[
			{
				"id":"double",
				"version":"1",
				"inputs":[{"name":"input","nodeId":"factor","port":"left","schema":{"type":"number"}}],
				"outputs":[{"name":"output","nodeId":"factor","port":"value","schema":{"type":"number"}}],
				"nodes":[
					{"id":"factor","componentType":"multiply","componentVersion":"1","config":{}},
					{"id":"constant","componentType":"constant","componentVersion":"1","config":{"value":2}}
				],
				"connections":[
					{"id":"constant-to-factor","source":{"nodeId":"constant","port":"value"},"target":{"nodeId":"factor","port":"right"}}
				]
			}
		],
		"nodes":[
			{"id":"source","componentType":"constant","componentVersion":"1","config":{"value":5}},
			{"id":"twice","componentType":"submodel","componentVersion":"1","config":{"submodelId":"double","submodelVersion":"1"}},
			{"id":"measure","componentType":"measure","componentVersion":"1","config":{}}
		],
		"connections":[
			{"id":"source-to-twice","source":{"nodeId":"source","port":"value"},"target":{"nodeId":"twice","port":"input"}},
			{"id":"twice-to-measure","source":{"nodeId":"twice","port":"output"},"target":{"nodeId":"measure","port":"value"}}
		],
		"experiment":{"seed":"42","replications":1,"outputs":["measure/value"]}
	}`)

	parsed, err := Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if len(parsed.Submodels) != 1 {
		t.Fatalf("Submodels = %d, want 1", len(parsed.Submodels))
	}
	encoded, err := Marshal(parsed)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	if !strings.Contains(string(encoded), `"submodels"`) {
		t.Fatalf("Marshal() omitted submodels: %s", encoded)
	}
}

func TestParseAndValidateExperimentSweep(t *testing.T) {
	t.Parallel()

	input := []byte(`{
		"formatVersion":"1",
		"id":"sweep",
		"name":"Sweep",
		"nodes":[
			{"id":"price","componentType":"constant","componentVersion":"1","config":{"value":10}},
			{"id":"measure","componentType":"measure","componentVersion":"1","config":{}}
		],
		"connections":[
			{"id":"price-to-measure","source":{"nodeId":"price","port":"value"},"target":{"nodeId":"measure","port":"value"}}
		],
		"experiment":{
			"seed":"42",
			"replications":100,
			"outputs":["measure/value"],
			"sweep":{
				"parameters":[
					{"name":"price","nodeId":"price","path":"#/value","values":[10,20,30]}
				]
			}
		}
	}`)

	parsed, err := Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if parsed.Experiment.Sweep == nil {
		t.Fatal("Experiment.Sweep = nil")
	}
	if got := len(parsed.Experiment.Sweep.Parameters); got != 1 {
		t.Fatalf("sweep parameters = %d, want 1", got)
	}
	if got := len(parsed.Experiment.Sweep.Parameters[0].Values); got != 3 {
		t.Fatalf("sweep values = %d, want 3", got)
	}
}

func TestParseRejectsInvalidExperimentSweep(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		sweep     string
		wantError string
	}{
		{name: "empty parameters", sweep: `{"parameters":[]}`, wantError: "parameters is required"},
		{name: "empty values", sweep: `{"parameters":[{"name":"price","nodeId":"price","path":"#/value","values":[]}]}`, wantError: "values is required"},
		{name: "invalid pointer", sweep: `{"parameters":[{"name":"price","nodeId":"price","path":"value","values":[10]}]}`, wantError: "JSON Pointer"},
		{name: "unknown node", sweep: `{"parameters":[{"name":"price","nodeId":"missing","path":"#/value","values":[10]}]}`, wantError: "unknown sweep node"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			input := []byte(`{
				"formatVersion":"1","id":"sweep","name":"Sweep",
				"nodes":[{"id":"price","componentType":"constant","componentVersion":"1","config":{"value":10}}],
				"connections":[],"experiment":{"seed":"42","replications":100,"outputs":[],"sweep":` + tt.sweep + `}}
			`)
			_, err := Parse(input)
			if err == nil {
				t.Fatal("Parse() error = nil")
			}
			if !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("Parse() error = %q, want it to contain %q", err, tt.wantError)
			}
		})
	}
}

func TestParseRejectsInvalidModels(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		input     string
		wantError string
	}{
		{
			name:      "unknown format version",
			input:     `{"formatVersion":"2","id":"m","name":"M","nodes":[],"connections":[],"experiment":{"seed":"1","replications":1,"outputs":[]}}`,
			wantError: "formatVersion",
		},
		{
			name:      "duplicate node ids",
			input:     `{"formatVersion":"1","id":"m","name":"M","nodes":[{"id":"n","componentType":"constant","componentVersion":"1","config":{}},{"id":"n","componentType":"constant","componentVersion":"1","config":{}}],"connections":[],"experiment":{"seed":"1","replications":1,"outputs":[]}}`,
			wantError: "duplicate node id",
		},
		{
			name:      "duplicate connection ids",
			input:     `{"formatVersion":"1","id":"m","name":"M","nodes":[],"connections":[{"id":"c","source":{"nodeId":"a","port":"x"},"target":{"nodeId":"b","port":"y"}},{"id":"c","source":{"nodeId":"a","port":"x"},"target":{"nodeId":"b","port":"y"}}],"experiment":{"seed":"1","replications":1,"outputs":[]}}`,
			wantError: "duplicate connection id",
		},
		{
			name:      "dangling node reference",
			input:     `{"formatVersion":"1","id":"m","name":"M","nodes":[{"id":"a","componentType":"constant","componentVersion":"1","config":{}}],"connections":[{"id":"c","source":{"nodeId":"missing","port":"x"},"target":{"nodeId":"a","port":"y"}}],"experiment":{"seed":"1","replications":1,"outputs":[]}}`,
			wantError: "unknown source node",
		},
		{
			name:      "unknown top-level field",
			input:     `{"formatVersion":"1","id":"m","name":"M","nodes":[],"connections":[],"experiment":{"seed":"1","replications":1,"outputs":[]},"extra":true}`,
			wantError: "unknown field",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := Parse([]byte(tt.input))
			if err == nil {
				t.Fatal("Parse() error = nil")
			}
			if !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("Parse() error = %q, want it to contain %q", err, tt.wantError)
			}
		})
	}
}

func TestSchemaValidation(t *testing.T) {
	t.Parallel()

	valid := []Schema{
		{Type: "null"},
		{Type: "boolean"},
		{Type: "integer", Minimum: float64Pointer(-2), Maximum: float64Pointer(10), Enum: []any{-1, 0, 1}},
		{Type: "number", Minimum: float64Pointer(0)},
		{Type: "string", Enum: []any{"a", "b"}},
		{Type: "object", Properties: map[string]*Schema{"count": {Type: "integer"}}, Required: []string{"count"}},
		{Type: "array", Items: &Schema{Type: "number"}},
	}
	for _, schema := range valid {
		schema := schema
		t.Run("valid "+schema.Type, func(t *testing.T) {
			t.Parallel()
			if err := ValidateSchema(schema); err != nil {
				t.Fatalf("ValidateSchema() error = %v", err)
			}
		})
	}

	invalid := []struct {
		name   string
		schema string
	}{
		{name: "unsupported reference", schema: `{"$ref":"#/defs/value"}`},
		{name: "unsupported union", schema: `{"type":["string","number"]}`},
		{name: "unsupported extra construct", schema: `{"type":"string","pattern":"^x"}`},
		{name: "unknown type", schema: `{"type":"bytes"}`},
		{name: "minimum on integer wrong shape", schema: `{"type":"string","minimum":1}`},
		{name: "items missing", schema: `{"type":"array"}`},
		{name: "enum wrong type", schema: `{"type":"integer","enum":[1.5]}`},
	}
	for _, tt := range invalid {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var schema Schema
			err := UnmarshalSchemaStrict([]byte(tt.schema), &schema)
			if err == nil {
				err = ValidateSchema(schema)
			}
			if err == nil {
				t.Fatal("invalid schema was accepted")
			}
		})
	}
}

func TestSchemasCompatible(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		source *Schema
		target *Schema
		want   bool
	}{
		{name: "integer to number", source: &Schema{Type: "integer"}, target: &Schema{Type: "number"}, want: true},
		{name: "number to integer", source: &Schema{Type: "number"}, target: &Schema{Type: "integer"}, want: false},
		{name: "string to number", source: &Schema{Type: "string"}, target: &Schema{Type: "number"}, want: false},
		{name: "arrays with compatible items", source: &Schema{Type: "array", Items: &Schema{Type: "integer"}}, target: &Schema{Type: "array", Items: &Schema{Type: "number"}}, want: true},
		{
			name: "object permits additional source properties",
			source: &Schema{Type: "object", Properties: map[string]*Schema{
				"count": {Type: "integer"},
				"label": {Type: "string"},
			}},
			target: &Schema{Type: "object", Properties: map[string]*Schema{"count": {Type: "number"}}, Required: []string{"count"}},
			want:   true,
		},
		{
			name:   "object rejects missing required target property",
			source: &Schema{Type: "object", Properties: map[string]*Schema{"label": {Type: "string"}}},
			target: &Schema{Type: "object", Properties: map[string]*Schema{"count": {Type: "integer"}}, Required: []string{"count"}},
			want:   false,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := SchemasCompatible(tt.source, tt.target); got != tt.want {
				t.Fatalf("SchemasCompatible() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestResolveSelector(t *testing.T) {
	t.Parallel()

	source := &Schema{
		Type: "object",
		Properties: map[string]*Schema{
			"price": {Type: "number"},
			"meta": {Type: "object", Properties: map[string]*Schema{
				"quantity": {Type: "integer"},
			}},
		},
	}

	tests := []struct {
		name     string
		selector string
		wantType string
		wantErr  string
	}{
		{name: "existing number field", selector: "#/price", wantType: "number"},
		{name: "existing nested integer field", selector: "#/meta/quantity", wantType: "integer"},
		{name: "missing field", selector: "#/missing", wantErr: "missing"},
		{name: "invalid pointer", selector: "/price", wantErr: "JSON Pointer"},
		{name: "invalid escape", selector: "#/meta~2quantity", wantErr: "escape"},
		{name: "non-object traversal", selector: "#/price/value", wantErr: "object"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			resolved, err := ResolveSelector(source, tt.selector)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("ResolveSelector() error = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ResolveSelector() error = %v", err)
			}
			if resolved.Type != tt.wantType {
				t.Fatalf("resolved type = %q, want %q", resolved.Type, tt.wantType)
			}
		})
	}
}

func TestValidateConnection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		sourceSchema *Schema
		targetSchema *Schema
		selector     string
		wantErr      string
	}{
		{
			name:         "integer to number",
			sourceSchema: &Schema{Type: "integer"},
			targetSchema: &Schema{Type: "number"},
		},
		{
			name:         "number to integer",
			sourceSchema: &Schema{Type: "number"},
			targetSchema: &Schema{Type: "integer"},
			wantErr:      "source node/amount -> target node/total",
		},
		{
			name: "compatible object field",
			sourceSchema: &Schema{Type: "object", Properties: map[string]*Schema{
				"count": {Type: "integer"},
			}},
			targetSchema: &Schema{Type: "number"},
			selector:     "#/count",
		},
		{
			name: "missing object field",
			sourceSchema: &Schema{Type: "object", Properties: map[string]*Schema{
				"count": {Type: "integer"},
			}},
			targetSchema: &Schema{Type: "number"},
			selector:     "#/missing",
			wantErr:      "source node/amount",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := ValidateConnection(
				"source node", "amount", tt.sourceSchema,
				"target node", "total", tt.targetSchema,
				tt.selector,
			)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("ValidateConnection() error = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("ValidateConnection() error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestSweepCommonRandomRoundTrips(t *testing.T) {
	t.Parallel()

	input := []byte(`{
		"formatVersion":"1",
		"id":"paired-sweep",
		"name":"Paired Sweep",
		"nodes":[{"id":"price","componentType":"constant","componentVersion":"1","config":{"value":10}}],
		"connections":[],
		"experiment":{
			"seed":"42",
			"replications":20,
			"outputs":["price/value"],
			"sweep":{
				"commonRandom":true,
				"parameters":[{"name":"price","nodeId":"price","path":"#/value","values":[10,20]}]
			}
		}
	}`)
	parsed, err := Parse(input)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if parsed.Experiment.Sweep == nil || !parsed.Experiment.Sweep.CommonRandom {
		t.Fatalf("commonRandom sweep = %#v", parsed.Experiment.Sweep)
	}
	marshaled, err := Marshal(parsed)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	roundTrip, err := Parse(marshaled)
	if err != nil {
		t.Fatalf("Parse(marshal) error = %v", err)
	}
	if roundTrip.Experiment.Sweep == nil || !roundTrip.Experiment.Sweep.CommonRandom {
		t.Fatal("commonRandom was lost during round trip")
	}
}

func float64Pointer(value float64) *float64 {
	return &value
}

func jsonSemanticallyEqual(a, b any) bool {
	encodedA, errA := json.Marshal(a)
	encodedB, errB := json.Marshal(b)
	return errA == nil && errB == nil && string(encodedA) == string(encodedB)
}
