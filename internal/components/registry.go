package components

import (
	"fmt"
	"sort"

	"github.com/benchmarx-co-uk/monty/internal/model"
)

type PortDirection string

const (
	PortDirectionInput  PortDirection = "input"
	PortDirectionOutput PortDirection = "output"
)

type PortKind string

const (
	PortKindValue PortKind = "value"
	PortKindEvent PortKind = "event"
)

type Cardinality string

const (
	CardinalityOne Cardinality = "one"
)

const (
	DirectionInput  = PortDirectionInput
	DirectionOutput = PortDirectionOutput
	KindValue       = PortKindValue
	KindEvent       = PortKindEvent
)

type PortDescriptor struct {
	Name        string
	Direction   PortDirection
	Kind        PortKind
	Schema      *model.Schema
	Cardinality Cardinality
}

type Descriptor struct {
	Type        string
	Version     string
	Label       string
	Description string
	Category    string
	Config      *model.Schema
	Inputs      []PortDescriptor
	Outputs     []PortDescriptor
}

type ComponentDescriptor = Descriptor
type Port = PortDescriptor
type Component = Descriptor

type Registry struct {
	descriptors map[string]Descriptor
	versions    map[string]map[string]struct{}
}

func NewRegistry(descriptors ...Descriptor) (*Registry, error) {
	registry := &Registry{
		descriptors: make(map[string]Descriptor, len(descriptors)),
		versions:    make(map[string]map[string]struct{}),
	}
	for i := range descriptors {
		descriptor := cloneDescriptor(descriptors[i])
		if descriptor.Type == "" {
			return nil, fmt.Errorf("component type is required")
		}
		if descriptor.Version == "" {
			return nil, fmt.Errorf("component %q: version is required", descriptor.Type)
		}
		if descriptor.Category == "" {
			descriptor.Category = componentCategory(descriptor.Type)
		}
		key := registryKey(descriptor.Type, descriptor.Version)
		if _, exists := registry.descriptors[key]; exists {
			return nil, fmt.Errorf("duplicate component descriptor %q version %q", descriptor.Type, descriptor.Version)
		}
		registry.descriptors[key] = descriptor
		if registry.versions[descriptor.Type] == nil {
			registry.versions[descriptor.Type] = make(map[string]struct{})
		}
		registry.versions[descriptor.Type][descriptor.Version] = struct{}{}
	}
	return registry, nil
}

func (r *Registry) Lookup(componentType, version string) (Descriptor, error) {
	if r == nil {
		return Descriptor{}, fmt.Errorf("component registry is nil")
	}
	if _, exists := r.versions[componentType]; !exists {
		return Descriptor{}, fmt.Errorf("unknown component type %q", componentType)
	}
	if _, exists := r.versions[componentType][version]; !exists {
		return Descriptor{}, fmt.Errorf("unsupported component version %q for type %q", version, componentType)
	}
	descriptor, exists := r.descriptors[registryKey(componentType, version)]
	if !exists {
		return Descriptor{}, fmt.Errorf("unsupported component version %q for type %q", version, componentType)
	}
	return cloneDescriptor(descriptor), nil
}

func (r *Registry) List() []Descriptor {
	if r == nil {
		return nil
	}
	descriptors := make([]Descriptor, 0, len(r.descriptors))
	for _, descriptor := range r.descriptors {
		descriptors = append(descriptors, cloneDescriptor(descriptor))
	}
	sort.Slice(descriptors, func(i, j int) bool {
		if descriptors[i].Type == descriptors[j].Type {
			return descriptors[i].Version < descriptors[j].Version
		}
		return descriptors[i].Type < descriptors[j].Type
	})
	return descriptors
}

func (r *Registry) Get(componentType, version string) (Descriptor, error) {
	return r.Lookup(componentType, version)
}

func (r *Registry) Descriptors() []Descriptor {
	return r.List()
}

