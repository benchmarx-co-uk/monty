package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/benchmarx-co-uk/monty/internal/components"
	"github.com/benchmarx-co-uk/monty/internal/model"
)

func TestInventoryStockBalanceAndStockout(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		config       string
		wantEnd      float64
		wantStock    []float64
		wantStockout float64
		wantError    string
	}{
		{
			name:         "lost demand and replenishment",
			config:       `{"initialStock":2,"leadTime":1,"reorderPoint":10,"orderQuantity":10,"demand":3,"reorderPolicy":"continuous"}`,
			wantEnd:      7,
			wantStock:    []float64{2, 0, 7},
			wantStockout: 1,
		},
		{
			name:         "no stockout with enough stock",
			config:       `{"initialStock":10,"leadTime":1,"reorderPoint":5,"orderQuantity":10,"demand":3,"reorderPolicy":"continuous"}`,
			wantEnd:      4,
			wantStock:    []float64{10, 7, 4},
			wantStockout: 0,
		},
		{
			name:      "negative initial stock",
			config:    `{"initialStock":-1,"leadTime":1,"reorderPoint":5,"orderQuantity":10,"demand":3,"reorderPolicy":"continuous"}`,
			wantError: "initialStock",
		},
		{
			name:      "unsupported reorder policy",
			config:    `{"initialStock":10,"leadTime":1,"reorderPoint":5,"orderQuantity":10,"demand":3,"reorderPolicy":"periodic"}`,
			wantError: "reorderPolicy",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := graphModel(
				[]model.Node{{ID: "inventory", ComponentType: "inventory", ComponentVersion: "1", Config: []byte(tt.config)}},
				[]model.Connection{},
			)
			m.Experiment.Seed = "42"
			m.Experiment.Replications = 1
			m.TimeSeries = &model.TimeSeries{Version: "1", Start: 0, Step: 1, Horizon: 2, Unit: "period", MaxPaths: 10, MaxPoints: 3}

			plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("Compile(inventory) error = %v, want %q", err, tt.wantError)
				}
				return
			}
			if err != nil {
				t.Fatalf("Compile(inventory) error = %v", err)
			}
			result, err := plan.Execute("42", 0)
			if err != nil {
				t.Fatalf("Execute(inventory) error = %v", err)
			}
			if got := result.Scalars["inventory/endingStock"]; math.Abs(got-tt.wantEnd) > 1e-12 {
				t.Fatalf("endingStock = %v, want %v", got, tt.wantEnd)
			}
			if got := result.Scalars["inventory/stockout"]; math.Abs(got-tt.wantStockout) > 1e-12 {
				t.Fatalf("stockout = %v, want %v", got, tt.wantStockout)
			}
			if got := result.Scalars["inventory/stockoutProbability"]; math.Abs(got-tt.wantStockout) > 1e-12 {
				t.Fatalf("stockoutProbability = %v, want %v", got, tt.wantStockout)
			}
			if got := result.Paths["inventory/stockBalance"]; !reflect.DeepEqual(got, tt.wantStock) {
				t.Fatalf("stockBalance = %v, want %v", got, tt.wantStock)
			}
		})
	}
}

func TestPortfolioPathsAndInvalidWeights(t *testing.T) {
	t.Parallel()

	t.Run("constant rebalance produces known value", func(t *testing.T) {
		t.Parallel()

		m := graphModel(
			[]model.Node{{ID: "portfolio", ComponentType: "portfolio", ComponentVersion: "1", Config: []byte(`{"correlation":"assets","initialValue":1000,"weights":[0.5,0.5],"initials":[100,50],"drifts":[0.6931471805599453,0],"volatilities":[0,0],"rebalance":"constant"}`)}},
			[]model.Connection{},
		)
		m.Experiment.Seed = "42"
		m.Experiment.Replications = 1
		m.Correlations = []model.Correlation{{
			Name: "assets", Version: "1", Inputs: []string{"equity", "cash"},
			Matrix: [][]float64{{1, 0}, {0, 1}},
		}}
		m.TimeSeries = &model.TimeSeries{Version: "1", Start: 0, Step: 1, Horizon: 2, Unit: "years", MaxPaths: 10, MaxPoints: 3}

		plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
		if err != nil {
			t.Fatalf("Compile(portfolio) error = %v", err)
		}
		result, err := plan.Execute("42", 0)
		if err != nil {
			t.Fatalf("Execute(portfolio) error = %v", err)
		}
		if got := result.Scalars["portfolio/value"]; math.Abs(got-2250) > 1e-12 {
			t.Fatalf("portfolio final value = %v, want 2250", got)
		}
		path := result.Paths["portfolio/path"]
		want := []float64{1000, 1500, 2250}
		if !reflect.DeepEqual(path, want) {
			t.Fatalf("portfolio path = %v, want %v", path, want)
		}
	})

	t.Run("buy and hold produces known value", func(t *testing.T) {
		t.Parallel()

		m := graphModel(
			[]model.Node{{ID: "portfolio", ComponentType: "portfolio", ComponentVersion: "1", Config: []byte(`{"correlation":"assets","initialValue":1000,"weights":[0.5,0.5],"initials":[100,50],"drifts":[0.6931471805599453,0],"volatilities":[0,0],"rebalance":"none"}`)}},
			[]model.Connection{},
		)
		m.Experiment.Seed = "42"
		m.Experiment.Replications = 1
		m.Correlations = []model.Correlation{{
			Name: "assets", Version: "1", Inputs: []string{"equity", "cash"},
			Matrix: [][]float64{{1, 0}, {0, 1}},
		}}
		m.TimeSeries = &model.TimeSeries{Version: "1", Start: 0, Step: 1, Horizon: 2, Unit: "years", MaxPaths: 10, MaxPoints: 3}

		plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
		if err != nil {
			t.Fatalf("Compile(portfolio) error = %v", err)
		}
		result, err := plan.Execute("42", 0)
		if err != nil {
			t.Fatalf("Execute(portfolio) error = %v", err)
		}
		if got := result.Scalars["portfolio/value"]; math.Abs(got-2500) > 1e-12 {
			t.Fatalf("portfolio final value = %v, want 2500", got)
		}
	})

	t.Run("weights must sum to one", func(t *testing.T) {
		t.Parallel()

		m := graphModel(
			[]model.Node{{ID: "portfolio", ComponentType: "portfolio", ComponentVersion: "1", Config: []byte(`{"correlation":"assets","initialValue":1000,"weights":[0.5,0.25],"initials":[100,50],"drifts":[0,0],"volatilities":[0,0],"rebalance":"none"}`)}},
			[]model.Connection{},
		)
		m.Correlations = []model.Correlation{{
			Name: "assets", Version: "1", Inputs: []string{"equity", "cash"},
			Matrix: [][]float64{{1, 0}, {0, 1}},
		}}
		m.TimeSeries = &model.TimeSeries{Version: "1", Start: 0, Step: 1, Horizon: 1, Unit: "years", MaxPaths: 10, MaxPoints: 2}

		_, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
		if err == nil || !strings.Contains(err.Error(), "weights must sum to 1") {
			t.Fatalf("Compile(portfolio) error = %v, want weights sum error", err)
		}
	})
}

func TestEuropeanOptionPayoffs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		config    string
		want      float64
		wantError string
	}{
		{name: "call zero volatility in the money", config: `{"optionType":"call","spot":100,"strike":80,"maturity":1,"riskFreeRate":0.05,"dividendYield":0,"volatility":0,"compounding":"continuous"}`, want: 23.901646039942889},
		{name: "put zero volatility out of the money", config: `{"optionType":"put","spot":100,"strike":80,"maturity":1,"riskFreeRate":0.05,"dividendYield":0,"volatility":0,"compounding":"continuous"}`, want: 0},
		{name: "annual discounting", config: `{"optionType":"call","spot":100,"strike":80,"maturity":1,"riskFreeRate":0.05,"dividendYield":0,"volatility":0,"compounding":"annual"}`, want: 23.930580607240390},
		{name: "unsupported type", config: `{"optionType":"straddle","spot":100,"strike":80,"maturity":1,"riskFreeRate":0.05,"dividendYield":0,"volatility":0.2,"compounding":"continuous"}`, wantError: "optionType"},
		{name: "negative spot", config: `{"optionType":"call","spot":0,"strike":80,"maturity":1,"riskFreeRate":0.05,"dividendYield":0,"volatility":0.2,"compounding":"continuous"}`, wantError: "spot"},
		{name: "negative maturity", config: `{"optionType":"call","spot":100,"strike":80,"maturity":0,"riskFreeRate":0.05,"dividendYield":0,"volatility":0.2,"compounding":"continuous"}`, wantError: "maturity"},
		{name: "negative volatility", config: `{"optionType":"call","spot":100,"strike":80,"maturity":1,"riskFreeRate":0.05,"dividendYield":0,"volatility":-0.2,"compounding":"continuous"}`, wantError: "volatility"},
		{name: "unsupported compounding", config: `{"optionType":"call","spot":100,"strike":80,"maturity":1,"riskFreeRate":0.05,"dividendYield":0,"volatility":0.2,"compounding":"monthly"}`, wantError: "compounding"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := graphModel(
				[]model.Node{{ID: "option", ComponentType: "europeanOption", ComponentVersion: "1", Config: []byte(tt.config)}},
				[]model.Connection{},
			)
			m.Experiment.Replications = 1

			plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
			if err == nil {
				_, err = plan.Execute("42", 0)
			}
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("European option error = %v, want %q", err, tt.wantError)
				}
				return
			}
			if err != nil {
				t.Fatalf("Execute(europeanOption) error = %v", err)
			}
			got := planExecuteScalar(t, plan, "option/value")
			if math.Abs(got-tt.want) > 1e-12 {
				t.Fatalf("european option value = %.15f, want %.15f", got, tt.want)
			}
		})
	}
}

func planExecuteScalar(t *testing.T, plan *Plan, output string) float64 {
	t.Helper()
	result, err := plan.Execute("42", 0)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	value, exists := result.Scalars[output]
	if !exists {
		t.Fatalf("scalar %q is missing", output)
	}
	return value
}

func normalCDF(value float64) float64 {
	return 0.5 * math.Erfc(-value/math.Sqrt(2))
}

func blackScholesCallPrice(spot, strike, riskFreeRate, dividendYield, volatility, maturity float64) float64 {
	if volatility == 0 {
		terminal := spot * math.Exp((riskFreeRate-dividendYield)*maturity)
		return math.Max(terminal-strike, 0) * math.Exp(-riskFreeRate*maturity)
	}
	d1 := (math.Log(spot/strike) + (riskFreeRate-dividendYield+0.5*volatility*volatility)*maturity) / (volatility * math.Sqrt(maturity))
	d2 := d1 - volatility*math.Sqrt(maturity)
	return spot*math.Exp(-dividendYield*maturity)*normalCDF(d1) - strike*math.Exp(-riskFreeRate*maturity)*normalCDF(d2)
}

func TestEuropeanOptionMonteCarloMatchesBlackScholes(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{{ID: "call", ComponentType: "europeanOption", ComponentVersion: "1", Config: []byte(`{"optionType":"call","spot":100,"strike":100,"maturity":1,"riskFreeRate":0.05,"dividendYield":0,"volatility":0.2,"compounding":"continuous"}`)}},
		[]model.Connection{},
	)
	m.Experiment.Seed = "12345"
	m.Experiment.Replications = 50000

	plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
	if err != nil {
		t.Fatalf("Compile(europeanOption) error = %v", err)
	}
	result, err := RunMonteCarlo(context.Background(), plan, m.Experiment.Seed, 50000, 50000, 20)
	if err != nil {
		t.Fatalf("RunMonteCarlo(europeanOption) error = %v", err)
	}
	got := result.Summaries["call/value"].Mean
	want := blackScholesCallPrice(100, 100, 0.05, 0, 0.2, 1)
	if math.Abs(got-want) > 0.35 {
		t.Fatalf("European call Monte Carlo mean = %.6f, want analytical %.6f within 0.35", got, want)
	}
}

