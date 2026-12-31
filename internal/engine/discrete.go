package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/benchmarx-co-uk/monty/internal/components"
	"github.com/benchmarx-co-uk/monty/internal/model"
	"github.com/benchmarx-co-uk/monty/internal/stats"
)

type DiscreteEntity struct {
	ID          uint64 `json:"id"`
	ArrivalTime int64  `json:"arrivalTime"`
	Priority    int64  `json:"priority,omitempty"`
	Patience    int64  `json:"-"`
	PrioritySet bool   `json:"-"`
	PatienceSet bool   `json:"-"`
}

type DiscreteTraceEntry struct {
	Replication uint64 `json:"replication"`
	Time        int64  `json:"time"`
	Event       string `json:"event"`
	NodeID      string `json:"nodeId"`
	EntityID    uint64 `json:"entityId"`
	WaitTime    int64  `json:"waitTime,omitempty"`
}

type DiscreteReplicationResult struct {
	Replication               uint64               `json:"replication"`
	Trace                     []DiscreteTraceEntry `json:"trace"`
	WaitTimes                 []float64            `json:"waitTimes"`
	LeadTimes                 []float64            `json:"leadTimes"`
	LeadTimeSummary           stats.Summary        `json:"leadTimeSummary"`
	Abandoned                 uint64               `json:"abandoned"`
	Completed                 uint64               `json:"completed"`
	Deadline                  int64                `json:"deadline,omitempty"`
	DeadlineMisses            uint64               `json:"deadlineMisses"`
	DeadlineMissProbability   float64              `json:"deadlineMissProbability"`
	DeadlineMissMethod        string               `json:"deadlineMissMethod,omitempty"`
	Horizon                   int64                `json:"horizon"`
	HorizonMethod             string               `json:"horizonMethod"`
	ObservationHorizon        int64                `json:"observationHorizon,omitempty"`
	Uptime                    int64                `json:"uptime"`
	Downtime                  int64                `json:"downtime"`
	FailureDowntime           int64                `json:"failureDowntime"`
	MaintenanceDowntime       int64                `json:"maintenanceDowntime"`
	CombinedDowntime          int64                `json:"combinedDowntime"`
	Availability              float64              `json:"availability"`
	AvailabilityMethod        string               `json:"availabilityMethod"`
	Throughput                float64              `json:"throughput"`
	ResourceCapacity          uint64               `json:"resourceCapacity"`
	ResourceBusyTime          int64                `json:"resourceBusyTime"`
	ResourceUtilisation       float64              `json:"resourceUtilisation"`
	ResourceUtilisationMethod string               `json:"resourceUtilisationMethod"`
	ResourceUtilisations      map[string]float64   `json:"resourceUtilisations,omitempty"`
	Summary                   stats.Summary        `json:"summary"`
}

type DiscreteEventResult struct {
	Count                   uint64                      `json:"count"`
	Abandoned               uint64                      `json:"abandoned"`
	TimeUnit                string                      `json:"timeUnit,omitempty"`
	Deadline                int64                       `json:"deadline,omitempty"`
	ObservationHorizon      int64                       `json:"observationHorizon,omitempty"`
	Summary                 stats.Summary               `json:"summary"`
	WaitTimes               []float64                   `json:"waitTimes"`
	LeadTimes               []float64                   `json:"leadTimes"`
	LeadTimeSummary         stats.Summary               `json:"leadTimeSummary"`
	DeadlineMisses          uint64                      `json:"deadlineMisses"`
	DeadlineMissProbability float64                     `json:"deadlineMissProbability"`
	DeadlineMissMethod      string                      `json:"deadlineMissMethod,omitempty"`
	DeadlineMissSummary     stats.Summary               `json:"deadlineMissSummary"`
	Throughput              stats.Summary               `json:"throughput"`
	ResourceUtilisation     stats.Summary               `json:"resourceUtilisation"`
	ReplicationWaitSummary  stats.Summary               `json:"replicationWaitSummary"`
	Availability            stats.Summary               `json:"availability"`
	Trace                   []DiscreteTraceEntry        `json:"trace"`
	Replications            []DiscreteReplicationResult `json:"replications"`
}

type DiscreteEventRunner struct {
	MaxEvents          int
	MaxSimulatedTime   int64
	MaxZeroDelayEvents int
	MaxSamples         int
}

func NewDiscreteEventRunner(maxEvents int, maxSimulatedTime int64, maxZeroDelayEvents, maxSamples int) (*DiscreteEventRunner, error) {
	if maxEvents < 1 {
		return nil, fmt.Errorf("max events must be positive")
	}
	if maxSimulatedTime < 0 {
		return nil, fmt.Errorf("maximum simulated time must not be negative")
	}
	if maxZeroDelayEvents < 1 {
		return nil, fmt.Errorf("zero-delay limit must be positive")
	}
	if maxSamples < 1 {
		return nil, fmt.Errorf("sample cap must be positive")
	}
	return &DiscreteEventRunner{
		MaxEvents:          maxEvents,
		MaxSimulatedTime:   maxSimulatedTime,
		MaxZeroDelayEvents: maxZeroDelayEvents,
		MaxSamples:         maxSamples,
	}, nil
}

func DefaultDiscreteEventRunner() *DiscreteEventRunner {
	runner, err := NewDiscreteEventRunner(1_000_000, 1_000_000_000, 10_000, 1_000_000)
	if err != nil {
		panic(err)
	}
	return runner
}

func (r *DiscreteEventRunner) Run(ctx context.Context, m *model.Model) (*DiscreteEventResult, error) {
	if r == nil {
		return nil, fmt.Errorf("discrete event runner is nil")
	}
	return RunDiscreteEventWithLimits(ctx, m, r.MaxEvents, r.MaxSimulatedTime, r.MaxZeroDelayEvents)
}

type discretePayload struct {
	Kind   string
	Entity DiscreteEntity
}

type discreteQueuedEntity struct {
	Entity DiscreteEntity
}

type downtimeInterval struct {
	Start int64
	End   int64
}

func unionDowntime(intervals []downtimeInterval, horizon int64) int64 {
	if horizon <= 0 || len(intervals) == 0 {
		return 0
	}
	clipped := make([]downtimeInterval, 0, len(intervals))
	for _, interval := range intervals {
		start := interval.Start
		end := interval.End
		if start < 0 {
			start = 0
		}
		if end > horizon {
			end = horizon
		}
		if end > start {
			clipped = append(clipped, downtimeInterval{Start: start, End: end})
		}
	}
	sort.Slice(clipped, func(i, j int) bool {
		if clipped[i].Start != clipped[j].Start {
			return clipped[i].Start < clipped[j].Start
		}
		return clipped[i].End < clipped[j].End
	})
	total := int64(0)
	if len(clipped) == 0 {
		return 0
	}
	currentStart := clipped[0].Start
	currentEnd := clipped[0].End
	for _, interval := range clipped[1:] {
		if interval.Start <= currentEnd {
			if interval.End > currentEnd {
				currentEnd = interval.End
			}
			continue
		}
		total += currentEnd - currentStart
		currentStart = interval.Start
		currentEnd = interval.End
	}
	total += currentEnd - currentStart
	return total
}

func maintenanceIntervals(schedule []model.MaintenanceWindow, horizon int64) []downtimeInterval {
	intervals := make([]downtimeInterval, 0, len(schedule))
	for _, window := range schedule {
		end := window.Start + window.Duration
		if end > horizon {
			end = horizon
		}
		if window.Start < horizon && end > window.Start {
			intervals = append(intervals, downtimeInterval{Start: window.Start, End: end})
		}
	}
	return intervals
}

func lessDiscreteQueuePriority(a, b DiscreteEntity) bool {
	if a.Priority != b.Priority {
		return a.Priority > b.Priority
	}
	if a.ArrivalTime != b.ArrivalTime {
		return a.ArrivalTime < b.ArrivalTime
	}
	return a.ID < b.ID
}

func sortDiscreteQueue(queue []DiscreteEntity) {
	sort.SliceStable(queue, func(i, j int) bool {
		return lessDiscreteQueuePriority(queue[i], queue[j])
	})
}

// IsDiscreteModel reports whether a model contains a built-in event component.
func IsDiscreteModel(m *model.Model) bool {
	if m == nil {
		return false
	}
	for _, node := range m.Nodes {
		switch node.ComponentType {
		case "arrivalSource", "queue", "resourcePool", "service":
			return true
		}
	}
	return false
}

func RunDiscreteEvent(ctx context.Context, m *model.Model, maxEvents int, maxSimulatedTime int64, maxZeroDelayEvents int) (*DiscreteEventResult, error) {
	return RunDiscreteEventWithLimits(ctx, m, maxEvents, maxSimulatedTime, maxZeroDelayEvents)
}

