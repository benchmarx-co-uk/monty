package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/benchmarx-co-uk/monty/internal/model"
)

// ExecutionResult contains each replication's one-sample numerical outputs.
type ExecutionResult struct {
	Outputs map[string]map[string]any
	Scalars map[string]float64
	Paths   map[string][]float64
}

// ScalarOutputs is an explicit alias for scalar result lookup.
type ScalarOutputs = map[string]float64

// Execute executes a compiled plan for one replication.
func Execute(plan *Plan, seed string, replicationIndex uint64) (*ExecutionResult, error) {
	return executePlan(plan, seed, replicationIndex, nil, "")
}

func executePlan(plan *Plan, seed string, replicationIndex uint64, externalInputs map[string]map[string]any, scopePrefix string) (*ExecutionResult, error) {
	if plan == nil {
		return nil, fmt.Errorf("execution plan is nil")
	}
	masterSeed, err := strconv.ParseUint(seed, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("experiment seed must be an unsigned 64-bit decimal string")
	}

	outputs := make(map[string]map[string]any)
	scalars := make(map[string]float64)
	paths := make(map[string][]float64)
	for _, node := range plan.Nodes {
		inputs := make(map[string]any)
		if externalInputs != nil {
			for port, value := range externalInputs[node.ID] {
				inputs[port] = clonePayload(value)
			}
		}
		for _, connection := range plan.Connections {
			if connection.TargetNode != node.ID {
				continue
			}
			value, exists := outputs[connection.SourceNode][connection.SourcePort]
			if !exists {
				return nil, fmt.Errorf("node %q: missing input %q", node.ID, connection.TargetPort)
			}
			if connection.Selector != "" {
				value, err = resolvePayloadSelector(value, connection.Selector)
				if err != nil {
					return nil, fmt.Errorf("connection %q: %w", connection.ID, err)
				}
			}
			inputs[connection.TargetPort] = clonePayload(value)
		}

		var nodeOutputs map[string]any
		var err error
		if node.Submodel != nil {
			nodeOutputs, err = executeSubmodelNode(node, inputs, masterSeed, replicationIndex, scopePrefix)
		} else {
			rng := newStream(masterSeed, replicationIndex, scopePrefix+node.ID)
			nodeOutputs, err = executeNodeWithCorrelationsAndGrid(node.ID, node.Descriptor.Type, node.Config, inputs, rng, plan.Correlations, plan.TimeSeries)
		}
		if err != nil {
			return nil, err
		}
		outputs[node.ID] = nodeOutputs
		for port, value := range nodeOutputs {
			if number, ok := value.(float64); ok {
				scalars[node.ID+"/"+port] = number
			}
			if values, ok := value.([]float64); ok {
				paths[node.ID+"/"+port] = append([]float64(nil), values...)
			}
		}
	}
	return &ExecutionResult{Outputs: outputs, Scalars: scalars, Paths: paths}, nil
}

func executeSubmodelNode(node NodePlan, inputs map[string]any, masterSeed uint64, replicationIndex uint64, scopePrefix string) (map[string]any, error) {
	externalInputs := make(map[string]map[string]any)
	for _, binding := range node.SubmodelInputs {
		value, exists := inputs[binding.Name]
		if !exists {
			return nil, fmt.Errorf("node %q: required submodel input %q is unconnected", node.ID, binding.Name)
		}
		if externalInputs[binding.NodeID] == nil {
			externalInputs[binding.NodeID] = make(map[string]any)
		}
		externalInputs[binding.NodeID][binding.Port] = clonePayload(value)
	}

	seed := strconv.FormatUint(masterSeed, 10)
	result, err := executePlan(node.Submodel, seed, replicationIndex, externalInputs, scopePrefix+node.ID+"/")
	if err != nil {
		return nil, fmt.Errorf("node %q: submodel execution: %w", node.ID, err)
	}
	outputs := make(map[string]any, len(node.SubmodelOutputs))
	for _, binding := range node.SubmodelOutputs {
		value, exists := result.Outputs[binding.NodeID][binding.Port]
		if !exists {
			return nil, fmt.Errorf("node %q: submodel output %q has no value", node.ID, binding.Name)
		}
		outputs[binding.Name] = clonePayload(value)
	}
	return outputs, nil
}

// Execute runs this plan for one replication.
func (p *Plan) Execute(seed string, replicationIndex uint64) (*ExecutionResult, error) {
	return Execute(p, seed, replicationIndex)
}

func executeNode(nodeID, componentType string, config []byte, inputs map[string]any, rng *splitMix64) (map[string]any, error) {
	return executeNodeWithCorrelations(nodeID, componentType, config, inputs, rng, nil)
}

func executeNodeWithCorrelations(nodeID, componentType string, config []byte, inputs map[string]any, rng *splitMix64, correlations []model.Correlation) (map[string]any, error) {
	return executeNodeWithCorrelationsAndGrid(nodeID, componentType, config, inputs, rng, correlations, nil)
}