func TestDiscountedCashFlowPresentValue(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		config    string
		want      float64
		wantError string
	}{
		{name: "zero rate sums dated flows", config: `{"times":[0,1,2],"amounts":[100,200,300],"discountRate":0,"compounding":"annual"}`, want: 600},
		{name: "annual compounding", config: `{"times":[0,1,2],"amounts":[100,100,100],"discountRate":0.10,"compounding":"annual"}`, want: 273.5537190082645},
		{name: "continuous compounding", config: `{"times":[0,1,2],"amounts":[100,100,100],"discountRate":0.10,"compounding":"continuous"}`, want: 272.3568171113941},
		{name: "times and amounts differ", config: `{"times":[0,1],"amounts":[100],"discountRate":0,"compounding":"annual"}`, wantError: "equal lengths"},
		{name: "unordered times", config: `{"times":[1,0],"amounts":[100,100],"discountRate":0,"compounding":"annual"}`, wantError: "strictly increasing"},
		{name: "negative annual rate", config: `{"times":[0,1],"amounts":[100,100],"discountRate":-1,"compounding":"annual"}`, wantError: "discountRate"},
		{name: "unsupported compounding", config: `{"times":[0],"amounts":[100],"discountRate":0.05,"compounding":"monthly"}`, wantError: "compounding"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := graphModel(
				[]model.Node{{ID: "dcf", ComponentType: "discountedCashFlow", ComponentVersion: "1", Config: []byte(tt.config)}},
				[]model.Connection{},
			)
			m.Experiment.Replications = 1

			plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
			if err != nil {
				t.Fatalf("Compile(discountedCashFlow) error = %v", err)
			}
			result, err := plan.Execute("42", 0)
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("Execute(discountedCashFlow) error = %v, want %q", err, tt.wantError)
				}
				return
			}
			if err != nil {
				t.Fatalf("Execute(discountedCashFlow) error = %v", err)
			}
			if got := result.Scalars["dcf/value"]; math.Abs(got-tt.want) > 1e-12 {
				t.Fatalf("discounted present value = %.15f, want %.15f", got, tt.want)
			}
		})
	}
}

func TestMaximumPortfolioDrawdown(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		path []float64
		want float64
	}{
		{name: "rising path has no drawdown", path: []float64{100, 120, 150}, want: 0},
		{name: "falling path measures peak to trough", path: []float64{100, 80, 60}, want: 0.4},
		{name: "recovery path preserves earlier decline", path: []float64{100, 120, 90, 130}, want: 0.25},
		{name: "empty path has no drawdown", path: nil, want: 0},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := maximumPortfolioDrawdown(tt.path)
			if math.Abs(got-tt.want) > 1e-12 {
				t.Fatalf("maximumPortfolioDrawdown(%v) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestPortfolioExposesDrawdown(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{{ID: "portfolio", ComponentType: "portfolio", ComponentVersion: "1", Config: []byte(`{"correlation":"assets","initialValue":100,"weights":[1],"initials":[100],"drifts":[-0.22314355131420976],"volatilities":[0],"rebalance":"constant"}`)}},
		[]model.Connection{},
	)
	m.Experiment.Seed = "42"
	m.Experiment.Replications = 1
	m.Correlations = []model.Correlation{{
		Name: "assets", Version: "1", Inputs: []string{"equity"},
		Matrix: [][]float64{{1}},
	}}
	m.TimeSeries = &model.TimeSeries{Version: "1", Start: 0, Step: 1, Horizon: 2, Unit: "years", MaxPaths: 10, MaxPoints: 3}

	plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
	if err != nil {
		t.Fatalf("Compile(portfolio) error = %v", err)
	}
	result, err := plan.Execute("42", 0)
	if err != nil {
		t.Fatalf("Execute(portfolio) error = %v", err)
	}
	got, exists := result.Scalars["portfolio/drawdown"]
	if !exists {
		t.Fatalf("portfolio/drawdown scalar is missing")
	}
	if math.Abs(got-0.36) > 1e-12 {
		t.Fatalf("portfolio/drawdown = %v, want 0.36", got)
	}

	distribution, err := RunMonteCarlo(context.Background(), plan, "42", 4, 100, 20)
	if err != nil {
		t.Fatalf("RunMonteCarlo(portfolio) error = %v", err)
	}
	drawdownSamples := distribution.Samples["portfolio/drawdown"]
	if len(drawdownSamples) != 4 {
		t.Fatalf("portfolio/drawdown sample count = %d, want 4", len(drawdownSamples))
	}
	for _, sample := range drawdownSamples {
		if math.Abs(sample-0.36) > 1e-12 {
			t.Fatalf("portfolio/drawdown sample = %v, want 0.36", sample)
		}
	}
	if math.Abs(distribution.Summaries["portfolio/drawdown"].Mean-0.36) > 1e-12 {
		t.Fatalf("portfolio/drawdown mean = %v, want 0.36", distribution.Summaries["portfolio/drawdown"].Mean)
	}
}

func TestPortfolioExposesLossAtHorizon(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{{ID: "portfolio", ComponentType: "portfolio", ComponentVersion: "1", Config: []byte(`{"correlation":"assets","initialValue":100,"weights":[1],"initials":[100],"drifts":[-0.22314355131420976],"volatilities":[0],"rebalance":"constant"}`)}},
		[]model.Connection{},
	)
	m.Experiment.Seed = "42"
	m.Experiment.Replications = 1
	m.Correlations = []model.Correlation{{
		Name: "assets", Version: "1", Inputs: []string{"equity"},
		Matrix: [][]float64{{1}},
	}}
	m.TimeSeries = &model.TimeSeries{Version: "1", Start: 0, Step: 1, Horizon: 2, Unit: "years", MaxPaths: 10, MaxPoints: 3}

	plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
	if err != nil {
		t.Fatal(err)
	}
	result, err := plan.Execute("42", 0)
	if err != nil {
		t.Fatal(err)
	}
	loss, exists := result.Scalars["portfolio/loss"]
	if !exists {
		t.Fatal("portfolio/loss scalar is missing")
	}
	if math.Abs(loss-36) > 1e-12 {
		t.Fatalf("portfolio/loss = %v, want 36", loss)
	}
}

func TestRunMonteCarloReportsEmpiricalPortfolioValueAtRisk(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{{ID: "portfolio", ComponentType: "portfolio", ComponentVersion: "1", Config: []byte(`{"correlation":"assets","initialValue":100,"weights":[1],"initials":[100],"drifts":[-0.22314355131420976],"volatilities":[0],"rebalance":"constant"}`)}},
		[]model.Connection{},
	)
	m.Experiment.Seed = "42"
	m.Experiment.Replications = 4
	m.Experiment.Outputs = []string{"portfolio/loss"}
	m.Experiment.ValueAtRisk = []model.ValueAtRisk{{Output: "portfolio/loss", Confidence: 95, Horizon: 2}}
	m.Correlations = []model.Correlation{{
		Name: "assets", Version: "1", Inputs: []string{"equity"},
		Matrix: [][]float64{{1}},
	}}
	m.TimeSeries = &model.TimeSeries{Version: "1", Start: 0, Step: 1, Horizon: 2, Unit: "years", MaxPaths: 10, MaxPoints: 3}

	plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
	if err != nil {
		t.Fatal(err)
	}
	result, err := RunMonteCarloWithValueAtRisk(context.Background(), plan, m.Experiment.Seed, 4, 10, 20, nil, nil, m.Experiment.ValueAtRisk)
	if err != nil {
		t.Fatal(err)
	}
	risk, exists := result.ValueAtRisk["portfolio/loss@confidence-95"]
	if !exists {
		t.Fatalf("VaR result missing: %#v", result.ValueAtRisk)
	}
	if math.Abs(risk.Value-36) > 1e-12 {
		t.Fatalf("VaR value = %v, want 36", risk.Value)
	}
	if risk.Horizon != 2 || risk.HorizonUnit != "years" ||
		risk.LossSignConvention != "initialValueMinusTerminalValuePositiveForLoss" ||
		risk.QuantileMethod != "linear-interpolation" ||
		risk.ObservedSampleCount != 4 || risk.RetainedSampleCount != 4 {
		t.Fatalf("VaR metadata = %#v", risk)
	}
}

func TestRunMonteCarloReportsEmpiricalPortfolioExpectedShortfall(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{{ID: "portfolio", ComponentType: "portfolio", ComponentVersion: "1", Config: []byte(`{"correlation":"assets","initialValue":100,"weights":[1],"initials":[100],"drifts":[-0.22314355131420976],"volatilities":[0],"rebalance":"constant"}`)}},
		[]model.Connection{},
	)
	m.Experiment.Seed = "42"
	m.Experiment.Replications = 4
	m.Experiment.Outputs = []string{"portfolio/loss"}
	m.Experiment.ValueAtRisk = []model.ValueAtRisk{{Output: "portfolio/loss", Confidence: 95, Horizon: 2}}
	m.Experiment.ExpectedShortfall = []model.ExpectedShortfall{{Output: "portfolio/loss", Confidence: 95, Horizon: 2}}
	m.Correlations = []model.Correlation{{
		Name: "assets", Version: "1", Inputs: []string{"equity"},
		Matrix: [][]float64{{1}},
	}}
	m.TimeSeries = &model.TimeSeries{Version: "1", Start: 0, Step: 1, Horizon: 2, Unit: "years", MaxPaths: 10, MaxPoints: 3}

	plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
	if err != nil {
		t.Fatal(err)
	}
	result, err := RunMonteCarloWithExpectedShortfall(context.Background(), plan, m.Experiment.Seed, 4, 10, 20, nil, nil, m.Experiment.ValueAtRisk, m.Experiment.ExpectedShortfall)
	if err != nil {
		t.Fatal(err)
	}
	risk, exists := result.ExpectedShortfall["portfolio/loss@confidence-95"]
	if !exists {
		t.Fatalf("expected shortfall result missing: %#v", result.ExpectedShortfall)
	}
	if math.Abs(risk.Value-36) > 1e-12 {
		t.Fatalf("expected shortfall value = %v, want 36", risk.Value)
	}
	if risk.Horizon != 2 || risk.HorizonUnit != "years" ||
		risk.LossSignConvention != "initialValueMinusTerminalValuePositiveForLoss" ||
		risk.QuantileMethod != "linear-interpolation" ||
		risk.TailBoundaryMethod != "losses-greater-than-or-equal-to-interpolated-var" ||
		risk.TailSampleCount != 4 ||
		risk.ObservedSampleCount != 4 || risk.RetainedSampleCount != 4 ||
		risk.UncertaintyMethod != "none-empirical-retained-sample-tail" {
		t.Fatalf("expected shortfall metadata = %#v", risk)
	}
}

func TestRunMonteCarloRetainsProcessPaths(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{{ID: "walk", ComponentType: "randomWalk", ComponentVersion: "1", Config: []byte(`{"initial":10,"drift":1,"volatility":0}`)}},
		[]model.Connection{},
	)
	m.Experiment.Seed = "42"
	m.Experiment.Replications = 3
	m.TimeSeries = &model.TimeSeries{Version: "1", Start: 0, Step: 0.5, Horizon: 1, Unit: "years", MaxPaths: 2, MaxPoints: 3}
	plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	result, err := RunMonteCarlo(context.Background(), plan, m.Experiment.Seed, m.Experiment.Replications, 100, 5)
	if err != nil {
		t.Fatalf("RunMonteCarlo() error = %v", err)
	}
	path, exists := result.TimeSeries["walk/value"]
	if !exists {
		t.Fatalf("TimeSeries = %v, want walk/value", result.TimeSeries)
	}
	if path.Count != 3 || path.Retained != 2 || !path.Capped || path.Unit != "years" {
		t.Fatalf("path metadata = %#v", path)
	}
	if !reflect.DeepEqual(path.Time, []float64{0, 0.5, 1}) {
		t.Fatalf("path time = %v", path.Time)
	}
	if !reflect.DeepEqual(path.Paths[0].Values, []float64{10, 10.5, 11}) {
		t.Fatalf("first path = %v", path.Paths[0].Values)
	}
}