func RunDiscreteEventWithLimits(ctx context.Context, m *model.Model, maxEvents int, maxSimulatedTime int64, maxZeroDelayEvents int) (*DiscreteEventResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if m == nil {
		return nil, fmt.Errorf("model is nil")
	}
	if err := model.ValidateModel(*m); err != nil {
		return nil, fmt.Errorf("invalid model: %w", err)
	}
	if m.Experiment.Replications <= 0 {
		return nil, fmt.Errorf("replications must be positive")
	}
	if m.Experiment.Replications > model.MaxReplications {
		return nil, fmt.Errorf("replications exceeds limit %d", model.MaxReplications)
	}

	registry := modelComponentsRegistry()
	arrivals := findDiscreteNodes(m.Nodes, registry, "arrivalSource")
	if len(arrivals) == 0 {
		return nil, fmt.Errorf("discrete model requires at least one arrivalSource")
	}
	queues := findDiscreteNodes(m.Nodes, registry, "queue")
	pools := findDiscreteNodes(m.Nodes, registry, "resourcePool")
	services := findDiscreteNodes(m.Nodes, registry, "service")
	if len(pools) == 0 {
		return nil, fmt.Errorf("discrete model requires at least one resourcePool")
	}
	if len(services) == 0 {
		return nil, fmt.Errorf("discrete model requires at least one service")
	}

	maxAccumulatorSamples := m.Experiment.Replications * maxEvents
	if maxAccumulatorSamples > 1_000_000 {
		maxAccumulatorSamples = 1_000_000
	}
	if m.Experiment.MaxSamples != nil && *m.Experiment.MaxSamples < maxAccumulatorSamples {
		maxAccumulatorSamples = *m.Experiment.MaxSamples
	}
	accumulator, err := stats.NewAccumulatorWithPercentiles(maxAccumulatorSamples, m.Experiment.Percentiles)
	if err != nil {
		return nil, err
	}
	throughputAccumulator, err := stats.NewAccumulator(maxAccumulatorSamples)
	if err != nil {
		return nil, err
	}
	utilisationAccumulator, err := stats.NewAccumulator(maxAccumulatorSamples)
	if err != nil {
		return nil, err
	}
	replicationWaitAccumulator, err := stats.NewAccumulatorWithPercentiles(maxAccumulatorSamples, m.Experiment.Percentiles)
	if err != nil {
		return nil, err
	}
	leadAccumulator, err := stats.NewAccumulatorWithPercentiles(maxAccumulatorSamples, m.Experiment.Percentiles)
	if err != nil {
		return nil, err
	}
	deadlineMissAccumulator, err := stats.NewAccumulator(maxAccumulatorSamples)
	if err != nil {
		return nil, err
	}
	availabilityAccumulator, err := stats.NewAccumulator(maxAccumulatorSamples)
	if err != nil {
		return nil, err
	}
	deadline := int64(0)
	if m.Experiment.Deadline != nil {
		deadline = *m.Experiment.Deadline
	}
	observationHorizon := int64(0)
	if m.Experiment.ObservationHorizon != nil {
		observationHorizon = *m.Experiment.ObservationHorizon
	}
	result := &DiscreteEventResult{
		TimeUnit:           m.Experiment.TimeUnit,
		Deadline:           deadline,
		ObservationHorizon: observationHorizon,
		Replications:       make([]DiscreteReplicationResult, 0, m.Experiment.Replications),
		WaitTimes:          make([]float64, 0),
		LeadTimes:          make([]float64, 0),
	}

	masterSeed, err := strconv.ParseUint(m.Experiment.Seed, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("experiment seed must be an unsigned 64-bit decimal string")
	}

	if len(m.Connections) > 0 {
		plan, err := NewCompiler(components.BuiltInRegistry()).CompileDiscreteGraph(*m)
		if err != nil {
			return nil, fmt.Errorf("invalid discrete-event graph: %w", err)
		}
		return runDiscreteGraphWithPlan(ctx, m, plan, masterSeed, maxEvents, maxSimulatedTime, maxZeroDelayEvents)
	}

	for replication := uint64(0); replication < uint64(m.Experiment.Replications); replication++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		replicationResult, err := runDiscreteReplication(ctx, m, masterSeed, replication, arrivals, queues, pools, services, maxEvents, maxSimulatedTime, maxZeroDelayEvents)
		if err != nil {
			return nil, err
		}
		result.Replications = append(result.Replications, *replicationResult)
		result.Count += replicationResult.Summary.Count
		result.Abandoned += replicationResult.Abandoned
		result.Trace = append(result.Trace, replicationResult.Trace...)
		result.WaitTimes = append(result.WaitTimes, replicationResult.WaitTimes...)
		result.LeadTimes = append(result.LeadTimes, replicationResult.LeadTimes...)
		for _, wait := range replicationResult.WaitTimes {
			if err := accumulator.Observe(wait); err != nil {
				return nil, err
			}
		}
		for _, leadTime := range replicationResult.LeadTimes {
			if err := leadAccumulator.Observe(leadTime); err != nil {
				return nil, err
			}
		}
		if err := deadlineMissAccumulator.Observe(replicationResult.DeadlineMissProbability); err != nil {
			return nil, err
		}
		result.DeadlineMisses += replicationResult.DeadlineMisses
		if err := throughputAccumulator.Observe(replicationResult.Throughput); err != nil {
			return nil, err
		}
		if err := utilisationAccumulator.Observe(replicationResult.ResourceUtilisation); err != nil {
			return nil, err
		}
		if err := availabilityAccumulator.Observe(replicationResult.Availability); err != nil {
			return nil, err
		}
		if replicationResult.Summary.Count > 0 {
			if err := replicationWaitAccumulator.Observe(replicationResult.Summary.Mean); err != nil {
				return nil, err
			}
		}
	}
	result.Summary = accumulator.Summary()
	result.LeadTimeSummary = leadAccumulator.Summary()
	if len(result.LeadTimes) > 0 {
		result.DeadlineMissProbability = float64(result.DeadlineMisses) / float64(len(result.LeadTimes))
		result.DeadlineMissMethod = "strict-lead-time-greater-than-deadline"
	}
	result.DeadlineMissSummary = markIndependentReplicationSummary(deadlineMissAccumulator.Summary())
	result.Throughput = markIndependentReplicationSummary(throughputAccumulator.Summary())
	result.ResourceUtilisation = markIndependentReplicationSummary(utilisationAccumulator.Summary())
	result.ReplicationWaitSummary = markIndependentReplicationSummary(replicationWaitAccumulator.Summary())
	result.Availability = markIndependentReplicationSummary(availabilityAccumulator.Summary())
	return result, nil
}

func modelComponentsRegistry() *components.Registry {
	return components.BuiltInRegistry()
}

func horizonMethod(observationHorizon int64) string {
	if observationHorizon > 0 {
		return "configured-observation-horizon"
	}
	return "last-recorded-event-time"
}

func markIndependentReplicationSummary(summary stats.Summary) stats.Summary {
	if summary.MeanConfidenceInterval95 != nil {
		summary.MeanConfidenceInterval95.Assumptions = "independent-replications"
	}
	if summary.MeanStudentTConfidenceInterval95 != nil {
		summary.MeanStudentTConfidenceInterval95.Assumptions = "independent-replications"
	}
	return summary
}

func findDiscreteNodes(nodes []model.Node, registry *components.Registry, componentType string) []model.Node {
	found := make([]model.Node, 0)
	for _, node := range nodes {
		if node.ComponentType != componentType {
			continue
		}
		if _, err := registry.Lookup(node.ComponentType, node.ComponentVersion); err == nil {
			found = append(found, node)
		}
	}
	return found
}

