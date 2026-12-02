package posts

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

func Index(r *web.Request) *web.Response {
	posts, err := actions.ListPosts(r, r.Page(15))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(posts)
}

func Store(r *web.Request) *web.Response {
	input, err := r.Validate[actions.PostInput]()
	if err != nil {
		return web.Fail(err)
	}

	post, err := actions.CreatePost(r, input)
	if err != nil {
		return web.Fail(err)
	}

	return web.Created(post)
}

func Show(r *web.Request) *web.Response {
	post, err := model.FromRoute[models.Post](r, "post")
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(post)
}

func Update(r *web.Request) *web.Response {
	post, err := model.FromRoute[models.Post](r, "post")
	if err != nil {
		return web.Fail(err)
	}

	input, err := r.Validate[actions.PostInput]()
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.UpdatePost(r, &post, input); err != nil {
		return web.Fail(err)
	}

	return web.JSON(post)
}

func Destroy(r *web.Request) *web.Response {
	post, err := model.FromRoute[models.Post](r, "post")
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &post); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