func TestRandomWalkAndGeometricBrownianPaths(t *testing.T) {
	t.Parallel()

	randomWalkModel := graphModel(
		[]model.Node{{ID: "walk", ComponentType: "randomWalk", ComponentVersion: "1", Config: []byte(`{"initial":1,"drift":2,"volatility":0}`)}},
		[]model.Connection{},
	)
	randomWalkModel.TimeSeries = &model.TimeSeries{Version: "1", Start: 0, Step: 1, Horizon: 2, Unit: "days", MaxPaths: 10, MaxPoints: 3}
	randomWalkPlan, err := NewCompiler(components.BuiltInRegistry()).Compile(randomWalkModel)
	if err != nil {
		t.Fatalf("Compile(randomWalk) error = %v", err)
	}
	randomWalk, err := randomWalkPlan.Execute("123", 0)
	if err != nil {
		t.Fatalf("Execute(randomWalk) error = %v", err)
	}
	walkValues := randomWalk.Outputs["walk"]["value"].([]float64)
	if !reflect.DeepEqual(walkValues, []float64{1, 3, 5}) {
		t.Fatalf("random walk values = %v, want [1 3 5]", walkValues)
	}

	gbmModel := graphModel(
		[]model.Node{{ID: "gbm", ComponentType: "geometricBrownian", ComponentVersion: "1", Config: []byte(`{"initial":1,"drift":0.6931471805599453,"volatility":0}`)}},
		[]model.Connection{},
	)
	gbmModel.TimeSeries = &model.TimeSeries{Version: "1", Start: 0, Step: 1, Horizon: 2, Unit: "days", MaxPaths: 10, MaxPoints: 3}
	gbmPlan, err := NewCompiler(components.BuiltInRegistry()).Compile(gbmModel)
	if err != nil {
		t.Fatalf("Compile(GBM) error = %v", err)
	}
	gbm, err := gbmPlan.Execute("123", 0)
	if err != nil {
		t.Fatalf("Execute(GBM) error = %v", err)
	}
	gbmValues := gbm.Outputs["gbm"]["value"].([]float64)
	if math.Abs(gbmValues[1]-2) > 1e-12 || math.Abs(gbmValues[2]-4) > 1e-12 {
		t.Fatalf("GBM edge values = %v, want [1 2 4]", gbmValues)
	}
}

func TestMeanRevertingPath(t *testing.T) {
	t.Parallel()

	modelWithPath := graphModel(
		[]model.Node{{ID: "mean", ComponentType: "meanReverting", ComponentVersion: "1", Config: []byte(`{"initial":0,"speed":1,"longRun":10,"volatility":0}`)}},
		[]model.Connection{},
	)
	modelWithPath.TimeSeries = &model.TimeSeries{Version: "1", Start: 0, Step: 1, Horizon: 2, Unit: "days", MaxPaths: 10, MaxPoints: 3}
	plan, err := NewCompiler(components.BuiltInRegistry()).Compile(modelWithPath)
	if err != nil {
		t.Fatalf("Compile(meanReverting) error = %v", err)
	}
	result, err := plan.Execute("123", 0)
	if err != nil {
		t.Fatalf("Execute(meanReverting) error = %v", err)
	}
	values := result.Outputs["mean"]["value"].([]float64)
	want := []float64{0, 10 * (1 - math.Exp(-1)), 10 * (1 - math.Exp(-2))}
	for i := range want {
		if math.Abs(values[i]-want[i]) > 1e-12 {
			t.Fatalf("mean-reverting values = %v, want %v", values, want)
		}
	}

	repeated, err := plan.Execute("123", 0)
	if err != nil {
		t.Fatalf("Execute(repeat) error = %v", err)
	}
	if !reflect.DeepEqual(result.Outputs["mean"]["value"], repeated.Outputs["mean"]["value"]) {
		t.Fatalf("mean-reverting repeat differs: %v != %v", result.Outputs["mean"]["value"], repeated.Outputs["mean"]["value"])
	}
}

func TestMeanRevertingReferenceMoments(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{{ID: "ou", ComponentType: "meanReverting", ComponentVersion: "1", Config: []byte(`{"initial":0,"speed":1,"longRun":10,"volatility":1}`)}},
		[]model.Connection{},
	)
	m.TimeSeries = &model.TimeSeries{Version: "1", Start: 0, Step: 1, Horizon: 1, Unit: "days", MaxPaths: 2000, MaxPoints: 2}
	plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
	if err != nil {
		t.Fatalf("Compile(meanReverting) error = %v", err)
	}

	mean := 0.0
	meanSquare := 0.0
	const replications = 2000
	for replication := 0; replication < replications; replication++ {
		result, err := plan.Execute("271828", uint64(replication))
		if err != nil {
			t.Fatalf("Execute(meanReverting) error = %v", err)
		}
		values := result.Outputs["ou"]["value"].([]float64)
		terminal := values[len(values)-1]
		mean += terminal
		meanSquare += terminal * terminal
	}
	mean /= replications
	variance := meanSquare/replications - mean*mean
	wantMean := 10 * (1 - math.Exp(-1))
	wantVariance := (1 - math.Exp(-2)) / 2
	if math.Abs(mean-wantMean) > 0.15 {
		t.Fatalf("mean-reverting terminal mean = %v, want ~%v", mean, wantMean)
	}
	if math.Abs(variance-wantVariance) > 0.12 {
		t.Fatalf("mean-reverting terminal variance = %v, want ~%v", variance, wantVariance)
	}
}

func TestProcessPathsRejectInvalidConfigAndGrid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		component  string
		config     string
		timeSeries *model.TimeSeries
		want       string
	}{
		{name: "negative GBM initial", component: "geometricBrownian", config: `{"initial":0,"drift":0,"volatility":0.2}`, timeSeries: &model.TimeSeries{Version: "1", Start: 0, Step: 1, Horizon: 1, Unit: "days", MaxPaths: 10, MaxPoints: 2}, want: "initial must be positive"},
		{name: "negative volatility", component: "randomWalk", config: `{"initial":1,"drift":0,"volatility":-1}`, timeSeries: &model.TimeSeries{Version: "1", Start: 0, Step: 1, Horizon: 1, Unit: "days", MaxPaths: 10, MaxPoints: 2}, want: "volatility"},
		{name: "negative mean-reverting speed", component: "meanReverting", config: `{"initial":1,"speed":-0.1,"longRun":5,"volatility":0.2}`, timeSeries: &model.TimeSeries{Version: "1", Start: 0, Step: 1, Horizon: 1, Unit: "days", MaxPaths: 10, MaxPoints: 2}, want: "speed"},
		{name: "missing mean-reverting long-run", component: "meanReverting", config: `{"initial":1,"speed":0.5,"volatility":0.2}`, timeSeries: &model.TimeSeries{Version: "1", Start: 0, Step: 1, Horizon: 1, Unit: "days", MaxPaths: 10, MaxPoints: 2}, want: "longRun"},
		{name: "negative mean-reverting volatility", component: "meanReverting", config: `{"initial":1,"speed":0.5,"longRun":5,"volatility":-0.2}`, timeSeries: &model.TimeSeries{Version: "1", Start: 0, Step: 1, Horizon: 1, Unit: "days", MaxPaths: 10, MaxPoints: 2}, want: "volatility"},
		{name: "missing grid", component: "randomWalk", config: `{"initial":1,"drift":0,"volatility":0.1}`, want: "timeSeries"},
		{name: "mean-reverting missing grid", component: "meanReverting", config: `{"initial":1,"speed":0.5,"longRun":5,"volatility":0.2}`, want: "timeSeries"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			m := graphModel(
				[]model.Node{{ID: "process", ComponentType: tt.component, ComponentVersion: "1", Config: []byte(tt.config)}},
				[]model.Connection{},
			)
			m.TimeSeries = tt.timeSeries
			if tt.timeSeries == nil {
				_, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
				if err == nil || !strings.Contains(err.Error(), tt.want) {
					t.Fatalf("Compile() error = %v, want %q", err, tt.want)
				}
				return
			}
			plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
			if err == nil {
				_, err = plan.Execute("1", 0)
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("process error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestCorrelatedNormalDrawsAreSeededAndCorrelated(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{
			{ID: "correlated", ComponentType: "correlatedNormal", ComponentVersion: "1", Config: []byte(`{"correlation":"assets","means":[10,20],"stddevs":[2,5]}`)},
		},
		[]model.Connection{},
	)
	m.Experiment.Seed = "12345"
	m.Experiment.Replications = 5000
	m.Correlations = []model.Correlation{{
		Name: "assets", Version: "1",
		Inputs: []string{"equity", "rates"},
		Matrix: [][]float64{{1, 0.75}, {0.75, 1}},
	}}

	plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}

	var sumX, sumY, sumXX, sumYY, sumXY float64
	for i := range 5000 {
		result, err := plan.Execute(m.Experiment.Seed, uint64(i))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		value := result.Outputs["correlated"]["value"].(map[string]any)
		x := value["equity"].(float64)
		y := value["rates"].(float64)
		sumX += x
		sumY += y
		sumXX += x * x
		sumYY += y * y
		sumXY += x * y
	}
	n := float64(5000)
	meanX, meanY := sumX/n, sumY/n
	cov := sumXY/n - meanX*meanY
	stdX := math.Sqrt(sumXX/n - meanX*meanX)
	stdY := math.Sqrt(sumYY/n - meanY*meanY)
	correlation := cov / (stdX * stdY)
	if math.Abs(meanX-10) > 0.25 || math.Abs(meanY-20) > 0.5 {
		t.Fatalf("marginal means = (%v,%v), want near (10,20)", meanX, meanY)
	}
	if math.Abs(correlation-0.75) > 0.06 {
		t.Fatalf("empirical correlation = %v, want within 0.06 of 0.75", correlation)
	}

	second, err := plan.Execute(m.Experiment.Seed, 4999)
	if err != nil {
		t.Fatalf("repeat Execute() error = %v", err)
	}
	third, err := plan.Execute(m.Experiment.Seed, 4999)
	if err != nil {
		t.Fatalf("repeat Execute() error = %v", err)
	}
	if !reflect.DeepEqual(second, third) {
		t.Fatal("correlatedNormal repeat draw differs for the same seed and replication")
	}
}

func TestCorrelatedNormalAcceptsSingularMatrix(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{
			{ID: "correlated", ComponentType: "correlatedNormal", ComponentVersion: "1", Config: []byte(`{"correlation":"paths","means":[0,0],"stddevs":[1,1]}`)},
		},
		[]model.Connection{},
	)
	m.Correlations = []model.Correlation{{
		Name: "paths", Version: "1",
		Inputs: []string{"a", "b"},
		Matrix: [][]float64{{1, 1}, {1, 1}},
	}}
	plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	result, err := plan.Execute("42", 0)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	value := result.Outputs["correlated"]["value"].(map[string]any)
	if math.Abs(value["a"].(float64)-value["b"].(float64)) > 1e-10 {
		t.Fatalf("singular matrix draws differ: %#v", value)
	}
}

