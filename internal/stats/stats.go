package stats

import (
	"fmt"
	"math"
	"sort"
	"strconv"
)

// Summary contains exact streaming statistics for a scalar sample.
type Summary struct {
	Count                            uint64              `json:"count"`
	Retained                         uint64              `json:"retained,omitempty"`
	Mean                             float64             `json:"mean"`
	Variance                         float64             `json:"variance"`
	Min                              float64             `json:"min"`
	Max                              float64             `json:"max"`
	SampleVariance                   float64             `json:"sampleVariance,omitempty"`
	StandardError                    *float64            `json:"standardError,omitempty"`
	Quantiles                        map[string]float64  `json:"quantiles,omitempty"`
	QuantileMethod                   string              `json:"quantileMethod,omitempty"`
	QuantileBasis                    string              `json:"quantileBasis,omitempty"`
	MeanConfidenceInterval95         *ConfidenceInterval `json:"meanConfidenceInterval95,omitempty"`
	MeanStudentTConfidenceInterval95 *ConfidenceInterval `json:"meanStudentTConfidenceInterval95,omitempty"`
	Thresholds                       []ThresholdResult   `json:"thresholds,omitempty"`
}

type ConfidenceInterval struct {
	Method           string  `json:"method"`
	Lower            float64 `json:"lower"`
	Upper            float64 `json:"upper"`
	SampleSize       uint64  `json:"sampleSize,omitempty"`
	DegreesOfFreedom uint64  `json:"degreesOfFreedom,omitempty"`
	Assumptions      string  `json:"assumptions,omitempty"`
}

type PairedDifferenceSummary struct {
	Count                            uint64              `json:"count"`
	Mean                             float64             `json:"mean"`
	Variance                         float64             `json:"variance"`
	SampleVariance                   float64             `json:"sampleVariance,omitempty"`
	StandardError                    *float64            `json:"standardError,omitempty"`
	MeanConfidenceInterval95         *ConfidenceInterval `json:"meanConfidenceInterval95,omitempty"`
	MeanStudentTConfidenceInterval95 *ConfidenceInterval `json:"meanStudentTConfidenceInterval95,omitempty"`
	Method                           string              `json:"method"`
}

const (
	ThresholdGreaterThan        = "greater-than"
	ThresholdGreaterThanOrEqual = "greater-than-or-equal"
)

type ThresholdConfig struct {
	Value      float64 `json:"value"`
	Comparison string  `json:"comparison"`
}

type ThresholdResult struct {
	Value                float64             `json:"value"`
	Comparison           string              `json:"comparison"`
	Count                uint64              `json:"count"`
	Probability          float64             `json:"probability"`
	StandardError        *float64            `json:"standardError,omitempty"`
	Method               string              `json:"method"`
	ConfidenceInterval95 *ConfidenceInterval `json:"confidenceInterval95,omitempty"`
}

type ValueAtRiskResult struct {
	Output              string  `json:"output,omitempty"`
	Confidence          float64 `json:"confidence"`
	Horizon             float64 `json:"horizon,omitempty"`
	HorizonUnit         string  `json:"horizonUnit,omitempty"`
	Value               float64 `json:"value"`
	LossSignConvention  string  `json:"lossSignConvention"`
	QuantileMethod      string  `json:"quantileMethod"`
	QuantileBasis       string  `json:"quantileBasis"`
	ObservedSampleCount uint64  `json:"observedSampleCount"`
	RetainedSampleCount uint64  `json:"retainedSampleCount"`
}

type ExpectedShortfallResult struct {
	Output              string  `json:"output,omitempty"`
	Confidence          float64 `json:"confidence"`
	Horizon             float64 `json:"horizon,omitempty"`
	HorizonUnit         string  `json:"horizonUnit,omitempty"`
	Value               float64 `json:"value"`
	LossSignConvention  string  `json:"lossSignConvention"`
	QuantileMethod      string  `json:"quantileMethod"`
	QuantileBasis       string  `json:"quantileBasis"`
	TailBoundaryMethod  string  `json:"tailBoundaryMethod"`
	TailSampleCount     uint64  `json:"tailSampleCount"`
	ObservedSampleCount uint64  `json:"observedSampleCount"`
	RetainedSampleCount uint64  `json:"retainedSampleCount"`
	UncertaintyMethod   string  `json:"uncertaintyMethod"`
}

type SummaryStatistics = Summary

// HistogramBin is one equal-width interval in a histogram.
type HistogramBin struct {
	Min   float64 `json:"min"`
	Max   float64 `json:"max"`
	Count uint64  `json:"count"`
}

