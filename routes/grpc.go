package routes

import (
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	appv1 "app/gen/app/v1"
	"app/rpc/posts"
	"app/rpc/versions"
)

func GRPC(server grpc.ServiceRegistrar) {
	healthpb.RegisterHealthServer(server, health.NewServer())
	appv1.RegisterVersionServiceServer(server, versions.Server{})
	appv1.RegisterPostServiceServer(server, posts.Server{})
}