func TestCorrelatedNormalRejectsInvalidConfig(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		config       string
		correlations []model.Correlation
		want         string
	}{
		{name: "unknown correlation", config: `{"correlation":"missing","means":[0],"stddevs":[1]}`, want: "unknown correlation"},
		{name: "means length mismatch", config: `{"correlation":"assets","means":[0],"stddevs":[1,1]}`, correlations: []model.Correlation{{Name: "assets", Version: "1", Inputs: []string{"x", "y"}, Matrix: [][]float64{{1, 0}, {0, 1}}}}, want: "means length"},
		{name: "negative stddev", config: `{"correlation":"assets","means":[0,0],"stddevs":[1,-1]}`, correlations: []model.Correlation{{Name: "assets", Version: "1", Inputs: []string{"x", "y"}, Matrix: [][]float64{{1, 0}, {0, 1}}}}, want: "stddev"},
		{name: "non-finite mean", config: `{"correlation":"assets","means":[1e400,0],"stddevs":[1,1]}`, correlations: []model.Correlation{{Name: "assets", Version: "1", Inputs: []string{"x", "y"}, Matrix: [][]float64{{1, 0}, {0, 1}}}}, want: "unmarshal"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			m := graphModel(
				[]model.Node{{ID: "correlated", ComponentType: "correlatedNormal", ComponentVersion: "1", Config: []byte(tt.config)}},
				[]model.Connection{},
			)
			if tt.correlations != nil {
				m.Correlations = tt.correlations
			}
			_, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Compile() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestRunMonteCarloProducesAggregatesAndSupportsCancellation(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{
			{ID: "left", ComponentType: "constant", ComponentVersion: "1", Config: []byte(`{"value":2}`)},
			{ID: "right", ComponentType: "uniform", ComponentVersion: "1", Config: []byte(`{"minimum":1,"maximum":3}`)},
			{ID: "sum", ComponentType: "add", ComponentVersion: "1", Config: []byte(`{}`)},
			{ID: "measure", ComponentType: "measure", ComponentVersion: "1", Config: []byte(`{}`)},
		},
		[]model.Connection{
			targetConnection("left-to-sum", "left", "sum", "left"),
			targetConnection("right-to-sum", "right", "sum", "right"),
			{
				ID:     "sum-to-measure",
				Source: model.Endpoint{NodeID: "sum", Port: "value"},
				Target: model.Endpoint{NodeID: "measure", Port: "value"},
			},
		},
	)
	m.Experiment.Replications = 20
	m.Experiment.Outputs = []string{"measure/value"}

	plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	result, err := RunMonteCarlo(context.Background(), plan, m.Experiment.Seed, m.Experiment.Replications, 100, 5)
	if err != nil {
		t.Fatalf("RunMonteCarlo() error = %v", err)
	}
	summary, exists := result.Summaries["measure/value"]
	if !exists {
		t.Fatalf("Summaries = %v, want measure/value", result.Summaries)
	}
	if summary.Count != 20 {
		t.Fatalf("Count = %d, want 20", summary.Count)
	}
	histogram, exists := result.Histograms["measure/value"]
	if !exists {
		t.Fatalf("Histograms = %v, want measure/value", result.Histograms)
	}
	if len(histogram.Bins) != 5 {
		t.Fatalf("histogram bins = %d, want 5", len(histogram.Bins))
	}
	if len(result.Summaries) != 1 {
		t.Fatalf("Summaries = %v, want only measure/value", result.Summaries)
	}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = RunMonteCarlo(cancelled, plan, m.Experiment.Seed, m.Experiment.Replications, 100, 5)
	if err != context.Canceled {
		t.Fatalf("RunMonteCarlo(cancelled) error = %v, want context.Canceled", err)
	}

	if _, err := RunMonteCarlo(context.Background(), plan, m.Experiment.Seed, 0, 100, 5); err == nil {
		t.Fatal("RunMonteCarlo(replications=0) error = nil")
	}
	if _, err := RunMonteCarlo(context.Background(), plan, m.Experiment.Seed, 21, 0, 5); err == nil {
		t.Fatal("RunMonteCarlo(maxSamples=0) error = nil")
	}
}

func TestRunMonteCarloWithConfiguredPercentilesAndRetention(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{
			{ID: "uniform", ComponentType: "uniform", ComponentVersion: "1", Config: []byte(`{"minimum":1,"maximum":5}`)},
			{ID: "measure", ComponentType: "measure", ComponentVersion: "1", Config: []byte(`{}`)},
		},
		[]model.Connection{
			{ID: "uniform-to-measure", Source: model.Endpoint{NodeID: "uniform", Port: "value"}, Target: model.Endpoint{NodeID: "measure", Port: "value"}},
		},
	)
	m.Experiment.Replications = 20
	m.Experiment.Outputs = []string{"measure/value"}

	plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
	if err != nil {
		t.Fatal(err)
	}
	result, err := RunMonteCarloWithOptions(context.Background(), plan, m.Experiment.Seed, 20, 5, 5, []float64{10, 90})
	if err != nil {
		t.Fatalf("RunMonteCarloWithOptions() error = %v", err)
	}
	summary := result.Summaries["measure/value"]
	if summary.Count != 20 || summary.Retained != 5 {
		t.Fatalf("summary counts = observed %d retained %d", summary.Count, summary.Retained)
	}
	if summary.QuantileMethod != "linear-interpolation" || summary.QuantileBasis != "retained-samples-capped" {
		t.Fatalf("quantile metadata = %#v", summary)
	}
	if _, exists := summary.Quantiles["P10"]; !exists {
		t.Fatalf("custom P10 missing: %#v", summary.Quantiles)
	}
	if _, exists := summary.Quantiles["P90"]; !exists {
		t.Fatalf("custom P90 missing: %#v", summary.Quantiles)
	}
}

func TestRunMonteCarloWithConfiguredThresholds(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{
			{ID: "constant", ComponentType: "constant", ComponentVersion: "1", Config: []byte(`{"value":3}`)},
			{ID: "measure", ComponentType: "measure", ComponentVersion: "1", Config: []byte(`{}`)},
		},
		[]model.Connection{
			{ID: "constant-to-measure", Source: model.Endpoint{NodeID: "constant", Port: "value"}, Target: model.Endpoint{NodeID: "measure", Port: "value"}},
		},
	)
	m.Experiment.Replications = 4
	m.Experiment.Outputs = []string{"measure/value"}

	plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
	if err != nil {
		t.Fatal(err)
	}
	result, err := RunMonteCarloWithThresholds(context.Background(), plan, m.Experiment.Seed, 4, 2, 5, nil, []model.Threshold{
		{Output: "measure/value", Value: 3, Comparison: "greater-than"},
		{Output: "measure/value", Value: 3, Comparison: "greater-than-or-equal"},
	})
	if err != nil {
		t.Fatal(err)
	}
	summary := result.Summaries["measure/value"]
	if summary.Count != 4 || summary.Retained != 2 {
		t.Fatalf("summary counts = observed %d retained %d", summary.Count, summary.Retained)
	}
	if len(summary.Thresholds) != 2 ||
		summary.Thresholds[0].Count != 0 ||
		summary.Thresholds[1].Count != 4 {
		t.Fatalf("threshold summary = %#v", summary.Thresholds)
	}
}

func TestRunSweepCommonRandomProducesPairedDifferences(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{
			{ID: "price", ComponentType: "constant", ComponentVersion: "1", Config: []byte(`{"value":10}`)},
			{ID: "measure", ComponentType: "measure", ComponentVersion: "1", Config: []byte(`{}`)},
		},
		[]model.Connection{
			{ID: "price-to-measure", Source: model.Endpoint{NodeID: "price", Port: "value"}, Target: model.Endpoint{NodeID: "measure", Port: "value"}},
		},
	)
	m.Experiment.Replications = 20
	m.Experiment.Outputs = []string{"measure/value"}
	m.Experiment.Sweep = &model.Sweep{
		CommonRandom: true,
		Parameters: []model.SweepParameter{
			{Name: "price", NodeID: "price", Path: "#/value", Values: []json.RawMessage{json.RawMessage(`10`), json.RawMessage(`20`)}},
		},
	}

	first, err := RunSweep(context.Background(), m, 100, 5)
	if err != nil {
		t.Fatalf("RunSweep(first) error = %v", err)
	}
	second, err := RunSweep(context.Background(), m, 100, 5)
	if err != nil {
		t.Fatalf("RunSweep(second) error = %v", err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatal("paired sweep result is not repeatable")
	}
	if first.Pairing == nil || first.Pairing.Mode != "common-random-numbers" {
		t.Fatalf("pairing = %#v", first.Pairing)
	}
	if first.Pairing.BaselineScenarioID != "scenario-0001" {
		t.Fatalf("baseline scenario = %q", first.Pairing.BaselineScenarioID)
	}
	if len(first.Scenarios) != 2 {
		t.Fatalf("scenarios = %d, want 2", len(first.Scenarios))
	}
	difference := first.Scenarios[1].PairedDifferences["measure/value"]
	if difference == nil {
		t.Fatal("paired difference is missing")
	}
	if difference.Count != 20 || math.Abs(difference.Mean-10) > 1e-12 {
		t.Fatalf("paired difference = %#v", difference)
	}
	if difference.MeanConfidenceInterval95 == nil || difference.MeanStudentTConfidenceInterval95 == nil {
		t.Fatalf("paired difference uncertainty = %#v", difference)
	}
	if first.Scenarios[0].Seed != first.Scenarios[1].Seed {
		t.Fatalf("paired scenario seeds differ: %q vs %q", first.Scenarios[0].Seed, first.Scenarios[1].Seed)
	}
}

func TestRunSweepCommonRandomAlignsUniformStreams(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{
			{ID: "random", ComponentType: "uniform", ComponentVersion: "1", Config: []byte(`{"minimum":0,"maximum":10}`)},
			{ID: "measure", ComponentType: "measure", ComponentVersion: "1", Config: []byte(`{}`)},
		},
		[]model.Connection{
			{ID: "random-to-measure", Source: model.Endpoint{NodeID: "random", Port: "value"}, Target: model.Endpoint{NodeID: "measure", Port: "value"}},
		},
	)
	m.Experiment.Replications = 20
	m.Experiment.Outputs = []string{"measure/value"}
	m.Experiment.Sweep = &model.Sweep{
		CommonRandom: true,
		Parameters: []model.SweepParameter{
			{Name: "minimum", NodeID: "random", Path: "#/minimum", Values: []json.RawMessage{json.RawMessage(`0`), json.RawMessage(`10`)}},
			{Name: "maximum", NodeID: "random", Path: "#/maximum", Values: []json.RawMessage{json.RawMessage(`10`), json.RawMessage(`20`)}},
		},
	}

	result, err := RunSweep(context.Background(), m, 100, 5)
	if err != nil {
		t.Fatalf("RunSweep() error = %v", err)
	}
	difference := result.Scenarios[3].PairedDifferences["measure/value"]
	if difference == nil {
		t.Fatal("paired difference is missing")
	}
	if math.Abs(difference.Mean-10) > 1e-12 {
		t.Fatalf("paired uniform difference mean = %v, want 10", difference.Mean)
	}
	if difference.Variance > 1e-12 {
		t.Fatalf("paired uniform difference variance = %v, want 0", difference.Variance)
	}
}

func TestValidatePairedPlansRejectsIncompatibleStreams(t *testing.T) {
	t.Parallel()

	baseline, err := NewCompiler(components.BuiltInRegistry()).Compile(graphModel(
		[]model.Node{
			{ID: "random-a", ComponentType: "uniform", ComponentVersion: "1", Config: []byte(`{"minimum":0,"maximum":10}`)},
			{ID: "measure", ComponentType: "measure", ComponentVersion: "1", Config: []byte(`{}`)},
		},
		[]model.Connection{
			{ID: "random-to-measure", Source: model.Endpoint{NodeID: "random-a", Port: "value"}, Target: model.Endpoint{NodeID: "measure", Port: "value"}},
		},
	))
	if err != nil {
		t.Fatalf("baseline compile: %v", err)
	}
	scenario, err := NewCompiler(components.BuiltInRegistry()).Compile(graphModel(
		[]model.Node{
			{ID: "random-b", ComponentType: "uniform", ComponentVersion: "1", Config: []byte(`{"minimum":0,"maximum":10}`)},
			{ID: "measure", ComponentType: "measure", ComponentVersion: "1", Config: []byte(`{}`)},
		},
		[]model.Connection{
			{ID: "random-to-measure", Source: model.Endpoint{NodeID: "random-b", Port: "value"}, Target: model.Endpoint{NodeID: "measure", Port: "value"}},
		},
	))
	if err != nil {
		t.Fatalf("scenario compile: %v", err)
	}
	if err := validatePairedPlans(baseline, scenario); err == nil {
		t.Fatal("validatePairedPlans accepted incompatible node streams")
	}
}