func executeNodeWithCorrelationsAndGrid(nodeID, componentType string, config []byte, inputs map[string]any, rng *splitMix64, correlations []model.Correlation, timeSeries *model.TimeSeries) (map[string]any, error) {
	switch componentType {
	case "constant":
		value, err := configNumber(config, "value")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		return map[string]any{"value": value}, nil
	case "uniform":
		minimum, err := configNumber(config, "minimum")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		maximum, err := configNumber(config, "maximum")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		if minimum > maximum {
			return nil, fmt.Errorf("node %q: uniform minimum must not exceed maximum", nodeID)
		}
		fraction := rng.Float64()
		return map[string]any{"value": minimum + (maximum-minimum)*fraction}, nil
	case "add":
		left, err := requiredNumber(nodeID, "left", inputs)
		if err != nil {
			return nil, err
		}
		right, err := requiredNumber(nodeID, "right", inputs)
		if err != nil {
			return nil, err
		}
		value := left + right
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return nil, fmt.Errorf("node %q: add result must be finite", nodeID)
		}
		return map[string]any{"value": value}, nil
	case "multiply":
		left, err := requiredNumber(nodeID, "left", inputs)
		if err != nil {
			return nil, err
		}
		right, err := requiredNumber(nodeID, "right", inputs)
		if err != nil {
			return nil, err
		}
		value := left * right
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return nil, fmt.Errorf("node %q: multiply result must be finite", nodeID)
		}
		return map[string]any{"value": value}, nil
	case "normal":
		mean, err := configNumber(config, "mean")
		if err != nil {
			if strings.Contains(err.Error(), "mean is required") {
				mean = 0
			} else {
				return nil, fmt.Errorf("node %q: %w", nodeID, err)
			}
		}
		stddev, err := configNumber(config, "stddev")
		if err != nil {
			if !strings.Contains(err.Error(), "stddev is required") {
				return nil, fmt.Errorf("node %q: %w", nodeID, err)
			}
			stddev, err = configNumber(config, "standardDeviation")
			if err != nil {
				stddev, err = configNumber(config, "sigma")
				if err != nil {
					return nil, fmt.Errorf("node %q: stddev is required", nodeID)
				}
			}
		}
		if stddev < 0 {
			return nil, fmt.Errorf("node %q: stddev must not be negative", nodeID)
		}
		value := mean
		if stddev != 0 {
			value += stddev * normalFloat64(rng)
		}
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return nil, fmt.Errorf("node %q: normal result must be finite", nodeID)
		}
		return map[string]any{"value": value}, nil
	case "correlatedNormal":
		correlationName, err := configString(config, "correlation")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		var correlation *model.Correlation
		for i := range correlations {
			if correlations[i].Name == correlationName {
				correlation = &correlations[i]
				break
			}
		}
		if correlation == nil {
			return nil, fmt.Errorf("node %q: unknown correlation %q", nodeID, correlationName)
		}
		means, err := configNumberArray(config, "means", model.MaxCorrelationInputs)
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		stddevs, err := configNumberArray(config, "stddevs", model.MaxCorrelationInputs)
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		n := len(correlation.Inputs)
		if len(means) != n {
			return nil, fmt.Errorf("node %q: means length must match correlation %q input count %d", nodeID, correlationName, n)
		}
		if len(stddevs) != n {
			return nil, fmt.Errorf("node %q: stddevs length must match correlation %q input count %d", nodeID, correlationName, n)
		}
		for i := range n {
			if math.IsNaN(means[i]) || math.IsInf(means[i], 0) {
				return nil, fmt.Errorf("node %q: means[%d] must be finite", nodeID, i)
			}
			if math.IsNaN(stddevs[i]) || math.IsInf(stddevs[i], 0) || stddevs[i] < 0 {
				return nil, fmt.Errorf("node %q: stddevs[%d] must be finite and non-negative", nodeID, i)
			}
		}
		eigenvectors, eigenvalues, err := symmetricEigenDecomposition(correlation.Matrix)
		if err != nil {
			return nil, fmt.Errorf("node %q: correlation factorization: %w", nodeID, err)
		}
		value := make(map[string]any, n)
		z := make([]float64, n)
		for i := range n {
			z[i] = normalFloat64(rng)
		}
		for i := range n {
			standard := 0.0
			for j := range n {
				standard += eigenvectors[i][j] * math.Sqrt(math.Max(eigenvalues[j], 0)) * z[j]
			}
			draw := means[i] + stddevs[i]*standard
			if math.IsNaN(draw) || math.IsInf(draw, 0) {
				return nil, fmt.Errorf("node %q: correlatedNormal result must be finite", nodeID)
			}
			value[correlation.Inputs[i]] = draw
		}
		return map[string]any{"value": value}, nil
	case "bernoulli":
		probability, err := configNumber(config, "probability")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		if probability < 0 || probability > 1 {
			return nil, fmt.Errorf("node %q: probability must be between 0 and 1", nodeID)
		}
		value := float64(0)
		if probability > 0 && (probability == 1 || rng.Float64() < probability) {
			value = 1
		}
		return map[string]any{"value": value}, nil
	case "binomial":
		trials, err := configInteger(config, "trials")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		if trials < 0 || trials > 100000 {
			return nil, fmt.Errorf("node %q: trials must be between 0 and 100000", nodeID)
		}
		probability, err := configNumber(config, "probability")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		if probability < 0 || probability > 1 {
			return nil, fmt.Errorf("node %q: probability must be between 0 and 1", nodeID)
		}
		successes := 0
		if probability > 0 {
			for i := 0; i < trials; i++ {
				if probability == 1 || rng.Float64() < probability {
					successes++
				}
			}
		}
		return map[string]any{"value": float64(successes)}, nil
	case "poisson":
		lambda, err := configInteger(config, "lambda")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		if lambda < 0 || lambda > 100000 {
			return nil, fmt.Errorf("node %q: lambda must be an integer between 0 and 100000", nodeID)
		}
		if lambda == 0 {
			return map[string]any{"value": float64(0)}, nil
		}
		limit := math.Exp(-float64(lambda))
		product := 1.0
		count := 0
		for {
			product *= rng.Float64()
			if product <= limit {
				break
			}
			count++
			if count > 100000 {
				return nil, fmt.Errorf("node %q: poisson draw exceeded the bounded operation limit", nodeID)
			}
		}
		return map[string]any{"value": float64(count)}, nil
	case "exponential":
		rate, err := configNumber(config, "rate")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		if math.IsNaN(rate) || math.IsInf(rate, 0) || rate <= 0 || rate > 1000000 {
			return nil, fmt.Errorf("node %q: rate must be finite and between 0 and 1000000", nodeID)
		}
		u := rng.Float64()
		value := -math.Log1p(-u) / rate
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
			return nil, fmt.Errorf("node %q: exponential result must be finite and non-negative", nodeID)
		}
		return map[string]any{"value": value}, nil
	case "triangular":
		minimum, err := configNumber(config, "minimum")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		mode, err := configNumber(config, "mode")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		maximum, err := configNumber(config, "maximum")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		if math.IsNaN(minimum) || math.IsInf(minimum, 0) || math.Abs(minimum) > 1000000 ||
			math.IsNaN(mode) || math.IsInf(mode, 0) || math.Abs(mode) > 1000000 ||
			math.IsNaN(maximum) || math.IsInf(maximum, 0) || math.Abs(maximum) > 1000000 {
			return nil, fmt.Errorf("node %q: triangular parameters must be finite and bounded to 1000000", nodeID)
		}
		if minimum > mode || mode > maximum {
			return nil, fmt.Errorf("node %q: triangular mode must satisfy minimum <= mode <= maximum", nodeID)
		}
		var value float64
		if minimum == maximum {
			value = minimum
		} else {
			u := rng.Float64()
			span := maximum - minimum
			cutoff := (mode - minimum) / span
			if u < cutoff {
				if cutoff == 0 {
					value = mode
				} else {
					value = minimum + math.Sqrt(u*span*(mode-minimum))
				}
			} else {
				if cutoff == 1 {
					value = mode
				} else {
					value = maximum - math.Sqrt((1-u)*span*(maximum-mode))
				}
			}
		}
		if math.IsNaN(value) || math.IsInf(value, 0) || value < minimum || value > maximum {
			return nil, fmt.Errorf("node %q: triangular result must be finite and within bounds", nodeID)
		}
		return map[string]any{"value": value}, nil
	case "lognormal":
		mu, err := configNumber(config, "mu")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		sigma, err := configNumber(config, "sigma")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		if math.IsNaN(mu) || math.IsInf(mu, 0) || mu < -709 || mu > 709 {
			return nil, fmt.Errorf("node %q: mu must be finite and between -709 and 709", nodeID)
		}
		if math.IsNaN(sigma) || math.IsInf(sigma, 0) || sigma < 0 || sigma > 100 {
			return nil, fmt.Errorf("node %q: sigma must be finite and between 0 and 100", nodeID)
		}
		value := math.Exp(mu)
		if sigma != 0 {
			value = math.Exp(mu + sigma*normalFloat64(rng))
		}
		if math.IsNaN(value) || math.IsInf(value, 0) || value <= 0 {
			return nil, fmt.Errorf("node %q: lognormal result must be finite and positive", nodeID)
		}
		return map[string]any{"value": value}, nil
	case "empirical":
		observations, err := configNumberArray(config, "observations", 10000)
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		if len(observations) == 0 {
			return nil, fmt.Errorf("node %q: observations must contain at least one value", nodeID)
		}
		index := int(rng.Float64() * float64(len(observations)))
		if index >= len(observations) {
			index = len(observations) - 1
		}
		return map[string]any{"value": observations[index]}, nil
	case "powerAnalysis":
		testName, err := configString(config, "test")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		if testName != "one-proportion-z" {
			return nil, fmt.Errorf("node %q: test must be \"one-proportion-z\"", nodeID)
		}
		nullProbability, err := configNumber(config, "nullProbability")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		alternativeProbability, err := configNumber(config, "alternativeProbability")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		sampleSize, err := configInteger(config, "sampleSize")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		significance, err := configNumber(config, "significance")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		sides, err := configString(config, "sides")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		if nullProbability < 0 || nullProbability > 1 || math.IsNaN(nullProbability) || math.IsInf(nullProbability, 0) {
			return nil, fmt.Errorf("node %q: nullProbability must be finite and between 0 and 1", nodeID)
		}
		if alternativeProbability < 0 || alternativeProbability > 1 || math.IsNaN(alternativeProbability) || math.IsInf(alternativeProbability, 0) {
			return nil, fmt.Errorf("node %q: alternativeProbability must be finite and between 0 and 1", nodeID)
		}
		if sampleSize < 1 || sampleSize > 100000 {
			return nil, fmt.Errorf("node %q: sampleSize must be between 1 and 100000", nodeID)
		}
		if significance <= 0 || significance >= 1 || math.IsNaN(significance) || math.IsInf(significance, 0) {
			return nil, fmt.Errorf("node %q: significance must be finite and greater than 0 and less than 1", nodeID)
		}
		if sides != "two-sided" && sides != "one-sided-greater" {
			return nil, fmt.Errorf("node %q: sides must be \"two-sided\" or \"one-sided-greater\"", nodeID)
		}
		criticalProbability := 1 - significance
		if sides == "two-sided" {
			criticalProbability = 1 - significance/2
		}
		criticalValue, err := inverseNormalCDF(criticalProbability)
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		successes := 0
		for i := 0; i < sampleSize; i++ {
			if alternativeProbability > 0 && (alternativeProbability == 1 || rng.Float64() < alternativeProbability) {
				successes++
			}
		}
		sampleProbability := float64(successes) / float64(sampleSize)
		variance := nullProbability * (1 - nullProbability)
		if variance <= 0 {
			return nil, fmt.Errorf("node %q: nullProbability must produce a positive variance", nodeID)
		}
		z := (sampleProbability - nullProbability) / math.Sqrt(variance/float64(sampleSize))
		rejected := false
		rejectionRule := ""
		if sides == "two-sided" {
			rejected = math.Abs(z) > criticalValue
			rejectionRule = fmt.Sprintf("|z| > %g", criticalValue)
		} else {
			rejected = z > criticalValue
			rejectionRule = fmt.Sprintf("z > %g", criticalValue)
		}
		reject := float64(0)
		if rejected {
			reject = 1
		}
		return map[string]any{"value": map[string]any{
			"reject":                 reject,
			"test":                   testName,
			"nullProbability":        nullProbability,
			"alternativeProbability": alternativeProbability,
			"effectSize":             alternativeProbability - nullProbability,
			"sampleSize":             float64(sampleSize),
			"significance":           significance,
			"sides":                  sides,
			"criticalValue":          criticalValue,
			"rejectionRule":          rejectionRule,
		}}, nil
	case "bootstrap":
		observations, err := configNumberArray(config, "observations", 10000)
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		if len(observations) == 0 {
			return nil, fmt.Errorf("node %q: observations must contain at least one value", nodeID)
		}
		for i, observation := range observations {
			if math.Abs(observation) > 1_000_000_000_000 {
				return nil, fmt.Errorf("node %q: observations[%d] must be bounded", nodeID, i)
			}
		}
		statistic, err := configString(config, "statistic")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		if statistic != "mean" && statistic != "median" {
			return nil, fmt.Errorf("node %q: statistic must be \"mean\" or \"median\"", nodeID)
		}
		resamples, err := configInteger(config, "resamples")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		if resamples < 1 || resamples > 100000 {
			return nil, fmt.Errorf("node %q: resamples must be between 1 and 100000", nodeID)
		}
		confidence, err := configNumber(config, "confidence")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		if confidence <= 0 || confidence > 100 {
			return nil, fmt.Errorf("node %q: confidence must be greater than 0 and at most 100", nodeID)
		}
		estimate := bootstrapStatistic(observations, statistic)
		draws := make([]float64, resamples)
		for i := range resamples {
			sample := make([]float64, len(observations))
			for j := range sample {
				index := int(rng.Float64() * float64(len(observations)))
				if index >= len(observations) {
					index = len(observations) - 1
				}
				sample[j] = observations[index]
			}
			draws[i] = bootstrapStatistic(sample, statistic)
			if math.IsNaN(draws[i]) || math.IsInf(draws[i], 0) {
				return nil, fmt.Errorf("node %q: bootstrap statistic must be finite", nodeID)
			}
		}
		sort.Float64s(draws)
		tail := (100 - confidence) / 200
		lower := bootstrapQuantile(draws, tail)
		upper := bootstrapQuantile(draws, 1-tail)
		return map[string]any{"value": map[string]any{
			"estimate":   estimate,
			"lower":      lower,
			"upper":      upper,
			"method":     fmt.Sprintf("percentile-bootstrap-%g", confidence),
			"statistic":  statistic,
			"sampleSize": float64(len(observations)),
			"resamples":  float64(resamples),
		}}, nil
	case "randomWalk", "geometricBrownian":
		initial, drift, volatility, err := configProcessParameters(config)
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		if math.IsNaN(initial) || math.IsInf(initial, 0) || math.Abs(initial) > 1_000_000_000_000 {
			return nil, fmt.Errorf("node %q: initial must be finite and bounded", nodeID)
		}
		if math.IsNaN(drift) || math.IsInf(drift, 0) || math.Abs(drift) > 1_000_000_000_000 {
			return nil, fmt.Errorf("node %q: drift must be finite and bounded", nodeID)
		}
		if math.IsNaN(volatility) || math.IsInf(volatility, 0) || volatility < 0 || volatility > 1_000_000 {
			return nil, fmt.Errorf("node %q: volatility must be finite, non-negative and bounded to 1000000", nodeID)
		}
		if timeSeries == nil {
			return nil, fmt.Errorf("node %q: %s requires a valid timeSeries grid", nodeID, componentType)
		}
		if componentType == "geometricBrownian" && initial <= 0 {
			return nil, fmt.Errorf("node %q: geometricBrownian initial must be positive", nodeID)
		}
		times := timeSeries.Grid()
		if len(times) == 0 {
			return nil, fmt.Errorf("node %q: timeSeries grid is empty", nodeID)
		}
		values := make([]float64, len(times))
		values[0] = initial
		value := initial
		for i := 1; i < len(times); i++ {
			dt := times[i] - times[i-1]
			if dt <= 0 || math.IsNaN(dt) || math.IsInf(dt, 0) {
				return nil, fmt.Errorf("node %q: timeSeries step must be positive and finite", nodeID)
			}
			z := normalFloat64(rng)
			if componentType == "randomWalk" {
				value += drift*dt + volatility*math.Sqrt(dt)*z
			} else {
				logReturn := (drift-0.5*volatility*volatility)*dt + volatility*math.Sqrt(dt)*z
				value *= math.Exp(logReturn)
			}
			if math.IsNaN(value) || math.IsInf(value, 0) {
				return nil, fmt.Errorf("node %q: %s result must be finite", nodeID, componentType)
			}
			if componentType == "geometricBrownian" && value <= 0 {
				return nil, fmt.Errorf("node %q: geometricBrownian result must be positive", nodeID)
			}
			values[i] = value
		}
		return map[string]any{"value": values}, nil
	case "meanReverting":
		initial, speed, longRun, volatility, err := configMeanRevertingParameters(config)
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		if math.IsNaN(initial) || math.IsInf(initial, 0) || math.Abs(initial) > 1_000_000_000_000 {
			return nil, fmt.Errorf("node %q: initial must be finite and bounded", nodeID)
		}
		if math.IsNaN(speed) || math.IsInf(speed, 0) || speed < 0 || speed > 1_000_000 {
			return nil, fmt.Errorf("node %q: speed must be finite, non-negative and bounded to 1000000", nodeID)
		}
		if math.IsNaN(longRun) || math.IsInf(longRun, 0) || math.Abs(longRun) > 1_000_000_000_000 {
			return nil, fmt.Errorf("node %q: longRun must be finite and bounded", nodeID)
		}
		if math.IsNaN(volatility) || math.IsInf(volatility, 0) || volatility < 0 || volatility > 1_000_000 {
			return nil, fmt.Errorf("node %q: volatility must be finite, non-negative and bounded to 1000000", nodeID)
		}
		if timeSeries == nil {
			return nil, fmt.Errorf("node %q: meanReverting requires a valid timeSeries grid", nodeID)
		}
		times := timeSeries.Grid()
		if len(times) == 0 {
			return nil, fmt.Errorf("node %q: timeSeries grid is empty", nodeID)
		}
		values := make([]float64, len(times))
		values[0] = initial
		value := initial
		for i := 1; i < len(times); i++ {
			dt := times[i] - times[i-1]
			if dt <= 0 || math.IsNaN(dt) || math.IsInf(dt, 0) {
				return nil, fmt.Errorf("node %q: timeSeries step must be positive and finite", nodeID)
			}
			var increment float64
			if speed == 0 {
				increment = volatility * math.Sqrt(dt) * normalFloat64(rng)
			} else {
				decay := math.Exp(-speed * dt)
				conditionalVariance := (-math.Expm1(-2 * speed * dt)) / (2 * speed)
				increment = longRun + (value-longRun)*decay
				increment += volatility * math.Sqrt(conditionalVariance) * normalFloat64(rng)
				increment -= value
			}
			value += increment
			if math.IsNaN(value) || math.IsInf(value, 0) {
				return nil, fmt.Errorf("node %q: meanReverting result must be finite", nodeID)
			}
			values[i] = value
		}
		return map[string]any{"value": values}, nil
	case "portfolio":
		params, err := configPortfolioParameters(config)
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		correlationName, err := configString(config, "correlation")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		var correlation *model.Correlation
		for i := range correlations {
			if correlations[i].Name == correlationName {
				correlation = &correlations[i]
				break
			}
		}
		if correlation == nil {
			return nil, fmt.Errorf("node %q: unknown correlation %q", nodeID, correlationName)
		}
		n := len(correlation.Inputs)
		if len(params.Weights) != n || len(params.Initials) != n || len(params.Drifts) != n || len(params.Volatilities) != n {
			return nil, fmt.Errorf("node %q: weights, initials, drifts and volatilities must match correlation %q input count %d", nodeID, correlationName, n)
		}
		if timeSeries == nil {
			return nil, fmt.Errorf("node %q: portfolio requires a valid timeSeries grid", nodeID)
		}
		times := timeSeries.Grid()
		if len(times) == 0 {
			return nil, fmt.Errorf("node %q: timeSeries grid is empty", nodeID)
		}
		eigenvectors, eigenvalues, err := symmetricEigenDecomposition(correlation.Matrix)
		if err != nil {
			return nil, fmt.Errorf("node %q: correlation factorization: %w", nodeID, err)
		}

		assetValues := append([]float64(nil), params.Initials...)
		portfolioValues := make([]float64, len(times))
		portfolioValues[0] = params.InitialValue
		portfolioValue := params.InitialValue
		for i := 1; i < len(times); i++ {
			dt := times[i] - times[i-1]
			if dt <= 0 || math.IsNaN(dt) || math.IsInf(dt, 0) {
				return nil, fmt.Errorf("node %q: timeSeries step must be positive and finite", nodeID)
			}
			z := make([]float64, n)
			for j := range n {
				z[j] = normalFloat64(rng)
			}
			standard := make([]float64, n)
			for j := range n {
				for k := range n {
					standard[j] += eigenvectors[j][k] * math.Sqrt(math.Max(eigenvalues[k], 0)) * z[k]
				}
			}

			relativeReturns := make([]float64, n)
			for j := range n {
				previous := assetValues[j]
				logReturn := (params.Drifts[j]-0.5*params.Volatilities[j]*params.Volatilities[j])*dt + params.Volatilities[j]*math.Sqrt(dt)*standard[j]
				assetValues[j] *= math.Exp(logReturn)
				if math.IsNaN(assetValues[j]) || math.IsInf(assetValues[j], 0) || assetValues[j] <= 0 {
					return nil, fmt.Errorf("node %q: portfolio asset result must be finite and positive", nodeID)
				}
				relativeReturns[j] = assetValues[j] / previous
			}

			if params.Rebalance == "constant" {
				multiplier := 0.0
				for j := range n {
					multiplier += params.Weights[j] * relativeReturns[j]
				}
				portfolioValue *= multiplier
			} else {
				portfolioValue = params.InitialValue
				for j := range n {
					portfolioValue += params.InitialValue * params.Weights[j] * (assetValues[j]/params.Initials[j] - 1)
				}
			}
			if math.IsNaN(portfolioValue) || math.IsInf(portfolioValue, 0) || portfolioValue <= 0 {
				return nil, fmt.Errorf("node %q: portfolio value must be finite and positive", nodeID)
			}
			portfolioValues[i] = portfolioValue
		}
		return map[string]any{
			"value":    portfolioValue,
			"path":     portfolioValues,
			"drawdown": maximumPortfolioDrawdown(portfolioValues),
			"loss":     params.InitialValue - portfolioValue,
		}, nil
	case "discountedCashFlow":
		times, err := configNumberArray(config, "times", 10000)
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		amounts, err := configNumberArray(config, "amounts", 10000)
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		rate, err := configNumber(config, "discountRate")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		compounding, err := configString(config, "compounding")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		if len(times) != len(amounts) {
			return nil, fmt.Errorf("node %q: times and amounts must have equal lengths", nodeID)
		}
		if len(times) == 0 {
			return nil, fmt.Errorf("node %q: times and amounts must not be empty", nodeID)
		}
		if math.IsNaN(rate) || math.IsInf(rate, 0) || math.Abs(rate) > 1000000 {
			return nil, fmt.Errorf("node %q: discountRate must be finite and bounded", nodeID)
		}
		if compounding != "annual" && compounding != "continuous" {
			return nil, fmt.Errorf("node %q: compounding must be \"annual\" or \"continuous\"", nodeID)
		}
		if compounding == "annual" && rate <= -1 {
			return nil, fmt.Errorf("node %q: discountRate must be greater than -1 for annual compounding", nodeID)
		}

		presentValue := 0.0
		previousTime := -1.0
		for i := range times {
			time := times[i]
			amount := amounts[i]
			if math.IsNaN(time) || math.IsInf(time, 0) || time < 0 || time > 1000000000 {
				return nil, fmt.Errorf("node %q: times[%d] must be finite, non-negative and bounded", nodeID, i)
			}
			if i > 0 && time <= previousTime {
				return nil, fmt.Errorf("node %q: times must be strictly increasing", nodeID)
			}
			previousTime = time
			if math.IsNaN(amount) || math.IsInf(amount, 0) || math.Abs(amount) > 1000000000000 {
				return nil, fmt.Errorf("node %q: amounts[%d] must be finite and bounded", nodeID, i)
			}
			var discounted float64
			if compounding == "annual" {
				discounted = amount / math.Pow(1+rate, time)
			} else {
				discounted = amount * math.Exp(-rate*time)
			}
			if math.IsNaN(discounted) || math.IsInf(discounted, 0) {
				return nil, fmt.Errorf("node %q: discounted cash flow result must be finite", nodeID)
			}
			presentValue += discounted
		}
		if math.IsNaN(presentValue) || math.IsInf(presentValue, 0) || math.Abs(presentValue) > 100000000000000 {
			return nil, fmt.Errorf("node %q: present value must be finite and bounded", nodeID)
		}
		return map[string]any{"value": presentValue}, nil
	case "europeanOption":
		params, err := configEuropeanOptionParameters(config)
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		z := normalFloat64(rng)
		logTerminal := (params.RiskFreeRate-params.DividendYield-0.5*params.Volatility*params.Volatility)*params.Maturity +
			params.Volatility*math.Sqrt(params.Maturity)*z
		terminalSpot := params.Spot * math.Exp(logTerminal)
		if math.IsNaN(terminalSpot) || math.IsInf(terminalSpot, 0) || terminalSpot <= 0 || terminalSpot > 1_000_000_000_000 {
			return nil, fmt.Errorf("node %q: terminal spot must be finite, positive and bounded", nodeID)
		}
		payoff := 0.0
		if params.OptionType == "call" {
			payoff = math.Max(terminalSpot-params.Strike, 0)
		} else {
			payoff = math.Max(params.Strike-terminalSpot, 0)
		}
		discountedPayoff := payoff
		if params.Compounding == "annual" {
			discountedPayoff = payoff / math.Pow(1+params.RiskFreeRate, params.Maturity)
		} else {
			discountedPayoff = payoff * math.Exp(-params.RiskFreeRate*params.Maturity)
		}
		if math.IsNaN(discountedPayoff) || math.IsInf(discountedPayoff, 0) || discountedPayoff < 0 || discountedPayoff > 1_000_000_000_000 {
			return nil, fmt.Errorf("node %q: discounted payoff must be finite, non-negative and bounded", nodeID)
		}
		return map[string]any{
			"value":        discountedPayoff,
			"payoff":       payoff,
			"terminalSpot": terminalSpot,
		}, nil
	case "inventory":
		params, err := configInventoryParameters(config)
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		if timeSeries == nil {
			return nil, fmt.Errorf("node %q: inventory requires a valid timeSeries grid", nodeID)
		}
		times := timeSeries.Grid()
		if len(times) == 0 {
			return nil, fmt.Errorf("node %q: timeSeries grid is empty", nodeID)
		}

		stock := params.InitialStock
		pending := make(map[int]float64)
		pendingCount := 0
		stockout := 0.0
		balance := make([]float64, len(times))
		balance[0] = stock

		for i := 1; i < len(times); i++ {
			if arrived := pending[i]; arrived != 0 {
				stock += arrived
				pendingCount--
				delete(pending, i)
			}

			demand, err := inventoryDemand(params.Demand, rng)
			if err != nil {
				return nil, fmt.Errorf("node %q: %w", nodeID, err)
			}
			if demand > stock {
				stockout = 1
				stock = 0
			} else {
				stock -= demand
			}
			if math.IsNaN(stock) || math.IsInf(stock, 0) || stock < 0 {
				return nil, fmt.Errorf("node %q: stock balance must be finite and non-negative", nodeID)
			}

			inventoryPosition := stock + pendingTotal(pending)
			shouldOrder := inventoryPosition <= params.ReorderPoint
			if shouldOrder && (params.ReorderPolicy == "continuous" || pendingCount == 0) {
				due := i + params.LeadTime
				if due >= len(times) {
					// Orders beyond the horizon remain pending and do not affect the balance.
				} else if params.LeadTime == 0 {
					stock += params.OrderQuantity
				} else {
					pending[due] += params.OrderQuantity
					pendingCount++
				}
			}
			balance[i] = stock
		}

		return map[string]any{
			"endingStock":         stock,
			"stockBalance":        balance,
			"stockout":            stockout,
			"stockoutProbability": stockout,
		}, nil
	case "compare":
		left, err := requiredNumber(nodeID, "left", inputs)
		if err != nil {
			return nil, err
		}
		right, err := requiredNumber(nodeID, "right", inputs)
		if err != nil {
			return nil, err
		}
		operator, err := configString(config, "operator")
		if err != nil {
			operator, err = configString(config, "mode")
			if err != nil {
				operator = "eq"
			}
		}
		var matched bool
		switch operator {
		case "eq", "equal", "equals", "==":
			matched = left == right
		case "ne", "notEqual", "not_equal", "!=":
			matched = left != right
		case "lt", "lessThan", "less_than", "<":
			matched = left < right
		case "lte", "lessThanOrEqual", "less_than_or_equal", "<=":
			matched = left <= right
		case "gt", "greaterThan", "greater_than", ">":
			matched = left > right
		case "gte", "greaterThanOrEqual", "greater_than_or_equal", ">=":
			matched = left >= right
		default:
			return nil, fmt.Errorf("node %q: unsupported compare operator %q", nodeID, operator)
		}
		value := float64(0)
		if matched {
			value = 1
		}
		return map[string]any{"value": value}, nil
	case "conditional":
		condition, err := requiredNumber(nodeID, "condition", inputs)
		if err != nil {
			return nil, err
		}
		trueValue, err := requiredNumberFromNames(nodeID, inputs, "trueValue", "whenTrue", "ifTrue")
		if err != nil {
			return nil, err
		}
		falseValue, err := requiredNumberFromNames(nodeID, inputs, "falseValue", "whenFalse", "ifFalse")
		if err != nil {
			return nil, err
		}
		value := falseValue
		if condition != 0 {
			value = trueValue
		}
		return map[string]any{"value": value}, nil
	case "measure":
		value, err := requiredNumber(nodeID, "value", inputs)
		if err != nil {
			return nil, err
		}
		return map[string]any{"value": value}, nil
	default:
		return nil, fmt.Errorf("node %q: unsupported numerical component %q", nodeID, componentType)
	}
}

