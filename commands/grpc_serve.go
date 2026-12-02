package commands

import (
	"cmp"
	"context"
	"flag"
	"net"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/console"

	"app/routes"
	"app/services"
)

// GRPCServe serves the application's gRPC services alongside serve.
type GRPCServe struct {
	address string
}

func (*GRPCServe) Name() string        { return "grpc:serve" }
func (*GRPCServe) Description() string { return "Serve the application over gRPC" }
func (*GRPCServe) LongRunning() bool   { return true }

func (g *GRPCServe) Flags(flags *flag.FlagSet) {
	flags.StringVar(&g.address, "address", "", "Listen on this `host:port`, instead of GRPC_ADDRESS")
}

func (g *GRPCServe) Run(ctx context.Context, c *console.Console) error {
	app := services.From(ctx)
	routes.GRPC(app.GRPC)

	listener, err := net.Listen("tcp", cmp.Or(g.address, app.GRPCAddress))
	if err != nil {
		return err
	}

	served := make(chan error, 1)
	go func() { served <- app.GRPC.Serve(listener) }()

	c.Infof("gRPC server running at `%s`. Press Ctrl+C to stop.", listener.Addr())

	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}

	timeout := config.From(ctx).Server.ShutdownTimeout
	c.Infof("Stopping. Waiting up to %s for calls in progress.", timeout)

	stopped := make(chan struct{})
	go func() {
		app.GRPC.GracefulStop()
		close(stopped)
	}()

	select {
	case <-stopped:
	case <-time.After(timeout):
		app.GRPC.Stop()
		c.Warnf("Stopped with calls still in progress after %s.", timeout)
	}

	return nil
}
