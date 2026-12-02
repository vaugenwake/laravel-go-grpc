package tests

import (
	"context"
	"net"
	"testing"

	"go.laravel.com/laraveltest"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	"app/bootstrap"
	"app/services"
)

func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":              "testing",
			"APP_DEBUG":            "true",
			"BCRYPT_ROUNDS":        "4",
			"BROADCAST_CONNECTION": "discard",
			"CACHE_STORE":          "memory",
			"FEATURE_STORE":        "memory",
			"INERTIA_SSR":          "false",
			"MAIL_MAILER":          "log",
			"OTEL_SDK_DISABLED":    "true",
			"QUEUE_CONNECTION":     "sync",
			"SEARCH_ENGINE":        "database",
			"SESSION_DRIVER":       "memory",
			"SMS_SENDER":           "log",
			"WORKFLOW_STORE":       "memory",
		}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, bootstrap.Options(), with...)
}

// GRPC serves the client's application over an in-memory gRPC connection
// with the services that register adds, as grpc:serve does with routes.GRPC.
func GRPC(t testing.TB, client *laraveltest.Client, register func(grpc.ServiceRegistrar)) *grpc.ClientConn {
	t.Helper()

	server := services.From(client.Context()).GRPC
	register(server)

	listener := bufconn.Listen(1 << 20)
	go server.Serve(listener)
	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient("passthrough:///bufconn",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("dial the gRPC server: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	return conn
}