func maximumPortfolioDrawdown(path []float64) float64 {
	if len(path) == 0 {
		return 0
	}
	peak := path[0]
	maximum := 0.0
	for _, value := range path {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return 0
		}
		if value > peak {
			peak = value
			continue
		}
		if peak > 0 {
			drawdown := (peak - value) / peak
			if drawdown > maximum {
				maximum = drawdown
			}
		}
	}
	return maximum
}

type europeanOptionParameters struct {
	OptionType    string
	Spot          float64
	Strike        float64
	Maturity      float64
	RiskFreeRate  float64
	DividendYield float64
	Volatility    float64
	Compounding   string
}

func configEuropeanOptionParameters(config []byte) (europeanOptionParameters, error) {
	optionType, err := configStringFromNames(config, "optionType", "type", "kind")
	if err != nil {
		return europeanOptionParameters{}, err
	}
	spot, err := configNumberFromNames(config, "spot", "initial")
	if err != nil {
		return europeanOptionParameters{}, err
	}
	strike, err := configNumber(config, "strike")
	if err != nil {
		return europeanOptionParameters{}, err
	}
	maturity, err := configNumber(config, "maturity")
	if err != nil {
		return europeanOptionParameters{}, err
	}
	riskFreeRate, err := configNumberFromNames(config, "riskFreeRate", "discountRate")
	if err != nil {
		return europeanOptionParameters{}, err
	}
	dividendYield, err := configOptionalNumber(config, "dividendYield", 0)
	if err != nil {
		return europeanOptionParameters{}, err
	}
	volatility, err := configNumber(config, "volatility")
	if err != nil {
		return europeanOptionParameters{}, err
	}
	compounding, err := configStringFromNames(config, "compounding")
	if err != nil {
		compounding = "continuous"
	}

	if optionType != "call" && optionType != "put" {
		return europeanOptionParameters{}, fmt.Errorf("optionType must be \"call\" or \"put\"")
	}
	if math.IsNaN(spot) || math.IsInf(spot, 0) || spot <= 0 || spot > 1_000_000_000_000 {
		return europeanOptionParameters{}, fmt.Errorf("spot must be finite, positive and bounded")
	}
	if math.IsNaN(strike) || math.IsInf(strike, 0) || strike <= 0 || strike > 1_000_000_000_000 {
		return europeanOptionParameters{}, fmt.Errorf("strike must be finite, positive and bounded")
	}
	if math.IsNaN(maturity) || math.IsInf(maturity, 0) || maturity <= 0 || maturity > 1_000_000 {
		return europeanOptionParameters{}, fmt.Errorf("maturity must be finite, positive and bounded")
	}
	if math.IsNaN(riskFreeRate) || math.IsInf(riskFreeRate, 0) || math.Abs(riskFreeRate) > 1_000_000 {
		return europeanOptionParameters{}, fmt.Errorf("riskFreeRate must be finite and bounded")
	}
	if math.IsNaN(dividendYield) || math.IsInf(dividendYield, 0) || math.Abs(dividendYield) > 1_000_000 {
		return europeanOptionParameters{}, fmt.Errorf("dividendYield must be finite and bounded")
	}
	if math.IsNaN(volatility) || math.IsInf(volatility, 0) || volatility < 0 || volatility > 1_000_000 {
		return europeanOptionParameters{}, fmt.Errorf("volatility must be finite, non-negative and bounded")
	}
	if compounding != "annual" && compounding != "continuous" {
		return europeanOptionParameters{}, fmt.Errorf("compounding must be \"annual\" or \"continuous\"")
	}
	if compounding == "annual" && riskFreeRate <= -1 {
		return europeanOptionParameters{}, fmt.Errorf("riskFreeRate must be greater than -1 for annual compounding")
	}
	return europeanOptionParameters{
		OptionType: optionType, Spot: spot, Strike: strike, Maturity: maturity,
		RiskFreeRate: riskFreeRate, DividendYield: dividendYield, Volatility: volatility,
		Compounding: compounding,
	}, nil
}

