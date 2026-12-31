package stats

import (
	"math"
	"strings"
	"testing"
)

func TestAccumulatorProducesSummaryAndHistogram(t *testing.T) {
	t.Parallel()

	accumulator, err := NewAccumulator(100)
	if err != nil {
		t.Fatalf("NewAccumulator() error = %v", err)
	}
	for _, value := range []float64{1, 2, 3} {
		if err := accumulator.Observe(value); err != nil {
			t.Fatalf("Observe(%v) error = %v", value, err)
		}
	}

	summary := accumulator.Summary()
	if summary.Count != 3 {
		t.Fatalf("Count = %d, want 3", summary.Count)
	}
	if summary.Mean != 2 {
		t.Fatalf("Mean = %v, want 2", summary.Mean)
	}
	if math.Abs(summary.Variance-(2.0/3.0)) > 1e-12 {
		t.Fatalf("Variance = %v, want 0.6666666666666666", summary.Variance)
	}

	histogram := accumulator.Histogram(3)
	if histogram.Count != 3 {
		t.Fatalf("Histogram.Count = %d, want 3", histogram.Count)
	}
	if len(histogram.Bins) != 3 {
		t.Fatalf("Histogram bins = %d, want 3", len(histogram.Bins))
	}
}

func TestAccumulatorRejectsNonFiniteAndCapsSamples(t *testing.T) {
	t.Parallel()

	accumulator, err := NewAccumulator(2)
	if err != nil {
		t.Fatalf("NewAccumulator() error = %v", err)
	}
	if err := accumulator.Observe(1); err != nil {
		t.Fatal(err)
	}
	if err := accumulator.Observe(2); err != nil {
		t.Fatal(err)
	}
	if err := accumulator.Observe(math.Inf(1)); err == nil {
		t.Fatal("Observe(+Inf) error = nil")
	}
	if err := accumulator.Observe(3); err != nil {
		t.Fatal(err)
	}
	if got := len(accumulator.Samples()); got != 2 {
		t.Fatalf("retained samples = %d, want 2", got)
	}
}

func TestEmpiricalValueAtRiskUsesHandCalculatedLossQuantile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		samples    []float64
		confidence float64
		want       float64
	}{
		{name: "95 percent uses upper tail loss", samples: []float64{0, 10, 20, 30}, confidence: 95, want: 28.5},
		{name: "100 percent uses maximum loss", samples: []float64{0, 10, 20, 30}, confidence: 100, want: 30},
		{name: "50 percent uses median loss", samples: []float64{10, 20, 30, 40}, confidence: 50, want: 25},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := EmpiricalValueAtRisk(tt.samples, tt.confidence)
			if err != nil {
				t.Fatalf("EmpiricalValueAtRisk() error = %v", err)
			}
			if math.Abs(got.Value-tt.want) > 1e-12 {
				t.Fatalf("VaR = %v, want %v", got.Value, tt.want)
			}
			if got.Confidence != tt.confidence || got.QuantileMethod != "linear-interpolation" {
				t.Fatalf("VaR metadata = %#v", got)
			}
		})
	}
}

func TestEmpiricalValueAtRiskRejectsInvalidConfidence(t *testing.T) {
	t.Parallel()

	for _, confidence := range []float64{-1, 0, 101, math.NaN(), math.Inf(1)} {
		if _, err := EmpiricalValueAtRisk([]float64{10, 20}, confidence); err == nil {
			t.Fatalf("EmpiricalValueAtRisk(confidence=%v) expected error", confidence)
		}
	}
}

func TestEmpiricalExpectedShortfallUsesTailBoundary(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		samples    []float64
		confidence float64
		wantValue  float64
		wantCount  uint64
	}{
		{name: "interpolated VaR tail", samples: []float64{0, 10, 20, 30}, confidence: 95, wantValue: 30, wantCount: 1},
		{name: "ties include every sample at boundary", samples: []float64{10, 10, 10, 10}, confidence: 95, wantValue: 10, wantCount: 4},
		{name: "50 percent median boundary", samples: []float64{10, 20, 30, 40}, confidence: 50, wantValue: 35, wantCount: 2},
		{name: "single retained sample", samples: []float64{7}, confidence: 95, wantValue: 7, wantCount: 1},
		{name: "100 percent includes maximum tail", samples: []float64{0, 10, 20, 30}, confidence: 100, wantValue: 30, wantCount: 1},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := EmpiricalExpectedShortfall(tt.samples, tt.confidence)
			if err != nil {
				t.Fatalf("EmpiricalExpectedShortfall() error = %v", err)
			}
			if math.Abs(got.Value-tt.wantValue) > 1e-12 {
				t.Fatalf("expected shortfall = %v, want %v", got.Value, tt.wantValue)
			}
			if got.TailSampleCount != tt.wantCount {
				t.Fatalf("tail sample count = %d, want %d", got.TailSampleCount, tt.wantCount)
			}
			if got.Confidence != tt.confidence ||
				got.QuantileMethod != "linear-interpolation" ||
				got.TailBoundaryMethod != "losses-greater-than-or-equal-to-interpolated-var" ||
				got.ObservedSampleCount != uint64(len(tt.samples)) ||
				got.RetainedSampleCount != uint64(len(tt.samples)) {
				t.Fatalf("expected shortfall metadata = %#v", got)
			}
		})
	}
}

