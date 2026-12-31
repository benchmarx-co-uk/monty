package engine

import (
	"context"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/benchmarx-co-uk/monty/internal/components"
	"github.com/benchmarx-co-uk/monty/internal/model"
)

func checkoutModel() model.Model {
	return model.Model{
		FormatVersion: model.FormatVersion1,
		ID:            "checkout",
		Name:          "Checkout Queue",
		Nodes: []model.Node{
			{ID: "arrivals", ComponentType: "arrivalSource", ComponentVersion: "1", Config: []byte(`{"count":4,"interval":5}`)},
			{ID: "checkoutQueue", ComponentType: "queue", ComponentVersion: "1", Config: []byte(`{"capacity":10}`)},
			{ID: "cashiers", ComponentType: "resourcePool", ComponentVersion: "1", Config: []byte(`{"capacity":1}`)},
			{ID: "service", ComponentType: "service", ComponentVersion: "1", Config: []byte(`{"duration":8}`)},
		},
		Connections: []model.Connection{},
		Experiment: model.Experiment{
			Seed:         "123",
			Replications: 3,
			Outputs:      []string{},
			TimeUnit:     "minutes",
		},
	}
}

func TestDiscreteDeadlineLeadTimeIsDeterministic(t *testing.T) {
	t.Parallel()

	m := checkoutModel()
	m.Nodes[0].Config = []byte(`{"count":1,"interval":1}`)
	m.Nodes[2].Config = []byte(`{"capacity":1}`)
	m.Nodes[3].Config = []byte(`{"duration":20}`)
	deadline := int64(10)
	m.Experiment.Deadline = &deadline

	result, err := RunDiscreteEvent(context.Background(), &m, 1000, 100, 100)
	if err != nil {
		t.Fatalf("RunDiscreteEvent() error = %v", err)
	}
	if len(result.LeadTimes) != 3 {
		t.Fatalf("lead times = %v, want one completion per replication", result.LeadTimes)
	}
	for _, leadTime := range result.LeadTimes {
		if leadTime != 20 {
			t.Fatalf("lead time = %v, want 20", leadTime)
		}
	}
	if result.DeadlineMisses != 3 {
		t.Fatalf("deadline misses = %d, want 3", result.DeadlineMisses)
	}
	if result.DeadlineMissProbability != 1 {
		t.Fatalf("deadline miss probability = %v, want 1", result.DeadlineMissProbability)
	}
}

func TestRunDiscreteEventReproducesTraceAndAggregatesWaits(t *testing.T) {
	t.Parallel()

	m := checkoutModel()
	first, err := RunDiscreteEvent(context.Background(), &m, 1000, 100, 100)
	if err != nil {
		t.Fatalf("RunDiscreteEvent(first) error = %v", err)
	}
	second, err := RunDiscreteEvent(context.Background(), &m, 1000, 100, 100)
	if err != nil {
		t.Fatalf("RunDiscreteEvent(second) error = %v", err)
	}

	if first.Summary.Count != 12 {
		t.Fatalf("wait count = %d, want 12", first.Summary.Count)
	}
	if first.TimeUnit != "minutes" {
		t.Fatalf("time unit = %q, want minutes", first.TimeUnit)
	}
	if first.Summary.Min != 0 || first.Summary.Max != 9 {
		t.Fatalf("wait range = %v/%v, want 0/9", first.Summary.Min, first.Summary.Max)
	}
	if len(first.Trace) != len(second.Trace) {
		t.Fatalf("trace lengths differ: %d/%d", len(first.Trace), len(second.Trace))
	}
	for i := range first.Trace {
		if first.Trace[i] != second.Trace[i] {
			t.Fatalf("trace[%d] = %#v, want %#v", i, first.Trace[i], second.Trace[i])
		}
	}
}