type portfolioParameters struct {
	InitialValue float64
	Weights      []float64
	Initials     []float64
	Drifts       []float64
	Volatilities []float64
	Rebalance    string
}

type inventoryDemandParameters struct {
	Kind     string
	Constant float64
	Lambda   int
	Rate     float64
}

type inventoryParameters struct {
	InitialStock  float64
	LeadTime      int
	ReorderPoint  float64
	OrderQuantity float64
	Demand        inventoryDemandParameters
	ReorderPolicy string
}

func configInventoryParameters(config []byte) (inventoryParameters, error) {
	initialStock, err := configNumberFromNames(config, "initialStock", "startingStock")
	if err != nil {
		return inventoryParameters{}, err
	}
	leadTime, err := configInteger(config, "leadTime")
	if err != nil {
		return inventoryParameters{}, err
	}
	reorderPoint, err := configNumber(config, "reorderPoint")
	if err != nil {
		return inventoryParameters{}, err
	}
	orderQuantity, err := configInteger(config, "orderQuantity")
	if err != nil {
		return inventoryParameters{}, err
	}
	reorderPolicy, err := configString(config, "reorderPolicy")
	if err != nil {
		return inventoryParameters{}, err
	}

	if math.IsNaN(initialStock) || math.IsInf(initialStock, 0) || initialStock < 0 || initialStock > 1_000_000_000_000 {
		return inventoryParameters{}, fmt.Errorf("initialStock must be finite, non-negative and bounded")
	}
	if leadTime < 0 || leadTime > 10000 {
		return inventoryParameters{}, fmt.Errorf("leadTime must be an integer between 0 and 10000")
	}
	if math.IsNaN(reorderPoint) || math.IsInf(reorderPoint, 0) || reorderPoint < 0 || reorderPoint > 1_000_000_000_000 {
		return inventoryParameters{}, fmt.Errorf("reorderPoint must be finite, non-negative and bounded")
	}
	if orderQuantity < 1 || orderQuantity > 1000000 {
		return inventoryParameters{}, fmt.Errorf("orderQuantity must be an integer between 1 and 1000000")
	}
	if reorderPolicy != "continuous" && reorderPolicy != "fixed" {
		return inventoryParameters{}, fmt.Errorf("reorderPolicy must be \"continuous\" or \"fixed\"")
	}

	demand, err := configInventoryDemand(config)
	if err != nil {
		return inventoryParameters{}, err
	}
	return inventoryParameters{
		InitialStock:  initialStock,
		LeadTime:      leadTime,
		ReorderPoint:  reorderPoint,
		OrderQuantity: float64(orderQuantity),
		Demand:        demand,
		ReorderPolicy: reorderPolicy,
	}, nil
}