func TestRunSweepProducesComparableSeededScenarios(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{
			{ID: "price", ComponentType: "constant", ComponentVersion: "1", Config: []byte(`{"value":10}`)},
			{ID: "measure", ComponentType: "measure", ComponentVersion: "1", Config: []byte(`{}`)},
		},
		[]model.Connection{
			{
				ID:     "price-to-measure",
				Source: model.Endpoint{NodeID: "price", Port: "value"},
				Target: model.Endpoint{NodeID: "measure", Port: "value"},
			},
		},
	)
	m.Experiment.Replications = 20
	m.Experiment.Outputs = []string{"measure/value"}
	m.Experiment.Sweep = &model.Sweep{
		Parameters: []model.SweepParameter{
			{
				Name: "price", NodeID: "price", Path: "#/value",
				Values: []json.RawMessage{
					json.RawMessage(`10`),
					json.RawMessage(`20`),
				},
			},
		},
	}

	first, err := RunSweep(context.Background(), m, 100, 5)
	if err != nil {
		t.Fatalf("RunSweep(first) error = %v", err)
	}
	second, err := RunSweep(context.Background(), m, 100, 5)
	if err != nil {
		t.Fatalf("RunSweep(second) error = %v", err)
	}
	if len(first.Scenarios) != 2 {
		t.Fatalf("scenarios = %d, want 2", len(first.Scenarios))
	}
	if first.Scenarios[0].Seed == first.Scenarios[1].Seed {
		t.Fatalf("scenario seeds are equal: %q", first.Scenarios[0].Seed)
	}
	if first.Scenarios[0].Result.Summaries["measure/value"].Mean != 10 {
		t.Fatalf("first scenario mean = %v, want 10", first.Scenarios[0].Result.Summaries["measure/value"].Mean)
	}
	if first.Scenarios[1].Result.Summaries["measure/value"].Mean != 20 {
		t.Fatalf("second scenario mean = %v, want 20", first.Scenarios[1].Result.Summaries["measure/value"].Mean)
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
		t.Fatalf("repeatable sweeps differ:\nfirst: %s\nsecond: %s", firstJSON, secondJSON)
	}
}

func TestCompileRejectsInvalidNumericalGraphs(t *testing.T) {
	t.Parallel()

	registry := testRegistry(t)
	tests := []struct {
		name      string
		model     model.Model
		wantError string
	}{
		{
			name: "dangling source node",
			model: graphModel(
				[]model.Node{
					sourceNode("source"),
					targetNode("target"),
				},
				[]model.Connection{{
					ID:     "edge",
					Source: model.Endpoint{NodeID: "missing", Port: "value"},
					Target: model.Endpoint{NodeID: "target", Port: "value"},
				}},
			),
			wantError: "unknown source node",
		},
		{
			name: "cycle",
			model: graphModel(
				[]model.Node{
					loopNode("a"),
					loopNode("b"),
				},
				[]model.Connection{
					targetConnection("a-to-b", "a", "b", "value"),
					targetConnection("b-to-a", "b", "a", "value"),
				},
			),
			wantError: "cycle",
		},
		{
			name: "missing required input",
			model: graphModel(
				[]model.Node{targetNode("target")},
				[]model.Connection{},
			),
			wantError: "required input",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := NewCompiler(registry).Compile(tt.model)
			if err == nil {
				t.Fatal("Compile() error = nil")
			}
			if !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("Compile() error = %q, want it to contain %q", err, tt.wantError)
			}
		})
	}
}

func TestCompileDiscreteGraphAcceptsCanonicalCheckout(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{
			{ID: "arrivals", ComponentType: "arrivalSource", ComponentVersion: "1", Config: []byte(`{"count":4,"interval":5}`)},
			{ID: "queue", ComponentType: "queue", ComponentVersion: "1", Config: []byte(`{"capacity":10}`)},
			{ID: "pool", ComponentType: "resourcePool", ComponentVersion: "1", Config: []byte(`{"capacity":1}`)},
			{ID: "service", ComponentType: "service", ComponentVersion: "1", Config: []byte(`{"duration":8}`)},
		},
		[]model.Connection{
			{ID: "arrivals-to-queue", Source: model.Endpoint{NodeID: "arrivals", Port: "entity"}, Target: model.Endpoint{NodeID: "queue", Port: "entity"}},
			{ID: "queue-to-pool", Source: model.Endpoint{NodeID: "queue", Port: "entity"}, Target: model.Endpoint{NodeID: "pool", Port: "acquire"}},
			{ID: "pool-to-service", Source: model.Endpoint{NodeID: "pool", Port: "acquired"}, Target: model.Endpoint{NodeID: "service", Port: "entity"}},
			{ID: "service-to-pool", Source: model.Endpoint{NodeID: "service", Port: "completed"}, Target: model.Endpoint{NodeID: "pool", Port: "release"}},
		},
	)

	plan, err := NewCompiler(components.BuiltInRegistry()).CompileDiscreteGraph(m)
	if err != nil {
		t.Fatalf("CompileDiscreteGraph() error = %v", err)
	}
	if got := len(plan.Connections); got != 4 {
		t.Fatalf("Connections = %d, want 4", got)
	}
	if got := plan.NodeIDs(); !equalStrings(got, []string{"arrivals", "pool", "queue", "service"}) {
		t.Fatalf("NodeIDs() = %v, want canonical sorted node IDs", got)
	}
}

func TestCompileDiscreteGraphAcceptsBranchingAndMultipleStages(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{
			{ID: "arrivals", ComponentType: "arrivalSource", ComponentVersion: "1", Config: []byte(`{"count":4,"interval":5}`)},
			{ID: "queue-a", ComponentType: "queue", ComponentVersion: "1", Config: []byte(`{"capacity":10}`)},
			{ID: "queue-b", ComponentType: "queue", ComponentVersion: "1", Config: []byte(`{"capacity":10}`)},
			{ID: "pool-a", ComponentType: "resourcePool", ComponentVersion: "1", Config: []byte(`{"capacity":1}`)},
			{ID: "pool-b", ComponentType: "resourcePool", ComponentVersion: "1", Config: []byte(`{"capacity":1}`)},
			{ID: "pool-c", ComponentType: "resourcePool", ComponentVersion: "1", Config: []byte(`{"capacity":1}`)},
			{ID: "service-a", ComponentType: "service", ComponentVersion: "1", Config: []byte(`{"duration":3}`)},
			{ID: "service-b", ComponentType: "service", ComponentVersion: "1", Config: []byte(`{"duration":4}`)},
			{ID: "service-c", ComponentType: "service", ComponentVersion: "1", Config: []byte(`{"duration":2}`)},
		},
		[]model.Connection{
			{ID: "arrival-a", Source: model.Endpoint{NodeID: "arrivals", Port: "entity"}, Target: model.Endpoint{NodeID: "queue-a", Port: "entity"}},
			{ID: "arrival-b", Source: model.Endpoint{NodeID: "arrivals", Port: "entity"}, Target: model.Endpoint{NodeID: "queue-b", Port: "entity"}},
			{ID: "queue-a-pool", Source: model.Endpoint{NodeID: "queue-a", Port: "entity"}, Target: model.Endpoint{NodeID: "pool-a", Port: "acquire"}},
			{ID: "queue-b-pool", Source: model.Endpoint{NodeID: "queue-b", Port: "entity"}, Target: model.Endpoint{NodeID: "pool-b", Port: "acquire"}},
			{ID: "pool-a-service", Source: model.Endpoint{NodeID: "pool-a", Port: "acquired"}, Target: model.Endpoint{NodeID: "service-a", Port: "entity"}},
			{ID: "pool-b-service", Source: model.Endpoint{NodeID: "pool-b", Port: "acquired"}, Target: model.Endpoint{NodeID: "service-b", Port: "entity"}},
			{ID: "service-a-release", Source: model.Endpoint{NodeID: "service-a", Port: "completed"}, Target: model.Endpoint{NodeID: "pool-a", Port: "release"}},
			{ID: "service-a-next", Source: model.Endpoint{NodeID: "service-a", Port: "completed"}, Target: model.Endpoint{NodeID: "pool-c", Port: "acquire"}},
			{ID: "pool-c-service", Source: model.Endpoint{NodeID: "pool-c", Port: "acquired"}, Target: model.Endpoint{NodeID: "service-c", Port: "entity"}},
			{ID: "service-c-release", Source: model.Endpoint{NodeID: "service-c", Port: "completed"}, Target: model.Endpoint{NodeID: "pool-c", Port: "release"}},
			{ID: "service-b-release", Source: model.Endpoint{NodeID: "service-b", Port: "completed"}, Target: model.Endpoint{NodeID: "pool-b", Port: "release"}},
		},
	)

	plan, err := NewCompiler(components.BuiltInRegistry()).CompileDiscreteGraph(m)
	if err != nil {
		t.Fatalf("CompileDiscreteGraph() error = %v", err)
	}
	if got := len(plan.Connections); got != 11 {
		t.Fatalf("Connections = %d, want 11", got)
	}
}

func TestCompileDiscreteGraphRejectsCycles(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{
			{ID: "arrivals", ComponentType: "arrivalSource", ComponentVersion: "1", Config: []byte(`{"count":4,"interval":5}`)},
			{ID: "queue", ComponentType: "queue", ComponentVersion: "1", Config: []byte(`{"capacity":10}`)},
			{ID: "pool", ComponentType: "resourcePool", ComponentVersion: "1", Config: []byte(`{"capacity":1}`)},
			{ID: "service", ComponentType: "service", ComponentVersion: "1", Config: []byte(`{"duration":8}`)},
		},
		[]model.Connection{
			{ID: "arrivals-queue", Source: model.Endpoint{NodeID: "arrivals", Port: "entity"}, Target: model.Endpoint{NodeID: "queue", Port: "entity"}},
			{ID: "queue-pool", Source: model.Endpoint{NodeID: "queue", Port: "entity"}, Target: model.Endpoint{NodeID: "pool", Port: "acquire"}},
			{ID: "pool-service", Source: model.Endpoint{NodeID: "pool", Port: "acquired"}, Target: model.Endpoint{NodeID: "service", Port: "entity"}},
			{ID: "service-queue", Source: model.Endpoint{NodeID: "service", Port: "completed"}, Target: model.Endpoint{NodeID: "queue", Port: "entity"}},
			{ID: "service-pool", Source: model.Endpoint{NodeID: "service", Port: "completed"}, Target: model.Endpoint{NodeID: "pool", Port: "release"}},
		},
	)

	_, err := NewCompiler(components.BuiltInRegistry()).CompileDiscreteGraph(m)
	if err == nil {
		t.Fatal("CompileDiscreteGraph() error = nil")
	}
	if !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("CompileDiscreteGraph() error = %q, want cycle", err)
	}
}

func TestCompileDiscreteGraphRejectsInvalidGraphs(t *testing.T) {
	t.Parallel()

	validNodes := []model.Node{
		{ID: "arrivals", ComponentType: "arrivalSource", ComponentVersion: "1", Config: []byte(`{"count":4,"interval":5}`)},
		{ID: "queue", ComponentType: "queue", ComponentVersion: "1", Config: []byte(`{"capacity":10}`)},
		{ID: "pool", ComponentType: "resourcePool", ComponentVersion: "1", Config: []byte(`{"capacity":1}`)},
		{ID: "service", ComponentType: "service", ComponentVersion: "1", Config: []byte(`{"duration":8}`)},
	}
	validConnections := []model.Connection{
		{ID: "arrivals-to-queue", Source: model.Endpoint{NodeID: "arrivals", Port: "entity"}, Target: model.Endpoint{NodeID: "queue", Port: "entity"}},
		{ID: "queue-to-pool", Source: model.Endpoint{NodeID: "queue", Port: "entity"}, Target: model.Endpoint{NodeID: "pool", Port: "acquire"}},
		{ID: "pool-to-service", Source: model.Endpoint{NodeID: "pool", Port: "acquired"}, Target: model.Endpoint{NodeID: "service", Port: "entity"}},
		{ID: "service-to-pool", Source: model.Endpoint{NodeID: "service", Port: "completed"}, Target: model.Endpoint{NodeID: "pool", Port: "release"}},
	}

	tests := []struct {
		name        string
		nodes       []model.Node
		connections []model.Connection
		wantError   string
	}{
		{name: "missing queue", nodes: []model.Node{validNodes[0], validNodes[2], validNodes[3]}, connections: validConnections, wantError: "unknown target node"},
		{name: "mixed numerical node", nodes: append(validNodes, model.Node{ID: "constant", ComponentType: "constant", ComponentVersion: "1", Config: []byte(`{"value":1}`)}), connections: validConnections, wantError: "mixed numerical"},
		{name: "dangling source", nodes: validNodes, connections: append(validConnections, model.Connection{ID: "dangling", Source: model.Endpoint{NodeID: "missing", Port: "entity"}, Target: model.Endpoint{NodeID: "queue", Port: "entity"}}), wantError: "unknown source node"},
		{name: "duplicate target input", nodes: validNodes, connections: append(validConnections, model.Connection{ID: "extra", Source: model.Endpoint{NodeID: "arrivals", Port: "entity"}, Target: model.Endpoint{NodeID: "queue", Port: "entity"}}), wantError: "already has a connection"},
		{name: "wrong resource route", nodes: validNodes, connections: []model.Connection{
			validConnections[0], validConnections[1], validConnections[2],
			{ID: "wrong-release", Source: model.Endpoint{NodeID: "service", Port: "completed"}, Target: model.Endpoint{NodeID: "queue", Port: "entity"}},
		}, wantError: "cycle"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			m := graphModel(tt.nodes, tt.connections)
			_, err := NewCompiler(components.BuiltInRegistry()).CompileDiscreteGraph(m)
			if err == nil {
				t.Fatal("CompileDiscreteGraph() error = nil")
			}
			if !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("CompileDiscreteGraph() error = %q, want it to contain %q", err, tt.wantError)
			}
		})
	}
}

