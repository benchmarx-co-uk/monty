package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/benchmarx-co-uk/monty/internal/stats"
)

func TestSweepFixtureProducesRepeatableComparableScenarios(t *testing.T) {
	t.Parallel()

	modelPath := filepath.Join(t.TempDir(), "sweep.json")
	modelJSON := []byte(`{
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
			"replications":20,
			"outputs":["measure/value"],
			"sweep":{"parameters":[
				{"name":"price","nodeId":"price","path":"#/value","values":[10,20]}
			]}
		}
	}`)
	if err := os.WriteFile(modelPath, modelJSON, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	first, err := loadAndRunSweep(modelPath)
	if err != nil {
		t.Fatalf("loadAndRunSweep(first) error = %v", err)
	}
	second, err := loadAndRunSweep(modelPath)
	if err != nil {
		t.Fatalf("loadAndRunSweep(second) error = %v", err)
	}
	if len(first.Scenarios) != 2 {
		t.Fatalf("scenarios = %d, want 2", len(first.Scenarios))
	}
	if first.Scenarios[0].Seed == first.Scenarios[1].Seed {
		t.Fatalf("scenario seeds are equal: %q", first.Scenarios[0].Seed)
	}
	if got := first.Scenarios[0].Result.Summaries["measure/value"].Mean; got != 10 {
		t.Fatalf("first scenario mean = %v, want 10", got)
	}
	if got := first.Scenarios[1].Result.Summaries["measure/value"].Mean; got != 20 {
		t.Fatalf("second scenario mean = %v, want 20", got)
	}

	firstJSON, err := json.Marshal(first)
	if err != nil {
		t.Fatalf("Marshal(first) error = %v", err)
	}
	secondJSON, err := json.Marshal(second)
	if err != nil {
		t.Fatalf("Marshal(second) error = %v", err)
	}
	if string(firstJSON) != string(secondJSON) {
		t.Fatal("repeat sweep fixture runs produced different JSON")
	}
}

func TestShopFixtureGoldenSeed(t *testing.T) {
	t.Parallel()

	fixture := filepath.Join("..", "..", "examples", "shop-revenue.json")
	first, err := loadAndRun(fixture)
	if err != nil {
		t.Fatalf("loadAndRun() error = %v", err)
	}
	second, err := loadAndRun(fixture)
	if err != nil {
		t.Fatalf("second loadAndRun() error = %v", err)
	}

	if first.Count != 1000 {
		t.Fatalf("Count = %d, want 1000", first.Count)
	}
	revenue, exists := first.Summaries["measurement/value"]
	if !exists {
		t.Fatalf("Summaries = %v, want measurement/value", first.Summaries)
	}
	if revenue.Count != 1000 {
		t.Fatalf("revenue.Count = %d, want 1000", revenue.Count)
	}
	assertGoldenFloat(t, "mean", revenue.Mean, 2494.1079639297864)
	assertGoldenFloat(t, "variance", revenue.Variance, 139179.0402468645)
	assertGoldenFloat(t, "min", revenue.Min, 1114.2423616397798)
	assertGoldenFloat(t, "max", revenue.Max, 3745.0192203470097)

	histogram, exists := first.Histograms["measurement/value"]
	if !exists {
		t.Fatalf("Histograms = %v, want measurement/value", first.Histograms)
	}
	if histogram.Count != 1000 {
		t.Fatalf("histogram.Count = %d, want 1000", histogram.Count)
	}
	if len(histogram.Bins) != 20 {
		t.Fatalf("len(histogram.Bins) = %d, want 20", len(histogram.Bins))
	}

	firstJSON, err := json.Marshal(first)
	if err != nil {
		t.Fatalf("Marshal(first) error = %v", err)
	}
	secondJSON, err := json.Marshal(second)
	if err != nil {
		t.Fatalf("Marshal(second) error = %v", err)
	}
	if string(firstJSON) != string(secondJSON) {
		t.Fatalf("same fixture and seed differ:\nfirst: %s\nsecond: %s", firstJSON, secondJSON)
	}
}

func TestCheckoutFixtureIsReproducible(t *testing.T) {
	t.Parallel()

	fixture := filepath.Join("..", "..", "examples", "checkout-queue.json")
	first, err := loadAndRunDiscrete(fixture)
	if err != nil {
		t.Fatalf("loadAndRunDiscrete() error = %v", err)
	}
	second, err := loadAndRunDiscrete(fixture)
	if err != nil {
		t.Fatalf("second loadAndRunDiscrete() error = %v", err)
	}
	if first.Count != 400 {
		t.Fatalf("Count = %d, want 400", first.Count)
	}
	if first.Summary.Min != 0 || first.Summary.Max != 9 {
		t.Fatalf("wait range = %v/%v, want 0/9", first.Summary.Min, first.Summary.Max)
	}
	firstJSON, err := json.Marshal(first)
	if err != nil {
		t.Fatalf("Marshal(first) error = %v", err)
	}
	secondJSON, err := json.Marshal(second)
	if err != nil {
		t.Fatalf("Marshal(second) error = %v", err)
	}
	if string(firstJSON) != string(secondJSON) {
		t.Fatalf("same checkout fixture and seed differ:\nfirst: %s\nsecond: %s", firstJSON, secondJSON)
	}
}

func TestStaffingCapacityScenariosAreReproducibleAndComparable(t *testing.T) {
	t.Parallel()

	fixture := filepath.Join("..", "..", "examples", "staffing-capacity.json")

	tests := []struct {
		name     string
		capacity int
	}{
		{name: "one-server", capacity: 1},
		{name: "two-servers", capacity: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			data, err := os.ReadFile(fixture)
			if err != nil {
				t.Fatalf("ReadFile() error = %v", err)
			}
			var m map[string]any
			if err := json.Unmarshal(data, &m); err != nil {
				t.Fatalf("Unmarshal() error = %v", err)
			}
			nodes := m["nodes"].([]any)
			for _, rawNode := range nodes {
				node := rawNode.(map[string]any)
				if node["componentType"] == "resourcePool" {
					node["config"].(map[string]any)["capacity"] = tt.capacity
				}
			}
			scenarioJSON, err := json.Marshal(m)
			if err != nil {
				t.Fatalf("Marshal() error = %v", err)
			}
			scenarioPath := filepath.Join(t.TempDir(), tt.name+".json")
			if err := os.WriteFile(scenarioPath, scenarioJSON, 0o600); err != nil {
				t.Fatalf("WriteFile() error = %v", err)
			}

			first, err := loadAndRunDiscrete(scenarioPath)
			if err != nil {
				t.Fatalf("loadAndRunDiscrete(first) error = %v", err)
			}
			second, err := loadAndRunDiscrete(scenarioPath)
			if err != nil {
				t.Fatalf("loadAndRunDiscrete(second) error = %v", err)
			}
			summaries := []struct {
				name    string
				summary stats.Summary
			}{
				{name: "throughput", summary: first.Throughput},
				{name: "utilisation", summary: first.ResourceUtilisation},
				{name: "replication wait", summary: first.ReplicationWaitSummary},
			}
			for _, item := range summaries {
				if item.summary.MeanConfidenceInterval95 == nil {
					t.Fatalf("%s summary is missing a 95%% mean confidence interval", item.name)
				}
				if item.summary.MeanConfidenceInterval95.Assumptions != "independent-replications" {
					t.Fatalf("%s assumptions = %q, want independent-replications", item.name, item.summary.MeanConfidenceInterval95.Assumptions)
				}
			}
			if len(first.Replications) == 0 {
				t.Fatal("replication results are empty")
			}
			for _, replication := range first.Replications {
				if replication.ResourceCapacity != uint64(tt.capacity) {
					t.Fatalf("resource capacity = %d, want %d", replication.ResourceCapacity, tt.capacity)
				}
				if replication.Throughput < 0 {
					t.Fatalf("throughput = %v, want non-negative", replication.Throughput)
				}
				if replication.ResourceUtilisation < 0 || replication.ResourceUtilisation > 1 {
					t.Fatalf("utilisation = %v, want between 0 and 1", replication.ResourceUtilisation)
				}
			}
			firstJSON, err := json.Marshal(first)
			if err != nil {
				t.Fatalf("Marshal(first) error = %v", err)
			}
			secondJSON, err := json.Marshal(second)
			if err != nil {
				t.Fatalf("Marshal(second) error = %v", err)
			}
			if string(firstJSON) != string(secondJSON) {
				t.Fatalf("scenario %q is not reproducible", tt.name)
			}
		})
	}
}