func configInventoryDemand(config []byte) (inventoryDemandParameters, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(config, &object); err != nil {
		return inventoryDemandParameters{}, fmt.Errorf("invalid inventory configuration: %w", err)
	}
	raw, exists := object["demand"]
	if !exists {
		return inventoryDemandParameters{}, fmt.Errorf("demand is required")
	}

	var constant float64
	if err := json.Unmarshal(raw, &constant); err == nil {
		if math.IsNaN(constant) || math.IsInf(constant, 0) || constant < 0 || constant > 1_000_000_000_000 {
			return inventoryDemandParameters{}, fmt.Errorf("demand must be finite, non-negative and bounded")
		}
		return inventoryDemandParameters{Kind: "constant", Constant: constant}, nil
	}

	var demand map[string]json.RawMessage
	if err := json.Unmarshal(raw, &demand); err != nil {
		return inventoryDemandParameters{}, fmt.Errorf("demand must be a finite number or supported distribution object")
	}
	typeRaw, hasType := demand["type"]
	distributionRaw, hasDistribution := demand["distribution"]
	kind := ""
	if hasType {
		if err := json.Unmarshal(typeRaw, &kind); err != nil {
			return inventoryDemandParameters{}, fmt.Errorf("demand distribution type must be a string")
		}
	}
	if hasDistribution && kind == "" {
		if err := json.Unmarshal(distributionRaw, &kind); err != nil {
			return inventoryDemandParameters{}, fmt.Errorf("demand distribution type must be a string")
		}
	}
	if kind == "poisson" {
		rawLambda, exists := demand["lambda"]
		if !exists {
			return inventoryDemandParameters{}, fmt.Errorf("poisson demand lambda is required")
		}
		var lambda int
		if err := json.Unmarshal(rawLambda, &lambda); err != nil || lambda < 0 || lambda > 100000 {
			return inventoryDemandParameters{}, fmt.Errorf("poisson demand lambda must be an integer between 0 and 100000")
		}
		return inventoryDemandParameters{Kind: "poisson", Lambda: lambda}, nil
	}
	if kind == "exponential" {
		rawRate, exists := demand["rate"]
		if !exists {
			return inventoryDemandParameters{}, fmt.Errorf("exponential demand rate is required")
		}
		var rate float64
		if err := json.Unmarshal(rawRate, &rate); err != nil || math.IsNaN(rate) || math.IsInf(rate, 0) || rate <= 0 || rate > 1000000 {
			return inventoryDemandParameters{}, fmt.Errorf("exponential demand rate must be finite and between 0 and 1000000")
		}
		return inventoryDemandParameters{Kind: "exponential", Rate: rate}, nil
	}
	return inventoryDemandParameters{}, fmt.Errorf("unsupported demand distribution %q", kind)
}