func TestRunDiscreteEventReplicationsDoNotLeakState(t *testing.T) {
	t.Parallel()

	m := checkoutModel()
	result, err := RunDiscreteEvent(context.Background(), &m, 100, 100, 100)
	if err != nil {
		t.Fatalf("RunDiscreteEvent() error = %v", err)
	}
	if len(result.Replications) != 3 {
		t.Fatalf("replication results = %d, want 3", len(result.Replications))
	}
	for i, replication := range result.Replications {
		if replication.Summary.Count != 4 {
			t.Fatalf("replication %d wait count = %d, want 4", i, replication.Summary.Count)
		}
	}
}

func TestRunDiscreteEventReportsReplicationMetricsAndIndependentUncertainty(t *testing.T) {
	t.Parallel()

	m := checkoutModel()
	m.Experiment.Replications = 3
	m.Nodes[2].Config = []byte(`{"capacity":1}`)
	m.Nodes[3].Config = []byte(`{"duration":8}`)
	m.Nodes[0].Config = []byte(`{"count":4,"interval":5}`)

	result, err := RunDiscreteEvent(context.Background(), &m, 1000, 100, 100)
	if err != nil {
		t.Fatalf("RunDiscreteEvent() error = %v", err)
	}
	if len(result.Replications) != 3 {
		t.Fatalf("replications = %d, want 3", len(result.Replications))
	}
	for i, replication := range result.Replications {
		if replication.Horizon != 32 {
			t.Fatalf("replication %d horizon = %d, want 32", i, replication.Horizon)
		}
		if replication.HorizonMethod != "last-recorded-event-time" {
			t.Fatalf("replication %d horizon method = %q", i, replication.HorizonMethod)
		}
		if math.Abs(replication.Throughput-0.125) > 1e-12 {
			t.Fatalf("replication %d throughput = %v, want 0.125", i, replication.Throughput)
		}
		if math.Abs(replication.ResourceUtilisation-1) > 1e-12 {
			t.Fatalf("replication %d utilisation = %v, want 1", i, replication.ResourceUtilisation)
		}
		if replication.ResourceUtilisationMethod != "time-weighted-busy-time-over-capacity-times-horizon" {
			t.Fatalf("replication %d utilisation method = %q", i, replication.ResourceUtilisationMethod)
		}
	}
	if result.Throughput.Count != 3 || math.Abs(result.Throughput.Mean-0.125) > 1e-12 {
		t.Fatalf("throughput summary = %#v", result.Throughput)
	}
	if result.ResourceUtilisation.Count != 3 || math.Abs(result.ResourceUtilisation.Mean-1) > 1e-12 {
		t.Fatalf("utilisation summary = %#v", result.ResourceUtilisation)
	}
	if result.ReplicationWaitSummary.Count != 3 {
		t.Fatalf("replication wait summary count = %d, want 3", result.ReplicationWaitSummary.Count)
	}
	if result.ReplicationWaitSummary.MeanConfidenceInterval95 == nil {
		t.Fatal("replication wait summary is missing independent-replication confidence interval")
	}
	if result.ReplicationWaitSummary.MeanConfidenceInterval95.Assumptions != "independent-replications" &&
		result.ReplicationWaitSummary.MeanConfidenceInterval95.Assumptions != "independent-observations" {
		t.Fatalf("replication wait assumptions = %q", result.ReplicationWaitSummary.MeanConfidenceInterval95.Assumptions)
	}
}