func runDiscreteReplication(
	ctx context.Context,
	m *model.Model,
	masterSeed uint64,
	replication uint64,
	arrivals []model.Node,
	queues []model.Node,
	pools []model.Node,
	services []model.Node,
	maxEvents int,
	maxSimulatedTime int64,
	maxZeroDelayEvents int,
) (*DiscreteReplicationResult, error) {
	scheduler, err := NewEventScheduler(maxEvents, maxSimulatedTime, maxZeroDelayEvents)
	if err != nil {
		return nil, err
	}
	observationHorizon := int64(0)
	if m.Experiment.ObservationHorizon != nil {
		observationHorizon = *m.Experiment.ObservationHorizon
	}

	queueCapacity := 0
	queuePriority := int64(0)
	queuePatience := int64(0)
	queuePatienceSet := false
	if len(queues) > 0 {
		if value, err := discreteConfigInt(queues[0].Config, "capacity"); err == nil && value >= 0 {
			queueCapacity = value
		}
		if value, err := discreteConfigInt(queues[0].Config, "priority"); err == nil {
			if value < -1_000_000 || value > 1_000_000 {
				return nil, fmt.Errorf("node %q: queue priority must be between -1000000 and 1000000", queues[0].ID)
			}
			queuePriority = int64(value)
		} else if strings.TrimSpace(string(queues[0].Config)) != "" {
			var raw map[string]json.RawMessage
			if json.Unmarshal(queues[0].Config, &raw) == nil {
				if _, exists := raw["priority"]; exists {
					return nil, fmt.Errorf("node %q: queue priority must be an integer", queues[0].ID)
				}
			}
		}
		if value, err := discreteConfigInt(queues[0].Config, "patience"); err == nil {
			if value < 0 || value > 1_000_000_000 {
				return nil, fmt.Errorf("node %q: queue patience must be between 0 and 1000000000", queues[0].ID)
			}
			queuePatience = int64(value)
			queuePatienceSet = true
		} else {
			var raw map[string]json.RawMessage
			if json.Unmarshal(queues[0].Config, &raw) == nil {
				if _, exists := raw["patience"]; exists {
					return nil, fmt.Errorf("node %q: queue patience must be a non-negative integer", queues[0].ID)
				}
			}
		}
	}
	poolCapacity := 1
	if value, err := discreteConfigInt(pools[0].Config, "capacity"); err == nil && value >= 1 {
		poolCapacity = value
	} else {
		return nil, fmt.Errorf("node %q: resourcePool capacity must be a positive integer", pools[0].ID)
	}
	serviceDuration := int64(0)
	serviceDistribution, hasServiceDistribution, err := discreteConfigDistribution(services[0].Config, "durationDistribution", "serviceTimeDistribution", "distribution", "duration", "serviceTime")
	if err != nil {
		return nil, fmt.Errorf("node %q: %w", services[0].ID, err)
	}
	serviceRng := newStream(masterSeed, replication, services[0].ID)
	if !hasServiceDistribution {
		if value, err := discreteConfigInt(services[0].Config, "duration"); err == nil && value >= 0 {
			serviceDuration = int64(value)
		} else if rawDuration, err := discreteConfigInt(services[0].Config, "serviceTime"); err == nil && rawDuration >= 0 {
			serviceDuration = int64(rawDuration)
		} else {
			return nil, fmt.Errorf("node %q: service duration must be a non-negative integer", services[0].ID)
		}
	}

	waitAccumulator, err := stats.NewAccumulatorWithPercentiles(maxEvents, m.Experiment.Percentiles)
	if err != nil {
		return nil, err
	}
	trace := make([]DiscreteTraceEntry, 0)
	waitTimes := make([]float64, 0)
	abandoned := uint64(0)
	queue := make([]DiscreteEntity, 0)
	available := poolCapacity
	completed := uint64(0)
	resourceBusyTime := int64(0)
	resourceBusyStart := make(map[uint64]int64)
	failureIntervals := make([]downtimeInterval, 0)
	entityArrivalTimes := make(map[uint64]int64)
	leadTimesByEntity := make(map[uint64]float64)

	startService := func(time int64, entity DiscreteEntity) []Event {
		available--
		wait := time - entity.ArrivalTime
		if wait < 0 {
			wait = 0
		}
		waitTimes = append(waitTimes, float64(wait))
		if err := waitAccumulator.Observe(float64(wait)); err != nil {
			return nil
		}
		trace = append(trace, DiscreteTraceEntry{
			Replication: replication,
			Time:        time,
			Event:       "serviceStart",
			NodeID:      services[0].ID,
			EntityID:    entity.ID,
			WaitTime:    wait,
		})
		drawnDuration := serviceDuration
		if hasServiceDistribution {
			drawnDuration, err = sampleDiscreteDuration(services[0].ID, serviceDistribution, serviceRng)
			if err != nil {
				return nil
			}
		}
		completionTime := time + drawnDuration
		if completionTime > maxSimulatedTime {
			return nil
		}
		if observationHorizon > 0 && completionTime > observationHorizon {
			completionTime = observationHorizon
		}
		resourceBusyStart[entity.ID] = time
		return []Event{{
			Time:     completionTime,
			Priority: 20,
			Payload:  discretePayload{Kind: "completion", Entity: entity},
		}}
	}

	for i, arrival := range arrivals {
		count, err := discreteConfigInt(arrival.Config, "count")
		if err != nil {
			return nil, fmt.Errorf("node %q: count must be a positive integer", arrival.ID)
		}
		if count < 1 {
			return nil, fmt.Errorf("node %q: count must be positive", arrival.ID)
		}
		arrivalDistribution, hasArrivalDistribution, err := discreteConfigDistribution(arrival.Config, "interArrivalDistribution", "arrivalDistribution", "intervalDistribution", "distribution", "interval", "interArrivalTime")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", arrival.ID, err)
		}
		interval, err := discreteConfigIntFromNames(arrival.Config, "interval", "interArrivalTime")
		if err != nil {
			interval = 0
		}
		if interval < 0 {
			return nil, fmt.Errorf("node %q: arrival interval must be non-negative", arrival.ID)
		}
		rng := newStream(masterSeed, replication, arrival.ID)
		arrivalTime := int64(0)
		arrivalPriority := queuePriority
		arrivalPrioritySet := false
		if value, err := discreteConfigInt(arrival.Config, "priority"); err == nil {
			if value < -1_000_000 || value > 1_000_000 {
				return nil, fmt.Errorf("node %q: arrival priority must be between -1000000 and 1000000", arrival.ID)
			}
			arrivalPriority = int64(value)
			arrivalPrioritySet = true
		} else {
			var raw map[string]json.RawMessage
			if json.Unmarshal(arrival.Config, &raw) == nil {
				if _, exists := raw["priority"]; exists {
					return nil, fmt.Errorf("node %q: arrival priority must be an integer", arrival.ID)
				}
			}
		}
		arrivalPatience := queuePatience
		arrivalPatienceSet := queuePatienceSet
		if value, err := discreteConfigInt(arrival.Config, "patience"); err == nil {
			if value < 0 || value > 1_000_000_000 {
				return nil, fmt.Errorf("node %q: arrival patience must be between 0 and 1000000000", arrival.ID)
			}
			arrivalPatience = int64(value)
			arrivalPatienceSet = true
		} else {
			var raw map[string]json.RawMessage
			if json.Unmarshal(arrival.Config, &raw) == nil {
				if _, exists := raw["patience"]; exists {
					return nil, fmt.Errorf("node %q: arrival patience must be a non-negative integer", arrival.ID)
				}
			}
		}
		for entityNumber := 1; entityNumber <= count; entityNumber++ {
			if hasArrivalDistribution {
				if entityNumber > 1 {
					draw, drawErr := sampleDiscreteDuration(arrival.ID, arrivalDistribution, rng)
					if drawErr != nil {
						return nil, drawErr
					}
					arrivalTime += draw
				}
			} else if interval > 0 {
				arrivalTime = int64(entityNumber-1) * int64(interval)
			} else if i == 0 {
				arrivalTime = int64(rng.Uint64() % 1)
			}
			if observationHorizon > 0 && arrivalTime >= observationHorizon {
				continue
			}
			if arrivalTime > maxSimulatedTime {
				return nil, fmt.Errorf("node %q: arrival exceeds simulated time limit %d", arrival.ID, maxSimulatedTime)
			}
			entity := DiscreteEntity{
				ID: uint64(entityNumber), ArrivalTime: arrivalTime,
				Priority: arrivalPriority, PrioritySet: arrivalPrioritySet,
				Patience: arrivalPatience, PatienceSet: arrivalPatienceSet,
			}
			if err := scheduler.Schedule(arrivalTime, 10, discretePayload{Kind: "arrival", Entity: entity}); err != nil {
				return nil, err
			}
		}
	}

	err = scheduler.Run(ctx, func(event Event) ([]Event, error) {
		payload, ok := event.Payload.(discretePayload)
		if !ok {
			return nil, fmt.Errorf("invalid discrete event payload")
		}
		switch payload.Kind {
		case "arrival":
			entityArrivalTimes[payload.Entity.ID] = event.Time
			trace = append(trace, DiscreteTraceEntry{
				Replication: replication,
				Time:        event.Time,
				Event:       "arrival",
				NodeID:      arrivals[0].ID,
				EntityID:    payload.Entity.ID,
			})
			if available > 0 {
				return startService(event.Time, payload.Entity), nil
			}
			if queueCapacity > 0 && len(queue) >= queueCapacity {
				return nil, fmt.Errorf("queue %q capacity %d exceeded", queues[0].ID, queueCapacity)
			}
			queue = append(queue, payload.Entity)
			sortDiscreteQueue(queue)
			if payload.Entity.PatienceSet {
				return []Event{{
					Time:     event.Time + payload.Entity.Patience,
					Priority: 15,
					Payload:  discretePayload{Kind: "abandonment", Entity: payload.Entity},
				}}, nil
			}
			return nil, nil
		case "abandonment":
			for i := range queue {
				if queue[i].ID == payload.Entity.ID {
					queue = append(queue[:i], queue[i+1:]...)
					sortDiscreteQueue(queue)
					abandoned++
					trace = append(trace, DiscreteTraceEntry{
						Replication: replication,
						Time:        event.Time,
						Event:       "abandoned",
						NodeID:      queues[0].ID,
						EntityID:    payload.Entity.ID,
					})
					break
				}
			}
			return nil, nil
		case "completion":
			if arrivalTime, exists := entityArrivalTimes[payload.Entity.ID]; exists {
				leadTime := event.Time - arrivalTime
				if leadTime < 0 {
					leadTime = 0
				}
				leadTimesByEntity[payload.Entity.ID] = float64(leadTime)
			}
			trace = append(trace, DiscreteTraceEntry{
				Replication: replication,
				Time:        event.Time,
				Event:       "completion",
				NodeID:      services[0].ID,
				EntityID:    payload.Entity.ID,
			})
			completed++
			if start, exists := resourceBusyStart[payload.Entity.ID]; exists {
				resourceBusyTime += event.Time - start
				failureIntervals = append(failureIntervals, downtimeInterval{Start: start, End: event.Time})
				delete(resourceBusyStart, payload.Entity.ID)
			}
			available++
			if len(queue) > 0 {
				next := queue[0]
				queue = queue[1:]
				return startService(event.Time, next), nil
			}
			return nil, nil
		default:
			return nil, fmt.Errorf("unsupported discrete event kind %q", payload.Kind)
		}
	})
	if err != nil {
		return nil, err
	}

	horizon := int64(0)
	if observationHorizon > 0 {
		horizon = observationHorizon
	} else {
		for _, entry := range trace {
			if entry.Time > horizon {
				horizon = entry.Time
			}
		}
	}
	for _, start := range resourceBusyStart {
		if horizon > start {
			resourceBusyTime += horizon - start
			failureIntervals = append(failureIntervals, downtimeInterval{Start: start, End: horizon})
		}
	}
	throughput := 0.0
	utilisation := 0.0
	resourceCapacity := uint64(poolCapacity)
	if horizon > 0 {
		throughput = float64(completed) / float64(horizon)
		denominator := float64(resourceCapacity) * float64(horizon)
		if denominator > 0 {
			utilisation = float64(resourceBusyTime) / denominator
			if utilisation > 1 {
				utilisation = 1
			}
		}
	}
	uptime := int64(0)
	failureDowntime := unionDowntime(failureIntervals, horizon)
	maintenanceIntervalValues := maintenanceIntervals(m.Experiment.MaintenanceSchedule, horizon)
	maintenanceDowntime := unionDowntime(maintenanceIntervalValues, horizon)
	combinedIntervals := append(append([]downtimeInterval{}, failureIntervals...), maintenanceIntervalValues...)
	combinedDowntime := unionDowntime(combinedIntervals, horizon)
	downtime := combinedDowntime
	availability := 0.0
	availabilityMethod := ""
	if observationHorizon > 0 {
		if downtime > observationHorizon {
			downtime = observationHorizon
		}
		uptime = observationHorizon - downtime
		if uptime < 0 {
			uptime = 0
		}
		availability = float64(uptime) / float64(observationHorizon)
		availabilityMethod = "uptime-over-observation-horizon"
	}
	summaryAccumulator, err := stats.NewAccumulatorWithPercentiles(len(waitTimes), m.Experiment.Percentiles)
	if err != nil {
		return nil, err
	}
	for _, wait := range waitTimes {
		if err := summaryAccumulator.Observe(wait); err != nil {
			return nil, err
		}
	}
	leadTimes := make([]float64, 0, len(leadTimesByEntity))
	entityIDs := make([]uint64, 0, len(leadTimesByEntity))
	for entityID := range leadTimesByEntity {
		entityIDs = append(entityIDs, entityID)
	}
	sort.Slice(entityIDs, func(i, j int) bool { return entityIDs[i] < entityIDs[j] })
	deadlineMisses := uint64(0)
	deadline := int64(0)
	if m.Experiment.Deadline != nil {
		deadline = *m.Experiment.Deadline
	}
	for _, entityID := range entityIDs {
		leadTime := leadTimesByEntity[entityID]
		leadTimes = append(leadTimes, leadTime)
		if m.Experiment.Deadline != nil && leadTime > float64(deadline) {
			deadlineMisses++
		}
	}
	leadSummaryAccumulator, err := stats.NewAccumulatorWithPercentiles(len(leadTimes), m.Experiment.Percentiles)
	if err != nil {
		return nil, err
	}
	for _, leadTime := range leadTimes {
		if err := leadSummaryAccumulator.Observe(leadTime); err != nil {
			return nil, err
		}
	}
	deadlineMissProbability := 0.0
	deadlineMissMethod := ""
	if m.Experiment.Deadline != nil && len(leadTimes) > 0 {
		deadlineMissProbability = float64(deadlineMisses) / float64(len(leadTimes))
		deadlineMissMethod = "strict-lead-time-greater-than-deadline"
	}
	return &DiscreteReplicationResult{
		Replication:               replication,
		Trace:                     trace,
		WaitTimes:                 waitTimes,
		LeadTimes:                 leadTimes,
		LeadTimeSummary:           leadSummaryAccumulator.Summary(),
		Abandoned:                 abandoned,
		Completed:                 completed,
		Deadline:                  deadline,
		DeadlineMisses:            deadlineMisses,
		DeadlineMissProbability:   deadlineMissProbability,
		DeadlineMissMethod:        deadlineMissMethod,
		Horizon:                   horizon,
		HorizonMethod:             horizonMethod(observationHorizon),
		ObservationHorizon:        observationHorizon,
		Uptime:                    uptime,
		Downtime:                  downtime,
		FailureDowntime:           failureDowntime,
		MaintenanceDowntime:       maintenanceDowntime,
		CombinedDowntime:          combinedDowntime,
		Availability:              availability,
		AvailabilityMethod:        availabilityMethod,
		Throughput:                throughput,
		ResourceCapacity:          resourceCapacity,
		ResourceBusyTime:          resourceBusyTime,
		ResourceUtilisation:       utilisation,
		ResourceUtilisationMethod: "time-weighted-busy-time-over-capacity-times-horizon",
		Summary:                   summaryAccumulator.Summary(),
	}, nil
}