func BuiltInRegistry() *Registry {
	constantSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"value": {Type: "number"},
		},
		Required: []string{"value"},
	}
	uniformSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"minimum": {Type: "number"},
			"maximum": {Type: "number"},
		},
		Required: []string{"minimum", "maximum"},
	}
	binarySchema := &model.Schema{
		Type:       "object",
		Properties: map[string]*model.Schema{},
	}
	normalSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"mean":   {Type: "number"},
			"stddev": {Type: "number"},
		},
		Required: []string{"mean", "stddev"},
	}
	correlatedNormalSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"correlation": {Type: "string"},
			"means":       {Type: "array", Items: &model.Schema{Type: "number"}},
			"stddevs":     {Type: "array", Items: &model.Schema{Type: "number"}},
		},
		Required: []string{"correlation", "means", "stddevs"},
	}
	bernoulliSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"probability": {Type: "number", Minimum: float64Pointer(0), Maximum: float64Pointer(1)},
		},
		Required: []string{"probability"},
	}
	binomialSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"trials":      {Type: "integer", Minimum: float64Pointer(0), Maximum: float64Pointer(100000)},
			"probability": {Type: "number", Minimum: float64Pointer(0), Maximum: float64Pointer(1)},
		},
		Required: []string{"trials", "probability"},
	}
	poissonSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"lambda": {Type: "integer", Minimum: float64Pointer(0), Maximum: float64Pointer(100000)},
		},
		Required: []string{"lambda"},
	}
	exponentialSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"rate": {Type: "number", Minimum: float64Pointer(0), Maximum: float64Pointer(1000000)},
		},
		Required: []string{"rate"},
	}
	triangularSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"minimum": {Type: "number", Minimum: float64Pointer(-1000000), Maximum: float64Pointer(1000000)},
			"mode":    {Type: "number", Minimum: float64Pointer(-1000000), Maximum: float64Pointer(1000000)},
			"maximum": {Type: "number", Minimum: float64Pointer(-1000000), Maximum: float64Pointer(1000000)},
		},
		Required: []string{"minimum", "mode", "maximum"},
	}
	lognormalSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"mu":    {Type: "number", Minimum: float64Pointer(-709), Maximum: float64Pointer(709)},
			"sigma": {Type: "number", Minimum: float64Pointer(0), Maximum: float64Pointer(100)},
		},
		Required: []string{"mu", "sigma"},
	}
	empiricalSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"observations": {Type: "array", Items: &model.Schema{Type: "number"}},
		},
		Required: []string{"observations"},
	}
	bootstrapSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"observations": {Type: "array", Items: &model.Schema{Type: "number"}},
			"statistic":    {Type: "string", Enum: []any{"mean", "median"}},
			"resamples":    {Type: "integer", Minimum: float64Pointer(1), Maximum: float64Pointer(100000)},
			"confidence":   {Type: "number", Minimum: float64Pointer(0), Maximum: float64Pointer(100)},
		},
		Required: []string{"observations", "statistic", "resamples", "confidence"},
	}
	powerAnalysisSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"test":                   {Type: "string", Enum: []any{"one-proportion-z"}},
			"nullProbability":        {Type: "number", Minimum: float64Pointer(0), Maximum: float64Pointer(1)},
			"alternativeProbability": {Type: "number", Minimum: float64Pointer(0), Maximum: float64Pointer(1)},
			"sampleSize":             {Type: "integer", Minimum: float64Pointer(1), Maximum: float64Pointer(100000)},
			"significance":           {Type: "number", Minimum: float64Pointer(0), Maximum: float64Pointer(1)},
			"sides":                  {Type: "string", Enum: []any{"two-sided", "one-sided-greater"}},
		},
		Required: []string{"test", "nullProbability", "alternativeProbability", "sampleSize", "significance", "sides"},
	}
	processSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"initial":    {Type: "number"},
			"start":      {Type: "number"},
			"drift":      {Type: "number"},
			"mean":       {Type: "number"},
			"mu":         {Type: "number"},
			"speed":      {Type: "number", Minimum: float64Pointer(0), Maximum: float64Pointer(1000000)},
			"longRun":    {Type: "number"},
			"volatility": {Type: "number", Minimum: float64Pointer(0), Maximum: float64Pointer(1000000)},
			"stddev":     {Type: "number", Minimum: float64Pointer(0), Maximum: float64Pointer(1000000)},
			"sigma":      {Type: "number", Minimum: float64Pointer(0), Maximum: float64Pointer(1000000)},
		},
		Required: []string{},
	}
	portfolioSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"correlation":  {Type: "string"},
			"initialValue": {Type: "number"},
			"weights":      {Type: "array", Items: &model.Schema{Type: "number"}},
			"initials":     {Type: "array", Items: &model.Schema{Type: "number"}},
			"drifts":       {Type: "array", Items: &model.Schema{Type: "number"}},
			"volatilities": {Type: "array", Items: &model.Schema{Type: "number"}},
			"rebalance":    {Type: "string", Enum: []any{"none", "constant"}},
		},
		Required: []string{"correlation", "initialValue", "weights", "initials", "drifts", "volatilities", "rebalance"},
	}
	discountedCashFlowSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"times":        {Type: "array", Items: &model.Schema{Type: "number"}},
			"amounts":      {Type: "array", Items: &model.Schema{Type: "number"}},
			"discountRate": {Type: "number"},
			"compounding":  {Type: "string", Enum: []any{"annual", "continuous"}},
		},
		Required: []string{"times", "amounts", "discountRate", "compounding"},
	}
	inventorySchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"initialStock":  {Type: "number", Minimum: float64Pointer(0), Maximum: float64Pointer(1000000000000)},
			"startingStock": {Type: "number"},
			"leadTime":      {Type: "integer", Minimum: float64Pointer(0), Maximum: float64Pointer(10000)},
			"reorderPoint":  {Type: "number", Minimum: float64Pointer(0), Maximum: float64Pointer(1000000000000)},
			"orderQuantity": {Type: "integer", Minimum: float64Pointer(1), Maximum: float64Pointer(1000000)},
			"demand":        {Type: "number", Minimum: float64Pointer(0), Maximum: float64Pointer(1000000000000)},
			"reorderPolicy": {Type: "string", Enum: []any{"continuous", "fixed"}},
		},
		Required: []string{"initialStock", "leadTime", "reorderPoint", "orderQuantity", "demand", "reorderPolicy"},
	}
	europeanOptionSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"optionType":    {Type: "string", Enum: []any{"call", "put"}},
			"spot":          {Type: "number"},
			"strike":        {Type: "number"},
			"maturity":      {Type: "number"},
			"riskFreeRate":  {Type: "number"},
			"dividendYield": {Type: "number"},
			"volatility":    {Type: "number"},
			"compounding":   {Type: "string", Enum: []any{"annual", "continuous"}},
		},
		Required: []string{"optionType", "spot", "strike", "maturity", "riskFreeRate", "volatility", "compounding"},
	}
	compareSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"operator": {Type: "string"},
		},
		Required: []string{"operator"},
	}
	conditionalSchema := &model.Schema{
		Type:       "object",
		Properties: map[string]*model.Schema{},
	}
	entitySchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"id":          {Type: "integer", Minimum: float64Pointer(0)},
			"arrivalTime": {Type: "integer", Minimum: float64Pointer(0)},
		},
		Required: []string{"id", "arrivalTime"},
	}
	arrivalSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"count":                    {Type: "integer", Minimum: float64Pointer(1)},
			"interval":                 {Type: "integer", Minimum: float64Pointer(0)},
			"interArrivalTime":         {Type: "integer", Minimum: float64Pointer(0)},
			"priority":                 {Type: "integer", Minimum: float64Pointer(-1000000), Maximum: float64Pointer(1000000)},
			"patience":                 {Type: "integer", Minimum: float64Pointer(0), Maximum: float64Pointer(1000000000)},
			"distribution":             {Type: "string", Enum: []any{"exponential", "poisson"}},
			"interArrivalDistribution": {Type: "string", Enum: []any{"exponential", "poisson"}},
			"intervalDistribution":     {Type: "string", Enum: []any{"exponential", "poisson"}},
			"rate":                     {Type: "number", Minimum: float64Pointer(0), Maximum: float64Pointer(1000000)},
			"lambda":                   {Type: "integer", Minimum: float64Pointer(0), Maximum: float64Pointer(100000)},
		},
		Required: []string{"count"},
	}
	queueSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"capacity": {Type: "integer", Minimum: float64Pointer(0)},
			"priority": {Type: "integer", Minimum: float64Pointer(-1000000), Maximum: float64Pointer(1000000)},
			"patience": {Type: "integer", Minimum: float64Pointer(0), Maximum: float64Pointer(1000000000)},
		},
	}
	poolSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"capacity": {Type: "integer", Minimum: float64Pointer(1)},
		},
		Required: []string{"capacity"},
	}
	serviceSchema := &model.Schema{
		Type: "object",
		Properties: map[string]*model.Schema{
			"duration":                {Type: "integer", Minimum: float64Pointer(0)},
			"serviceTime":             {Type: "integer", Minimum: float64Pointer(0)},
			"distribution":            {Type: "string", Enum: []any{"exponential", "poisson"}},
			"durationDistribution":    {Type: "string", Enum: []any{"exponential", "poisson"}},
			"serviceTimeDistribution": {Type: "string", Enum: []any{"exponential", "poisson"}},
			"rate":                    {Type: "number", Minimum: float64Pointer(0), Maximum: float64Pointer(1000000)},
			"lambda":                  {Type: "integer", Minimum: float64Pointer(0), Maximum: float64Pointer(100000)},
		},
		Required: []string{},
	}

	registry, err := NewRegistry(
		Descriptor{
			Type:        "constant",
			Version:     "1",
			Label:       "Constant",
			Description: "Produces a fixed numeric value.",
			Config:      constantSchema,
			Outputs: []PortDescriptor{{
				Name:        "value",
				Direction:   PortDirectionOutput,
				Kind:        PortKindValue,
				Schema:      &model.Schema{Type: "number"},
				Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "uniform",
			Version:     "1",
			Label:       "Uniform",
			Description: "Produces a uniformly distributed numeric value.",
			Config:      uniformSchema,
			Outputs: []PortDescriptor{{
				Name:        "value",
				Direction:   PortDirectionOutput,
				Kind:        PortKindValue,
				Schema:      &model.Schema{Type: "number"},
				Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "add",
			Version:     "1",
			Label:       "Add",
			Description: "Adds two numeric values.",
			Config:      binarySchema,
			Inputs: []PortDescriptor{
				{Name: "left", Direction: PortDirectionInput, Kind: PortKindValue, Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne},
				{Name: "right", Direction: PortDirectionInput, Kind: PortKindValue, Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne},
			},
			Outputs: []PortDescriptor{{
				Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue,
				Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "multiply",
			Version:     "1",
			Label:       "Multiply",
			Description: "Multiplies two numeric values.",
			Config:      binarySchema,
			Inputs: []PortDescriptor{
				{Name: "left", Direction: PortDirectionInput, Kind: PortKindValue, Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne},
				{Name: "right", Direction: PortDirectionInput, Kind: PortKindValue, Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne},
			},
			Outputs: []PortDescriptor{{
				Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue,
				Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "normal",
			Version:     "1",
			Label:       "Normal",
			Description: "Produces a normally distributed numeric value.",
			Config:      normalSchema,
			Outputs: []PortDescriptor{{
				Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue,
				Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "correlatedNormal",
			Version:     "1",
			Label:       "Correlated Normal",
			Description: "Produces a seeded multivariate normal object using a named correlation group.",
			Config:      correlatedNormalSchema,
			Outputs: []PortDescriptor{{
				Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue,
				Schema: &model.Schema{Type: "object"}, Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "bernoulli",
			Version:     "1",
			Label:       "Bernoulli",
			Description: "Produces a seeded integer-valued Bernoulli trial.",
			Config:      bernoulliSchema,
			Outputs: []PortDescriptor{{
				Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue,
				Schema: &model.Schema{Type: "integer", Minimum: float64Pointer(0), Maximum: float64Pointer(1)}, Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "binomial",
			Version:     "1",
			Label:       "Binomial",
			Description: "Produces a seeded integer-valued binomial count.",
			Config:      binomialSchema,
			Outputs: []PortDescriptor{{
				Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue,
				Schema: &model.Schema{Type: "integer", Minimum: float64Pointer(0)}, Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "poisson",
			Version:     "1",
			Label:       "Poisson",
			Description: "Produces a seeded Poisson-distributed integer count.",
			Config:      poissonSchema,
			Outputs: []PortDescriptor{{
				Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue,
				Schema: &model.Schema{Type: "integer", Minimum: float64Pointer(0)}, Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "exponential",
			Version:     "1",
			Label:       "Exponential",
			Description: "Produces a seeded exponential waiting time at a configured rate.",
			Config:      exponentialSchema,
			Outputs: []PortDescriptor{{
				Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue,
				Schema: &model.Schema{Type: "number", Minimum: float64Pointer(0)}, Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "triangular",
			Version:     "1",
			Label:       "Triangular",
			Description: "Produces a bounded seeded triangular expert estimate.",
			Config:      triangularSchema,
			Outputs: []PortDescriptor{{
				Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue,
				Schema: &model.Schema{Type: "number", Minimum: float64Pointer(-1000000), Maximum: float64Pointer(1000000)}, Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "lognormal",
			Version:     "1",
			Label:       "Lognormal",
			Description: "Produces a positive seeded lognormal quantity.",
			Config:      lognormalSchema,
			Outputs: []PortDescriptor{{
				Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue,
				Schema: &model.Schema{Type: "number", Minimum: float64Pointer(0)}, Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "empirical",
			Version:     "1",
			Label:       "Empirical",
			Description: "Samples uniformly from bounded model-supplied observations.",
			Config:      empiricalSchema,
			Outputs: []PortDescriptor{{
				Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue,
				Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "bootstrap",
			Version:     "1",
			Label:       "Bootstrap",
			Description: "Resamples bounded observations with replacement and reports a percentile bootstrap statistic interval.",
			Config:      bootstrapSchema,
			Outputs: []PortDescriptor{{
				Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue,
				Schema: &model.Schema{
					Type: "object",
					Properties: map[string]*model.Schema{
						"estimate":   {Type: "number"},
						"lower":      {Type: "number"},
						"upper":      {Type: "number"},
						"method":     {Type: "string"},
						"statistic":  {Type: "string", Enum: []any{"mean", "median"}},
						"sampleSize": {Type: "integer"},
						"resamples":  {Type: "integer"},
					},
					Required: []string{"estimate", "lower", "upper", "method", "statistic", "sampleSize", "resamples"},
				},
				Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "powerAnalysis",
			Version:     "1",
			Label:       "Statistical Power",
			Description: "Runs a bounded one-proportion z-test simulation and emits a per-replication rejection indicator.",
			Config:      powerAnalysisSchema,
			Outputs: []PortDescriptor{{
				Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue,
				Schema: &model.Schema{
					Type: "object",
					Properties: map[string]*model.Schema{
						"reject":                 {Type: "integer", Minimum: float64Pointer(0), Maximum: float64Pointer(1)},
						"test":                   {Type: "string", Enum: []any{"one-proportion-z"}},
						"nullProbability":        {Type: "number"},
						"alternativeProbability": {Type: "number"},
						"effectSize":             {Type: "number"},
						"sampleSize":             {Type: "integer"},
						"significance":           {Type: "number"},
						"sides":                  {Type: "string", Enum: []any{"two-sided", "one-sided-greater"}},
						"criticalValue":          {Type: "number"},
						"rejectionRule":          {Type: "string"},
					},
					Required: []string{"reject", "test", "nullProbability", "alternativeProbability", "effectSize", "sampleSize", "significance", "sides", "criticalValue", "rejectionRule"},
				},
				Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "randomWalk",
			Version:     "1",
			Label:       "Random Walk",
			Description: "Produces a bounded arithmetic random-walk path on the model time grid.",
			Config:      processSchema,
			Outputs: []PortDescriptor{{
				Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue,
				Schema: &model.Schema{Type: "array", Items: &model.Schema{Type: "number"}}, Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "geometricBrownian",
			Version:     "1",
			Label:       "Geometric Brownian",
			Description: "Produces a bounded geometric Brownian-motion path on the model time grid.",
			Config:      processSchema,
			Outputs: []PortDescriptor{{
				Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue,
				Schema: &model.Schema{Type: "array", Items: &model.Schema{Type: "number"}}, Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "meanReverting",
			Version:     "1",
			Label:       "Mean Reverting",
			Description: "Produces a bounded Ornstein-Uhlenbeck mean-reverting path on the model time grid.",
			Config:      processSchema,
			Outputs: []PortDescriptor{{
				Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue,
				Schema: &model.Schema{Type: "array", Items: &model.Schema{Type: "number"}}, Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "portfolio",
			Version:     "1",
			Label:       "Portfolio",
			Description: "Produces a bounded correlated-asset portfolio value and path.",
			Config:      portfolioSchema,
			Outputs: []PortDescriptor{
				{Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue, Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne},
				{Name: "path", Direction: PortDirectionOutput, Kind: PortKindValue, Schema: &model.Schema{Type: "array", Items: &model.Schema{Type: "number"}}, Cardinality: CardinalityOne},
				{Name: "drawdown", Direction: PortDirectionOutput, Kind: PortKindValue, Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne},
				{Name: "loss", Direction: PortDirectionOutput, Kind: PortKindValue, Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne},
			},
		},
		Descriptor{
			Type:        "discountedCashFlow",
			Version:     "1",
			Label:       "Discounted Cash Flow",
			Description: "Calculates present value from bounded dated cash flows.",
			Config:      discountedCashFlowSchema,
			Outputs: []PortDescriptor{{
				Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue,
				Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "europeanOption",
			Version:     "1",
			Label:       "European Option",
			Description: "Estimates a discounted European call or put payoff under risk-neutral geometric Brownian motion.",
			Config:      europeanOptionSchema,
			Outputs: []PortDescriptor{
				{Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue, Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne},
				{Name: "payoff", Direction: PortDirectionOutput, Kind: PortKindValue, Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne},
				{Name: "terminalSpot", Direction: PortDirectionOutput, Kind: PortKindValue, Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne},
			},
		},
		Descriptor{
			Type:        "inventory",
			Version:     "1",
			Label:       "Inventory",
			Description: "Simulates deterministic or seeded demand, replenishment lead time and stockout risk.",
			Config:      inventorySchema,
			Outputs: []PortDescriptor{
				{Name: "endingStock", Direction: PortDirectionOutput, Kind: PortKindValue, Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne},
				{Name: "stockBalance", Direction: PortDirectionOutput, Kind: PortKindValue, Schema: &model.Schema{Type: "array", Items: &model.Schema{Type: "number"}}, Cardinality: CardinalityOne},
				{Name: "stockout", Direction: PortDirectionOutput, Kind: PortKindValue, Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne},
				{Name: "stockoutProbability", Direction: PortDirectionOutput, Kind: PortKindValue, Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne},
			},
		},
		Descriptor{
			Type:        "compare",
			Version:     "1",
			Label:       "Compare",
			Description: "Compares two numeric values.",
			Config:      compareSchema,
			Inputs: []PortDescriptor{
				{Name: "left", Direction: PortDirectionInput, Kind: PortKindValue, Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne},
				{Name: "right", Direction: PortDirectionInput, Kind: PortKindValue, Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne},
			},
			Outputs: []PortDescriptor{{
				Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue,
				Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "conditional",
			Version:     "1",
			Label:       "Conditional",
			Description: "Selects one numeric value based on a condition.",
			Config:      conditionalSchema,
			Inputs: []PortDescriptor{
				{Name: "condition", Direction: PortDirectionInput, Kind: PortKindValue, Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne},
				{Name: "trueValue", Direction: PortDirectionInput, Kind: PortKindValue, Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne},
				{Name: "falseValue", Direction: PortDirectionInput, Kind: PortKindValue, Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne},
			},
			Outputs: []PortDescriptor{{
				Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue,
				Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "measure",
			Version:     "1",
			Label:       "Measure",
			Description: "Marks a numeric value for per-replication measurement.",
			Config:      conditionalSchema,
			Inputs: []PortDescriptor{{
				Name: "value", Direction: PortDirectionInput, Kind: PortKindValue,
				Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne,
			}},
			Outputs: []PortDescriptor{{
				Name: "value", Direction: PortDirectionOutput, Kind: PortKindValue,
				Schema: &model.Schema{Type: "number"}, Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "arrivalSource",
			Version:     "1",
			Label:       "Arrival source",
			Description: "Generates customer arrival events at deterministic or seeded stochastic simulated times.",
			Config:      arrivalSchema,
			Outputs: []PortDescriptor{{
				Name: "entity", Direction: PortDirectionOutput, Kind: PortKindEvent,
				Schema: entitySchema, Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "queue",
			Version:     "1",
			Label:       "Queue",
			Description: "Queues arriving entities until a resource is available.",
			Config:      queueSchema,
			Inputs: []PortDescriptor{{
				Name: "entity", Direction: PortDirectionInput, Kind: PortKindEvent,
				Schema: entitySchema, Cardinality: CardinalityOne,
			}},
			Outputs: []PortDescriptor{{
				Name: "entity", Direction: PortDirectionOutput, Kind: PortKindEvent,
				Schema: entitySchema, Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "resourcePool",
			Version:     "1",
			Label:       "Resource pool",
			Description: "Provides a bounded set of run-local resources.",
			Config:      poolSchema,
			Inputs: []PortDescriptor{
				{
					Name: "acquire", Direction: PortDirectionInput, Kind: PortKindEvent,
					Schema: entitySchema, Cardinality: CardinalityOne,
				},
				{
					Name: "release", Direction: PortDirectionInput, Kind: PortKindEvent,
					Schema: entitySchema, Cardinality: CardinalityOne,
				},
			},
			Outputs: []PortDescriptor{{
				Name: "acquired", Direction: PortDirectionOutput, Kind: PortKindEvent,
				Schema: entitySchema, Cardinality: CardinalityOne,
			}},
		},
		Descriptor{
			Type:        "service",
			Version:     "1",
			Label:       "Service",
			Description: "Services queued entities for a deterministic or seeded stochastic duration.",
			Config:      serviceSchema,
			Inputs: []PortDescriptor{{
				Name: "entity", Direction: PortDirectionInput, Kind: PortKindEvent,
				Schema: entitySchema, Cardinality: CardinalityOne,
			}},
			Outputs: []PortDescriptor{{
				Name: "completed", Direction: PortDirectionOutput, Kind: PortKindEvent,
				Schema: entitySchema, Cardinality: CardinalityOne,
			}},
		},
	)
	if err != nil {
		panic(fmt.Sprintf("invalid built-in component registry: %v", err))
	}
	return registry
}

func Lookup(componentType, version string) (Descriptor, error) {
	return BuiltInRegistry().Lookup(componentType, version)
}

func Get(componentType, version string) (Descriptor, error) {
	return Lookup(componentType, version)
}

func DefaultRegistry() *Registry {
	return BuiltInRegistry()
}

func List() []Descriptor {
	return BuiltInRegistry().List()
}

func ListDescriptors() []Descriptor {
	return List()
}

func registryKey(componentType, version string) string {
	return componentType + "\x00" + version
}

func componentCategory(componentType string) string {
	switch componentType {
	case "arrivalSource", "queue", "resourcePool", "service":
		return "discrete-event-modeling"
	case "portfolio", "discountedCashFlow", "europeanOption":
		return "quantitative-finance"
	case "inventory":
		return "business-and-operations"
	case "randomWalk", "geometricBrownian", "meanReverting":
		return "stochastic-processes"
	case "normal", "correlatedNormal", "bernoulli", "binomial", "poisson",
		"exponential", "triangular", "lognormal", "empirical", "bootstrap", "powerAnalysis":
		return "probability-distributions"
	default:
		return "numerical-basics"
	}
}

func cloneDescriptor(descriptor Descriptor) Descriptor {
	cloned := Descriptor{
		Type:        descriptor.Type,
		Version:     descriptor.Version,
		Label:       descriptor.Label,
		Description: descriptor.Description,
		Category:    descriptor.Category,
		Config:      cloneSchema(descriptor.Config),
		Inputs:      make([]PortDescriptor, len(descriptor.Inputs)),
		Outputs:     make([]PortDescriptor, len(descriptor.Outputs)),
	}
	for i, port := range descriptor.Inputs {
		cloned.Inputs[i] = port
		cloned.Inputs[i].Schema = cloneSchema(port.Schema)
	}
	for i, port := range descriptor.Outputs {
		cloned.Outputs[i] = port
		cloned.Outputs[i].Schema = cloneSchema(port.Schema)
	}
	return cloned
}

func cloneSchema(schema *model.Schema) *model.Schema {
	if schema == nil {
		return nil
	}
	cloned := &model.Schema{
		Type:     schema.Type,
		Required: append([]string(nil), schema.Required...),
		Enum:     make([]any, len(schema.Enum)),
	}
	for i, value := range schema.Enum {
		cloned.Enum[i] = cloneEnumValue(value)
	}
	if schema.Minimum != nil {
		value := *schema.Minimum
		cloned.Minimum = &value
	}
	if schema.Maximum != nil {
		value := *schema.Maximum
		cloned.Maximum = &value
	}
	if schema.Items != nil {
		cloned.Items = cloneSchema(schema.Items)
	}
	if schema.Properties != nil {
		cloned.Properties = make(map[string]*model.Schema, len(schema.Properties))
		for name, property := range schema.Properties {
			cloned.Properties[name] = cloneSchema(property)
		}
	}
	return cloned
}

func cloneEnumValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		cloned := make(map[string]any, len(typed))
		for key, item := range typed {
			cloned[key] = cloneEnumValue(item)
		}
		return cloned
	case []any:
		cloned := make([]any, len(typed))
		for i, item := range typed {
			cloned[i] = cloneEnumValue(item)
		}
		return cloned
	default:
		return value
	}
}

func float64Pointer(value float64) *float64 {
	return &value
}