func TestRunDiscreteEventStochasticTimesAreRepeatableAndIsolated(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		arrivals  model.Node
		service   model.Node
		wantError string
	}{
		{
			name:     "exponential arrival and service distributions",
			arrivals: model.Node{ID: "arrivals", ComponentType: "arrivalSource", ComponentVersion: "1", Config: []byte(`{"count":4,"distribution":"exponential","rate":0.5}`)},
			service:  model.Node{ID: "service", ComponentType: "service", ComponentVersion: "1", Config: []byte(`{"distribution":"exponential","rate":0.25}`)},
		},
		{
			name:     "poisson arrival and service distributions",
			arrivals: model.Node{ID: "arrivals", ComponentType: "arrivalSource", ComponentVersion: "1", Config: []byte(`{"count":4,"distribution":"poisson","lambda":3}`)},
			service:  model.Node{ID: "service", ComponentType: "service", ComponentVersion: "1", Config: []byte(`{"distribution":"poisson","lambda":2}`)},
		},
		{
			name:      "invalid exponential service rate",
			arrivals:  model.Node{ID: "arrivals", ComponentType: "arrivalSource", ComponentVersion: "1", Config: []byte(`{"count":4,"distribution":"exponential","rate":0.5}`)},
			service:   model.Node{ID: "service", ComponentType: "service", ComponentVersion: "1", Config: []byte(`{"distribution":"exponential","rate":0}`)},
			wantError: "rate",
		},
		{
			name:      "unsupported service distribution",
			arrivals:  model.Node{ID: "arrivals", ComponentType: "arrivalSource", ComponentVersion: "1", Config: []byte(`{"count":4,"interval":5}`)},
			service:   model.Node{ID: "service", ComponentType: "service", ComponentVersion: "1", Config: []byte(`{"distribution":"unsupported","lambda":2}`)},
			wantError: "unsupported",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := model.Model{
				FormatVersion: model.FormatVersion1,
				ID:            "stochastic-checkout",
				Name:          "Stochastic Checkout",
				Nodes:         []model.Node{tt.arrivals, {ID: "checkoutQueue", ComponentType: "queue", ComponentVersion: "1", Config: []byte(`{"capacity":10}`)}, {ID: "cashiers", ComponentType: "resourcePool", ComponentVersion: "1", Config: []byte(`{"capacity":2}`)}, tt.service},
				Connections:   []model.Connection{},
				Experiment: model.Experiment{
					Seed: "987654321", Replications: 3, Outputs: []string{}, TimeUnit: "minutes",
				},
			}

			first, err := RunDiscreteEvent(context.Background(), &m, 1000, 1000, 100)
			if tt.wantError != "" {
				if err == nil {
					t.Fatalf("RunDiscreteEvent() error = nil, want error containing %q", tt.wantError)
				}
				if !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("RunDiscreteEvent() error = %q, want containing %q", err, tt.wantError)
				}
				return
			}
			if err != nil {
				t.Fatalf("RunDiscreteEvent(first) error = %v", err)
			}
			second, err := RunDiscreteEvent(context.Background(), &m, 1000, 1000, 100)
			if err != nil {
				t.Fatalf("RunDiscreteEvent(second) error = %v", err)
			}
			if !reflect.DeepEqual(first.Trace, second.Trace) {
				t.Fatalf("stochastic traces differ across identical runs:\nfirst=%#v\nsecond=%#v", first.Trace, second.Trace)
			}
			if len(first.Replications) != 3 {
				t.Fatalf("replications = %d, want 3", len(first.Replications))
			}
		})
	}
}

