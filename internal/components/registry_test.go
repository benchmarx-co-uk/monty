package components

import (
	"testing"
)

func TestBuiltInDescriptorCategories(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"constant":      "numerical-basics",
		"normal":        "probability-distributions",
		"bootstrap":     "probability-distributions",
		"randomWalk":    "stochastic-processes",
		"portfolio":     "quantitative-finance",
		"inventory":     "business-and-operations",
		"arrivalSource": "discrete-event-modeling",
		"service":       "discrete-event-modeling",
	}
	for component, wantCategory := range tests {
		component := component
		wantCategory := wantCategory
		t.Run(component, func(t *testing.T) {
			t.Parallel()
			descriptor, err := Lookup(component, "1")
			if err != nil {
				t.Fatalf("Lookup() error = %v", err)
			}
			if descriptor.Category != wantCategory {
				t.Fatalf("category = %q, want %q", descriptor.Category, wantCategory)
			}
		})
	}
}

func TestBuiltInDescriptors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		component   string
		version     string
		outputPort  string
		inputCount  int
		outputCount int
	}{
		{name: "constant", component: "constant", version: "1", outputPort: "value"},
		{name: "uniform", component: "uniform", version: "1", outputPort: "value"},
		{name: "add", component: "add", version: "1", outputPort: "value", inputCount: 2},
		{name: "multiply", component: "multiply", version: "1", outputPort: "value", inputCount: 2},
		{name: "normal", component: "normal", version: "1", outputPort: "value"},
		{name: "correlatedNormal", component: "correlatedNormal", version: "1", outputPort: "value"},
		{name: "bernoulli", component: "bernoulli", version: "1", outputPort: "value"},
		{name: "binomial", component: "binomial", version: "1", outputPort: "value"},
		{name: "poisson", component: "poisson", version: "1", outputPort: "value"},
		{name: "exponential", component: "exponential", version: "1", outputPort: "value"},
		{name: "triangular", component: "triangular", version: "1", outputPort: "value"},
		{name: "lognormal", component: "lognormal", version: "1", outputPort: "value"},
		{name: "empirical", component: "empirical", version: "1", outputPort: "value"},
		{name: "bootstrap", component: "bootstrap", version: "1", outputPort: "value"},
		{name: "randomWalk", component: "randomWalk", version: "1", outputPort: "value"},
		{name: "geometricBrownian", component: "geometricBrownian", version: "1", outputPort: "value"},
		{name: "meanReverting", component: "meanReverting", version: "1", outputPort: "value"},
		{name: "portfolio", component: "portfolio", version: "1", outputPort: "value"},
		{name: "discountedCashFlow", component: "discountedCashFlow", version: "1", outputPort: "value"},
		{name: "europeanOption", component: "europeanOption", version: "1", outputPort: "value"},
		{name: "inventory", component: "inventory", version: "1", outputPort: "endingStock"},
		{name: "compare", component: "compare", version: "1", outputPort: "value", inputCount: 2},
		{name: "conditional", component: "conditional", version: "1", outputPort: "value", inputCount: 3},
		{name: "measure", component: "measure", version: "1", outputPort: "value", inputCount: 1},
		{name: "arrivalSource", component: "arrivalSource", version: "1", outputPort: "entity"},
		{name: "queue", component: "queue", version: "1", outputPort: "entity", inputCount: 1},
		{name: "resourcePool", component: "resourcePool", version: "1", outputPort: "acquired", inputCount: 2},
		{name: "service", component: "service", version: "1", outputPort: "completed", inputCount: 1},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			descriptor, err := Lookup(tt.component, tt.version)
			if err != nil {
				t.Fatalf("Lookup() error = %v", err)
			}
			if descriptor.Type != tt.component {
				t.Fatalf("descriptor type = %q, want %q", descriptor.Type, tt.component)
			}
			if descriptor.Version != tt.version {
				t.Fatalf("descriptor version = %q, want %q", descriptor.Version, tt.version)
			}
			if descriptor.Label == "" {
				t.Fatalf("descriptor label is empty for %q", descriptor.Type)
			}
			if len(descriptor.Inputs) != tt.inputCount {
				t.Fatalf("descriptor inputs = %d, want %d", len(descriptor.Inputs), tt.inputCount)
			}
			outputCount := tt.outputCount
			if outputCount == 0 {
				outputCount = 1
			}
			if tt.component == "portfolio" {
				outputCount = 4
			}
			if tt.component == "europeanOption" {
				outputCount = 3
			}
			if tt.component == "inventory" {
				outputCount = 4
			}
			if len(descriptor.Outputs) != outputCount {
				t.Fatalf("descriptor outputs = %d, want %d", len(descriptor.Outputs), outputCount)
			}
			output := descriptor.Outputs[0]
			if output.Name != tt.outputPort {
				t.Fatalf("output port = %q, want %q", output.Name, tt.outputPort)
			}
			if output.Direction != PortDirectionOutput || (output.Kind != PortKindValue && output.Kind != PortKindEvent) {
				t.Fatalf("output direction/kind = %q/%q", output.Direction, output.Kind)
			}
			if output.Cardinality != CardinalityOne {
				t.Fatalf("output cardinality = %q, want %q", output.Cardinality, CardinalityOne)
			}
			if output.Kind == PortKindValue {
				if output.Schema == nil || (output.Schema.Type != "number" && output.Schema.Type != "integer" && output.Schema.Type != "object" && output.Schema.Type != "array") {
					t.Fatalf("value output schema = %#v, want number, integer, object or array schema", output.Schema)
				}
			} else if output.Schema == nil || output.Schema.Type != "object" {
				t.Fatalf("event output schema = %#v, want object schema", output.Schema)
			}
		})
	}
}