func TestSubmodelExecutesWithTypedPortsAndIsolatedRandomStreams(t *testing.T) {
	t.Parallel()

	submodel := model.Submodel{
		ID:      "double",
		Version: "1",
		Inputs: []model.SubmodelPort{
			{Name: "input", NodeID: "factor", Port: "left", Schema: &model.Schema{Type: "number"}},
		},
		Outputs: []model.SubmodelPort{
			{Name: "output", NodeID: "factor", Port: "value", Schema: &model.Schema{Type: "number"}},
		},
		Nodes: []model.Node{
			{ID: "factor", ComponentType: "multiply", ComponentVersion: "1", Config: []byte(`{}`)},
			{ID: "constant", ComponentType: "constant", ComponentVersion: "1", Config: []byte(`{"value":2}`)},
		},
		Connections: []model.Connection{{
			ID:     "constant-to-factor",
			Source: model.Endpoint{NodeID: "constant", Port: "value"},
			Target: model.Endpoint{NodeID: "factor", Port: "right"},
		}},
	}

	m := graphModel(
		[]model.Node{
			{ID: "source", ComponentType: "constant", ComponentVersion: "1", Config: []byte(`{"value":5}`)},
			{ID: "twice", ComponentType: "submodel", ComponentVersion: "1", Config: []byte(`{"submodelId":"double","submodelVersion":"1"}`)},
			{ID: "measure", ComponentType: "measure", ComponentVersion: "1", Config: []byte(`{}`)},
		},
		[]model.Connection{
			{ID: "source-to-twice", Source: model.Endpoint{NodeID: "source", Port: "value"}, Target: model.Endpoint{NodeID: "twice", Port: "input"}},
			{ID: "twice-to-measure", Source: model.Endpoint{NodeID: "twice", Port: "output"}, Target: model.Endpoint{NodeID: "measure", Port: "value"}},
		},
	)
	m.Submodels = []model.Submodel{submodel}

	plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	result, err := plan.Execute(m.Experiment.Seed, 0)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got := result.Scalars["measure/value"]; got != 10 {
		t.Fatalf("measure/value = %v, want 10", got)
	}
}

func TestNestedSubmodelsExecuteAndStayIsolated(t *testing.T) {
	t.Parallel()

	inner := model.Submodel{
		ID: "double", Version: "1",
		Inputs:  []model.SubmodelPort{{Name: "input", NodeID: "factor", Port: "left", Schema: &model.Schema{Type: "number"}}},
		Outputs: []model.SubmodelPort{{Name: "output", NodeID: "factor", Port: "value", Schema: &model.Schema{Type: "number"}}},
		Nodes: []model.Node{
			{ID: "factor", ComponentType: "multiply", ComponentVersion: "1", Config: []byte(`{}`)},
			{ID: "constant", ComponentType: "constant", ComponentVersion: "1", Config: []byte(`{"value":2}`)},
		},
		Connections: []model.Connection{{ID: "constant-to-factor", Source: model.Endpoint{NodeID: "constant", Port: "value"}, Target: model.Endpoint{NodeID: "factor", Port: "right"}}},
	}
	outer := model.Submodel{
		ID: "nested", Version: "1",
		Inputs:      []model.SubmodelPort{{Name: "input", NodeID: "twice", Port: "input", Schema: &model.Schema{Type: "number"}}},
		Outputs:     []model.SubmodelPort{{Name: "output", NodeID: "twice", Port: "output", Schema: &model.Schema{Type: "number"}}},
		Nodes:       []model.Node{{ID: "twice", ComponentType: "submodel", ComponentVersion: "1", Config: []byte(`{"submodelId":"double","submodelVersion":"1"}`)}},
		Connections: []model.Connection{},
	}

	m := graphModel(
		[]model.Node{
			{ID: "three", ComponentType: "constant", ComponentVersion: "1", Config: []byte(`{"value":3}`)},
			{ID: "nested", ComponentType: "submodel", ComponentVersion: "1", Config: []byte(`{"submodelId":"nested","submodelVersion":"1"}`)},
			{ID: "measure", ComponentType: "measure", ComponentVersion: "1", Config: []byte(`{}`)},
		},
		[]model.Connection{
			{ID: "three-to-nested", Source: model.Endpoint{NodeID: "three", Port: "value"}, Target: model.Endpoint{NodeID: "nested", Port: "input"}},
			{ID: "nested-to-measure", Source: model.Endpoint{NodeID: "nested", Port: "output"}, Target: model.Endpoint{NodeID: "measure", Port: "value"}},
		},
	)
	m.Submodels = []model.Submodel{inner, outer}

	plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	result, err := plan.Execute(m.Experiment.Seed, 0)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got := result.Scalars["measure/value"]; got != 6 {
		t.Fatalf("measure/value = %v, want 6", got)
	}
}

func TestSubmodelRecursiveReferenceRejected(t *testing.T) {
	t.Parallel()

	submodels := []model.Submodel{
		{
			ID: "a", Version: "1",
			Inputs:      []model.SubmodelPort{},
			Outputs:     []model.SubmodelPort{},
			Nodes:       []model.Node{{ID: "child", ComponentType: "submodel", ComponentVersion: "1", Config: []byte(`{"submodelId":"b","submodelVersion":"1"}`)}},
			Connections: []model.Connection{},
		},
		{
			ID: "b", Version: "1",
			Inputs:      []model.SubmodelPort{},
			Outputs:     []model.SubmodelPort{},
			Nodes:       []model.Node{{ID: "child", ComponentType: "submodel", ComponentVersion: "1", Config: []byte(`{"submodelId":"a","submodelVersion":"1"}`)}},
			Connections: []model.Connection{},
		},
	}
	m := graphModel(
		[]model.Node{{ID: "root", ComponentType: "submodel", ComponentVersion: "1", Config: []byte(`{"submodelId":"a","submodelVersion":"1"}`)}},
		[]model.Connection{},
	)
	m.Submodels = submodels

	_, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
	if err == nil {
		t.Fatal("Compile() error = nil")
	}
	if !strings.Contains(err.Error(), "recursive") {
		t.Fatalf("Compile() error = %q, want recursive reference", err)
	}
}

func TestCompileProducesStableTopologicalOrder(t *testing.T) {
	t.Parallel()

	registry := testRegistry(t)
	first := graphModel(
		[]model.Node{
			targetNode("result"),
			sourceNode("right"),
			sourceNode("left"),
		},
		[]model.Connection{
			targetConnection("left-to-result", "left", "result", "left"),
			targetConnection("right-to-result", "right", "result", "right"),
		},
	)
	second := graphModel(
		[]model.Node{
			sourceNode("left"),
			sourceNode("right"),
			targetNode("result"),
		},
		[]model.Connection{
			targetConnection("right-to-result", "right", "result", "right"),
			targetConnection("left-to-result", "left", "result", "left"),
		},
	)

	firstPlan, err := NewCompiler(registry).Compile(first)
	if err != nil {
		t.Fatalf("Compile(first) error = %v", err)
	}
	secondPlan, err := NewCompiler(registry).Compile(second)
	if err != nil {
		t.Fatalf("Compile(second) error = %v", err)
	}

	want := []string{"left", "right", "result"}
	if got := firstPlan.NodeIDs(); !equalStrings(got, want) {
		t.Fatalf("first NodeIDs() = %v, want %v", got, want)
	}
	if got := secondPlan.NodeIDs(); !equalStrings(got, want) {
		t.Fatalf("second NodeIDs() = %v, want %v", got, want)
	}
}

func TestExecuteProducesReproducibleScalarOutputs(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{
			{ID: "left", ComponentType: "constant", ComponentVersion: "1", Config: []byte(`{"value":2.5}`)},
			{ID: "right", ComponentType: "uniform", ComponentVersion: "1", Config: []byte(`{"minimum":1,"maximum":3}`)},
			{ID: "sum", ComponentType: "add", ComponentVersion: "1", Config: []byte(`{}`)},
			{ID: "product", ComponentType: "multiply", ComponentVersion: "1", Config: []byte(`{}`)},
		},
		[]model.Connection{
			targetConnection("left-to-sum", "left", "sum", "left"),
			targetConnection("right-to-sum", "right", "sum", "right"),
			targetConnection("sum-to-product", "sum", "product", "left"),
			targetConnection("left-to-product", "left", "product", "right"),
		},
	)

	first, err := NewCompiler(components.BuiltInRegistry()).CompileAndExecute(m)
	if err != nil {
		t.Fatalf("CompileAndExecute(first) error = %v", err)
	}
	second, err := NewCompiler(components.BuiltInRegistry()).CompileAndExecute(m)
	if err != nil {
		t.Fatalf("CompileAndExecute(second) error = %v", err)
	}

	if !equalScalarOutputs(first.Scalars, second.Scalars) {
		t.Fatalf("scalar outputs differ: first=%v second=%v", first.Scalars, second.Scalars)
	}
	if got := first.Scalars["sum/value"]; got < 3.5 || got > 5.5 {
		t.Fatalf("sum/value = %v, want [3.5, 5.5]", got)
	}
	if got := first.Scalars["product/value"]; got < 8.75 || got > 13.75 {
		t.Fatalf("product/value = %v, want [8.75, 13.75]", got)
	}
}

func TestExecuteDoesNotMutateInputsAndRejectsInvalidParameters(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		nodes       []model.Node
		connections []model.Connection
		wantError   string
	}{
		{
			name: "uniform minimum greater than maximum",
			nodes: []model.Node{{
				ID: "bad", ComponentType: "uniform", ComponentVersion: "1",
				Config: []byte(`{"minimum":5,"maximum":1}`),
			}},
			wantError: "minimum",
		},
		{
			name: "constant is not finite",
			nodes: []model.Node{{
				ID: "bad", ComponentType: "constant", ComponentVersion: "1",
				Config: []byte(`{"value":1e400}`),
			}},
			wantError: "invalid config",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			connections := tt.connections
			if connections == nil {
				connections = []model.Connection{}
			}
			m := graphModel(tt.nodes, connections)
			_, err := NewCompiler(components.BuiltInRegistry()).CompileAndExecute(m)
			if err == nil {
				t.Fatal("CompileAndExecute() error = nil")
			}
			if !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("CompileAndExecute() error = %q, want it to contain %q", err, tt.wantError)
			}
		})
	}

	m := graphModel(
		[]model.Node{
			{ID: "constant", ComponentType: "constant", ComponentVersion: "1", Config: []byte(`{"value":4}`)},
			{ID: "add", ComponentType: "add", ComponentVersion: "1", Config: []byte(`{}`)},
		},
		[]model.Connection{targetConnection("constant-to-add", "constant", "add", "left")},
	)
	m.Nodes[1].Config = []byte(`{ "left": "not-used" }`)
	result, err := NewCompiler(components.BuiltInRegistry()).CompileAndExecute(m)
	if err == nil {
		t.Fatalf("CompileAndExecute() error = nil, result=%v", result)
	}
	if !strings.Contains(err.Error(), "required input") {
		t.Fatalf("CompileAndExecute() error = %q, want required input", err)
	}
}

func equalScalarOutputs(got, want map[string]float64) bool {
	if len(got) != len(want) {
		return false
	}
	for key, value := range got {
		if want[key] != value {
			return false
		}
	}
	return true
}

