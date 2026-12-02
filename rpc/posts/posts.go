package posts

import (
	"context"

	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"app/actions"
	appv1 "app/gen/app/v1"
	"app/models"
	"app/rpc"
)

const (
	defaultPageSize = 15
	maxPageSize     = 100
)

type Server struct {
	appv1.UnimplementedPostServiceServer
}

func (Server) ListPosts(ctx context.Context, req *appv1.ListPostsRequest) (*appv1.ListPostsResponse, error) {
	page, err := pageOf(req)
	if err != nil {
		return nil, err
	}

	posts, err := actions.ListPosts(ctx, page)
	if err != nil {
		return nil, err
	}

	res := &appv1.ListPostsResponse{}
	for _, post := range posts.Items() {
		res.Posts = append(res.Posts, toProto(post))
	}
	if posts.HasMorePages() {
		res.NextPageToken = posts.NextCursor().String()
	}

	return res, nil
}

func (Server) GetPost(ctx context.Context, req *appv1.GetPostRequest) (*appv1.GetPostResponse, error) {
	post, err := model.Find[models.Post](ctx, req.GetId())
	if err != nil {
		return nil, err
	}

	return &appv1.GetPostResponse{Post: toProto(post)}, nil
}

func (Server) CreatePost(ctx context.Context, req *appv1.CreatePostRequest) (*appv1.CreatePostResponse, error) {
	input := actions.PostInput{Title: req.GetTitle(), Body: req.GetBody()}
	if err := rpc.Validate(ctx, &input); err != nil {
		return nil, err
	}

	post, err := actions.CreatePost(ctx, input)
	if err != nil {
		return nil, err
	}

	return &appv1.CreatePostResponse{Post: toProto(post)}, nil
}

func (Server) UpdatePost(ctx context.Context, req *appv1.UpdatePostRequest) (*appv1.UpdatePostResponse, error) {
	post, err := model.Find[models.Post](ctx, req.GetId())
	if err != nil {
		return nil, err
	}

	input := actions.PostInput{Title: req.GetTitle(), Body: req.GetBody()}
	if err := rpc.Validate(ctx, &input); err != nil {
		return nil, err
	}

	if err := actions.UpdatePost(ctx, &post, input); err != nil {
		return nil, err
	}

	return &appv1.UpdatePostResponse{Post: toProto(post)}, nil
}

func (Server) DeletePost(ctx context.Context, req *appv1.DeletePostRequest) (*appv1.DeletePostResponse, error) {
	post, err := model.Find[models.Post](ctx, req.GetId())
	if err != nil {
		return nil, err
	}

	if err := model.Delete(ctx, &post); err != nil {
		return nil, err
	}

	return &appv1.DeletePostResponse{}, nil
}

// pageOf reads the page the request asks for, following the usual gRPC
// convention: a page_size of 0 means the default, and the page_token is one
// that ListPosts returned.
func pageOf(req *appv1.ListPostsRequest) (pagination.Page, error) {
	size := int(req.GetPageSize())
	if size < 0 {
		return pagination.Page{}, status.Error(codes.InvalidArgument, "page_size must not be negative")
	}
	if size == 0 {
		size = defaultPageSize
	}

	page := pagination.Page{Size: min(size, maxPageSize)}
	if req.GetPageToken() == "" {
		return page, nil
	}

	cursor, err := pagination.ParseCursor(req.GetPageToken())
	if err != nil {
		return pagination.Page{}, status.Error(codes.InvalidArgument, "page_token is not one that ListPosts returned")
	}
	page.Cursor = cursor

	return page, nil
}

func toProto(post models.Post) *appv1.Post {
	return &appv1.Post{
		Id:         post.ID,
		Title:      post.Title,
		Body:       post.Body,
		CreateTime: timestamppb.New(post.CreatedAt),
		UpdateTime: timestamppb.New(post.UpdatedAt),
	}
}