func TestEmpiricalExpectedShortfallRejectsInvalidInput(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name       string
		samples    []float64
		confidence float64
	}{
		{name: "empty", samples: nil, confidence: 95},
		{name: "zero confidence", samples: []float64{10}, confidence: 0},
		{name: "above 100 confidence", samples: []float64{10}, confidence: 100.1},
		{name: "non-finite confidence", samples: []float64{10}, confidence: math.Inf(1)},
		{name: "non-finite loss", samples: []float64{10, math.NaN()}, confidence: 95},
	} {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := EmpiricalExpectedShortfall(tt.samples, tt.confidence); err == nil {
				t.Fatalf("EmpiricalExpectedShortfall(%v, %v) expected error", tt.samples, tt.confidence)
			}
		})
	}
}

func TestAccumulatorReportsCustomPercentilesAndRetention(t *testing.T) {
	t.Parallel()

	accumulator, err := NewAccumulatorWithPercentiles(2, []float64{0, 50, 100})
	if err != nil {
		t.Fatalf("NewAccumulatorWithPercentiles() error = %v", err)
	}
	for _, value := range []float64{1, 2, 3} {
		if err := accumulator.Observe(value); err != nil {
			t.Fatalf("Observe(%v) error = %v", value, err)
		}
	}

	summary := accumulator.Summary()
	if summary.Count != 3 {
		t.Fatalf("observed count = %d, want 3", summary.Count)
	}
	if summary.Retained != 2 {
		t.Fatalf("retained count = %d, want 2", summary.Retained)
	}
	if summary.QuantileMethod != "linear-interpolation" {
		t.Fatalf("quantile method = %q", summary.QuantileMethod)
	}
	if summary.QuantileBasis != "retained-samples-capped" {
		t.Fatalf("quantile basis = %q", summary.QuantileBasis)
	}
	if summary.Quantiles["P0"] != 1 || summary.Quantiles["P50"] != 1.5 || summary.Quantiles["P100"] != 2 {
		t.Fatalf("custom quantiles = %#v", summary.Quantiles)
	}
}

func TestAccumulatorReportsStrictAndInclusiveThresholdCountsAcrossRetainedCap(t *testing.T) {
	t.Parallel()

	accumulator, err := NewAccumulatorWithThresholds(2, []float64(nil), []ThresholdConfig{
		{Value: 2, Comparison: ThresholdGreaterThan},
		{Value: 2, Comparison: ThresholdGreaterThanOrEqual},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []float64{1, 2, 3, 4} {
		if err := accumulator.Observe(value); err != nil {
			t.Fatal(err)
		}
	}

	summary := accumulator.Summary()
	if summary.Count != 4 || summary.Retained != 2 {
		t.Fatalf("counts = observed %d retained %d", summary.Count, summary.Retained)
	}
	if len(summary.Thresholds) != 2 {
		t.Fatalf("thresholds = %#v", summary.Thresholds)
	}
	strict := summary.Thresholds[0]
	if strict.Count != 2 || strict.Comparison != ThresholdGreaterThan || strict.Probability != 0.5 {
		t.Fatalf("strict threshold = %#v", strict)
	}
	inclusive := summary.Thresholds[1]
	if inclusive.Count != 3 || inclusive.Comparison != ThresholdGreaterThanOrEqual || inclusive.Probability != 0.75 {
		t.Fatalf("inclusive threshold = %#v", inclusive)
	}
	if strict.StandardError == nil || strict.Method != "binomial-wald-95" {
		t.Fatalf("strict uncertainty = %#v", strict)
	}
}

func TestAccumulatorRejectsInvalidThresholdConfiguration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		config    ThresholdConfig
		wantError string
	}{
		{name: "non-finite", config: ThresholdConfig{Value: math.Inf(1), Comparison: ThresholdGreaterThan}, wantError: "threshold value"},
		{name: "unknown comparison", config: ThresholdConfig{Value: 1, Comparison: "equal"}, wantError: "threshold comparison"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewAccumulatorWithThresholds(100, nil, []ThresholdConfig{tt.config})
			if err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("NewAccumulatorWithThresholds() error = %v, want %q", err, tt.wantError)
			}
		})
	}
}