// Histogram contains bounded histogram inputs and their equal-width bins.
type Histogram struct {
	Count uint64         `json:"count"`
	Bins  []HistogramBin `json:"bins"`
}

// Accumulator updates summary statistics with Welford's algorithm.
type Accumulator struct {
	count           uint64
	mean            float64
	m2              float64
	min             float64
	max             float64
	maxSamples      int
	samples         []float64
	percentiles     []float64
	thresholds      []ThresholdConfig
	thresholdCounts []uint64
}

type PairedDifferenceAccumulator struct {
	count uint64
	mean  float64
	m2    float64
}

func NewPairedDifferenceAccumulator() *PairedDifferenceAccumulator {
	return &PairedDifferenceAccumulator{}
}

func (a *PairedDifferenceAccumulator) Observe(difference float64) error {
	if a == nil {
		return fmt.Errorf("paired difference accumulator is nil")
	}
	if math.IsNaN(difference) || math.IsInf(difference, 0) {
		return fmt.Errorf("paired difference must be finite")
	}
	a.count++
	delta := difference - a.mean
	a.mean += delta / float64(a.count)
	a.m2 += delta * (difference - a.mean)
	return nil
}

func (a *PairedDifferenceAccumulator) Summary() PairedDifferenceSummary {
	if a == nil {
		return PairedDifferenceSummary{}
	}
	variance := 0.0
	sampleVariance := 0.0
	if a.count > 1 {
		variance = a.m2 / float64(a.count)
		sampleVariance = a.m2 / float64(a.count-1)
	}
	summary := PairedDifferenceSummary{
		Count:    a.count,
		Mean:     a.mean,
		Variance: variance,
		Method:   "paired-difference",
	}
	if a.count > 1 {
		summary.SampleVariance = sampleVariance
		margin := 1.96 * math.Sqrt(sampleVariance/float64(a.count))
		summary.MeanConfidenceInterval95 = &ConfidenceInterval{
			Method:      "normal-approximation-95",
			Lower:       a.mean - margin,
			Upper:       a.mean + margin,
			SampleSize:  a.count,
			Assumptions: "paired-replications",
		}
		standardError := math.Sqrt(sampleVariance / float64(a.count))
		summary.StandardError = &standardError
		if critical, ok := studentTCritical95(float64(a.count - 1)); ok {
			studentMargin := critical * standardError
			summary.MeanStudentTConfidenceInterval95 = &ConfidenceInterval{
				Method:           "student-t-95-paired-replications",
				Lower:            a.mean - studentMargin,
				Upper:            a.mean + studentMargin,
				SampleSize:       a.count,
				DegreesOfFreedom: a.count - 1,
				Assumptions:      "paired-replications",
			}
		}
	}
	return summary
}

func NewAccumulator(maxSamples int) (*Accumulator, error) {
	if maxSamples < 1 {
		return nil, fmt.Errorf("sample cap must be positive")
	}
	return &Accumulator{
		min:         0,
		max:         0,
		maxSamples:  maxSamples,
		samples:     make([]float64, 0, maxSamples),
		percentiles: []float64{25, 50, 75, 95},
	}, nil
}

func NewAccumulatorWithPercentiles(maxSamples int, percentiles []float64) (*Accumulator, error) {
	accumulator, err := NewAccumulator(maxSamples)
	if err != nil {
		return nil, err
	}
	if percentiles == nil {
		return accumulator, nil
	}
	if len(percentiles) > 100 {
		return nil, fmt.Errorf("percentile count exceeds limit 100")
	}
	seen := make(map[float64]struct{}, len(percentiles))
	for i, percentile := range percentiles {
		if math.IsNaN(percentile) || math.IsInf(percentile, 0) || percentile < 0 || percentile > 100 {
			return nil, fmt.Errorf("percentile %d must be between 0 and 100", i)
		}
		if _, exists := seen[percentile]; exists {
			return nil, fmt.Errorf("duplicate percentile %v", percentile)
		}
		seen[percentile] = struct{}{}
	}
	accumulator.percentiles = append([]float64(nil), percentiles...)
	sort.Float64s(accumulator.percentiles)
	return accumulator, nil
}