func TestAdditionalComponentsExecute(t *testing.T) {
	t.Parallel()

	rng := newStream(1, 0, "normal")
	tests := []struct {
		name      string
		component string
		config    []byte
		inputs    map[string]any
		want      float64
		wantError string
	}{
		{name: "normal with zero deviation", component: "normal", config: []byte(`{"mean":4,"stddev":0}`), inputs: map[string]any{}, want: 4},
		{name: "compare greater than", component: "compare", config: []byte(`{"operator":"gt"}`), inputs: map[string]any{"left": float64(3), "right": float64(2)}, want: 1},
		{name: "conditional true", component: "conditional", config: []byte(`{}`), inputs: map[string]any{"condition": float64(1), "trueValue": float64(7), "falseValue": float64(9)}, want: 7},
		{name: "measure pass through", component: "measure", config: []byte(`{}`), inputs: map[string]any{"value": float64(12)}, want: 12},
		{name: "bernoulli probability zero", component: "bernoulli", config: []byte(`{"probability":0}`), want: 0},
		{name: "bernoulli probability one", component: "bernoulli", config: []byte(`{"probability":1}`), want: 1},
		{name: "binomial zero trials", component: "binomial", config: []byte(`{"trials":0,"probability":0.5}`), want: 0},
		{name: "binomial probability zero", component: "binomial", config: []byte(`{"trials":8,"probability":0}`), want: 0},
		{name: "binomial probability one", component: "binomial", config: []byte(`{"trials":8,"probability":1}`), want: 8},
		{name: "poisson zero lambda", component: "poisson", config: []byte(`{"lambda":0}`), want: 0},
		{name: "normal rejects negative deviation", component: "normal", config: []byte(`{"mean":0,"stddev":-1}`), wantError: "negative"},
		{name: "bernoulli rejects negative probability", component: "bernoulli", config: []byte(`{"probability":-0.1}`), wantError: "probability"},
		{name: "bernoulli rejects probability above one", component: "bernoulli", config: []byte(`{"probability":1.1}`), wantError: "probability"},
		{name: "binomial rejects negative trials", component: "binomial", config: []byte(`{"trials":-1,"probability":0.5}`), wantError: "trials"},
		{name: "binomial rejects fractional trials", component: "binomial", config: []byte(`{"trials":1.5,"probability":0.5}`), wantError: "trials"},
		{name: "binomial rejects excessive trials", component: "binomial", config: []byte(`{"trials":100001,"probability":0.5}`), wantError: "trials"},
		{name: "binomial rejects invalid probability", component: "binomial", config: []byte(`{"trials":8,"probability":-0.1}`), wantError: "probability"},
		{name: "poisson rejects negative lambda", component: "poisson", config: []byte(`{"lambda":-1}`), wantError: "lambda"},
		{name: "poisson rejects fractional lambda", component: "poisson", config: []byte(`{"lambda":1.5}`), wantError: "lambda"},
		{name: "poisson rejects excessive lambda", component: "poisson", config: []byte(`{"lambda":100001}`), wantError: "lambda"},
		{name: "exponential rejects zero rate", component: "exponential", config: []byte(`{"rate":0}`), wantError: "rate"},
		{name: "exponential rejects negative rate", component: "exponential", config: []byte(`{"rate":-1}`), wantError: "rate"},
		{name: "triangular degenerate", component: "triangular", config: []byte(`{"minimum":5,"mode":5,"maximum":5}`), want: 5},
		{name: "triangular rejects reversed bounds", component: "triangular", config: []byte(`{"minimum":3,"mode":2,"maximum":4}`), wantError: "mode"},
		{name: "triangular rejects excessive bound", component: "triangular", config: []byte(`{"minimum":-1000001,"mode":0,"maximum":1000001}`), wantError: "bounded"},
		{name: "lognormal zero sigma", component: "lognormal", config: []byte(`{"mu":0,"sigma":0}`), want: 1},
		{name: "lognormal rejects negative sigma", component: "lognormal", config: []byte(`{"mu":0,"sigma":-1}`), wantError: "sigma"},
		{name: "lognormal rejects excessive sigma", component: "lognormal", config: []byte(`{"mu":0,"sigma":101}`), wantError: "sigma"},
		{name: "empirical observation", component: "empirical", config: []byte(`{"observations":[1,2,3]}`), want: 2},
		{name: "empirical rejects empty observations", component: "empirical", config: []byte(`{"observations":[]}`), wantError: "observations"},
		{name: "empirical rejects string observation", component: "empirical", config: []byte(`{"observations":[1,"two"]}`), wantError: "observations"},
		{name: "empirical rejects excessive observations", component: "empirical", config: []byte(`{"observations":[` + strings.Repeat("1,", 10000) + `1]}`), wantError: "observations"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			outputs, err := executeNode("test", tt.component, tt.config, tt.inputs, rng)
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("executeNode() error = %v, want %q", err, tt.wantError)
				}
				return
			}
			if err != nil {
				t.Fatalf("executeNode() error = %v", err)
			}
			if got := outputs["value"].(float64); got != tt.want {
				t.Fatalf("value = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPoissonAndExponentialComponentsAreSeededAndReproducible(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{
			{ID: "poisson", ComponentType: "poisson", ComponentVersion: "1", Config: []byte(`{"lambda":4}`)},
			{ID: "exponential", ComponentType: "exponential", ComponentVersion: "1", Config: []byte(`{"rate":0.5}`)},
			{ID: "measurePoisson", ComponentType: "measure", ComponentVersion: "1", Config: []byte(`{}`)},
			{ID: "measureExponential", ComponentType: "measure", ComponentVersion: "1", Config: []byte(`{}`)},
		},
		[]model.Connection{
			{ID: "poisson-to-measure", Source: model.Endpoint{NodeID: "poisson", Port: "value"}, Target: model.Endpoint{NodeID: "measurePoisson", Port: "value"}},
			{ID: "exponential-to-measure", Source: model.Endpoint{NodeID: "exponential", Port: "value"}, Target: model.Endpoint{NodeID: "measureExponential", Port: "value"}},
		},
	)
	m.Experiment.Seed = "314159"
	m.Experiment.Replications = 64
	m.Experiment.Outputs = []string{"measurePoisson/value", "measureExponential/value"}

	plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	first, err := RunMonteCarlo(context.Background(), plan, m.Experiment.Seed, m.Experiment.Replications, 1000, 20)
	if err != nil {
		t.Fatalf("first RunMonteCarlo() error = %v", err)
	}
	second, err := RunMonteCarlo(context.Background(), plan, m.Experiment.Seed, m.Experiment.Replications, 1000, 20)
	if err != nil {
		t.Fatalf("second RunMonteCarlo() error = %v", err)
	}

	if !reflect.DeepEqual(first, second) {
		t.Fatalf("seeded distributions differ:\nfirst:  %#v\nsecond: %#v", first, second)
	}
	for _, name := range []string{"measurePoisson/value", "measureExponential/value"} {
		summary := first.Summaries[name]
		if summary.Count != 64 {
			t.Fatalf("%s count = %d, want 64", name, summary.Count)
		}
	}
	if first.Summaries["measurePoisson/value"].Min < 0 {
		t.Fatalf("poisson min = %v, want >= 0", first.Summaries["measurePoisson/value"].Min)
	}
	if mean := first.Summaries["measurePoisson/value"].Mean; mean < 2.5 || mean > 5.5 {
		t.Fatalf("poisson mean = %v, want a reference-range mean near 4", mean)
	}
	if first.Summaries["measureExponential/value"].Min < 0 ||
		math.IsInf(first.Summaries["measureExponential/value"].Max, 0) ||
		math.IsNaN(first.Summaries["measureExponential/value"].Max) {
		t.Fatalf("exponential range = %v/%v, want finite non-negative values",
			first.Summaries["measureExponential/value"].Min,
			first.Summaries["measureExponential/value"].Max)
	}
	if mean := first.Summaries["measureExponential/value"].Mean; mean < 1.25 || mean > 2.75 {
		t.Fatalf("exponential mean = %v, want a reference-range mean near 2", mean)
	}
}

func TestPowerAnalysisRejectsAtNullAndStrongEffectCases(t *testing.T) {
	t.Parallel()

	runPower := func(alternative float64) float64 {
		config := []byte(fmt.Sprintf(`{"test":"one-proportion-z","nullProbability":0.5,"alternativeProbability":%g,"sampleSize":100,"significance":0.05,"sides":"two-sided"}`, alternative))
		rejections := 0
		const replications = 5000
		for i := range replications {
			rng := newStream(314159, uint64(i), "power")
			outputs, err := executeNode("power", "powerAnalysis", config, nil, rng)
			if err != nil {
				t.Fatalf("executeNode(power) error = %v", err)
			}
			value := outputs["value"].(map[string]any)
			rejections += int(value["reject"].(float64))
		}
		return float64(rejections) / replications
	}

	nullPower := runPower(0.5)
	if nullPower < 0.03 || nullPower > 0.07 {
		t.Fatalf("null rejection rate = %v, want approximately 0.05", nullPower)
	}
	strongPower := runPower(0.8)
	if strongPower < 0.95 {
		t.Fatalf("strong-effect rejection rate = %v, want at least 0.95", strongPower)
	}
}

func TestPowerAnalysisRejectsInvalidConfiguration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		config string
	}{
		{name: "unsupported test", config: `{"test":"t-test","nullProbability":0.5,"alternativeProbability":0.6,"sampleSize":100,"significance":0.05,"sides":"two-sided"}`},
		{name: "invalid probability", config: `{"test":"one-proportion-z","nullProbability":1.1,"alternativeProbability":0.6,"sampleSize":100,"significance":0.05,"sides":"two-sided"}`},
		{name: "zero sample", config: `{"test":"one-proportion-z","nullProbability":0.5,"alternativeProbability":0.6,"sampleSize":0,"significance":0.05,"sides":"two-sided"}`},
		{name: "invalid significance", config: `{"test":"one-proportion-z","nullProbability":0.5,"alternativeProbability":0.6,"sampleSize":100,"significance":1,"sides":"two-sided"}`},
		{name: "invalid sides", config: `{"test":"one-proportion-z","nullProbability":0.5,"alternativeProbability":0.6,"sampleSize":100,"significance":0.05,"sides":"lower"}`},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rng := newStream(42, 0, "power")
			if _, err := executeNode("power", "powerAnalysis", []byte(tt.config), nil, rng); err == nil {
				t.Fatalf("executeNode(power) error = nil")
			}
		})
	}
}

func TestBootstrapStatisticIsSeededAndReportsKnownData(t *testing.T) {
	t.Parallel()

	config := []byte(`{"observations":[1,2,3,4],"statistic":"mean","resamples":1000,"confidence":95}`)
	rng := newStream(314159, 0, "bootstrap")
	first, err := executeNode("bootstrap", "bootstrap", config, nil, rng)
	if err != nil {
		t.Fatalf("executeNode() error = %v", err)
	}
	rng = newStream(314159, 0, "bootstrap")
	second, err := executeNode("bootstrap", "bootstrap", config, nil, rng)
	if err != nil {
		t.Fatalf("executeNode() repeat error = %v", err)
	}

	value, ok := first["value"].(map[string]any)
	if !ok {
		t.Fatalf("bootstrap value = %#v, want result object", first["value"])
	}
	if !reflect.DeepEqual(value, second["value"]) {
		t.Fatalf("seeded bootstrap differs:\nfirst:  %#v\nsecond: %#v", value, second["value"])
	}
	if got := value["estimate"].(float64); got != 2.5 {
		t.Fatalf("estimate = %v, want 2.5", got)
	}
	lower := value["lower"].(float64)
	upper := value["upper"].(float64)
	if lower > upper || lower < 1 || upper > 4 {
		t.Fatalf("bootstrap interval = [%v,%v], want bounded percentile interval", lower, upper)
	}
	if value["method"] != "percentile-bootstrap-95" {
		t.Fatalf("method = %#v", value["method"])
	}
	if value["statistic"] != "mean" || value["sampleSize"] != 4.0 || value["resamples"] != 1000.0 {
		t.Fatalf("bootstrap metadata = %#v", value)
	}
}

func TestBootstrapMedianUsesKnownData(t *testing.T) {
	t.Parallel()

	rng := newStream(42, 0, "bootstrap")
	outputs, err := executeNode("bootstrap", "bootstrap", []byte(`{"observations":[1,9,3,7],"statistic":"median","resamples":200,"confidence":95}`), nil, rng)
	if err != nil {
		t.Fatalf("executeNode() error = %v", err)
	}
	value := outputs["value"].(map[string]any)
	if got := value["estimate"].(float64); got != 5 {
		t.Fatalf("median estimate = %v, want 5", got)
	}
	if value["statistic"] != "median" {
		t.Fatalf("statistic = %#v, want median", value["statistic"])
	}
}

