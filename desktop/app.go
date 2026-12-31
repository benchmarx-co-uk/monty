package main

import (
	"context"
	"encoding/json"
	"os"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/benchmarx-co-uk/monty/internal/runtime/protocol"
)

type NativeRuntime struct {
	mu      sync.Mutex
	cancels map[string]context.CancelFunc
}

func NewNativeRuntime() *NativeRuntime {
	return &NativeRuntime{cancels: make(map[string]context.CancelFunc)}
}

func (r *NativeRuntime) Handle(ctx context.Context, request protocol.Request) protocol.Response {
	if request.Operation == protocol.OperationCancel {
		var payload struct {
			RequestID string `json:"requestId"`
		}
		if err := json.Unmarshal(request.Payload, &payload); err == nil {
			r.mu.Lock()
			cancel := r.cancels[payload.RequestID]
			r.mu.Unlock()
			if cancel != nil {
				cancel()
			}
		}
		return protocol.Response{
			ProtocolVersion: protocol.ProtocolVersion,
			RequestID:       request.RequestID,
			Operation:       protocol.OperationCancel,
			Status:          protocol.StatusCancelled,
		}
	}

	runContext, cancel := context.WithCancel(ctx)
	r.mu.Lock()
	r.cancels[request.RequestID] = cancel
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.cancels, request.RequestID)
		r.mu.Unlock()
		cancel()
	}()

	return protocol.Handle(runContext, request)
}

type App struct {
	ctx     context.Context
	runtime *NativeRuntime
}

func NewApp() *App {
	return &App{runtime: NewNativeRuntime()}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

func (a *App) beforeClose(context.Context) bool {
	return false
}

func (a *App) shutdown(context.Context) {}

func (a *App) HandleRequest(request protocol.Request) protocol.Response {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return a.runtime.Handle(ctx, request)
}

func (a *App) OpenModel() (string, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Open MIMIC model",
		Filters: []runtime.FileFilter{{
			DisplayName: "JSON Models (*.json)",
			Pattern:     "*.json",
		}},
	})
	if err != nil || path == "" {
		return "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (a *App) SaveModel(text string) (string, error) {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title: "Save MIMIC model",
		Filters: []runtime.FileFilter{{
			DisplayName: "JSON Models (*.json)",
			Pattern:     "*.json",
		}},
		DefaultFilename: "mimic-model.json",
	})
	if err != nil || path == "" {
		return "", err
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return "", err
	}
	return path, nil
}