func inventoryDemand(params inventoryDemandParameters, rng *splitMix64) (float64, error) {
	switch params.Kind {
	case "constant":
		return params.Constant, nil
	case "poisson":
		if params.Lambda == 0 {
			return 0, nil
		}
		limit := math.Exp(-float64(params.Lambda))
		product := 1.0
		count := 0
		for {
			product *= rng.Float64()
			if product <= limit {
				break
			}
			count++
			if count > 100000 {
				return 0, fmt.Errorf("poisson demand draw exceeded the bounded operation limit")
			}
		}
		return float64(count), nil
	case "exponential":
		u := rng.Float64()
		value := -math.Log1p(-u) / params.Rate
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
			return 0, fmt.Errorf("exponential demand must be finite and non-negative")
		}
		return value, nil
	default:
		return 0, fmt.Errorf("unsupported demand distribution")
	}
}

func pendingTotal(pending map[int]float64) float64 {
	total := 0.0
	for _, quantity := range pending {
		total += quantity
	}
	return total
}

func configPortfolioParameters(config []byte) (portfolioParameters, error) {
	initialValue, err := configNumber(config, "initialValue")
	if err != nil {
		return portfolioParameters{}, err
	}
	weights, err := configNumberArray(config, "weights", model.MaxCorrelationInputs)
	if err != nil {
		return portfolioParameters{}, err
	}
	initials, err := configNumberArray(config, "initials", model.MaxCorrelationInputs)
	if err != nil {
		return portfolioParameters{}, err
	}
	drifts, err := configNumberArray(config, "drifts", model.MaxCorrelationInputs)
	if err != nil {
		return portfolioParameters{}, err
	}
	volatilities, err := configNumberArray(config, "volatilities", model.MaxCorrelationInputs)
	if err != nil {
		return portfolioParameters{}, err
	}
	rebalance, err := configString(config, "rebalance")
	if err != nil {
		return portfolioParameters{}, err
	}

	if math.IsNaN(initialValue) || math.IsInf(initialValue, 0) || initialValue <= 0 || initialValue > 1_000_000_000_000 {
		return portfolioParameters{}, fmt.Errorf("initialValue must be finite, positive and bounded")
	}
	if len(weights) == 0 || len(initials) == 0 || len(drifts) == 0 || len(volatilities) == 0 {
		return portfolioParameters{}, fmt.Errorf("portfolio arrays must not be empty")
	}
	if len(weights) != len(initials) || len(weights) != len(drifts) || len(weights) != len(volatilities) {
		return portfolioParameters{}, fmt.Errorf("weights, initials, drifts and volatilities must have equal lengths")
	}
	weightTotal := 0.0
	for i := range weights {
		if math.IsNaN(weights[i]) || math.IsInf(weights[i], 0) || weights[i] < 0 || weights[i] > 1 {
			return portfolioParameters{}, fmt.Errorf("weights[%d] must be finite and in [0,1]", i)
		}
		weightTotal += weights[i]
		if math.IsNaN(initials[i]) || math.IsInf(initials[i], 0) || initials[i] <= 0 || initials[i] > 1_000_000_000_000 {
			return portfolioParameters{}, fmt.Errorf("initials[%d] must be finite, positive and bounded", i)
		}
		if math.IsNaN(drifts[i]) || math.IsInf(drifts[i], 0) || math.Abs(drifts[i]) > 1_000_000_000_000 {
			return portfolioParameters{}, fmt.Errorf("drifts[%d] must be finite and bounded", i)
		}
		if math.IsNaN(volatilities[i]) || math.IsInf(volatilities[i], 0) || volatilities[i] < 0 || volatilities[i] > 1_000_000 {
			return portfolioParameters{}, fmt.Errorf("volatilities[%d] must be finite, non-negative and bounded to 1000000", i)
		}
	}
	if math.Abs(weightTotal-1) > 1e-12 {
		return portfolioParameters{}, fmt.Errorf("weights must sum to 1")
	}
	if rebalance != "none" && rebalance != "constant" {
		return portfolioParameters{}, fmt.Errorf("rebalance must be \"none\" or \"constant\"")
	}
	return portfolioParameters{
		InitialValue: initialValue,
		Weights:      weights,
		Initials:     initials,
		Drifts:       drifts,
		Volatilities: volatilities,
		Rebalance:    rebalance,
	}, nil
}