type discreteGraphPayload struct {
	Kind       string
	Entity     DiscreteEntity
	SourceNode string
	SourcePort string
	TargetNode string
	TargetPort string
}

func runDiscreteGraphWithPlan(
	ctx context.Context,
	m *model.Model,
	plan *DiscretePlan,
	masterSeed uint64,
	maxEvents int,
	maxSimulatedTime int64,
	maxZeroDelayEvents int,
) (*DiscreteEventResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	maxAccumulatorSamples := m.Experiment.Replications * maxEvents
	if maxAccumulatorSamples > 1_000_000 {
		maxAccumulatorSamples = 1_000_000
	}
	if m.Experiment.MaxSamples != nil && *m.Experiment.MaxSamples < maxAccumulatorSamples {
		maxAccumulatorSamples = *m.Experiment.MaxSamples
	}
	accumulator, err := stats.NewAccumulatorWithPercentiles(maxAccumulatorSamples, m.Experiment.Percentiles)
	if err != nil {
		return nil, err
	}
	throughputAccumulator, err := stats.NewAccumulator(maxAccumulatorSamples)
	if err != nil {
		return nil, err
	}
	utilisationAccumulator, err := stats.NewAccumulator(maxAccumulatorSamples)
	if err != nil {
		return nil, err
	}
	replicationWaitAccumulator, err := stats.NewAccumulatorWithPercentiles(maxAccumulatorSamples, m.Experiment.Percentiles)
	if err != nil {
		return nil, err
	}
	leadAccumulator, err := stats.NewAccumulatorWithPercentiles(maxAccumulatorSamples, m.Experiment.Percentiles)
	if err != nil {
		return nil, err
	}
	deadlineMissAccumulator, err := stats.NewAccumulator(maxAccumulatorSamples)
	if err != nil {
		return nil, err
	}
	availabilityAccumulator, err := stats.NewAccumulator(maxAccumulatorSamples)
	if err != nil {
		return nil, err
	}
	deadline := int64(0)
	if m.Experiment.Deadline != nil {
		deadline = *m.Experiment.Deadline
	}
	observationHorizon := int64(0)
	if m.Experiment.ObservationHorizon != nil {
		observationHorizon = *m.Experiment.ObservationHorizon
	}
	result := &DiscreteEventResult{
		TimeUnit:           m.Experiment.TimeUnit,
		Deadline:           deadline,
		ObservationHorizon: observationHorizon,
		Replications:       make([]DiscreteReplicationResult, 0, m.Experiment.Replications),
		WaitTimes:          make([]float64, 0),
		LeadTimes:          make([]float64, 0),
	}

	nodeByID := make(map[string]DiscreteNodePlan, len(plan.Nodes))
	for _, node := range plan.Nodes {
		nodeByID[node.ID] = node
	}
	routes := make(map[string][]string, len(plan.Connections))
	for _, connection := range plan.Connections {
		key := connection.SourceNode + "\x00" + connection.SourcePort
		routes[key] = append(routes[key], connection.TargetNode+"\x00"+connection.TargetPort)
	}

	for replication := uint64(0); replication < uint64(m.Experiment.Replications); replication++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		replicationResult, err := runDiscreteGraphReplication(
			ctx, m, plan, nodeByID, routes, masterSeed, replication,
			maxEvents, maxSimulatedTime, maxZeroDelayEvents,
		)
		if err != nil {
			return nil, err
		}
		result.Replications = append(result.Replications, *replicationResult)
		result.Count += replicationResult.Summary.Count
		result.Abandoned += replicationResult.Abandoned
		result.Trace = append(result.Trace, replicationResult.Trace...)
		result.WaitTimes = append(result.WaitTimes, replicationResult.WaitTimes...)
		result.LeadTimes = append(result.LeadTimes, replicationResult.LeadTimes...)
		for _, wait := range replicationResult.WaitTimes {
			if err := accumulator.Observe(wait); err != nil {
				return nil, err
			}
		}
		for _, leadTime := range replicationResult.LeadTimes {
			if err := leadAccumulator.Observe(leadTime); err != nil {
				return nil, err
			}
		}
		if err := deadlineMissAccumulator.Observe(replicationResult.DeadlineMissProbability); err != nil {
			return nil, err
		}
		result.DeadlineMisses += replicationResult.DeadlineMisses
		if err := throughputAccumulator.Observe(replicationResult.Throughput); err != nil {
			return nil, err
		}
		if err := utilisationAccumulator.Observe(replicationResult.ResourceUtilisation); err != nil {
			return nil, err
		}
		if err := availabilityAccumulator.Observe(replicationResult.Availability); err != nil {
			return nil, err
		}
		if replicationResult.Summary.Count > 0 {
			if err := replicationWaitAccumulator.Observe(replicationResult.Summary.Mean); err != nil {
				return nil, err
			}
		}
	}
	result.Summary = accumulator.Summary()
	result.LeadTimeSummary = leadAccumulator.Summary()
	if len(result.LeadTimes) > 0 {
		result.DeadlineMissProbability = float64(result.DeadlineMisses) / float64(len(result.LeadTimes))
		result.DeadlineMissMethod = "strict-lead-time-greater-than-deadline"
	}
	result.DeadlineMissSummary = markIndependentReplicationSummary(deadlineMissAccumulator.Summary())
	result.Throughput = markIndependentReplicationSummary(throughputAccumulator.Summary())
	result.ResourceUtilisation = markIndependentReplicationSummary(utilisationAccumulator.Summary())
	result.ReplicationWaitSummary = markIndependentReplicationSummary(replicationWaitAccumulator.Summary())
	result.Availability = markIndependentReplicationSummary(availabilityAccumulator.Summary())
	return result, nil
}