func TestQueueDescriptorSupportsPriorityAndPatience(t *testing.T) {
	t.Parallel()

	descriptor, err := Lookup("queue", "1")
	if err != nil {
		t.Fatalf("Lookup() error = %v", err)
	}
	if descriptor.Config == nil || descriptor.Config.Properties["priority"] == nil {
		t.Fatal("queue config missing priority property")
	}
	if descriptor.Config.Properties["patience"] == nil {
		t.Fatal("queue config missing patience property")
	}
	if descriptor.Config.Properties["priority"].Type != "integer" {
		t.Fatalf("priority type = %q, want integer", descriptor.Config.Properties["priority"].Type)
	}
	if descriptor.Config.Properties["patience"].Type != "integer" {
		t.Fatalf("patience type = %q, want integer", descriptor.Config.Properties["patience"].Type)
	}
}

func TestResourcePoolHasAcquireAndReleaseInputs(t *testing.T) {
	t.Parallel()

	descriptor, err := Lookup("resourcePool", "1")
	if err != nil {
		t.Fatalf("Lookup() error = %v", err)
	}
	names := make(map[string]bool)
	for _, input := range descriptor.Inputs {
		names[input.Name] = true
		if input.Direction != PortDirectionInput || input.Kind != PortKindEvent {
			t.Fatalf("input %q direction/kind = %q/%q", input.Name, input.Direction, input.Kind)
		}
	}
	if !names["acquire"] || !names["release"] {
		t.Fatalf("resourcePool inputs = %v, want acquire and release", names)
	}
}

func TestRegistryRejectsUnknownComponentsAndVersions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		component string
		version   string
		want      string
	}{
		{name: "unknown type", component: "missing", version: "1", want: "unknown component type"},
		{name: "unsupported constant version", component: "constant", version: "2", want: "unsupported component version"},
		{name: "unsupported uniform version", component: "uniform", version: "0", want: "unsupported component version"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := Lookup(tt.component, tt.version)
			if err == nil {
				t.Fatal("Lookup() error = nil")
			}
			if !contains(err.Error(), tt.want) {
				t.Fatalf("Lookup() error = %q, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestDescriptorCopiesDoNotMutateRegistry(t *testing.T) {
	t.Parallel()

	first, err := Lookup("constant", "1")
	if err != nil {
		t.Fatalf("Lookup() error = %v", err)
	}
	first.Description = "mutated"
	first.Outputs[0].Name = "mutated"
	first.Outputs[0].Schema.Type = "string"

	second, err := Lookup("constant", "1")
	if err != nil {
		t.Fatalf("Lookup() error = %v", err)
	}
	if second.Description == "mutated" || second.Outputs[0].Name != "value" {
		t.Fatalf("returned descriptor alias mutated registry: %#v", second)
	}
	if second.Outputs[0].Schema.Type != "number" {
		t.Fatalf("returned schema alias mutated registry: %#v", second.Outputs[0].Schema)
	}
}

func contains(value, substring string) bool {
	for i := 0; i+len(substring) <= len(value); i++ {
		if value[i:i+len(substring)] == substring {
			return true
		}
	}
	return false
}