func TestSupplyChainFixtureIsReproducibleWithLeadTimes(t *testing.T) {
	t.Parallel()

	fixture := filepath.Join("..", "..", "examples", "supply-chain-delays.json")
	first, err := loadAndRunDiscrete(fixture)
	if err != nil {
		t.Fatalf("loadAndRunDiscrete(first) error = %v", err)
	}
	second, err := loadAndRunDiscrete(fixture)
	if err != nil {
		t.Fatalf("loadAndRunDiscrete(second) error = %v", err)
	}
	if first.Deadline != 45 {
		t.Fatalf("Deadline = %d, want 45", first.Deadline)
	}
	if len(first.LeadTimes) == 0 {
		t.Fatal("LeadTimes is empty")
	}
	if first.LeadTimeSummary.Count != uint64(len(first.LeadTimes)) {
		t.Fatalf("lead-time count = %d, want %d", first.LeadTimeSummary.Count, len(first.LeadTimes))
	}
	if first.DeadlineMisses > uint64(len(first.LeadTimes)) {
		t.Fatalf("deadline misses = %d exceeds lead times = %d", first.DeadlineMisses, len(first.LeadTimes))
	}
	if first.DeadlineMissProbability < 0 || first.DeadlineMissProbability > 1 {
		t.Fatalf("deadline miss probability = %v, want a probability", first.DeadlineMissProbability)
	}
	firstJSON, err := json.Marshal(first)
	if err != nil {
		t.Fatalf("Marshal(first) error = %v", err)
	}
	secondJSON, err := json.Marshal(second)
	if err != nil {
		t.Fatalf("Marshal(second) error = %v", err)
	}
	if string(firstJSON) != string(secondJSON) {
		t.Fatal("same supply-chain fixture and seed differ")
	}
}