func TestRunCanonicalDiscreteGraphRoutesEntitiesByConnections(t *testing.T) {
	t.Parallel()

	m := checkoutModel()
	m.Nodes = []model.Node{
		{ID: "arrivals", ComponentType: "arrivalSource", ComponentVersion: "1", Config: []byte(`{"count":4,"interval":5}`)},
		{ID: "service", ComponentType: "service", ComponentVersion: "1", Config: []byte(`{"duration":8}`)},
		{ID: "cashiers", ComponentType: "resourcePool", ComponentVersion: "1", Config: []byte(`{"capacity":1}`)},
		{ID: "queue", ComponentType: "queue", ComponentVersion: "1", Config: []byte(`{"capacity":10}`)},
	}
	m.Connections = []model.Connection{
		{ID: "arrivals-to-queue", Source: model.Endpoint{NodeID: "arrivals", Port: "entity"}, Target: model.Endpoint{NodeID: "queue", Port: "entity"}},
		{ID: "queue-to-pool", Source: model.Endpoint{NodeID: "queue", Port: "entity"}, Target: model.Endpoint{NodeID: "cashiers", Port: "acquire"}},
		{ID: "pool-to-service", Source: model.Endpoint{NodeID: "cashiers", Port: "acquired"}, Target: model.Endpoint{NodeID: "service", Port: "entity"}},
		{ID: "service-to-pool", Source: model.Endpoint{NodeID: "service", Port: "completed"}, Target: model.Endpoint{NodeID: "cashiers", Port: "release"}},
	}

	plan, err := NewCompiler(components.BuiltInRegistry()).CompileDiscreteGraph(m)
	if err != nil {
		t.Fatalf("CompileDiscreteGraph() error = %v", err)
	}
	first, err := RunDiscreteEvent(context.Background(), &m, 1000, 100, 100)
	if err != nil {
		t.Fatalf("RunDiscreteEvent(first) error = %v", err)
	}
	second, err := RunDiscreteEvent(context.Background(), &m, 1000, 100, 100)
	if err != nil {
		t.Fatalf("RunDiscreteEvent(second) error = %v", err)
	}

	if len(plan.Connections) != 4 {
		t.Fatalf("plan connections = %d, want 4", len(plan.Connections))
	}
	if first.Summary.Count != 12 || first.Summary.Max != 9 {
		t.Fatalf("wait summary = %#v, want count 12 and max 9", first.Summary)
	}
	if first.TimeUnit != "minutes" {
		t.Fatalf("time unit = %q, want minutes", first.TimeUnit)
	}
	for i := range first.Trace {
		if first.Trace[i] != second.Trace[i] {
			t.Fatalf("trace[%d] = %#v, want identical %#v", i, first.Trace[i], second.Trace[i])
		}
	}

	routeNodes := map[string]bool{}
	for _, entry := range first.Trace {
		routeNodes[entry.NodeID] = true
	}
	for _, nodeID := range []string{"arrivals", "queue", "cashiers", "service"} {
		if !routeNodes[nodeID] {
			t.Fatalf("trace route nodes = %v, missing %q", routeNodes, nodeID)
		}
	}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := RunDiscreteEvent(cancelled, &m, 1000, 100, 100); err != context.Canceled {
		t.Fatalf("RunDiscreteEvent(cancelled) error = %v, want context.Canceled", err)
	}
}

