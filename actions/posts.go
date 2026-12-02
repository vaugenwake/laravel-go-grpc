package actions

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"app/models"
)

// PostInput is a post's writable fields. Every transport validates it with
// these rules before calling CreatePost or UpdatePost.
type PostInput struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

func (p *PostInput) Rules() validation.Rules {
	return validation.For(p,
		rule.Field(&p.Title, rule.Required, rule.Max(255)),
		rule.Field(&p.Body, rule.Required),
	)
}

// ListPosts returns a page of posts, newest first. The cursor encodes the
// order, so every transport pages through this one query...
func ListPosts(ctx context.Context, page pagination.Page) (*pagination.CursorPaginator[models.Post], error) {
	return model.Query[models.Post]().OrderByDesc("id").CursorPaginate(ctx, page)
}

func CreatePost(ctx context.Context, input PostInput) (models.Post, error) {
	post := models.Post{Title: input.Title, Body: input.Body}
	if err := model.Create(ctx, &post); err != nil {
		return models.Post{}, err
	}

	return post, nil
}

func UpdatePost(ctx context.Context, post *models.Post, input PostInput) error {
	return model.Update(ctx, post, db.Values{"title": input.Title, "body": input.Body})
}
