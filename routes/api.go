package routes

import (
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/posts"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/version", version)

	route.Resource("posts", routing.Resource{
		Index:   posts.Index,
		Store:   posts.Store,
		Show:    posts.Show,
		Update:  posts.Update,
		Destroy: posts.Destroy,
	})
}

func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"laravel": laravel.Version})
}