func TestRunCanonicalDiscreteGraphStochasticTimesAreRepeatable(t *testing.T) {
	t.Parallel()

	m := model.Model{
		FormatVersion: model.FormatVersion1,
		ID:            "stochastic-graph",
		Name:          "Stochastic Graph",
		Nodes: []model.Node{
			{ID: "arrivals", ComponentType: "arrivalSource", ComponentVersion: "1", Config: []byte(`{"count":4,"distribution":{"type":"exponential","rate":0.5}}`)},
			{ID: "queue", ComponentType: "queue", ComponentVersion: "1", Config: []byte(`{"capacity":10}`)},
			{ID: "pool", ComponentType: "resourcePool", ComponentVersion: "1", Config: []byte(`{"capacity":1}`)},
			{ID: "service", ComponentType: "service", ComponentVersion: "1", Config: []byte(`{"duration":{"type":"poisson","lambda":2}}`)},
		},
		Connections: []model.Connection{
			{ID: "arrivals-to-queue", Source: model.Endpoint{NodeID: "arrivals", Port: "entity"}, Target: model.Endpoint{NodeID: "queue", Port: "entity"}},
			{ID: "queue-to-pool", Source: model.Endpoint{NodeID: "queue", Port: "entity"}, Target: model.Endpoint{NodeID: "pool", Port: "acquire"}},
			{ID: "pool-to-service", Source: model.Endpoint{NodeID: "pool", Port: "acquired"}, Target: model.Endpoint{NodeID: "service", Port: "entity"}},
			{ID: "service-to-pool", Source: model.Endpoint{NodeID: "service", Port: "completed"}, Target: model.Endpoint{NodeID: "pool", Port: "release"}},
		},
		Experiment: model.Experiment{Seed: "123456789", Replications: 3, Outputs: []string{}, TimeUnit: "minutes"},
	}

	first, err := RunDiscreteEvent(context.Background(), &m, 1000, 1000, 100)
	if err != nil {
		t.Fatalf("RunDiscreteEvent(first) error = %v", err)
	}
	second, err := RunDiscreteEvent(context.Background(), &m, 1000, 1000, 100)
	if err != nil {
		t.Fatalf("RunDiscreteEvent(second) error = %v", err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("identical stochastic graph runs differ:\nfirst=%#v\nsecond=%#v", first, second)
	}
	if first.Summary.Count != 12 {
		t.Fatalf("wait count = %d, want 12", first.Summary.Count)
	}
}

func TestRunDiscreteGraphSupportsBranchingAndMultipleStages(t *testing.T) {
	t.Parallel()

	m := model.Model{
		FormatVersion: model.FormatVersion1,
		ID:            "branched-stages",
		Name:          "Branched Stages",
		Nodes: []model.Node{
			{ID: "arrival", ComponentType: "arrivalSource", ComponentVersion: "1", Config: []byte(`{"count":3,"interval":2}`)},
			{ID: "queue-a", ComponentType: "queue", ComponentVersion: "1", Config: []byte(`{"capacity":10}`)},
			{ID: "queue-b", ComponentType: "queue", ComponentVersion: "1", Config: []byte(`{"capacity":10}`)},
			{ID: "pool-a", ComponentType: "resourcePool", ComponentVersion: "1", Config: []byte(`{"capacity":1}`)},
			{ID: "pool-b", ComponentType: "resourcePool", ComponentVersion: "1", Config: []byte(`{"capacity":1}`)},
			{ID: "pool-c", ComponentType: "resourcePool", ComponentVersion: "1", Config: []byte(`{"capacity":1}`)},
			{ID: "service-a", ComponentType: "service", ComponentVersion: "1", Config: []byte(`{"duration":2}`)},
			{ID: "service-b", ComponentType: "service", ComponentVersion: "1", Config: []byte(`{"duration":3}`)},
			{ID: "service-c", ComponentType: "service", ComponentVersion: "1", Config: []byte(`{"duration":1}`)},
		},
		Connections: []model.Connection{
			{ID: "arrival-a", Source: model.Endpoint{NodeID: "arrival", Port: "entity"}, Target: model.Endpoint{NodeID: "queue-a", Port: "entity"}},
			{ID: "arrival-b", Source: model.Endpoint{NodeID: "arrival", Port: "entity"}, Target: model.Endpoint{NodeID: "queue-b", Port: "entity"}},
			{ID: "queue-a-pool", Source: model.Endpoint{NodeID: "queue-a", Port: "entity"}, Target: model.Endpoint{NodeID: "pool-a", Port: "acquire"}},
			{ID: "queue-b-pool", Source: model.Endpoint{NodeID: "queue-b", Port: "entity"}, Target: model.Endpoint{NodeID: "pool-b", Port: "acquire"}},
			{ID: "pool-a-service", Source: model.Endpoint{NodeID: "pool-a", Port: "acquired"}, Target: model.Endpoint{NodeID: "service-a", Port: "entity"}},
			{ID: "pool-b-service", Source: model.Endpoint{NodeID: "pool-b", Port: "acquired"}, Target: model.Endpoint{NodeID: "service-b", Port: "entity"}},
			{ID: "service-a-next", Source: model.Endpoint{NodeID: "service-a", Port: "completed"}, Target: model.Endpoint{NodeID: "pool-c", Port: "acquire"}},
			{ID: "service-a-release", Source: model.Endpoint{NodeID: "service-a", Port: "completed"}, Target: model.Endpoint{NodeID: "pool-a", Port: "release"}},
			{ID: "pool-c-service", Source: model.Endpoint{NodeID: "pool-c", Port: "acquired"}, Target: model.Endpoint{NodeID: "service-c", Port: "entity"}},
			{ID: "service-c-release", Source: model.Endpoint{NodeID: "service-c", Port: "completed"}, Target: model.Endpoint{NodeID: "pool-c", Port: "release"}},
			{ID: "service-b-release", Source: model.Endpoint{NodeID: "service-b", Port: "completed"}, Target: model.Endpoint{NodeID: "pool-b", Port: "release"}},
		},
		Experiment: model.Experiment{
			Seed: "456789", Replications: 2, Outputs: []string{}, TimeUnit: "minutes",
		},
	}

	first, err := RunDiscreteEvent(context.Background(), &m, 1000, 100, 100)
	if err != nil {
		t.Fatalf("RunDiscreteEvent(first) error = %v", err)
	}
	second, err := RunDiscreteEvent(context.Background(), &m, 1000, 100, 100)
	if err != nil {
		t.Fatalf("RunDiscreteEvent(second) error = %v", err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("branching graph runs differ:\nfirst=%#v\nsecond=%#v", first, second)
	}
	nodes := make(map[string]bool)
	for _, entry := range first.Trace {
		nodes[entry.NodeID] = true
	}
	for _, nodeID := range []string{"arrival", "queue-a", "queue-b", "pool-a", "pool-b", "pool-c", "service-a", "service-b", "service-c"} {
		if !nodes[nodeID] {
			t.Fatalf("trace nodes = %v, missing %q", nodes, nodeID)
		}
	}
}

func TestRunDiscreteGraphQueuePriorityAndAbandonment(t *testing.T) {
	t.Parallel()

	m := model.Model{
		FormatVersion: model.FormatVersion1,
		ID:            "priority-abandonment",
		Name:          "Priority Abandonment",
		Nodes: []model.Node{
			{ID: "arrival", ComponentType: "arrivalSource", ComponentVersion: "1", Config: []byte(`{"count":3,"interval":0,"priority":2}`)},
			{ID: "queue", ComponentType: "queue", ComponentVersion: "1", Config: []byte(`{"capacity":10,"priority":2,"patience":2}`)},
			{ID: "pool", ComponentType: "resourcePool", ComponentVersion: "1", Config: []byte(`{"capacity":1}`)},
			{ID: "service", ComponentType: "service", ComponentVersion: "1", Config: []byte(`{"duration":10}`)},
		},
		Connections: []model.Connection{
			{ID: "arrival-to-queue", Source: model.Endpoint{NodeID: "arrival", Port: "entity"}, Target: model.Endpoint{NodeID: "queue", Port: "entity"}},
			{ID: "queue-to-pool", Source: model.Endpoint{NodeID: "queue", Port: "entity"}, Target: model.Endpoint{NodeID: "pool", Port: "acquire"}},
			{ID: "pool-to-service", Source: model.Endpoint{NodeID: "pool", Port: "acquired"}, Target: model.Endpoint{NodeID: "service", Port: "entity"}},
			{ID: "service-to-pool", Source: model.Endpoint{NodeID: "service", Port: "completed"}, Target: model.Endpoint{NodeID: "pool", Port: "release"}},
		},
		Experiment: model.Experiment{Seed: "42", Replications: 1, Outputs: []string{}, TimeUnit: "minutes"},
	}

	result, err := RunDiscreteEvent(context.Background(), &m, 1000, 100, 100)
	if err != nil {
		t.Fatalf("RunDiscreteEvent() error = %v", err)
	}
	if result.Abandoned != 2 {
		t.Fatalf("abandoned = %d, want 2", result.Abandoned)
	}

	abandoned := make([]uint64, 0)
	serviceStarts := make([]uint64, 0)
	for _, entry := range result.Trace {
		switch entry.Event {
		case "abandoned":
			abandoned = append(abandoned, entry.EntityID)
		case "serviceStart":
			serviceStarts = append(serviceStarts, entry.EntityID)
		}
	}
	if len(abandoned) != 2 {
		t.Fatalf("abandoned entity IDs = %v, want 2 abandoned waiting entities", abandoned)
	}
	if len(serviceStarts) != 1 {
		t.Fatalf("service start entity IDs = %v, want exactly one service start", serviceStarts)
	}
	for _, abandonedID := range abandoned {
		if abandonedID == serviceStarts[0] {
			t.Fatalf("served entity %d was also abandoned", abandonedID)
		}
	}
}

func TestDiscreteQueueConfigRejectsInvalidPriorityAndPatience(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		config    string
		wantError string
	}{
		{name: "negative priority", config: `{"capacity":10,"priority":-1000001}`, wantError: "priority"},
		{name: "negative patience", config: `{"capacity":10,"patience":-1}`, wantError: "patience"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := checkoutModel()
			m.Nodes[1].Config = []byte(tt.config)
			_, err := RunDiscreteEvent(context.Background(), &m, 1000, 100, 100)
			if err == nil {
				t.Fatalf("RunDiscreteEvent() error = nil, want containing %q", tt.wantError)
			}
			if !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("RunDiscreteEvent() error = %q, want containing %q", err, tt.wantError)
			}
		})
	}
}