func runDiscreteGraphReplication(
	ctx context.Context,
	m *model.Model,
	plan *DiscretePlan,
	nodeByID map[string]DiscreteNodePlan,
	routes map[string][]string,
	masterSeed uint64,
	replication uint64,
	maxEvents int,
	maxSimulatedTime int64,
	maxZeroDelayEvents int,
) (*DiscreteReplicationResult, error) {
	scheduler, err := NewEventScheduler(maxEvents, maxSimulatedTime, maxZeroDelayEvents)
	if err != nil {
		return nil, err
	}
	observationHorizon := int64(0)
	if m.Experiment.ObservationHorizon != nil {
		observationHorizon = *m.Experiment.ObservationHorizon
	}

	arrivalNodes := make([]DiscreteNodePlan, 0)
	queueNodes := make(map[string]DiscreteNodePlan)
	poolNodes := make(map[string]DiscreteNodePlan)
	serviceNodes := make(map[string]DiscreteNodePlan)
	for _, node := range plan.Nodes {
		switch node.Descriptor.Type {
		case "arrivalSource":
			arrivalNodes = append(arrivalNodes, node)
		case "queue":
			queueNodes[node.ID] = node
		case "resourcePool":
			poolNodes[node.ID] = node
		case "service":
			serviceNodes[node.ID] = node
		}
	}
	queueState := make(map[string][]DiscreteEntity)
	queueCapacity := make(map[string]int)
	queuePriority := make(map[string]int64)
	queuePatience := make(map[string]int64)
	queuePatienceSet := make(map[string]bool)
	for nodeID, node := range queueNodes {
		capacity, err := discreteConfigInt(node.Config, "capacity")
		if err != nil {
			capacity = 0
		}
		if capacity < 0 {
			return nil, fmt.Errorf("node %q: queue capacity must be non-negative", nodeID)
		}
		queueCapacity[nodeID] = capacity
		queueState[nodeID] = make([]DiscreteEntity, 0)
		priority := int64(0)
		if value, err := discreteConfigInt(node.Config, "priority"); err == nil {
			if value < -1_000_000 || value > 1_000_000 {
				return nil, fmt.Errorf("node %q: queue priority must be between -1000000 and 1000000", nodeID)
			}
			priority = int64(value)
		} else {
			var raw map[string]json.RawMessage
			if json.Unmarshal(node.Config, &raw) == nil {
				if _, exists := raw["priority"]; exists {
					return nil, fmt.Errorf("node %q: queue priority must be an integer", nodeID)
				}
			}
		}
		queuePriority[nodeID] = priority
		if value, err := discreteConfigInt(node.Config, "patience"); err == nil {
			if value < 0 || value > 1_000_000_000 {
				return nil, fmt.Errorf("node %q: queue patience must be between 0 and 1000000000", nodeID)
			}
			queuePatience[nodeID] = int64(value)
			queuePatienceSet[nodeID] = true
		} else {
			var raw map[string]json.RawMessage
			if json.Unmarshal(node.Config, &raw) == nil {
				if _, exists := raw["patience"]; exists {
					return nil, fmt.Errorf("node %q: queue patience must be a non-negative integer", nodeID)
				}
			}
		}
	}
	poolAvailable := make(map[string]int)
	poolWaiting := make(map[string][]DiscreteEntity)
	for nodeID, node := range poolNodes {
		capacity, err := discreteConfigInt(node.Config, "capacity")
		if err != nil || capacity < 1 {
			return nil, fmt.Errorf("node %q: resourcePool capacity must be a positive integer", nodeID)
		}
		poolAvailable[nodeID] = capacity
		poolWaiting[nodeID] = make([]DiscreteEntity, 0)
	}
	serviceDuration := make(map[string]int64)
	serviceDistribution := make(map[string]*discreteDurationDistribution)
	serviceHasDistribution := make(map[string]bool)
	serviceRng := make(map[string]*splitMix64)
	for nodeID, node := range serviceNodes {
		distribution, hasDistribution, err := discreteConfigDistribution(node.Config, "durationDistribution", "serviceTimeDistribution", "distribution", "duration", "serviceTime")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", nodeID, err)
		}
		serviceDistribution[nodeID] = distribution
		serviceHasDistribution[nodeID] = hasDistribution
		duration := int64(0)
		if !hasDistribution {
			rawDuration, err := discreteConfigInt(node.Config, "duration")
			if err != nil || rawDuration < 0 {
				return nil, fmt.Errorf("node %q: service duration must be a non-negative integer", nodeID)
			}
			duration = int64(rawDuration)
		}
		serviceDuration[nodeID] = duration
		serviceRng[nodeID] = newStream(masterSeed, replication, nodeID)
	}

	trace := make([]DiscreteTraceEntry, 0)
	waitTimes := make([]float64, 0)
	abandoned := uint64(0)
	completed := uint64(0)
	resourceBusyTime := make(map[string]int64)
	resourceBusyStart := make(map[string]map[uint64]int64)
	failureIntervals := make([]downtimeInterval, 0)
	entityArrivalTimes := make(map[uint64]int64)
	leadTimesByEntity := make(map[uint64]float64)
	for nodeID := range poolNodes {
		resourceBusyTime[nodeID] = 0
		resourceBusyStart[nodeID] = make(map[uint64]int64)
	}

	routeTargets := func(sourceNode, sourcePort string) ([]string, []string, error) {
		targets, exists := routes[sourceNode+"\x00"+sourcePort]
		if !exists {
			return nil, nil, fmt.Errorf("node %q port %q has no graph route", sourceNode, sourcePort)
		}
		nodeIDs := make([]string, 0, len(targets))
		ports := make([]string, 0, len(targets))
		for _, target := range targets {
			parts := strings.SplitN(target, "\x00", 2)
			if len(parts) != 2 {
				return nil, nil, fmt.Errorf("invalid graph route for node %q port %q", sourceNode, sourcePort)
			}
			nodeIDs = append(nodeIDs, parts[0])
			ports = append(ports, parts[1])
		}
		return nodeIDs, ports, nil
	}

	nextEntityID := uint64(1)
	for _, arrivalNode := range arrivalNodes {
		arrivalCount, err := discreteConfigInt(arrivalNode.Config, "count")
		if err != nil || arrivalCount < 1 {
			return nil, fmt.Errorf("node %q: count must be a positive integer", arrivalNode.ID)
		}
		arrivalDistribution, hasArrivalDistribution, err := discreteConfigDistribution(arrivalNode.Config, "interArrivalDistribution", "arrivalDistribution", "intervalDistribution", "distribution", "interval", "interArrivalTime")
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", arrivalNode.ID, err)
		}
		arrivalInterval, err := discreteConfigIntFromNames(arrivalNode.Config, "interval", "interArrivalTime")
		if err != nil {
			arrivalInterval = 0
		}
		if arrivalInterval < 0 {
			return nil, fmt.Errorf("node %q: arrival interval must be non-negative", arrivalNode.ID)
		}
		arrivalRng := newStream(masterSeed, replication, arrivalNode.ID)
		arrivalTime := int64(0)
		arrivalPriority := int64(0)
		arrivalPrioritySet := false
		if value, err := discreteConfigInt(arrivalNode.Config, "priority"); err == nil {
			if value < -1_000_000 || value > 1_000_000 {
				return nil, fmt.Errorf("node %q: arrival priority must be between -1000000 and 1000000", arrivalNode.ID)
			}
			arrivalPriority = int64(value)
			arrivalPrioritySet = true
		} else {
			var raw map[string]json.RawMessage
			if json.Unmarshal(arrivalNode.Config, &raw) == nil {
				if _, exists := raw["priority"]; exists {
					return nil, fmt.Errorf("node %q: arrival priority must be an integer", arrivalNode.ID)
				}
			}
		}
		arrivalPatience := int64(0)
		arrivalPatienceSet := false
		if value, err := discreteConfigInt(arrivalNode.Config, "patience"); err == nil {
			if value < 0 || value > 1_000_000_000 {
				return nil, fmt.Errorf("node %q: arrival patience must be between 0 and 1000000000", arrivalNode.ID)
			}
			arrivalPatience = int64(value)
			arrivalPatienceSet = true
		} else {
			var raw map[string]json.RawMessage
			if json.Unmarshal(arrivalNode.Config, &raw) == nil {
				if _, exists := raw["patience"]; exists {
					return nil, fmt.Errorf("node %q: arrival patience must be a non-negative integer", arrivalNode.ID)
				}
			}
		}
		for entityNumber := 1; entityNumber <= arrivalCount; entityNumber++ {
			if hasArrivalDistribution {
				if entityNumber > 1 {
					draw, err := sampleDiscreteDuration(arrivalNode.ID, arrivalDistribution, arrivalRng)
					if err != nil {
						return nil, err
					}
					arrivalTime += draw
				}
			} else {
				arrivalTime = int64(entityNumber-1) * int64(arrivalInterval)
			}
			if observationHorizon > 0 && arrivalTime >= observationHorizon {
				continue
			}
			if arrivalTime > maxSimulatedTime {
				return nil, fmt.Errorf("node %q: arrival exceeds simulated time limit %d", arrivalNode.ID, maxSimulatedTime)
			}
			entity := DiscreteEntity{
				ID: nextEntityID, ArrivalTime: arrivalTime,
				Priority: arrivalPriority, PrioritySet: arrivalPrioritySet,
				Patience: arrivalPatience, PatienceSet: arrivalPatienceSet,
			}
			nextEntityID++
			if err := scheduler.Schedule(arrivalTime, 10, discreteGraphPayload{
				Kind: "arrival", Entity: entity, SourceNode: arrivalNode.ID, SourcePort: "entity",
			}); err != nil {
				return nil, err
			}
		}
	}

	err = scheduler.Run(ctx, func(event Event) ([]Event, error) {
		payload, ok := event.Payload.(discreteGraphPayload)
		if !ok {
			return nil, fmt.Errorf("invalid graph discrete event payload")
		}

		if payload.Kind == "arrival" {
			entityArrivalTimes[payload.Entity.ID] = event.Time
			trace = append(trace, DiscreteTraceEntry{
				Replication: replication, Time: event.Time, Event: "arrival",
				NodeID: payload.SourceNode, EntityID: payload.Entity.ID,
			})
			targetNodes, targetPorts, err := routeTargets(payload.SourceNode, payload.SourcePort)
			if err != nil {
				return nil, err
			}
			events := make([]Event, 0, len(targetNodes))
			for i, targetNode := range targetNodes {
				if _, exists := nodeByID[targetNode]; !exists {
					return nil, fmt.Errorf("route target node %q is missing", targetNode)
				}
				events = append(events, Event{
					Time: event.Time, Priority: 20,
					Payload: discreteGraphPayload{
						Kind: "route", Entity: payload.Entity,
						TargetNode: targetNode, TargetPort: targetPorts[i],
					},
				})
			}
			return events, nil
		}

		if payload.Kind == "completion" {
			if arrivalTime, exists := entityArrivalTimes[payload.Entity.ID]; exists {
				leadTime := event.Time - arrivalTime
				if leadTime < 0 {
					leadTime = 0
				}
				leadTimeValue := float64(leadTime)
				if existing, exists := leadTimesByEntity[payload.Entity.ID]; !exists || leadTimeValue > existing {
					leadTimesByEntity[payload.Entity.ID] = leadTimeValue
				}
			}
			trace = append(trace, DiscreteTraceEntry{
				Replication: replication, Time: event.Time, Event: "completion",
				NodeID: payload.SourceNode, EntityID: payload.Entity.ID,
			})
			completed++
			targetNodes, targetPorts, err := routeTargets(payload.SourceNode, payload.SourcePort)
			if err != nil {
				return nil, err
			}
			events := make([]Event, 0, len(targetNodes))
			for i, targetNode := range targetNodes {
				events = append(events, Event{
					Time: event.Time, Priority: 70,
					Payload: discreteGraphPayload{
						Kind: "route", Entity: payload.Entity,
						TargetNode: targetNode, TargetPort: targetPorts[i],
					},
				})
			}
			return events, nil
		}

		if payload.Kind == "abandonment" {
			waiting := poolWaiting[payload.TargetNode]
			for i := range waiting {
				if waiting[i].ID == payload.Entity.ID {
					waiting = append(waiting[:i], waiting[i+1:]...)
					poolWaiting[payload.TargetNode] = waiting
					abandoned++
					trace = append(trace, DiscreteTraceEntry{
						Replication: replication, Time: event.Time, Event: "abandoned",
						NodeID: payload.TargetNode, EntityID: payload.Entity.ID,
					})
					break
				}
			}
			return nil, nil
		}

		if payload.Kind != "route" {
			return nil, fmt.Errorf("unsupported graph discrete event kind %q", payload.Kind)
		}

		targetNode, exists := nodeByID[payload.TargetNode]
		if !exists {
			return nil, fmt.Errorf("route target node %q is missing", payload.TargetNode)
		}
		switch targetNode.Descriptor.Type {
		case "queue":
			if payload.TargetPort != "entity" {
				return nil, fmt.Errorf("node %q: unsupported target port %q", targetNode.ID, payload.TargetPort)
			}
			capacity := queueCapacity[targetNode.ID]
			queue := queueState[targetNode.ID]
			if capacity > 0 && len(queue) >= capacity {
				return nil, fmt.Errorf("queue %q capacity %d exceeded", targetNode.ID, capacity)
			}
			entity := payload.Entity
			if !entity.PrioritySet {
				entity.Priority = queuePriority[targetNode.ID]
				entity.PrioritySet = true
			}
			if !entity.PatienceSet && queuePatienceSet[targetNode.ID] {
				entity.Patience = queuePatience[targetNode.ID]
				entity.PatienceSet = true
			}
			queue = append(queue, entity)
			queueState[targetNode.ID] = queue
			trace = append(trace, DiscreteTraceEntry{
				Replication: replication, Time: event.Time, Event: "queue",
				NodeID: targetNode.ID, EntityID: entity.ID,
			})
			sortDiscreteQueue(queue)
			queue = queue[1:]
			queueState[targetNode.ID] = queue
			targetNodes, targetPorts, err := routeTargets(targetNode.ID, "entity")
			if err != nil {
				return nil, err
			}
			events := make([]Event, 0, len(targetNodes))
			for i, targetNodeID := range targetNodes {
				events = append(events, Event{
					Time: event.Time, Priority: 30,
					Payload: discreteGraphPayload{
						Kind: "route", Entity: entity,
						TargetNode: targetNodeID, TargetPort: targetPorts[i],
					},
				})
				if entity.PatienceSet {
					if _, isPool := poolNodes[targetNodeID]; isPool {
						events = append(events, Event{
							Time: event.Time + entity.Patience, Priority: 15,
							Payload: discreteGraphPayload{
								Kind: "abandonment", Entity: entity,
								TargetNode: targetNodeID,
							},
						})
					}
				}
			}
			return events, nil

		case "resourcePool":
			switch payload.TargetPort {
			case "acquire":
				trace = append(trace, DiscreteTraceEntry{
					Replication: replication, Time: event.Time, Event: "resourceAcquire",
					NodeID: targetNode.ID, EntityID: payload.Entity.ID,
				})
				if poolAvailable[targetNode.ID] > 0 {
					poolAvailable[targetNode.ID]--
					resourceBusyStart[targetNode.ID][payload.Entity.ID] = event.Time
					acquiredNodes, acquiredPorts, err := routeTargets(targetNode.ID, "acquired")
					if err != nil {
						return nil, err
					}
					events := make([]Event, 0, len(acquiredNodes))
					for i, acquiredNode := range acquiredNodes {
						events = append(events, Event{
							Time: event.Time, Priority: 40,
							Payload: discreteGraphPayload{
								Kind: "route", Entity: payload.Entity,
								TargetNode: acquiredNode,
								TargetPort: acquiredPorts[i],
							},
						})
					}
					return events, nil
				}
				poolWaiting[targetNode.ID] = append(poolWaiting[targetNode.ID], payload.Entity)
				waiting := poolWaiting[targetNode.ID]
				sortDiscreteQueue(waiting)
				poolWaiting[targetNode.ID] = waiting
				return nil, nil

			case "release":
				trace = append(trace, DiscreteTraceEntry{
					Replication: replication, Time: event.Time, Event: "resourceRelease",
					NodeID: targetNode.ID, EntityID: payload.Entity.ID,
				})
				if start, exists := resourceBusyStart[targetNode.ID][payload.Entity.ID]; exists {
					resourceBusyTime[targetNode.ID] += event.Time - start
					failureIntervals = append(failureIntervals, downtimeInterval{Start: start, End: event.Time})
					delete(resourceBusyStart[targetNode.ID], payload.Entity.ID)
				}
				poolAvailable[targetNode.ID]++
				waiting := poolWaiting[targetNode.ID]
				if len(waiting) == 0 {
					return nil, nil
				}
				next := waiting[0]
				waiting = waiting[1:]
				poolWaiting[targetNode.ID] = waiting
				poolAvailable[targetNode.ID]--
				resourceBusyStart[targetNode.ID][next.ID] = event.Time
				acquiredNodes, acquiredPorts, err := routeTargets(targetNode.ID, "acquired")
				if err != nil {
					return nil, err
				}
				trace = append(trace, DiscreteTraceEntry{
					Replication: replication, Time: event.Time, Event: "resourceAcquired",
					NodeID: targetNode.ID, EntityID: next.ID,
				})
				events := make([]Event, 0, len(acquiredNodes))
				for i, acquiredNode := range acquiredNodes {
					events = append(events, Event{
						Time: event.Time, Priority: 40,
						Payload: discreteGraphPayload{
							Kind: "route", Entity: next,
							TargetNode: acquiredNode,
							TargetPort: acquiredPorts[i],
						},
					})
				}
				return events, nil
			default:
				return nil, fmt.Errorf("node %q: unsupported target port %q", targetNode.ID, payload.TargetPort)
			}

		case "service":
			if payload.TargetPort != "entity" {
				return nil, fmt.Errorf("node %q: unsupported target port %q", targetNode.ID, payload.TargetPort)
			}
			wait := event.Time - payload.Entity.ArrivalTime
			if wait < 0 {
				wait = 0
			}
			waitTimes = append(waitTimes, float64(wait))
			trace = append(trace, DiscreteTraceEntry{
				Replication: replication, Time: event.Time, Event: "serviceStart",
				NodeID: targetNode.ID, EntityID: payload.Entity.ID, WaitTime: wait,
			})
			drawnDuration := serviceDuration[targetNode.ID]
			if serviceHasDistribution[targetNode.ID] {
				var err error
				drawnDuration, err = sampleDiscreteDuration(targetNode.ID, serviceDistribution[targetNode.ID], serviceRng[targetNode.ID])
				if err != nil {
					return nil, err
				}
			}
			completionTime := event.Time + drawnDuration
			if completionTime > maxSimulatedTime {
				return nil, fmt.Errorf("node %q: service completion exceeds simulated time limit %d", targetNode.ID, maxSimulatedTime)
			}
			if observationHorizon > 0 && completionTime > observationHorizon {
				completionTime = observationHorizon
			}
			return []Event{{
				Time: completionTime, Priority: 60,
				Payload: discreteGraphPayload{
					Kind: "completion", Entity: payload.Entity,
					SourceNode: targetNode.ID, SourcePort: "completed",
				},
			}}, nil
		default:
			return nil, fmt.Errorf("node %q: unsupported graph target component %q", targetNode.ID, targetNode.Descriptor.Type)
		}
	})
	if err != nil {
		return nil, err
	}

	horizon := int64(0)
	if observationHorizon > 0 {
		horizon = observationHorizon
	} else {
		for _, entry := range trace {
			if entry.Time > horizon {
				horizon = entry.Time
			}
		}
	}
	resourceCapacity := uint64(0)
	totalBusyTime := int64(0)
	resourceUtilisations := make(map[string]float64)
	for nodeID, poolNode := range poolNodes {
		capacity, err := discreteConfigInt(poolNode.Config, "capacity")
		if err != nil || capacity < 1 {
			return nil, fmt.Errorf("node %q: resourcePool capacity must be a positive integer", nodeID)
		}
		resourceCapacity += uint64(capacity)
		for _, start := range resourceBusyStart[nodeID] {
			if horizon > start {
				resourceBusyTime[nodeID] += horizon - start
				failureIntervals = append(failureIntervals, downtimeInterval{Start: start, End: horizon})
			}
		}
		totalBusyTime += resourceBusyTime[nodeID]
		perPool := 0.0
		denominator := float64(capacity) * float64(horizon)
		if denominator > 0 {
			perPool = float64(resourceBusyTime[nodeID]) / denominator
			if perPool > 1 {
				perPool = 1
			}
		}
		resourceUtilisations[nodeID] = perPool
	}
	throughput := 0.0
	utilisation := 0.0
	if horizon > 0 {
		throughput = float64(completed) / float64(horizon)
		denominator := float64(resourceCapacity) * float64(horizon)
		if denominator > 0 {
			utilisation = float64(totalBusyTime) / denominator
			if utilisation > 1 {
				utilisation = 1
			}
		}
	}
	uptime := int64(0)
	failureDowntime := unionDowntime(failureIntervals, horizon)
	maintenanceIntervalValues := maintenanceIntervals(m.Experiment.MaintenanceSchedule, horizon)
	maintenanceDowntime := unionDowntime(maintenanceIntervalValues, horizon)
	combinedIntervals := append(append([]downtimeInterval{}, failureIntervals...), maintenanceIntervalValues...)
	combinedDowntime := unionDowntime(combinedIntervals, horizon)
	downtime := combinedDowntime
	availability := 0.0
	availabilityMethod := ""
	if observationHorizon > 0 {
		if downtime > observationHorizon {
			downtime = observationHorizon
		}
		uptime = observationHorizon - downtime
		availability = float64(uptime) / float64(observationHorizon)
		availabilityMethod = "uptime-over-observation-horizon"
	}
	summaryAccumulator, err := stats.NewAccumulatorWithPercentiles(len(waitTimes), m.Experiment.Percentiles)
	if err != nil {
		return nil, err
	}
	for _, wait := range waitTimes {
		if err := summaryAccumulator.Observe(wait); err != nil {
			return nil, err
		}
	}
	leadTimes := make([]float64, 0, len(leadTimesByEntity))
	entityIDs := make([]uint64, 0, len(leadTimesByEntity))
	for entityID := range leadTimesByEntity {
		entityIDs = append(entityIDs, entityID)
	}
	sort.Slice(entityIDs, func(i, j int) bool { return entityIDs[i] < entityIDs[j] })
	deadlineMisses := uint64(0)
	deadline := int64(0)
	if m.Experiment.Deadline != nil {
		deadline = *m.Experiment.Deadline
	}
	for _, entityID := range entityIDs {
		leadTime := leadTimesByEntity[entityID]
		leadTimes = append(leadTimes, leadTime)
		if m.Experiment.Deadline != nil && leadTime > float64(deadline) {
			deadlineMisses++
		}
	}
	leadSummaryAccumulator, err := stats.NewAccumulatorWithPercentiles(len(leadTimes), m.Experiment.Percentiles)
	if err != nil {
		return nil, err
	}
	for _, leadTime := range leadTimes {
		if err := leadSummaryAccumulator.Observe(leadTime); err != nil {
			return nil, err
		}
	}
	deadlineMissProbability := 0.0
	deadlineMissMethod := ""
	if m.Experiment.Deadline != nil && len(leadTimes) > 0 {
		deadlineMissProbability = float64(deadlineMisses) / float64(len(leadTimes))
		deadlineMissMethod = "strict-lead-time-greater-than-deadline"
	}
	return &DiscreteReplicationResult{
		Replication:               replication,
		Trace:                     trace,
		WaitTimes:                 waitTimes,
		LeadTimes:                 leadTimes,
		LeadTimeSummary:           leadSummaryAccumulator.Summary(),
		Abandoned:                 abandoned,
		Completed:                 completed,
		Deadline:                  deadline,
		DeadlineMisses:            deadlineMisses,
		DeadlineMissProbability:   deadlineMissProbability,
		DeadlineMissMethod:        deadlineMissMethod,
		Horizon:                   horizon,
		HorizonMethod:             horizonMethod(observationHorizon),
		ObservationHorizon:        observationHorizon,
		Uptime:                    uptime,
		Downtime:                  downtime,
		FailureDowntime:           failureDowntime,
		MaintenanceDowntime:       maintenanceDowntime,
		CombinedDowntime:          combinedDowntime,
		Availability:              availability,
		AvailabilityMethod:        availabilityMethod,
		Throughput:                throughput,
		ResourceCapacity:          resourceCapacity,
		ResourceBusyTime:          totalBusyTime,
		ResourceUtilisation:       utilisation,
		ResourceUtilisationMethod: "time-weighted-busy-time-over-capacity-times-horizon",
		ResourceUtilisations:      resourceUtilisations,
		Summary:                   summaryAccumulator.Summary(),
	}, nil
}

