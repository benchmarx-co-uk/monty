package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/benchmarx-co-uk/monty/internal/components"
	"github.com/benchmarx-co-uk/monty/internal/engine"
	"github.com/benchmarx-co-uk/monty/internal/model"
	"github.com/benchmarx-co-uk/monty/internal/runtime/protocol"
)

func loadAndRun(path string) (*engine.MonteCarloResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read model: %w", err)
	}
	m, err := model.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("validate model: %w", err)
	}
	plan, err := engine.NewCompiler(components.BuiltInRegistry()).Compile(*m)
	if err != nil {
		return nil, fmt.Errorf("compile model: %w", err)
	}
	maxSamples := 1_000_000
	if m.Experiment.MaxSamples != nil {
		maxSamples = *m.Experiment.MaxSamples
	}
	result, err := engine.RunMonteCarloWithExpectedShortfall(
		context.Background(),
		plan,
		m.Experiment.Seed,
		m.Experiment.Replications,
		maxSamples,
		engine.DefaultHistogramBins,
		m.Experiment.Percentiles,
		m.Experiment.Thresholds,
		m.Experiment.ValueAtRisk,
		m.Experiment.ExpectedShortfall,
	)
	if err != nil {
		return nil, fmt.Errorf("run model: %w", err)
	}
	return result, nil
}

func loadAndRunSweep(path string) (*engine.SweepResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read model: %w", err)
	}
	m, err := model.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("validate model: %w", err)
	}
	maxSamples := 1_000_000
	if m.Experiment.MaxSamples != nil {
		maxSamples = *m.Experiment.MaxSamples
	}
	result, err := engine.RunSweepWithThresholdsAndRiskMetrics(
		context.Background(),
		*m,
		maxSamples,
		engine.DefaultHistogramBins,
		m.Experiment.Percentiles,
		m.Experiment.Thresholds,
		m.Experiment.ValueAtRisk,
		m.Experiment.ExpectedShortfall,
	)
	if err != nil {
		return nil, fmt.Errorf("run sweep: %w", err)
	}
	return result, nil
}

func loadAndRunDiscrete(path string) (*engine.DiscreteEventResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read model: %w", err)
	}
	m, err := model.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("validate model: %w", err)
	}
	result, err := engine.RunDiscreteEvent(
		context.Background(),
		m,
		1_000_000,
		1_000_000_000,
		10_000,
	)
	if err != nil {
		return nil, fmt.Errorf("run model: %w", err)
	}
	return result, nil
}

func run(args []string) error {
	if len(args) != 2 || args[0] != "run" {
		return fmt.Errorf("usage: monty run <model.json>")
	}
	data, err := os.ReadFile(args[1])
	if err == nil {
		if m, parseErr := model.Parse(data); parseErr == nil {
			if m.Experiment.Sweep != nil {
				result, err := loadAndRunSweep(args[1])
				if err != nil {
					return err
				}
				encoder := json.NewEncoder(os.Stdout)
				encoder.SetIndent("", "  ")
				if err := encoder.Encode(result); err != nil {
					return fmt.Errorf("encode result: %w", err)
				}
				return nil
			}
			if engine.IsDiscreteModel(m) {
				result, err := loadAndRunDiscrete(args[1])
				if err != nil {
					return err
				}
				encoder := json.NewEncoder(os.Stdout)
				encoder.SetIndent("", "  ")
				if err := encoder.Encode(result); err != nil {
					return fmt.Errorf("encode result: %w", err)
				}
				return nil
			}
		}
	}
	result, err := loadAndRun(args[1])
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(result); err != nil {
		return fmt.Errorf("encode result: %w", err)
	}
	return nil
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "descriptors" {
		response := protocol.Handle(context.Background(), protocol.Request{
			ProtocolVersion: protocol.ProtocolVersion,
			RequestID:       "cli-descriptors",
			Operation:       protocol.OperationDescriptors,
		})
		if response.Status != protocol.StatusOK {
			fmt.Fprintln(os.Stderr, response.Error.Message)
			os.Exit(1)
		}
		if _, err := os.Stdout.Write(response.Payload); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