func TestDiscreteObservationHorizonProducesKnownAvailability(t *testing.T) {
	t.Parallel()

	horizon := int64(200)
	m := model.Model{
		FormatVersion: model.FormatVersion1,
		ID:            "component-reliability",
		Name:          "Component Reliability",
		Nodes: []model.Node{
			{ID: "failures", ComponentType: "arrivalSource", ComponentVersion: "1", Config: []byte(`{"count":3,"interval":50}`)},
			{ID: "repairQueue", ComponentType: "queue", ComponentVersion: "1", Config: []byte(`{"capacity":10}`)},
			{ID: "repairCrew", ComponentType: "resourcePool", ComponentVersion: "1", Config: []byte(`{"capacity":1}`)},
			{ID: "repair", ComponentType: "service", ComponentVersion: "1", Config: []byte(`{"duration":10}`)},
		},
		Connections: []model.Connection{},
		Experiment: model.Experiment{
			Seed: "42", Replications: 1, Outputs: []string{},
			TimeUnit: "hours", ObservationHorizon: &horizon,
		},
	}

	first, err := RunDiscreteEvent(context.Background(), &m, 1000, 1000, 100)
	if err != nil {
		t.Fatalf("RunDiscreteEvent(first) error = %v", err)
	}
	second, err := RunDiscreteEvent(context.Background(), &m, 1000, 1000, 100)
	if err != nil {
		t.Fatalf("RunDiscreteEvent(second) error = %v", err)
	}
	if first.ObservationHorizon != 200 {
		t.Fatalf("observation horizon = %d, want 200", first.ObservationHorizon)
	}
	if first.Replications[0].Downtime != 30 {
		t.Fatalf("downtime = %d, want 30", first.Replications[0].Downtime)
	}
	if first.Replications[0].Uptime != 170 {
		t.Fatalf("uptime = %d, want 170", first.Replications[0].Uptime)
	}
	if math.Abs(first.Replications[0].Availability-0.85) > 1e-12 {
		t.Fatalf("availability = %v, want 0.85", first.Replications[0].Availability)
	}
	if first.Availability.Count != 1 || math.Abs(first.Availability.Mean-0.85) > 1e-12 {
		t.Fatalf("availability summary = %#v", first.Availability)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("identical reliability runs differ:\nfirst=%#v\nsecond=%#v", first, second)
	}
}

