//go:build js && wasm

package main

import (
	"context"
	"encoding/json"
	"sync"
	"syscall/js"

	"github.com/benchmarx-co-uk/monty/internal/runtime/protocol"
)

var (
	cancellations   = make(map[string]context.CancelFunc)
	cancellationsMu sync.Mutex
)

func main() {
	js.Global().Set("montyHandle", js.FuncOf(handleRequest))
	js.Global().Set("montyCancel", js.FuncOf(cancelRequest))
	select {}
}

func handleRequest(_ js.Value, args []js.Value) interface{} {
	if len(args) != 1 {
		return postResponse(protocol.Response{
			ProtocolVersion: protocol.ProtocolVersion,
			Operation:       protocol.OperationError,
			Status:          protocol.StatusError,
			Error:           &protocol.ProtocolError{Code: "INVALID_REQUEST", Message: "request JSON is required"},
		})
	}
	request, err := protocol.ParseRequest([]byte(args[0].String()))
	if err != nil {
		postResponse(protocol.Response{
			ProtocolVersion: protocol.ProtocolVersion,
			RequestID:       "",
			Operation:       protocol.OperationError,
			Status:          protocol.StatusError,
			Error:           &protocol.ProtocolError{Code: "INVALID_REQUEST", Message: err.Error()},
		})
		return nil
	}
	if request.Operation == protocol.OperationCancel {
		cancelRequestByPayload(request)
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancellationsMu.Lock()
	cancellations[request.RequestID] = cancel
	cancellationsMu.Unlock()

	go func() {
		response := protocol.HandleWithProgress(ctx, request, func(progress protocol.Progress) {
			postResponse(protocol.Response{
				ProtocolVersion: protocol.ProtocolVersion,
				RequestID:       request.RequestID,
				Operation:       protocol.OperationProgress,
				Status:          protocol.StatusProgress,
				Progress:        &progress,
			})
		})
		postResponse(response)
		cancellationsMu.Lock()
		delete(cancellations, request.RequestID)
		cancellationsMu.Unlock()
	}()
	return nil
}

func cancelRequest(_ js.Value, args []js.Value) interface{} {
	if len(args) != 1 {
		return nil
	}
	requestID := args[0].String()
	cancellationsMu.Lock()
	cancel := cancellations[requestID]
	cancellationsMu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

func cancelRequestByPayload(request protocol.Request) {
	var payload struct {
		RequestID string `json:"requestId"`
	}
	if err := json.Unmarshal(request.Payload, &payload); err == nil {
		cancelRequest(js.Undefined(), []js.Value{js.ValueOf(payload.RequestID)})
	}
	postResponse(protocol.Response{
		ProtocolVersion: protocol.ProtocolVersion,
		RequestID:       request.RequestID,
		Operation:       protocol.OperationCancel,
		Status:          protocol.StatusCancelled,
	})
}

func postResponse(response protocol.Response) interface{} {
	data, err := json.Marshal(response)
	if err != nil {
		return nil
	}
	callback := js.Global().Get("montyPostResponse")
	if callback.Type() == js.TypeFunction {
		callback.Invoke(string(data))
	}
	return nil
}
