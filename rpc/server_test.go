package rpc_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	appv1 "app/gen/app/v1"
	"app/tests"
)

type versions struct {
	appv1.UnimplementedVersionServiceServer
	get func(ctx context.Context) (*appv1.GetVersionResponse, error)
}

func (v versions) GetVersion(ctx context.Context, _ *appv1.GetVersionRequest) (*appv1.GetVersionResponse, error) {
	return v.get(ctx)
}

func serve(t *testing.T, client *laraveltest.Client, get func(ctx context.Context) (*appv1.GetVersionResponse, error)) appv1.VersionServiceClient {
	conn := tests.GRPC(t, client, func(s grpc.ServiceRegistrar) {
		appv1.RegisterVersionServiceServer(s, versions{get: get})
	})

	return appv1.NewVersionServiceClient(conn)
}

func TestCallsRunInTheApplicationsContext(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_NAME": "Acme"}))
	rpc := serve(t, client, func(ctx context.Context) (*appv1.GetVersionResponse, error) {
		return &appv1.GetVersionResponse{Laravel: config.From(ctx).App.Name}, nil
	})

	res, err := rpc.GetVersion(t.Context(), &appv1.GetVersionRequest{})
	if err != nil {
		t.Fatalf("GetVersion: %v", err)
	}
	if res.GetLaravel() != "Acme" {
		t.Errorf("the call saw app name %q, want Acme", res.GetLaravel())
	}
}

func TestFailuresAreReportedAndHiddenFromTheClient(t *testing.T) {
	errDatabaseDown := errors.New("database is down at 10.0.0.5")
	client := tests.New(t)
	rpc := serve(t, client, func(context.Context) (*appv1.GetVersionResponse, error) {
		return nil, errDatabaseDown
	})

	_, err := rpc.GetVersion(t.Context(), &appv1.GetVersionRequest{})

	assertStatus(t, err, codes.Internal, "internal error")
	client.AssertReported(errDatabaseDown)
}

func TestStatusErrorsReachTheClientUnreported(t *testing.T) {
	client := tests.New(t)
	rpc := serve(t, client, func(context.Context) (*appv1.GetVersionResponse, error) {
		return nil, status.Error(codes.NotFound, "no such version")
	})

	_, err := rpc.GetVersion(t.Context(), &appv1.GetVersionRequest{})

	assertStatus(t, err, codes.NotFound, "no such version")
	client.AssertNothingReported()
}

func TestAPanicFailsOnlyItsOwnCall(t *testing.T) {
	calls := 0
	rpc := serve(t, tests.New(t), func(context.Context) (*appv1.GetVersionResponse, error) {
		calls++
		if calls == 1 {
			panic("boom")
		}

		return &appv1.GetVersionResponse{}, nil
	})

	_, err := rpc.GetVersion(t.Context(), &appv1.GetVersionRequest{})
	assertStatus(t, err, codes.Internal, "internal error")

	if _, err := rpc.GetVersion(t.Context(), &appv1.GetVersionRequest{}); err != nil {
		t.Errorf("the call after the panic failed: %v", err)
	}
}

func assertStatus(t *testing.T, err error, code codes.Code, message string) {
	t.Helper()

	got := status.Convert(err)
	if got.Code() != code || got.Message() != message {
		t.Errorf("the call failed with %s %q, want %s %q", got.Code(), got.Message(), code, message)
	}
}

func TestCallsAreLoggedLikeHTTPRequests(t *testing.T) {
	logs := captureLogs(t)
	rpc := serve(t, tests.New(t), func(context.Context) (*appv1.GetVersionResponse, error) {
		return nil, status.Error(codes.NotFound, "no such version")
	})

	_, _ = rpc.GetVersion(t.Context(), &appv1.GetVersionRequest{})

	call := logs.find(t, "GRPC /app.v1.VersionService/GetVersion 404")
	if call["status"] != int64(404) || call["code"] != "NotFound" {
		t.Errorf("the call logged status %v and code %v, want 404 and NotFound", call["status"], call["code"])
	}
	if _, ok := call["duration_ms"].(float64); !ok {
		t.Errorf("the call logged duration_ms %v, want a number of milliseconds", call["duration_ms"])
	}
}

type logRecords struct {
	mu      sync.Mutex
	records []slog.Record
}

func captureLogs(t *testing.T) *logRecords {
	logs := &logRecords{}
	previous := slog.Default()
	slog.SetDefault(slog.New(logs))
	t.Cleanup(func() { slog.SetDefault(previous) })

	return logs
}

func (l *logRecords) find(t *testing.T, message string) map[string]any {
	t.Helper()

	l.mu.Lock()
	defer l.mu.Unlock()

	for _, record := range l.records {
		if record.Message != message {
			continue
		}
		attrs := map[string]any{}
		record.Attrs(func(attr slog.Attr) bool {
			attrs[attr.Key] = attr.Value.Any()
			return true
		})

		return attrs
	}
	t.Fatalf("nothing logged %q", message)

	return nil
}

func (l *logRecords) Enabled(context.Context, slog.Level) bool { return true }
func (l *logRecords) WithAttrs([]slog.Attr) slog.Handler       { return l }
func (l *logRecords) WithGroup(string) slog.Handler            { return l }

func (l *logRecords) Handle(_ context.Context, record slog.Record) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.records = append(l.records, record)

	return nil
}

func TestUnknownMethodsAreLogged(t *testing.T) {
	logs := captureLogs(t)
	conn := tests.GRPC(t, tests.New(t), func(grpc.ServiceRegistrar) {})

	err := conn.Invoke(t.Context(), "/app.v1.VersionService/Missing", &appv1.GetVersionRequest{}, &appv1.GetVersionResponse{})

	assertStatus(t, err, codes.Unimplemented, "unknown method /app.v1.VersionService/Missing")
	logs.find(t, "GRPC /app.v1.VersionService/Missing 501")
}

func TestErrorsWithA4xxStatusReachTheClientAsTheirCode(t *testing.T) {
	client := tests.New(t)
	rpc := serve(t, client, func(context.Context) (*appv1.GetVersionResponse, error) {
		return nil, fmt.Errorf("checking ownership: %w", &web.Error{Status: http.StatusForbidden, Message: "That post isn't yours."})
	})

	_, err := rpc.GetVersion(t.Context(), &appv1.GetVersionRequest{})

	assertStatus(t, err, codes.PermissionDenied, "That post isn't yours.")
	client.AssertNothingReported()
}
