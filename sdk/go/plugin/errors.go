package plugin

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"time"

	"connectrpc.com/connect"
	kernelv1 "vantaloom.dev/proto/gen/vantaloom/kernel/v1"
	"vantaloom.dev/sdk/go/diagnostic"
	"vantaloom.dev/sdk/go/transport"
)

type errorReporter struct {
	queue   chan *kernelv1.ReportPluginErrorRequest
	dropped atomic.Uint64
}

func (e *RuntimeEnv) startErrorReporter(ctx context.Context) {
	if e.KernelURL == "" || e.InternalToken == "" {
		return
	}
	r := &errorReporter{queue: make(chan *kernelv1.ReportPluginErrorRequest, 64)}
	e.errors = r
	client := e.KernelTransportClient()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case report := <-r.queue:
				report.Dropped = r.dropped.Swap(0)
				sendCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
				_, err := client.ReportPluginError(sendCtx, connect.NewRequest(report))
				cancel()
				if err != nil {
					r.dropped.Add(report.Dropped + 1)
				}
			}
		}
	}()
}

// ReportError records a failed background operation without waiting for the
// kernel. operation must be a constant identifier and err is only classified.
func (e RuntimeEnv) ReportError(operation string, err error) {
	e.reportError(operation, err, 0, false)
}

func (e RuntimeEnv) reportError(operation string, err error, elapsed time.Duration, stream bool) {
	if e.errors == nil || err == nil || errors.Is(err, context.Canceled) || connect.CodeOf(err) == connect.CodeCanceled {
		return
	}
	report := &kernelv1.ReportPluginErrorRequest{
		Operation:  strings.Clone(operation[:min(len(operation), 176)]),
		Code:       connect.CodeOf(err).String(),
		Reason:     diagnostic.Reason(err.Error()),
		DurationMs: uint32(min(elapsed.Milliseconds(), (1<<32)-1)),
		Stream:     stream,
	}
	select {
	case e.errors.queue <- report:
	default:
		e.errors.dropped.Add(1)
	}
}

// HandlerOptions includes the default wire codecs and streaming error
// reporting. The host observes unary HTTP failures directly.
func (e RuntimeEnv) HandlerOptions() []connect.HandlerOption {
	return append(transport.DefaultHandlerOptions(), connect.WithInterceptors(streamErrors{e}))
}

type streamErrors struct{ env RuntimeEnv }

func (s streamErrors) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc { return next }
func (s streamErrors) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}
func (s streamErrors) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		start := time.Now()
		err := next(ctx, conn)
		s.env.reportError(conn.Spec().Procedure, err, time.Since(start), true)
		return err
	}
}