func discreteConfigInt(config json.RawMessage, name string) (int, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(config, &object); err != nil {
		return 0, err
	}
	raw, exists := object[name]
	if !exists {
		return 0, fmt.Errorf("%s is required", name)
	}
	var value int
	if err := json.Unmarshal(raw, &value); err != nil {
		return 0, fmt.Errorf("%s must be an integer", name)
	}
	return value, nil
}

func discreteConfigIntFromNames(config json.RawMessage, names ...string) (int, error) {
	for _, name := range names {
		value, err := discreteConfigInt(config, name)
		if err == nil {
			return value, nil
		}
	}
	return 0, fmt.Errorf("none of %v is configured", names)
}

type discreteDurationDistribution struct {
	Kind   string
	Lambda int
	Rate   float64
}

func discreteConfigDistribution(config json.RawMessage, names ...string) (*discreteDurationDistribution, bool, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(config, &object); err != nil {
		return nil, false, fmt.Errorf("invalid discrete configuration: %w", err)
	}

	var raw json.RawMessage
	for _, name := range names {
		if candidate, exists := object[name]; exists {
			raw = candidate
			break
		}
	}
	if len(raw) == 0 {
		return nil, false, nil
	}

	var kind string
	params := object
	trimmed := string(raw)
	if strings.TrimSpace(trimmed) == "" {
		return nil, false, nil
	}
	first := strings.TrimSpace(trimmed)[0]
	if first >= '0' && first <= '9' || first == '-' || first == '+' || first == '.' {
		return nil, false, nil
	}
	var kindText string
	if err := json.Unmarshal(raw, &kindText); err == nil {
		kind = kindText
	} else {
		var nested map[string]json.RawMessage
		if err := json.Unmarshal(raw, &nested); err != nil {
			return nil, false, fmt.Errorf("distribution must be a string or object")
		}
		params = nested
		for _, name := range []string{"type", "kind", "distribution"} {
			if value, exists := nested[name]; exists {
				if err := json.Unmarshal(value, &kindText); err != nil {
					return nil, false, fmt.Errorf("distribution type must be a string")
				}
				kind = kindText
				break
			}
		}
		if parameters, exists := nested["parameters"]; exists {
			if err := json.Unmarshal(parameters, &params); err != nil {
				return nil, false, fmt.Errorf("distribution parameters must be an object")
			}
		}
	}

	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		return nil, false, fmt.Errorf("distribution type is required")
	}

	switch kind {
	case "exponential":
		rateText, exists := params["rate"]
		if !exists {
			return nil, false, fmt.Errorf("exponential distribution rate is required")
		}
		var rate float64
		if err := json.Unmarshal(rateText, &rate); err != nil {
			return nil, false, fmt.Errorf("exponential distribution rate must be finite")
		}
		if math.IsNaN(rate) || math.IsInf(rate, 0) || rate <= 0 || rate > 1000000 {
			return nil, false, fmt.Errorf("exponential distribution rate must be finite and between 0 and 1000000")
		}
		return &discreteDurationDistribution{Kind: kind, Rate: rate}, true, nil
	case "poisson":
		lambdaText, exists := params["lambda"]
		if !exists {
			return nil, false, fmt.Errorf("poisson distribution lambda is required")
		}
		var lambda float64
		if err := json.Unmarshal(lambdaText, &lambda); err != nil || math.IsNaN(lambda) || math.IsInf(lambda, 0) || math.Trunc(lambda) != lambda {
			return nil, false, fmt.Errorf("poisson distribution lambda must be an integer")
		}
		if lambda < 0 || lambda > 100000 {
			return nil, false, fmt.Errorf("poisson distribution lambda must be between 0 and 100000")
		}
		return &discreteDurationDistribution{Kind: kind, Lambda: int(lambda)}, true, nil
	default:
		return nil, false, fmt.Errorf("unsupported discrete distribution %q", kind)
	}
}