func NewAccumulatorWithThresholds(maxSamples int, percentiles []float64, thresholds []ThresholdConfig) (*Accumulator, error) {
	accumulator, err := NewAccumulatorWithPercentiles(maxSamples, percentiles)
	if err != nil {
		return nil, err
	}
	accumulator.thresholds = make([]ThresholdConfig, len(thresholds))
	accumulator.thresholdCounts = make([]uint64, len(thresholds))
	for i, threshold := range thresholds {
		if math.IsNaN(threshold.Value) || math.IsInf(threshold.Value, 0) {
			return nil, fmt.Errorf("threshold value must be finite")
		}
		if threshold.Comparison != ThresholdGreaterThan && threshold.Comparison != ThresholdGreaterThanOrEqual {
			return nil, fmt.Errorf("threshold comparison must be greater-than or greater-than-or-equal")
		}
		accumulator.thresholds[i] = threshold
	}
	return accumulator, nil
}

func NewOnlineAccumulator(maxSamples int) (*Accumulator, error) {
	return NewAccumulator(maxSamples)
}

func (a *Accumulator) Observe(value float64) error {
	if a == nil {
		return fmt.Errorf("accumulator is nil")
	}
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return fmt.Errorf("sample must be finite")
	}
	if a.count == 0 {
		a.min = value
		a.max = value
	} else {
		if value < a.min {
			a.min = value
		}
		if value > a.max {
			a.max = value
		}
	}
	a.count++
	delta := value - a.mean
	a.mean += delta / float64(a.count)
	a.m2 += delta * (value - a.mean)
	for i, threshold := range a.thresholds {
		exceeds := threshold.Comparison == ThresholdGreaterThan && value > threshold.Value
		if threshold.Comparison == ThresholdGreaterThanOrEqual {
			exceeds = value >= threshold.Value
		}
		if exceeds {
			a.thresholdCounts[i]++
		}
	}
	if len(a.samples) < a.maxSamples {
		a.samples = append(a.samples, value)
	}
	return nil
}

func (a *Accumulator) Count() uint64 {
	if a == nil {
		return 0
	}
	return a.count
}

func (a *Accumulator) Mean() float64 {
	if a == nil {
		return 0
	}
	return a.mean
}

func (a *Accumulator) Variance() float64 {
	if a == nil || a.count == 0 {
		return 0
	}
	if a.count == 1 {
		return 0
	}
	return a.m2 / float64(a.count)
}

func (a *Accumulator) Summary() Summary {
	if a == nil {
		return Summary{}
	}
	variance := a.Variance()
	sampleVariance := 0.0
	if a.count > 1 {
		sampleVariance = a.m2 / float64(a.count-1)
	}
	quantiles := exactQuantiles(a.samples, a.percentiles)
	basis := "retained-samples-all"
	if a.count > uint64(len(a.samples)) {
		basis = "retained-samples-capped"
	}
	summary := Summary{
		Count:          a.count,
		Retained:       uint64(len(a.samples)),
		Mean:           a.mean,
		Variance:       variance,
		Min:            a.min,
		Max:            a.max,
		SampleVariance: sampleVariance,
		Quantiles:      quantiles,
		QuantileMethod: "linear-interpolation",
		QuantileBasis:  basis,
	}
	if a.count > 1 {
		margin := 1.96 * math.Sqrt(sampleVariance/float64(a.count))
		summary.MeanConfidenceInterval95 = &ConfidenceInterval{
			Method:      "normal-approximation-95",
			Lower:       a.mean - margin,
			Upper:       a.mean + margin,
			SampleSize:  a.count,
			Assumptions: "independent-observations",
		}
		standardError := math.Sqrt(sampleVariance / float64(a.count))
		summary.StandardError = &standardError
		if critical, ok := studentTCritical95(float64(a.count - 1)); ok {
			studentMargin := critical * standardError
			summary.MeanStudentTConfidenceInterval95 = &ConfidenceInterval{
				Method:           "student-t-95-independent-observations",
				Lower:            a.mean - studentMargin,
				Upper:            a.mean + studentMargin,
				SampleSize:       a.count,
				DegreesOfFreedom: a.count - 1,
				Assumptions:      "independent-observations",
			}
		}
	}
	if len(a.thresholds) > 0 {
		summary.Thresholds = make([]ThresholdResult, len(a.thresholds))
		for i, threshold := range a.thresholds {
			count := a.thresholdCounts[i]
			probability := 0.0
			if a.count > 0 {
				probability = float64(count) / float64(a.count)
			}
			result := ThresholdResult{
				Value:       threshold.Value,
				Comparison:  threshold.Comparison,
				Count:       count,
				Probability: probability,
				Method:      "binomial-wald-95",
			}
			if a.count > 0 {
				standardError := math.Sqrt(probability * (1 - probability) / float64(a.count))
				result.StandardError = &standardError
				margin := 1.96 * standardError
				lower := probability - margin
				if lower < 0 {
					lower = 0
				}
				upper := probability + margin
				if upper > 1 {
					upper = 1
				}
				result.ConfidenceInterval95 = &ConfidenceInterval{
					Method:      "binomial-wald-95",
					Lower:       lower,
					Upper:       upper,
					SampleSize:  a.count,
					Assumptions: "independent-replications",
				}
			}
			summary.Thresholds[i] = result
		}
	}
	return summary
}

