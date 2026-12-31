package engine

import (
	"context"
	"strings"
	"testing"
)

func TestEventSchedulerOrdersEqualTimeByPriorityThenSequence(t *testing.T) {
	t.Parallel()

	scheduler, err := NewEventScheduler(100, 100, 100)
	if err != nil {
		t.Fatalf("NewEventScheduler() error = %v", err)
	}

	if err := scheduler.Schedule(10, 10, "first"); err != nil {
		t.Fatalf("Schedule(first) error = %v", err)
	}
	if err := scheduler.Schedule(10, 10, "second"); err != nil {
		t.Fatalf("Schedule(second) error = %v", err)
	}
	if err := scheduler.Schedule(10, 20, "third"); err != nil {
		t.Fatalf("Schedule(third) error = %v", err)
	}
	if err := scheduler.Schedule(5, 100, "early"); err != nil {
		t.Fatalf("Schedule(early) error = %v", err)
	}

	var got []string
	err = scheduler.Run(context.Background(), func(event Event) ([]Event, error) {
		got = append(got, event.Payload.(string))
		return nil, nil
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	want := []string{"early", "first", "second", "third"}
	if len(got) != len(want) {
		t.Fatalf("payload order = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("payload order = %v, want %v", got, want)
		}
	}
}

func TestEventSchedulerBoundsCancellationLimitsAndZeroDelayLoops(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		maxEvents int
		maxTime   int64
		maxZero   int
		setup     func(*EventScheduler) error
		handler   EventHandler
		cancel    bool
		wantError string
	}{
		{
			name:      "pre-cancelled run",
			maxEvents: 10,
			maxTime:   100,
			maxZero:   10,
			cancel:    true,
			wantError: context.Canceled.Error(),
		},
		{
			name:      "event limit",
			maxEvents: 2,
			maxTime:   100,
			maxZero:   10,
			setup: func(s *EventScheduler) error {
				if err := s.Schedule(1, 1, "a"); err != nil {
					return err
				}
				return s.Schedule(2, 1, "b")
			},
			handler: func(event Event) ([]Event, error) {
				if event.Time == 1 {
					return []Event{{Time: 3, Priority: 1, Payload: "c"}}, nil
				}
				return nil, nil
			},
			wantError: "event limit",
		},
		{
			name:      "zero-delay loop",
			maxEvents: 100,
			maxTime:   100,
			maxZero:   3,
			setup: func(s *EventScheduler) error {
				return s.Schedule(1, 1, "start")
			},
			handler: func(event Event) ([]Event, error) {
				return []Event{{Time: event.Time, Priority: 1, Payload: "again"}}, nil
			},
			wantError: "zero-delay limit",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			scheduler, err := NewEventScheduler(tt.maxEvents, tt.maxTime, tt.maxZero)
			if err != nil {
				t.Fatalf("NewEventScheduler() error = %v", err)
			}
			if tt.setup != nil {
				if err := tt.setup(scheduler); err != nil {
					t.Fatalf("setup() error = %v", err)
				}
			}

			ctx := context.Background()
			cancel := func() {}
			if tt.cancel {
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			handler := tt.handler
			if handler == nil {
				handler = func(Event) ([]Event, error) {
					return nil, nil
				}
			}

			err = scheduler.Run(ctx, handler)
			if err == nil {
				t.Fatal("Run() error = nil")
			}
			if !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("Run() error = %q, want it to contain %q", err, tt.wantError)
			}
		})
	}

	t.Run("maximum simulated time", func(t *testing.T) {
		t.Parallel()

		scheduler, err := NewEventScheduler(10, 5, 10)
		if err != nil {
			t.Fatalf("NewEventScheduler() error = %v", err)
		}
		err = scheduler.Schedule(6, 1, "late")
		if err == nil {
			t.Fatal("Schedule() error = nil")
		}
		if !strings.Contains(err.Error(), "simulated time limit") {
			t.Fatalf("Schedule() error = %q, want it to contain simulated time limit", err)
		}
	})
}