func sampleDiscreteDuration(nodeID string, distribution *discreteDurationDistribution, rng *splitMix64) (int64, error) {
	if distribution == nil {
		return 0, fmt.Errorf("node %q: discrete distribution is nil", nodeID)
	}
	switch distribution.Kind {
	case "exponential":
		u := rng.Float64()
		value := -math.Log1p(-u) / distribution.Rate
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
			return 0, fmt.Errorf("node %q: exponential duration must be finite and non-negative", nodeID)
		}
		rounded := math.Ceil(value)
		if rounded > float64(math.MaxInt64) {
			return 0, fmt.Errorf("node %q: exponential duration exceeds integer bounds", nodeID)
		}
		return int64(rounded), nil
	case "poisson":
		if distribution.Lambda == 0 {
			return 0, nil
		}
		limit := math.Exp(-float64(distribution.Lambda))
		product := 1.0
		count := 0
		for {
			product *= rng.Float64()
			if product <= limit {
				break
			}
			count++
			if count > 100000 {
				return 0, fmt.Errorf("node %q: poisson duration exceeded the bounded operation limit", nodeID)
			}
		}
		return int64(count), nil
	default:
		return 0, fmt.Errorf("node %q: unsupported discrete distribution %q", nodeID, distribution.Kind)
	}
}
