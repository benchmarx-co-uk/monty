package engine

import (
	"container/heap"
	"context"
	"fmt"
)

// Event is an immutable scheduled payload tagged with deterministic execution metadata.
type Event struct {
	Time     int64
	Priority int64
	Sequence uint64
	Payload  any
}

type EventHandler func(Event) ([]Event, error)

type eventHeap []Event

func (h eventHeap) Len() int { return len(h) }
func (h eventHeap) Less(i, j int) bool {
	if h[i].Time != h[j].Time {
		return h[i].Time < h[j].Time
	}
	if h[i].Priority != h[j].Priority {
		return h[i].Priority < h[j].Priority
	}
	return h[i].Sequence < h[j].Sequence
}
func (h eventHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *eventHeap) Push(value any) {
	*h = append(*h, value.(Event))
}
func (h *eventHeap) Pop() any {
	old := *h
	last := old[len(old)-1]
	*h = old[:len(old)-1]
	return last
}

// EventScheduler is a bounded deterministic discrete-event priority queue.
type EventScheduler struct {
	events             eventHeap
	maxEvents          int
	maxSimulatedTime   int64
	maxZeroDelayEvents int
	totalScheduled     int
	nextSequence       uint64
	currentTime        int64
	running            bool
}

func NewEventScheduler(maxEvents int, maxSimulatedTime int64, maxZeroDelayEvents int) (*EventScheduler, error) {
	if maxEvents < 1 {
		return nil, fmt.Errorf("max events must be positive")
	}
	if maxSimulatedTime < 0 {
		return nil, fmt.Errorf("maximum simulated time must not be negative")
	}
	if maxZeroDelayEvents < 1 {
		return nil, fmt.Errorf("zero-delay limit must be positive")
	}
	scheduler := &EventScheduler{
		maxEvents:          maxEvents,
		maxSimulatedTime:   maxSimulatedTime,
		maxZeroDelayEvents: maxZeroDelayEvents,
		currentTime:        0,
	}
	heap.Init(&scheduler.events)
	return scheduler, nil
}

func (s *EventScheduler) Schedule(time, priority int64, payload any) error {
	if s == nil {
		return fmt.Errorf("event scheduler is nil")
	}
	if time < 0 {
		return fmt.Errorf("event time must not be negative")
	}
	if time > s.maxSimulatedTime {
		return fmt.Errorf("event exceeds simulated time limit %d", s.maxSimulatedTime)
	}
	if s.running && time < s.currentTime {
		return fmt.Errorf("event time %d moves backwards from simulated time %d", time, s.currentTime)
	}
	if s.totalScheduled >= s.maxEvents {
		return fmt.Errorf("event limit %d exceeded", s.maxEvents)
	}

	s.nextSequence++
	s.totalScheduled++
	heap.Push(&s.events, Event{
		Time:     time,
		Priority: priority,
		Sequence: s.nextSequence,
		Payload:  payload,
	})
	return nil
}

func (s *EventScheduler) Run(ctx context.Context, handler EventHandler) error {
	if s == nil {
		return fmt.Errorf("event scheduler is nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if handler == nil {
		return fmt.Errorf("event handler is nil")
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	s.running = true
	s.currentTime = 0
	defer func() {
		s.running = false
	}()

	zeroDelayCount := 0
	for s.events.Len() > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		event := heap.Pop(&s.events).(Event)
		if event.Time > s.currentTime {
			s.currentTime = event.Time
			zeroDelayCount = 0
		} else {
			zeroDelayCount++
			if zeroDelayCount > s.maxZeroDelayEvents {
				return fmt.Errorf("zero-delay limit %d exceeded", s.maxZeroDelayEvents)
			}
		}

		followUps, err := handler(event)
		if err != nil {
			return err
		}
		for _, followUp := range followUps {
			if err := s.Schedule(followUp.Time, followUp.Priority, followUp.Payload); err != nil {
				return err
			}
		}
	}
	return nil
}