func configProcessParameters(config []byte) (initial, drift, volatility float64, err error) {
	initial, err = configNumberFromNames(config, "initial", "start")
	if err != nil {
		return 0, 0, 0, err
	}
	drift, err = configNumberFromNames(config, "drift", "mean", "mu")
	if err != nil {
		return 0, 0, 0, err
	}
	volatility, err = configNumberFromNames(config, "volatility", "stddev", "sigma")
	if err != nil {
		return 0, 0, 0, err
	}
	return initial, drift, volatility, nil
}

func configMeanRevertingParameters(config []byte) (initial, speed, longRun, volatility float64, err error) {
	initial, err = configNumberFromNames(config, "initial", "start")
	if err != nil {
		return 0, 0, 0, 0, err
	}
	speed, err = configNumberFromNames(config, "speed", "meanReversion")
	if err != nil {
		return 0, 0, 0, 0, fmt.Errorf("speed is required")
	}
	longRun, err = configNumberFromNames(config, "longRun", "mean", "level")
	if err != nil {
		return 0, 0, 0, 0, fmt.Errorf("longRun is required")
	}
	volatility, err = configNumberFromNames(config, "volatility", "stddev", "sigma")
	if err != nil {
		return 0, 0, 0, 0, err
	}
	return initial, speed, longRun, volatility, nil
}

func configNumberFromNames(config []byte, names ...string) (float64, error) {
	var last error
	for _, name := range names {
		value, err := configNumber(config, name)
		if err == nil {
			return value, nil
		}
		last = err
	}
	return 0, last
}

func configStringFromNames(config []byte, names ...string) (string, error) {
	var last error
	for _, name := range names {
		value, err := configString(config, name)
		if err == nil {
			return value, nil
		}
		last = err
	}
	return "", last
}

func configOptionalNumber(config []byte, name string, fallback float64) (float64, error) {
	value, err := configNumber(config, name)
	if err != nil {
		var object map[string]json.RawMessage
		if decodeErr := json.Unmarshal(config, &object); decodeErr != nil {
			return 0, fmt.Errorf("invalid %s config: %w", name, decodeErr)
		}
		if _, exists := object[name]; !exists {
			return fallback, nil
		}
		return 0, err
	}
	return value, nil
}

func configNumber(config []byte, name string) (float64, error) {
	var object map[string]json.RawMessage
	decoder := json.NewDecoder(bytes.NewReader(config))
	decoder.UseNumber()
	if err := decoder.Decode(&object); err != nil {
		return 0, fmt.Errorf("invalid %s config: %w", name, err)
	}
	raw, exists := object[name]
	if !exists {
		return 0, fmt.Errorf("%s is required", name)
	}
	numberText := strings.TrimSpace(string(raw))
	number, err := strconv.ParseFloat(numberText, 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, fmt.Errorf("%s must be finite", name)
	}
	return number, nil
}

func bootstrapStatistic(values []float64, statistic string) float64 {
	if statistic == "median" {
		sorted := append([]float64(nil), values...)
		sort.Float64s(sorted)
		middle := len(sorted) / 2
		if len(sorted)%2 == 1 {
			return sorted[middle]
		}
		return (sorted[middle-1] + sorted[middle]) / 2
	}
	total := 0.0
	for _, value := range values {
		total += value
	}
	return total / float64(len(values))
}

func bootstrapQuantile(sorted []float64, level float64) float64 {
	if len(sorted) == 1 {
		return sorted[0]
	}
	position := level * float64(len(sorted)-1)
	lower := int(math.Floor(position))
	upper := int(math.Ceil(position))
	if lower == upper {
		return sorted[lower]
	}
	weight := position - float64(lower)
	return sorted[lower]*(1-weight) + sorted[upper]*weight
}

func configInteger(config []byte, name string) (int, error) {
	var object map[string]json.RawMessage
	decoder := json.NewDecoder(bytes.NewReader(config))
	decoder.UseNumber()
	if err := decoder.Decode(&object); err != nil {
		return 0, fmt.Errorf("invalid %s config: %w", name, err)
	}
	raw, exists := object[name]
	if !exists {
		return 0, fmt.Errorf("%s is required", name)
	}
	numberText := strings.TrimSpace(string(raw))
	number, err := strconv.ParseFloat(numberText, 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) || math.Trunc(number) != number {
		return 0, fmt.Errorf("%s must be an integer", name)
	}
	maxInt := int(^uint(0) >> 1)
	minInt := -maxInt - 1
	if number < float64(minInt) || number > float64(maxInt) {
		return 0, fmt.Errorf("%s must be an integer", name)
	}
	return int(number), nil
}

func configNumberArray(config []byte, name string, maximum int) ([]float64, error) {
	var object map[string]json.RawMessage
	decoder := json.NewDecoder(bytes.NewReader(config))
	decoder.UseNumber()
	if err := decoder.Decode(&object); err != nil {
		return nil, fmt.Errorf("invalid %s config: %w", name, err)
	}
	raw, exists := object[name]
	if !exists {
		return nil, fmt.Errorf("%s is required", name)
	}
	var values []json.RawMessage
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, fmt.Errorf("%s must be an array of finite numbers", name)
	}
	if len(values) > maximum {
		return nil, fmt.Errorf("%s must contain at most %d values", name, maximum)
	}
	result := make([]float64, len(values))
	for i, value := range values {
		numberText := strings.TrimSpace(string(value))
		number, err := strconv.ParseFloat(numberText, 64)
		if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
			return nil, fmt.Errorf("%s[%d] must be a finite number", name, i)
		}
		result[i] = number
	}
	return result, nil
}

