package rpc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/tracing"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// NewServer returns a gRPC server whose calls run in the application's
// context, as HTTP requests do, so services.From, queries, and logging work
// in every service method.
func NewServer(app *laravel.App) *grpc.Server {
	return grpc.NewServer(
		grpc.ChainUnaryInterceptor(func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (res any, err error) {
			ctx, finish := start(app, ctx, info.FullMethod)
			defer func() { err = finish(recover(), err) }()

			return handler(ctx, req)
		}),
		grpc.ChainStreamInterceptor(func(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) (err error) {
			ctx, finish := start(app, stream.Context(), info.FullMethod)
			defer func() { err = finish(recover(), err) }()

			return handler(srv, scopedStream{stream, ctx})
		}),
		grpc.UnknownServiceHandler(func(_ any, stream grpc.ServerStream) error {
			method, _ := grpc.MethodFromServerStream(stream)

			return status.Errorf(codes.Unimplemented, "unknown method %s", method)
		}),
	)
}

// start begins a call as the HTTP kernel begins a request, and returns the
// function that ends it with the status the client gets.
func start(app *laravel.App, ctx context.Context, method string) (context.Context, func(panicked any, err error) error) {
	started := time.Now()
	// Each call tracks its own writes, as each HTTP request does, so one
	// call's writes don't pin another's reads to the primary...
	ctx = db.TrackWrites(app.Context(ctx))
	ctx, span := tracing.Start(ctx, method, "rpc.system", "grpc", "rpc.method", method)

	return ctx, func(panicked any, err error) error {
		if panicked != nil {
			err = fmt.Errorf("rpc: %s panicked: %v", method, panicked)
		}
		err = reported(ctx, err)
		code := status.Code(err)

		span.SetAttributes(attribute.Int("rpc.grpc.status_code", int(code)))
		if code != codes.OK {
			span.SetStatus(otelcodes.Error, code.String())
		}
		span.End()

		logCall(ctx, method, code, time.Since(started))

		return err
	}
}

// reported reports a failure that isn't a gRPC status, as a handler's 500
// is, and hides its message from the client.
func reported(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if _, ok := status.FromError(err); ok {
		return err
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return status.FromContextError(err).Err()
	}

	laravel.Report(ctx, err)

	return status.Error(codes.Internal, "internal error")
}

// logCall logs a call in the shape of the HTTP request log, so the dev
// console prints it as a request line. Like the HTTP kernel, it logs at info
// only locally, where no platform access log records calls, and logs health
// checks at debug.
func logCall(ctx context.Context, method string, code codes.Code, elapsed time.Duration) {
	level := slog.LevelDebug
	if config.From(ctx).App.Env == config.Local && !strings.HasPrefix(method, "/grpc.health.v1.Health/") {
		level = slog.LevelInfo
	}

	httpStatus := httpStatuses[code]
	slog.Log(ctx, level, fmt.Sprintf("GRPC %s %d", method, httpStatus),
		"status", httpStatus,
		"code", code.String(),
		"duration_ms", float64(elapsed.Microseconds())/1000,
	)
}

// httpStatuses maps each gRPC code to the HTTP status that gRPC's own HTTP
// mapping gives it, so the request log colors calls as it colors requests.
var httpStatuses = map[codes.Code]int{
	codes.OK:                 200,
	codes.Canceled:           499,
	codes.Unknown:            500,
	codes.InvalidArgument:    400,
	codes.DeadlineExceeded:   504,
	codes.NotFound:           404,
	codes.AlreadyExists:      409,
	codes.PermissionDenied:   403,
	codes.ResourceExhausted:  429,
	codes.FailedPrecondition: 400,
	codes.Aborted:            409,
	codes.OutOfRange:         400,
	codes.Unimplemented:      501,
	codes.Internal:           500,
	codes.Unavailable:        503,
	codes.DataLoss:           500,
	codes.Unauthenticated:    401,
}

type scopedStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s scopedStream) Context() context.Context { return s.ctx }
