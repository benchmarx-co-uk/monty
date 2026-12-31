package main

import (
	"context"
	"encoding/json"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/benchmarx-co-uk/monty/internal/runtime/protocol"
)

func TestCanonicalWebRootIncludesIndex(t *testing.T) {
	t.Parallel()

	webRoot := canonicalWebRoot()
	if _, err := fs.ReadFile(webRoot, "index.html"); err != nil {
		t.Fatalf("read canonical web index: %v", err)
	}
}

func TestNativeRuntimeDescriptorsMatchProtocol(t *testing.T) {
	t.Parallel()

	runtime := NewNativeRuntime()
	response := runtime.Handle(context.Background(), protocol.Request{
		ProtocolVersion: protocol.ProtocolVersion,
		RequestID:       "desktop-descriptors",
		Operation:       protocol.OperationDescriptors,
	})
	if response.Status != protocol.StatusOK || response.Operation != protocol.OperationDescriptors {
		t.Fatalf("descriptor response = %#v", response)
	}
	var payload protocol.DescriptorPayload
	if err := json.Unmarshal(response.Payload, &payload); err != nil {
		t.Fatalf("decode descriptors: %v", err)
	}
	if len(payload.Descriptors) != 29 {
		t.Fatalf("descriptor count = %d, want 29", len(payload.Descriptors))
	}
	foundBootstrap := false
	for _, descriptor := range payload.Descriptors {
		if descriptor.Type == "bootstrap" {
			foundBootstrap = true
			if descriptor.Category != "probability-distributions" || len(descriptor.Outputs) != 1 {
				t.Fatalf("bootstrap descriptor = %#v", descriptor)
			}
		}
	}
	if !foundBootstrap {
		t.Fatal("bootstrap descriptor missing")
	}
}

func TestNativeRuntimeRunMatchesProtocol(t *testing.T) {
	t.Parallel()

	runtime := NewNativeRuntime()
	modelJSON, err := os.ReadFile(filepath.Join("..", "examples", "shop-revenue.json"))
	if err != nil {
		t.Fatal(err)
	}
	request := protocol.Request{
		ProtocolVersion: protocol.ProtocolVersion,
		RequestID:       "desktop-shop-run",
		Operation:       protocol.OperationRun,
		Model:           modelJSON,
	}

	response := runtime.Handle(context.Background(), request)
	if response.Status != protocol.StatusOK {
		t.Fatalf("status = %q, want %q (error=%v)", response.Status, protocol.StatusOK, response.Error)
	}
	var result struct {
		Count     uint64 `json:"count"`
		Summaries map[string]struct {
			Mean float64 `json:"mean"`
		} `json:"summaries"`
	}
	if err := json.Unmarshal(response.Payload, &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.Count != 1000 {
		t.Fatalf("count = %d, want 1000", result.Count)
	}
	revenue, exists := result.Summaries["measurement/value"]
	if !exists {
		t.Fatalf("summaries = %v, want measurement/value", result.Summaries)
	}
	if math.Abs(revenue.Mean-2494.1079639297864) > 1e-12 {
		t.Fatalf("mean = %.17g, want 2494.1079639297864", revenue.Mean)
	}
}