func TestDiscreteMaintenanceDistinguishesOverlapAndFailureDowntime(t *testing.T) {
	t.Parallel()

	horizon := int64(200)
	m := model.Model{
		FormatVersion: model.FormatVersion1,
		ID:            "maintenance-reliability",
		Name:          "Maintenance Reliability",
		Nodes: []model.Node{
			{ID: "failures", ComponentType: "arrivalSource", ComponentVersion: "1", Config: []byte(`{"count":3,"interval":50}`)},
			{ID: "repairQueue", ComponentType: "queue", ComponentVersion: "1", Config: []byte(`{"capacity":10}`)},
			{ID: "repairCrew", ComponentType: "resourcePool", ComponentVersion: "1", Config: []byte(`{"capacity":1}`)},
			{ID: "repair", ComponentType: "service", ComponentVersion: "1", Config: []byte(`{"duration":10}`)},
		},
		Connections: []model.Connection{},
		Experiment: model.Experiment{
			Seed: "42", Replications: 1, Outputs: []string{},
			TimeUnit: "hours", ObservationHorizon: &horizon,
			MaintenanceSchedule: []model.MaintenanceWindow{
				{Start: 25, Duration: 10},
				{Start: 55, Duration: 10},
			},
		},
	}

	first, err := RunDiscreteEvent(context.Background(), &m, 1000, 1000, 100)
	if err != nil {
		t.Fatalf("RunDiscreteEvent(first) error = %v", err)
	}
	replication := first.Replications[0]
	if replication.FailureDowntime != 30 {
		t.Fatalf("failure downtime = %d, want 30", replication.FailureDowntime)
	}
	if replication.MaintenanceDowntime != 20 {
		t.Fatalf("maintenance downtime = %d, want 20", replication.MaintenanceDowntime)
	}
	if replication.CombinedDowntime != 45 {
		t.Fatalf("combined downtime = %d, want 45", replication.CombinedDowntime)
	}
	if replication.Uptime != 155 {
		t.Fatalf("uptime = %d, want 155", replication.Uptime)
	}
	if math.Abs(replication.Availability-0.775) > 1e-12 {
		t.Fatalf("availability = %v, want 0.775", replication.Availability)
	}

	m.Connections = []model.Connection{
		{ID: "failure-to-repair-queue", Source: model.Endpoint{NodeID: "failures", Port: "entity"}, Target: model.Endpoint{NodeID: "repairQueue", Port: "entity"}},
		{ID: "repair-queue-to-crew", Source: model.Endpoint{NodeID: "repairQueue", Port: "entity"}, Target: model.Endpoint{NodeID: "repairCrew", Port: "acquire"}},
		{ID: "crew-to-repair", Source: model.Endpoint{NodeID: "repairCrew", Port: "acquired"}, Target: model.Endpoint{NodeID: "repair", Port: "entity"}},
		{ID: "repair-to-crew-release", Source: model.Endpoint{NodeID: "repair", Port: "completed"}, Target: model.Endpoint{NodeID: "repairCrew", Port: "release"}},
	}
	graph, err := RunDiscreteEvent(context.Background(), &m, 1000, 1000, 100)
	if err != nil {
		t.Fatalf("RunDiscreteEvent(graph) error = %v", err)
	}
	graphReplication := graph.Replications[0]
	if graphReplication.FailureDowntime != 30 ||
		graphReplication.MaintenanceDowntime != 20 ||
		graphReplication.CombinedDowntime != 45 ||
		graphReplication.Uptime != 155 {
		t.Fatalf("graph maintenance metrics = failure=%d maintenance=%d combined=%d uptime=%d",
			graphReplication.FailureDowntime,
			graphReplication.MaintenanceDowntime,
			graphReplication.CombinedDowntime,
			graphReplication.Uptime)
	}
}