func TestProjectCompletionFixtureIsRepeatableAndDeadlineAware(t *testing.T) {
	t.Parallel()

	fixture := filepath.Join("..", "..", "examples", "project-completion-risk.json")
	first, err := loadAndRun(fixture)
	if err != nil {
		t.Fatalf("loadAndRun(first) error = %v", err)
	}
	second, err := loadAndRun(fixture)
	if err != nil {
		t.Fatalf("loadAndRun(second) error = %v", err)
	}

	completion, exists := first.Summaries["measure/value"]
	if !exists {
		t.Fatalf("Summaries = %v, want measure/value", first.Summaries)
	}
	if completion.Count != 100 {
		t.Fatalf("completion count = %d, want 100", completion.Count)
	}
	if completion.Min < 9 || completion.Max > 17 {
		t.Fatalf("completion range = %v/%v, want within [9,17]", completion.Min, completion.Max)
	}
	if len(completion.Thresholds) != 1 {
		t.Fatalf("completion thresholds = %#v, want one deadline threshold", completion.Thresholds)
	}
	if completion.Thresholds[0].Comparison != "greater-than" ||
		completion.Thresholds[0].Value != 12 ||
		completion.Thresholds[0].Count > completion.Count ||
		completion.Thresholds[0].Probability < 0 ||
		completion.Thresholds[0].Probability > 1 {
		t.Fatalf("completion deadline threshold = %#v", completion.Thresholds[0])
	}

	firstJSON, err := json.Marshal(first)
	if err != nil {
		t.Fatalf("Marshal(first) error = %v", err)
	}
	secondJSON, err := json.Marshal(second)
	if err != nil {
		t.Fatalf("Marshal(second) error = %v", err)
	}
	if string(firstJSON) != string(secondJSON) {
		t.Fatal("same project-completion fixture and seed differ")
	}
}