func TestAccumulatorRejectsInvalidPercentiles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		percentiles []float64
		wantError   string
	}{
		{name: "negative", percentiles: []float64{-1}, wantError: "percentile"},
		{name: "above 100", percentiles: []float64{101}, wantError: "percentile"},
		{name: "not finite", percentiles: []float64{math.NaN()}, wantError: "percentile"},
		{name: "duplicate", percentiles: []float64{25, 25}, wantError: "duplicate"},
		{name: "too many", percentiles: make([]float64, 101), wantError: "percentile"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.name == "too many" {
				for i := range tt.percentiles {
					tt.percentiles[i] = float64(i)
				}
			}
			_, err := NewAccumulatorWithPercentiles(100, tt.percentiles)
			if err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("NewAccumulatorWithPercentiles() error = %v, want %q", err, tt.wantError)
			}
		})
	}
}

func TestAccumulatorEmptyAndBoundaryPercentiles(t *testing.T) {
	t.Parallel()

	accumulator, err := NewAccumulatorWithPercentiles(100, []float64{0, 100})
	if err != nil {
		t.Fatal(err)
	}
	empty := accumulator.Summary()
	if empty.Quantiles != nil {
		t.Fatalf("empty quantiles = %#v, want nil", empty.Quantiles)
	}
	if err := accumulator.Observe(7); err != nil {
		t.Fatal(err)
	}
	summary := accumulator.Summary()
	if summary.Quantiles["P0"] != 7 || summary.Quantiles["P100"] != 7 {
		t.Fatalf("boundary quantiles = %#v", summary.Quantiles)
	}
	if summary.QuantileBasis != "retained-samples-all" {
		t.Fatalf("quantile basis = %q", summary.QuantileBasis)
	}
}

func TestMeanConfidenceInterval95UsesSampleVariance(t *testing.T) {
	t.Parallel()

	accumulator, err := NewAccumulator(100)
	if err != nil {
		t.Fatalf("NewAccumulator() error = %v", err)
	}
	for _, value := range []float64{1, 2, 3} {
		if err := accumulator.Observe(value); err != nil {
			t.Fatalf("Observe(%v) error = %v", value, err)
		}
	}

	summary := accumulator.Summary()
	interval := summary.MeanConfidenceInterval95
	if interval == nil {
		t.Fatal("MeanConfidenceInterval95 = nil")
	}
	if interval.Method != "normal-approximation-95" {
		t.Fatalf("interval method = %q", interval.Method)
	}
	if math.Abs(interval.Lower-0.8683934723883336) > 1e-12 || math.Abs(interval.Upper-3.1316065276116665) > 1e-12 {
		t.Fatalf("interval = [%v, %v], want [0.8683934723883336, 3.1316065276116665]", interval.Lower, interval.Upper)
	}
}

func TestAccumulatorReportsStudentTIntervalAndStandardError(t *testing.T) {
	t.Parallel()

	accumulator, err := NewAccumulator(100)
	if err != nil {
		t.Fatalf("NewAccumulator() error = %v", err)
	}
	for _, value := range []float64{1, 2, 3} {
		if err := accumulator.Observe(value); err != nil {
			t.Fatalf("Observe(%v) error = %v", value, err)
		}
	}

	summary := accumulator.Summary()
	if summary.StandardError == nil {
		t.Fatal("StandardError = nil")
	}
	if math.Abs(*summary.StandardError-math.Sqrt(1.0/3.0)) > 1e-12 {
		t.Fatalf("standard error = %v, want %v", *summary.StandardError, math.Sqrt(1.0/3.0))
	}
	interval := summary.MeanStudentTConfidenceInterval95
	if interval == nil {
		t.Fatal("MeanStudentTConfidenceInterval95 = nil")
	}
	if interval.Method != "student-t-95-independent-observations" {
		t.Fatalf("interval method = %q", interval.Method)
	}
	if interval.DegreesOfFreedom != 2 {
		t.Fatalf("degrees of freedom = %v, want 2", interval.DegreesOfFreedom)
	}
	if math.Abs(interval.Lower-(-0.4841377117195456)) > 1e-10 ||
		math.Abs(interval.Upper-4.4841377117195456) > 1e-10 {
		t.Fatalf("student-t interval = [%v, %v]", interval.Lower, interval.Upper)
	}
}

func TestAccumulatorOmitsInsufficientStudentTReporting(t *testing.T) {
	t.Parallel()

	empty, err := NewAccumulator(100)
	if err != nil {
		t.Fatal(err)
	}
	if empty.Summary().StandardError != nil {
		t.Fatal("empty summary has standard error")
	}
	if empty.Summary().MeanStudentTConfidenceInterval95 != nil {
		t.Fatal("empty summary has Student-t interval")
	}

	one, err := NewAccumulator(100)
	if err != nil {
		t.Fatal(err)
	}
	if err := one.Observe(7); err != nil {
		t.Fatal(err)
	}
	summary := one.Summary()
	if summary.StandardError != nil {
		t.Fatal("single observation has standard error")
	}
	if summary.MeanStudentTConfidenceInterval95 != nil {
		t.Fatal("single observation has Student-t interval")
	}
}