func configString(config []byte, name string) (string, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(config, &object); err != nil {
		return "", fmt.Errorf("invalid %s config: %w", name, err)
	}
	raw, exists := object[name]
	if !exists {
		return "", fmt.Errorf("%s is required", name)
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", fmt.Errorf("%s must be a string", name)
	}
	return value, nil
}

func requiredNumber(nodeID, port string, inputs map[string]any) (float64, error) {
	value, exists := inputs[port]
	if !exists {
		return 0, fmt.Errorf("node %q: required input %q is unconnected", nodeID, port)
	}
	number, ok := value.(float64)
	if !ok {
		return 0, fmt.Errorf("node %q: input %q must be a number", nodeID, port)
	}
	if math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, fmt.Errorf("node %q: input %q must be finite", nodeID, port)
	}
	return number, nil
}

func requiredNumberFromNames(nodeID string, inputs map[string]any, names ...string) (float64, error) {
	for _, name := range names {
		if _, exists := inputs[name]; exists {
			return requiredNumber(nodeID, name, inputs)
		}
	}
	return 0, fmt.Errorf("node %q: required input %q is unconnected", nodeID, names[0])
}

func resolvePayloadSelector(payload any, selector string) (any, error) {
	object, ok := payload.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("selector %q requires an object payload", selector)
	}
	if strings.HasPrefix(selector, "#") {
		selector = strings.TrimPrefix(selector, "#")
	}
	if !strings.HasPrefix(selector, "/") {
		return nil, fmt.Errorf("selector %q is not a valid JSON Pointer", selector)
	}
	current := any(object)
	for _, segment := range strings.Split(strings.TrimPrefix(selector, "/"), "/") {
		decoded, err := decodePointerSegment(segment)
		if err != nil {
			return nil, err
		}
		currentObject, ok := current.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("selector %q does not resolve", selector)
		}
		value, exists := currentObject[decoded]
		if !exists {
			return nil, fmt.Errorf("selector %q does not resolve", selector)
		}
		current = value
	}
	return clonePayload(current), nil
}

func decodePointerSegment(segment string) (string, error) {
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
			return "", fmt.Errorf("invalid JSON Pointer escape")
		}
	}
	return decoded.String(), nil
}

func clonePayload(payload any) any {
	switch typed := payload.(type) {
	case map[string]any:
		cloned := make(map[string]any, len(typed))
		for key, value := range typed {
			cloned[key] = clonePayload(value)
		}
		return cloned
	case []any:
		cloned := make([]any, len(typed))
		for i, value := range typed {
			cloned[i] = clonePayload(value)
		}
		return cloned
	default:
		return payload
	}
}

func symmetricEigenDecomposition(matrix [][]float64) ([][]float64, []float64, error) {
	n := len(matrix)
	if n == 0 {
		return nil, nil, fmt.Errorf("correlation matrix is empty")
	}
	a := make([][]float64, n)
	v := make([][]float64, n)
	for i := range n {
		a[i] = append([]float64(nil), matrix[i]...)
		v[i] = make([]float64, n)
		v[i][i] = 1
	}
	const tolerance = 1e-12
	for sweep := 0; sweep < 100*n*n; sweep++ {
		p, q := 0, 0
		largest := 0.0
		for i := 0; i < n; i++ {
			for j := i + 1; j < n; j++ {
				if math.Abs(a[i][j]) > largest {
					largest = math.Abs(a[i][j])
					p, q = i, j
				}
			}
		}
		if largest <= tolerance {
			break
		}
		app, aqq, apq := a[p][p], a[q][q], a[p][q]
		phi := 0.5 * math.Atan2(2*apq, aqq-app)
		cos, sin := math.Cos(phi), math.Sin(phi)
		for k := 0; k < n; k++ {
			if k != p && k != q {
				akp, akq := a[k][p], a[k][q]
				a[k][p] = cos*akp - sin*akq
				a[p][k] = a[k][p]
				a[k][q] = sin*akp + cos*akq
				a[q][k] = a[k][q]
			}
		}
		a[p][p] = cos*cos*app - 2*sin*cos*apq + sin*sin*aqq
		a[q][q] = sin*sin*app + 2*sin*cos*apq + cos*cos*aqq
		a[p][q], a[q][p] = 0, 0
		for k := 0; k < n; k++ {
			vkp, vkq := v[k][p], v[k][q]
			v[k][p] = cos*vkp - sin*vkq
			v[k][q] = sin*vkp + cos*vkq
		}
	}
	eigenvalues := make([]float64, n)
	for i := range n {
		eigenvalues[i] = a[i][i]
		if eigenvalues[i] < -1e-10 {
			return nil, nil, fmt.Errorf("matrix is not positive semidefinite")
		}
		if eigenvalues[i] < 0 {
			eigenvalues[i] = 0
		}
	}
	return v, eigenvalues, nil
}

type splitMix64 struct {
	state uint64
}

func newStream(masterSeed, replicationIndex uint64, nodeID string) *splitMix64 {
	var nodeHash uint64 = 14695981039346656037
	for i := 0; i < len(nodeID); i++ {
		nodeHash ^= uint64(nodeID[i])
		nodeHash *= 1099511628211
	}
	state := masterSeed ^ mix64(replicationIndex) ^ mix64(nodeHash)
	return &splitMix64{state: state}
}

func mix64(value uint64) uint64 {
	value ^= value >> 30
	value *= 0xbf58476d1ce4e5b9
	value ^= value >> 27
	value *= 0x94d049bb133111eb
	value ^= value >> 31
	return value
}

func (r *splitMix64) Uint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	return mix64(r.state)
}

func (r *splitMix64) Float64() float64 {
	return float64(r.Uint64()>>11) * (1.0 / 9007199254740992.0)
}

func inverseNormalCDF(probability float64) (float64, error) {
	if math.IsNaN(probability) || math.IsInf(probability, 0) || probability <= 0 || probability >= 1 {
		return 0, fmt.Errorf("normal quantile probability must be between 0 and 1")
	}
	const (
		a1 = -39.6968302866538
		a2 = 220.946098424521
		a3 = -275.928510446969
		a4 = 138.357751867269
		a5 = -30.6647980661472
		a6 = 2.506628277459239
		b1 = -54.4760987982241
		b2 = 161.585836858040
		b3 = -155.698979859887
		b4 = 66.8013118877197
		b5 = -13.2806815528857
		c1 = -7.78489400243029e-03
		c2 = -0.322396458041136
		c3 = -2.40075827716184
		c4 = -2.549732539343734
		c5 = 4.374664141464968
		c6 = 2.938163982698783
		d1 = 7.784695709041462e-03
		d2 = 0.322467129070039
		d3 = 2.445134137143
		d4 = 3.754408661907416
	)
	pLow := 0.02425
	pHigh := 1 - pLow
	var x float64
	if probability < pLow {
		q := math.Sqrt(-2 * math.Log(probability))
		x = (((((c1*q+c2)*q+c3)*q+c4)*q+c5)*q + c6) /
			((((d1*q+d2)*q+d3)*q+d4)*q + 1)
	} else if probability <= pHigh {
		q := probability - 0.5
		r := q * q
		x = (((((a1*r+a2)*r+a3)*r+a4)*r+a5)*r + a6) * q /
			(((((b1*r+b2)*r+b3)*r+b4)*r+b5)*r + 1)
	} else {
		q := math.Sqrt(-2 * math.Log(1-probability))
		x = -(((((c1*q+c2)*q+c3)*q+c4)*q+c5)*q + c6) /
			((((d1*q+d2)*q+d3)*q+d4)*q + 1)
	}
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return 0, fmt.Errorf("normal quantile computation failed")
	}
	return x, nil
}

func normalFloat64(rng *splitMix64) float64 {
	u1 := rng.Float64()
	if u1 == 0 {
		u1 = 1.0 / 9007199254740992.0
	}
	u2 := rng.Float64()
	radius := math.Sqrt(-2 * math.Log(u1))
	angle := 2 * math.Pi * u2
	return radius * math.Cos(angle)
}
