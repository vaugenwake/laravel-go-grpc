package feature_test

import (
	"testing"

	laravel "go.laravel.com"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	appv1 "app/gen/app/v1"
	"app/routes"
	"app/tests"
)

func TestTheGRPCServiceReportsLaravelsVersion(t *testing.T) {
	conn := tests.GRPC(t, tests.New(t), routes.GRPC)

	res, err := appv1.NewVersionServiceClient(conn).GetVersion(t.Context(), &appv1.GetVersionRequest{})
	if err != nil {
		t.Fatalf("GetVersion: %v", err)
	}
	if res.GetLaravel() != laravel.Version {
		t.Errorf("GetVersion returned %q, want %q", res.GetLaravel(), laravel.Version)
	}
}

func TestTheGRPCServerWatchesItsHealth(t *testing.T) {
	conn := tests.GRPC(t, tests.New(t), routes.GRPC)

	watch, err := healthpb.NewHealthClient(conn).Watch(t.Context(), &healthpb.HealthCheckRequest{})
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	res, err := watch.Recv()
	if err != nil {
		t.Fatalf("Recv: %v", err)
	}
	if res.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		t.Errorf("Watch sent %s, want SERVING", res.GetStatus())
	}
}