func (a *Accumulator) Result() Summary {
	return a.Summary()
}

func (a *Accumulator) Samples() []float64 {
	if a == nil {
		return nil
	}
	return append([]float64(nil), a.samples...)
}

func (a *Accumulator) Histogram(binCount int) Histogram {
	if a == nil {
		return Histogram{}
	}
	if binCount < 1 {
		binCount = 1
	}
	histogram := Histogram{
		Count: a.count,
		Bins:  make([]HistogramBin, binCount),
	}
	if a.count == 0 {
		return histogram
	}
	width := (a.max - a.min) / float64(binCount)
	if width == 0 {
		histogram.Bins[0] = HistogramBin{Min: a.min, Max: a.max, Count: a.count}
		return histogram
	}
	for i := range histogram.Bins {
		histogram.Bins[i].Min = a.min + float64(i)*width
		histogram.Bins[i].Max = a.min + float64(i+1)*width
	}
	histogram.Bins[len(histogram.Bins)-1].Max = a.max
	for _, value := range a.samples {
		index := int((value - a.min) / width)
		if index < 0 {
			index = 0
		}
		if index >= binCount {
			index = binCount - 1
		}
		histogram.Bins[index].Count++
	}
	histogram.Count = a.count
	return histogram
}

func (a *Accumulator) HistogramBins(binCount int) Histogram {
	return a.Histogram(binCount)
}

func EmpiricalValueAtRisk(losses []float64, confidence float64) (ValueAtRiskResult, error) {
	if math.IsNaN(confidence) || math.IsInf(confidence, 0) || confidence <= 0 || confidence > 100 {
		return ValueAtRiskResult{}, fmt.Errorf("confidence must be greater than 0 and at most 100")
	}
	copied := append([]float64(nil), losses...)
	for i, loss := range copied {
		if math.IsNaN(loss) || math.IsInf(loss, 0) {
			return ValueAtRiskResult{}, fmt.Errorf("loss sample %d must be finite", i)
		}
	}
	sort.Float64s(copied)
	value := 0.0
	if len(copied) > 0 {
		value = quantile(copied, confidence/100)
	}
	return ValueAtRiskResult{
		Confidence:          confidence,
		Value:               value,
		LossSignConvention:  "initialValueMinusTerminalValuePositiveForLoss",
		QuantileMethod:      "linear-interpolation",
		QuantileBasis:       "retained-samples-all",
		ObservedSampleCount: uint64(len(copied)),
		RetainedSampleCount: uint64(len(copied)),
	}, nil
}

func EmpiricalExpectedShortfall(losses []float64, confidence float64) (ExpectedShortfallResult, error) {
	if math.IsNaN(confidence) || math.IsInf(confidence, 0) || confidence <= 0 || confidence > 100 {
		return ExpectedShortfallResult{}, fmt.Errorf("confidence must be greater than 0 and at most 100")
	}
	if len(losses) == 0 {
		return ExpectedShortfallResult{}, fmt.Errorf("expected shortfall requires at least one retained loss sample")
	}
	copied := append([]float64(nil), losses...)
	for i, loss := range copied {
		if math.IsNaN(loss) || math.IsInf(loss, 0) {
			return ExpectedShortfallResult{}, fmt.Errorf("loss sample %d must be finite", i)
		}
	}
	sort.Float64s(copied)
	threshold := quantile(copied, confidence/100)
	sum := 0.0
	var count uint64
	for _, loss := range copied {
		if loss >= threshold {
			sum += loss
			count++
		}
	}
	if count == 0 {
		return ExpectedShortfallResult{}, fmt.Errorf("expected shortfall tail has no samples at or above VaR")
	}
	return ExpectedShortfallResult{
		Confidence:          confidence,
		Value:               sum / float64(count),
		LossSignConvention:  "initialValueMinusTerminalValuePositiveForLoss",
		QuantileMethod:      "linear-interpolation",
		QuantileBasis:       "retained-samples-all",
		TailBoundaryMethod:  "losses-greater-than-or-equal-to-interpolated-var",
		TailSampleCount:     count,
		ObservedSampleCount: uint64(len(copied)),
		RetainedSampleCount: uint64(len(copied)),
		UncertaintyMethod:   "none-empirical-retained-sample-tail",
	}, nil
}