func TestStatisticalPowerFixtureIsRepeatableAndReportsUncertainty(t *testing.T) {
	t.Parallel()

	fixture := filepath.Join("..", "..", "examples", "statistical-power.json")
	first, err := loadAndRun(fixture)
	if err != nil {
		t.Fatalf("loadAndRun(first) error = %v", err)
	}
	second, err := loadAndRun(fixture)
	if err != nil {
		t.Fatalf("loadAndRun(second) error = %v", err)
	}

	summary, exists := first.Summaries["measure/value"]
	if !exists {
		t.Fatalf("Summaries = %v, want measure/value", first.Summaries)
	}
	if summary.Count != 1000 {
		t.Fatalf("power count = %d, want 1000", summary.Count)
	}
	if summary.Mean < 0.2 || summary.Mean > 0.8 {
		t.Fatalf("power mean = %v, want a documented 100-sample two-sided reference range", summary.Mean)
	}
	if len(summary.Thresholds) != 1 {
		t.Fatalf("thresholds = %#v, want one power threshold", summary.Thresholds)
	}
	threshold := summary.Thresholds[0]
	if threshold.Count < 200 || threshold.Count > 800 {
		t.Fatalf("rejection count = %d, want reference range 200-800", threshold.Count)
	}
	if threshold.Probability < 0.2 || threshold.Probability > 0.8 || threshold.ConfidenceInterval95 == nil {
		t.Fatalf("power threshold uncertainty = %#v", threshold)
	}

	firstJSON, err := json.Marshal(first)
	if err != nil {
		t.Fatalf("Marshal(first) error = %v", err)
	}
	secondJSON, err := json.Marshal(second)
	if err != nil {
		t.Fatalf("Marshal(second) error = %v", err)
	}
	if string(firstJSON) != string(secondJSON) {
		t.Fatal("same statistical-power fixture and seed differ")
	}
}

func TestHypothesisTestBehaviorFixtureShowsNullAndAlternativeOutcomes(t *testing.T) {
	t.Parallel()

	fixture := filepath.Join("..", "..", "examples", "hypothesis-test-behavior.json")
	first, err := loadAndRunSweep(fixture)
	if err != nil {
		t.Fatalf("loadAndRunSweep(first) error = %v", err)
	}
	second, err := loadAndRunSweep(fixture)
	if err != nil {
		t.Fatalf("loadAndRunSweep(second) error = %v", err)
	}

	if len(first.Scenarios) != 3 {
		t.Fatalf("scenarios = %d, want 3 null/alternative scenarios", len(first.Scenarios))
	}
	if first.Pairing == nil || first.Pairing.Mode != "common-random-numbers" {
		t.Fatalf("pairing = %#v, want common-random-numbers", first.Pairing)
	}

	for i, scenario := range first.Scenarios {
		summary, exists := scenario.Result.Summaries["measure/value"]
		if !exists {
			t.Fatalf("scenario %d summaries = %v, want measure/value", i, scenario.Result.Summaries)
		}
		if summary.Count != 2000 {
			t.Fatalf("scenario %d count = %d, want 2000", i, summary.Count)
		}
		if summary.Mean < 0 || summary.Mean > 1 {
			t.Fatalf("scenario %d rejection mean = %v, want a probability", i, summary.Mean)
		}
		if len(summary.Thresholds) != 1 {
			t.Fatalf("scenario %d thresholds = %#v, want one rejection threshold", i, summary.Thresholds)
		}
	}

	nullMean := first.Scenarios[0].Result.Summaries["measure/value"].Mean
	moderateMean := first.Scenarios[1].Result.Summaries["measure/value"].Mean
	strongMean := first.Scenarios[2].Result.Summaries["measure/value"].Mean
	if nullMean < 0.03 || nullMean > 0.07 {
		t.Fatalf("null rejection rate = %v, want approximately 0.05", nullMean)
	}
	if moderateMean < 0.2 || moderateMean > 0.8 {
		t.Fatalf("moderate-alternative rejection rate = %v, want a documented reference range", moderateMean)
	}
	if strongMean < 0.95 {
		t.Fatalf("strong-alternative rejection rate = %v, want at least 0.95", strongMean)
	}

	firstJSON, err := json.Marshal(first)
	if err != nil {
		t.Fatalf("Marshal(first) error = %v", err)
	}
	secondJSON, err := json.Marshal(second)
	if err != nil {
		t.Fatalf("Marshal(second) error = %v", err)
	}
	if string(firstJSON) != string(secondJSON) {
		t.Fatal("same hypothesis-test fixture and seed differ")
	}
}

