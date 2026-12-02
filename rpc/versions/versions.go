package versions

import (
	"context"

	laravel "go.laravel.com"

	appv1 "app/gen/app/v1"
)

type Server struct {
	appv1.UnimplementedVersionServiceServer
}

func (Server) GetVersion(context.Context, *appv1.GetVersionRequest) (*appv1.GetVersionResponse, error) {
	return &appv1.GetVersionResponse{Laravel: laravel.Version}, nil
}