func exactQuantiles(samples []float64, percentiles []float64) map[string]float64 {
	if len(samples) == 0 {
		return nil
	}
	copied := append([]float64(nil), samples...)
	sort.Float64s(copied)
	if len(percentiles) == 0 {
		percentiles = []float64{25, 50, 75, 95}
	}
	result := make(map[string]float64, len(percentiles))
	for _, percentile := range percentiles {
		key := "P" + strconv.FormatFloat(percentile, 'f', -1, 64)
		result[key] = quantile(copied, percentile/100)
	}
	return result
}

func quantile(sorted []float64, fraction float64) float64 {
	if len(sorted) == 1 {
		return sorted[0]
	}
	position := fraction * float64(len(sorted)-1)
	lower := int(math.Floor(position))
	upper := int(math.Ceil(position))
	if lower == upper {
		return sorted[lower]
	}
	weight := position - float64(lower)
	return sorted[lower]*(1-weight) + sorted[upper]*weight
}

func studentTCritical95(degreesOfFreedom float64) (float64, bool) {
	if degreesOfFreedom < 1 || math.IsNaN(degreesOfFreedom) || math.IsInf(degreesOfFreedom, 0) {
		return 0, false
	}
	low := 0.0
	high := 1.0
	for studentTCDF(high, degreesOfFreedom) < 0.975 {
		high *= 2
		if high > 1_000_000 {
			return 0, false
		}
	}
	for i := 0; i < 100; i++ {
		middle := (low + high) / 2
		if studentTCDF(middle, degreesOfFreedom) < 0.975 {
			low = middle
		} else {
			high = middle
		}
	}
	return (low + high) / 2, true
}

func studentTCDF(value, degreesOfFreedom float64) float64 {
	if value == 0 {
		return 0.5
	}
	x := degreesOfFreedom / (degreesOfFreedom + value*value)
	tail := 0.5 * regularizedIncompleteBeta(x, degreesOfFreedom/2, 0.5)
	if value > 0 {
		return 1 - tail
	}
	return tail
}

func regularizedIncompleteBeta(x, a, b float64) float64 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	logBeta := logGamma(a+b) - logGamma(a) - logGamma(b) +
		a*math.Log(x) + b*math.Log1p(-x)
	prefix := math.Exp(logBeta)
	if x < (a+1)/(a+b+2) {
		return prefix * betaContinuedFraction(a, b, x) / a
	}
	return 1 - prefix*betaContinuedFraction(b, a, 1-x)/b
}

func betaContinuedFraction(a, b, x float64) float64 {
	const maxIterations = 200
	const epsilon = 3e-14
	const fpMin = 1e-300

	qab := a + b
	qap := a + 1
	qam := a - 1
	c := 1.0
	d := 1 - qab*x/qap
	if math.Abs(d) < fpMin {
		d = fpMin
	}
	d = 1 / d
	result := d
	for m := 1; m <= maxIterations; m++ {
		m2 := 2 * m
		aa := float64(m) * (b - float64(m)) * x /
			((qam + float64(m2)) * (a + float64(m2)))
		d = 1 + aa*d
		if math.Abs(d) < fpMin {
			d = fpMin
		}
		c = 1 + aa/c
		if math.Abs(c) < fpMin {
			c = fpMin
		}
		d = 1 / d
		result *= d * c

		aa = -(a + float64(m)) * (qab + float64(m)) * x /
			((a + float64(m2)) * (qap + float64(m2)))
		d = 1 + aa*d
		if math.Abs(d) < fpMin {
			d = fpMin
		}
		c = 1 + aa/c
		if math.Abs(c) < fpMin {
			c = fpMin
		}
		d = 1 / d
		delta := d * c
		result *= delta
		if math.Abs(delta-1) < epsilon {
			break
		}
	}
	return result
}

func logGamma(value float64) float64 {
	coefficients := [...]float64{
		676.5203681218851,
		-1259.1392167224028,
		771.3234287776531,
		-176.6150291621406,
		12.507343278686905,
		-0.13857109526572012,
		9.9843695780195716e-6,
		1.5056327351493116e-7,
	}
	if value < 0.5 {
		return math.Log(math.Pi) - math.Log(math.Sin(math.Pi*value)) - logGamma(1-value)
	}
	value--
	result := 0.99999999999980993
	for i, coefficient := range coefficients {
		result += coefficient / (value + float64(i) + 1)
	}
	t := value + float64(len(coefficients)) - 0.5
	return 0.5*math.Log(2*math.Pi) + (value+0.5)*math.Log(t) - t + math.Log(result)
}