func TestSamplingDistributionFixtureIsRepeatableAndIdentifiesTheMean(t *testing.T) {
	t.Parallel()

	fixture := filepath.Join("..", "..", "examples", "sampling-distribution.json")
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	experiment, ok := document["experiment"].(map[string]any)
	if !ok {
		t.Fatal("experiment is missing")
	}
	if experiment["replications"] != float64(1000) {
		t.Fatalf("replications = %v, want 1000", experiment["replications"])
	}

	nodes, ok := document["nodes"].([]any)
	if !ok {
		t.Fatal("nodes are missing")
	}
	var populationTrials float64
	var populationProbability float64
	var scale float64
	for _, rawNode := range nodes {
		node := rawNode.(map[string]any)
		config := node["config"].(map[string]any)
		switch node["componentType"] {
		case "binomial":
			populationTrials = config["trials"].(float64)
			populationProbability = config["probability"].(float64)
		case "constant":
			scale = config["value"].(float64)
		}
	}
	if populationTrials != 30 || populationProbability != 0.5 {
		t.Fatalf("population = Bernoulli trials %v at probability %v, want 30 at 0.5", populationTrials, populationProbability)
	}
	if math.Abs(scale-(1.0/30.0)) > 1e-12 {
		t.Fatalf("sample mean scale = %v, want %v", scale, 1.0/30.0)
	}

	first, err := loadAndRun(fixture)
	if err != nil {
		t.Fatalf("loadAndRun(first) error = %v", err)
	}
	second, err := loadAndRun(fixture)
	if err != nil {
		t.Fatalf("loadAndRun(second) error = %v", err)
	}

	summary, exists := first.Summaries["measure/value"]
	if !exists {
		t.Fatalf("Summaries = %v, want measure/value", first.Summaries)
	}
	if summary.Count != 1000 {
		t.Fatalf("sample-mean count = %d, want 1000", summary.Count)
	}
	assertGoldenFloat(t, "sample-mean mean", summary.Mean, 0.4962000000000008)
	assertGoldenFloat(t, "sample-mean variance", summary.Variance, 0.007910004444444441)
	if summary.Min < 0 || summary.Max > 1 {
		t.Fatalf("sample-proportion range = %v/%v, want [0,1]", summary.Min, summary.Max)
	}

	firstJSON, err := json.Marshal(first)
	if err != nil {
		t.Fatalf("Marshal(first) error = %v", err)
	}
	secondJSON, err := json.Marshal(second)
	if err != nil {
		t.Fatalf("Marshal(second) error = %v", err)
	}
	if string(firstJSON) != string(secondJSON) {
		t.Fatal("same sampling-distribution fixture and seed differ")
	}
}

