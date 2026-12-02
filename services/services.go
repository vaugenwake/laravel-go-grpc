package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"google.golang.org/grpc"

	"app/rpc"
)

type Services struct {
	GRPC        *grpc.Server
	GRPCAddress string
}

func New(env *config.Env, app *laravel.App) Services {
	return Services{
		GRPC:        rpc.NewServer(app),
		GRPCAddress: env.String("GRPC_ADDRESS", "127.0.0.1:9090"),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