func TestBootstrapStatisticRejectsInvalidConfiguration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		config  string
		wantErr string
	}{
		{name: "empty observations", config: `{"observations":[],"statistic":"mean","resamples":100,"confidence":95}`, wantErr: "observations"},
		{name: "too many observations", config: `{"observations":[` + strings.Repeat("1,", 10000) + `1],"statistic":"mean","resamples":100,"confidence":95}`, wantErr: "observations"},
		{name: "unknown statistic", config: `{"observations":[1,2],"statistic":"range","resamples":100,"confidence":95}`, wantErr: "statistic"},
		{name: "zero resamples", config: `{"observations":[1,2],"statistic":"mean","resamples":0,"confidence":95}`, wantErr: "resamples"},
		{name: "excessive resamples", config: `{"observations":[1,2],"statistic":"mean","resamples":100001,"confidence":95}`, wantErr: "resamples"},
		{name: "invalid confidence", config: `{"observations":[1,2],"statistic":"mean","resamples":100,"confidence":100.1}`, wantErr: "confidence"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rng := newStream(42, 0, "bootstrap")
			_, err := executeNode("bootstrap", "bootstrap", []byte(tt.config), nil, rng)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("executeNode() error = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestEmpiricalComponentIsSeededAndReproducible(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{
			{ID: "empirical", ComponentType: "empirical", ComponentVersion: "1", Config: []byte(`{"observations":[-2.5,1,7,12]}`)},
			{ID: "measurement", ComponentType: "measure", ComponentVersion: "1", Config: []byte(`{}`)},
		},
		[]model.Connection{
			{ID: "empirical-to-measure", Source: model.Endpoint{NodeID: "empirical", Port: "value"}, Target: model.Endpoint{NodeID: "measurement", Port: "value"}},
		},
	)
	m.Experiment.Seed = "314159"
	m.Experiment.Replications = 64
	m.Experiment.Outputs = []string{"measurement/value"}

	plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	first, err := RunMonteCarlo(context.Background(), plan, m.Experiment.Seed, m.Experiment.Replications, 1000, 20)
	if err != nil {
		t.Fatalf("first RunMonteCarlo() error = %v", err)
	}
	second, err := RunMonteCarlo(context.Background(), plan, m.Experiment.Seed, m.Experiment.Replications, 1000, 20)
	if err != nil {
		t.Fatalf("second RunMonteCarlo() error = %v", err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("seeded empirical draws differ:\nfirst:  %#v\nsecond: %#v", first, second)
	}
	summary := first.Summaries["measurement/value"]
	if summary.Count != 64 {
		t.Fatalf("empirical count = %d, want 64", summary.Count)
	}
	if summary.Min < -2.5 || summary.Max > 12 {
		t.Fatalf("empirical range = %v/%v, want observations in [-2.5,12]", summary.Min, summary.Max)
	}
}

func TestTriangularAndLognormalComponentsAreSeededAndReproducible(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{
			{ID: "triangular", ComponentType: "triangular", ComponentVersion: "1", Config: []byte(`{"minimum":1,"mode":3,"maximum":8}`)},
			{ID: "lognormal", ComponentType: "lognormal", ComponentVersion: "1", Config: []byte(`{"mu":0,"sigma":0.5}`)},
			{ID: "measureTriangular", ComponentType: "measure", ComponentVersion: "1", Config: []byte(`{}`)},
			{ID: "measureLognormal", ComponentType: "measure", ComponentVersion: "1", Config: []byte(`{}`)},
		},
		[]model.Connection{
			{ID: "triangular-to-measure", Source: model.Endpoint{NodeID: "triangular", Port: "value"}, Target: model.Endpoint{NodeID: "measureTriangular", Port: "value"}},
			{ID: "lognormal-to-measure", Source: model.Endpoint{NodeID: "lognormal", Port: "value"}, Target: model.Endpoint{NodeID: "measureLognormal", Port: "value"}},
		},
	)
	m.Experiment.Seed = "314159"
	m.Experiment.Replications = 64
	m.Experiment.Outputs = []string{"measureTriangular/value", "measureLognormal/value"}

	plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	first, err := RunMonteCarlo(context.Background(), plan, m.Experiment.Seed, m.Experiment.Replications, 1000, 20)
	if err != nil {
		t.Fatalf("first RunMonteCarlo() error = %v", err)
	}
	second, err := RunMonteCarlo(context.Background(), plan, m.Experiment.Seed, m.Experiment.Replications, 1000, 20)
	if err != nil {
		t.Fatalf("second RunMonteCarlo() error = %v", err)
	}

	if !reflect.DeepEqual(first, second) {
		t.Fatalf("seeded distributions differ:\nfirst:  %#v\nsecond: %#v", first, second)
	}
	triangular := first.Summaries["measureTriangular/value"]
	if triangular.Count != 64 || triangular.Min < 1 || triangular.Max > 8 {
		t.Fatalf("triangular summary = %#v, want 64 finite samples within [1,8]", triangular)
	}
	lognormal := first.Summaries["measureLognormal/value"]
	if lognormal.Count != 64 || lognormal.Min <= 0 ||
		math.IsInf(lognormal.Max, 0) || math.IsNaN(lognormal.Max) {
		t.Fatalf("lognormal summary = %#v, want 64 finite positive samples", lognormal)
	}
}

func TestDiscreteProbabilityComponentsAreSeededAndReproducible(t *testing.T) {
	t.Parallel()

	m := graphModel(
		[]model.Node{
			{ID: "bernoulli", ComponentType: "bernoulli", ComponentVersion: "1", Config: []byte(`{"probability":0.35}`)},
			{ID: "binomial", ComponentType: "binomial", ComponentVersion: "1", Config: []byte(`{"trials":20,"probability":0.4}`)},
			{ID: "measureBernoulli", ComponentType: "measure", ComponentVersion: "1", Config: []byte(`{}`)},
			{ID: "measureBinomial", ComponentType: "measure", ComponentVersion: "1", Config: []byte(`{}`)},
		},
		[]model.Connection{
			{ID: "b-to-m", Source: model.Endpoint{NodeID: "bernoulli", Port: "value"}, Target: model.Endpoint{NodeID: "measureBernoulli", Port: "value"}},
			{ID: "n-to-m", Source: model.Endpoint{NodeID: "binomial", Port: "value"}, Target: model.Endpoint{NodeID: "measureBinomial", Port: "value"}},
		},
	)
	m.Experiment.Seed = "314159"
	m.Experiment.Replications = 64
	m.Experiment.Outputs = []string{"measureBernoulli/value", "measureBinomial/value"}

	plan, err := NewCompiler(components.BuiltInRegistry()).Compile(m)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	first, err := RunMonteCarlo(context.Background(), plan, m.Experiment.Seed, m.Experiment.Replications, 1000, 20)
	if err != nil {
		t.Fatalf("first RunMonteCarlo() error = %v", err)
	}
	second, err := RunMonteCarlo(context.Background(), plan, m.Experiment.Seed, m.Experiment.Replications, 1000, 20)
	if err != nil {
		t.Fatalf("second RunMonteCarlo() error = %v", err)
	}

	if !reflect.DeepEqual(first, second) {
		t.Fatalf("seeded distributions differ:\nfirst:  %#v\nsecond: %#v", first, second)
	}
	for _, name := range []string{"measureBernoulli/value", "measureBinomial/value"} {
		summary := first.Summaries[name]
		if summary.Count != 64 {
			t.Fatalf("%s count = %d, want 64", name, summary.Count)
		}
	}
	if first.Summaries["measureBernoulli/value"].Min < 0 ||
		first.Summaries["measureBernoulli/value"].Max > 1 {
		t.Fatalf("bernoulli range = %v/%v, want 0/1",
			first.Summaries["measureBernoulli/value"].Min,
			first.Summaries["measureBernoulli/value"].Max)
	}
	if first.Summaries["measureBinomial/value"].Min < 0 ||
		first.Summaries["measureBinomial/value"].Max > 20 {
		t.Fatalf("binomial range = %v/%v, want 0/20",
			first.Summaries["measureBinomial/value"].Min,
			first.Summaries["measureBinomial/value"].Max)
	}
}

func TestClonePayloadDoesNotShareNestedData(t *testing.T) {
	t.Parallel()

	original := map[string]any{
		"nested": map[string]any{"value": float64(3)},
		"items":  []any{map[string]any{"value": float64(4)}},
	}
	cloned, ok := clonePayload(original).(map[string]any)
	if !ok {
		t.Fatal("clonePayload() did not preserve object")
	}

	cloned["nested"].(map[string]any)["value"] = float64(99)
	cloned["items"].([]any)[0].(map[string]any)["value"] = float64(99)

	if got := original["nested"].(map[string]any)["value"]; got != float64(3) {
		t.Fatalf("nested original changed to %v", got)
	}
	if got := original["items"].([]any)[0].(map[string]any)["value"]; got != float64(4) {
		t.Fatalf("array original changed to %v", got)
	}
}

func testRegistry(t *testing.T) *components.Registry {
	t.Helper()

	registry, err := components.NewRegistry(
		components.Descriptor{
			Type:    "source",
			Version: "1",
			Outputs: []components.PortDescriptor{{
				Name:        "value",
				Direction:   components.PortDirectionOutput,
				Kind:        components.PortKindValue,
				Schema:      &model.Schema{Type: "number"},
				Cardinality: components.CardinalityOne,
			}},
		},
		components.Descriptor{
			Type:    "target",
			Version: "1",
			Inputs: []components.PortDescriptor{{
				Name:        "left",
				Direction:   components.PortDirectionInput,
				Kind:        components.PortKindValue,
				Schema:      &model.Schema{Type: "number"},
				Cardinality: components.CardinalityOne,
			}, {
				Name:        "right",
				Direction:   components.PortDirectionInput,
				Kind:        components.PortKindValue,
				Schema:      &model.Schema{Type: "number"},
				Cardinality: components.CardinalityOne,
			}},
			Outputs: []components.PortDescriptor{{
				Name:        "value",
				Direction:   components.PortDirectionOutput,
				Kind:        components.PortKindValue,
				Schema:      &model.Schema{Type: "number"},
				Cardinality: components.CardinalityOne,
			}},
		},
		components.Descriptor{
			Type:    "loop",
			Version: "1",
			Inputs: []components.PortDescriptor{{
				Name:        "value",
				Direction:   components.PortDirectionInput,
				Kind:        components.PortKindValue,
				Schema:      &model.Schema{Type: "number"},
				Cardinality: components.CardinalityOne,
			}},
			Outputs: []components.PortDescriptor{{
				Name:        "value",
				Direction:   components.PortDirectionOutput,
				Kind:        components.PortKindValue,
				Schema:      &model.Schema{Type: "number"},
				Cardinality: components.CardinalityOne,
			}},
		},
	)
	if err != nil {
		t.Fatalf("NewRegistry() error = %v", err)
	}
	return registry
}

func graphModel(nodes []model.Node, connections []model.Connection) model.Model {
	return model.Model{
		FormatVersion: model.FormatVersion1,
		ID:            "graph",
		Name:          "Graph",
		Nodes:         nodes,
		Connections:   connections,
		Experiment: model.Experiment{
			Seed:         "1",
			Replications: 1,
			Outputs:      []string{},
		},
	}
}

func sourceNode(id string) model.Node {
	return model.Node{ID: id, ComponentType: "source", ComponentVersion: "1", Config: []byte(`{}`)}
}

func targetNode(id string) model.Node {
	return model.Node{ID: id, ComponentType: "target", ComponentVersion: "1", Config: []byte(`{}`)}
}

func loopNode(id string) model.Node {
	return model.Node{ID: id, ComponentType: "loop", ComponentVersion: "1", Config: []byte(`{}`)}
}

func connection(id, source, target string) model.Connection {
	return targetConnection(id, source, target, "value")
}

func targetConnection(id, source, target, targetPort string) model.Connection {
	return model.Connection{
		ID:     id,
		Source: model.Endpoint{NodeID: source, Port: "value"},
		Target: model.Endpoint{NodeID: target, Port: targetPort},
	}
}

func equalStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