func TestProjectCompletionKnownDeadlineFixture(t *testing.T) {
	t.Parallel()

	modelPath := filepath.Join(t.TempDir(), "project-completion-known.json")
	modelJSON := []byte(`{
		"formatVersion":"1",
		"id":"project-completion-known",
		"name":"Known Project Completion",
		"nodes":[
			{"id":"taskA","componentType":"triangular","componentVersion":"1","config":{"minimum":4,"mode":4,"maximum":4}},
			{"id":"taskB","componentType":"triangular","componentVersion":"1","config":{"minimum":3,"mode":3,"maximum":3}},
			{"id":"taskC","componentType":"triangular","componentVersion":"1","config":{"minimum":5,"mode":5,"maximum":5}},
			{"id":"tasksAB","componentType":"add","componentVersion":"1","config":{}},
			{"id":"completion","componentType":"add","componentVersion":"1","config":{}},
			{"id":"measure","componentType":"measure","componentVersion":"1","config":{}}
		],
		"connections":[
			{"id":"a-to-ab","source":{"nodeId":"taskA","port":"value"},"target":{"nodeId":"tasksAB","port":"left"}},
			{"id":"b-to-ab","source":{"nodeId":"taskB","port":"value"},"target":{"nodeId":"tasksAB","port":"right"}},
			{"id":"ab-to-completion","source":{"nodeId":"tasksAB","port":"value"},"target":{"nodeId":"completion","port":"left"}},
			{"id":"c-to-completion","source":{"nodeId":"taskC","port":"value"},"target":{"nodeId":"completion","port":"right"}},
			{"id":"completion-to-measure","source":{"nodeId":"completion","port":"value"},"target":{"nodeId":"measure","port":"value"}}
		],
		"experiment":{
			"seed":"42",
			"replications":4,
			"outputs":["measure/value"],
			"timeUnit":"days",
			"thresholds":[
				{"output":"measure/value","value":12,"comparison":"greater-than"},
				{"output":"measure/value","value":12,"comparison":"greater-than-or-equal"}
			]
		}
	}`)
	if err := os.WriteFile(modelPath, modelJSON, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	result, err := loadAndRun(modelPath)
	if err != nil {
		t.Fatalf("loadAndRun() error = %v", err)
	}
	summary, exists := result.Summaries["measure/value"]
	if !exists {
		t.Fatalf("Summaries = %v, want measure/value", result.Summaries)
	}
	if summary.Min != 12 || summary.Max != 12 || summary.Mean != 12 {
		t.Fatalf("known completion summary = %#v, want 12 on every replication", summary)
	}
	if len(summary.Thresholds) != 2 ||
		summary.Thresholds[0].Count != 0 ||
		summary.Thresholds[1].Count != 4 {
		t.Fatalf("known deadline thresholds = %#v, want strict 0 and inclusive 4", summary.Thresholds)
	}
}

func TestComponentReliabilityFixtureIsRepeatableAndAvailable(t *testing.T) {
	t.Parallel()

	fixture := filepath.Join("..", "..", "examples", "component-reliability.json")
	first, err := loadAndRunDiscrete(fixture)
	if err != nil {
		t.Fatalf("loadAndRunDiscrete(first) error = %v", err)
	}
	second, err := loadAndRunDiscrete(fixture)
	if err != nil {
		t.Fatalf("loadAndRunDiscrete(second) error = %v", err)
	}
	if first.ObservationHorizon != 200 {
		t.Fatalf("observation horizon = %d, want 200", first.ObservationHorizon)
	}
	if len(first.Replications) != 4 {
		t.Fatalf("replications = %d, want 4", len(first.Replications))
	}
	for _, replication := range first.Replications {
		if replication.Downtime != 45 {
			t.Fatalf("downtime = %d, want 45", replication.Downtime)
		}
		if replication.FailureDowntime != 40 {
			t.Fatalf("failure downtime = %d, want 40", replication.FailureDowntime)
		}
		if replication.MaintenanceDowntime != 10 {
			t.Fatalf("maintenance downtime = %d, want 10", replication.MaintenanceDowntime)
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
	}
	firstJSON, err := json.Marshal(first)
	if err != nil {
		t.Fatalf("Marshal(first) error = %v", err)
	}
	secondJSON, err := json.Marshal(second)
	if err != nil {
		t.Fatalf("Marshal(second) error = %v", err)
	}
	if string(firstJSON) != string(secondJSON) {
		t.Fatal("same component-reliability fixture and seed differ")
	}
}

func assertGoldenFloat(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-12 {
		t.Fatalf("%s = %.17g, want %.17g", name, got, want)
	}
}
