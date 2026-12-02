package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"app/database/factories"
	appv1 "app/gen/app/v1"
	"app/routes"
	"app/tests"
)

func postService(t *testing.T) (*laraveltest.Client, appv1.PostServiceClient) {
	client := tests.New(t)

	return client, appv1.NewPostServiceClient(tests.GRPC(t, client, routes.GRPC))
}

func TestGRPCListsPostsNewestFirstAPageAtATime(t *testing.T) {
	client, rpc := postService(t)
	posts := client.CreateMany(3, factories.Post)

	first, err := rpc.ListPosts(t.Context(), &appv1.ListPostsRequest{PageSize: 2})
	if err != nil {
		t.Fatalf("ListPosts: %v", err)
	}
	assertPostIDs(t, first.GetPosts(), posts[2].ID, posts[1].ID)

	last, err := rpc.ListPosts(t.Context(), &appv1.ListPostsRequest{PageSize: 2, PageToken: first.GetNextPageToken()})
	if err != nil {
		t.Fatalf("ListPosts with the next page token: %v", err)
	}
	assertPostIDs(t, last.GetPosts(), posts[0].ID)
	if last.GetNextPageToken() != "" {
		t.Errorf("the last page has next_page_token %q, want none", last.GetNextPageToken())
	}
}

func TestGRPCRejectsAPageTokenItDidNotIssue(t *testing.T) {
	_, rpc := postService(t)

	_, err := rpc.ListPosts(t.Context(), &appv1.ListPostsRequest{PageToken: "not-a-token"})

	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("ListPosts with a bad token failed with %v, want InvalidArgument", err)
	}
}

func TestGRPCCreatesAPost(t *testing.T) {
	client, rpc := postService(t)

	res, err := rpc.CreatePost(t.Context(), &appv1.CreatePostRequest{Title: "Hello", Body: "First post."})
	if err != nil {
		t.Fatalf("CreatePost: %v", err)
	}
	if res.GetPost().GetId() == 0 || res.GetPost().GetCreateTime() == nil {
		t.Errorf("CreatePost returned %v, want the stored post with its ID and timestamps", res.GetPost())
	}

	client.AssertDatabaseHas("posts", db.Values{"id": res.GetPost().GetId(), "title": "Hello", "body": "First post."})
}

func TestGRPCRejectsAnInvalidPostWithFieldViolations(t *testing.T) {
	client, rpc := postService(t)

	_, err := rpc.CreatePost(t.Context(), &appv1.CreatePostRequest{})

	got := status.Convert(err)
	if got.Code() != codes.InvalidArgument {
		t.Fatalf("CreatePost failed with %v, want InvalidArgument", err)
	}
	var fields []string
	for _, detail := range got.Details() {
		if badRequest, ok := detail.(*errdetails.BadRequest); ok {
			for _, violation := range badRequest.GetFieldViolations() {
				fields = append(fields, violation.GetField())
			}
		}
	}
	if fmt.Sprint(fields) != "[title body]" {
		t.Errorf("CreatePost reported violations for %v, want [title body]", fields)
	}
	client.AssertDatabaseEmpty("posts")
	client.AssertNothingReported()
}

func TestGRPCGetsAPost(t *testing.T) {
	client, rpc := postService(t)
	post := client.Create(factories.Post)

	res, err := rpc.GetPost(t.Context(), &appv1.GetPostRequest{Id: post.ID})
	if err != nil {
		t.Fatalf("GetPost: %v", err)
	}
	if res.GetPost().GetTitle() != post.Title {
		t.Errorf("GetPost returned title %q, want %q", res.GetPost().GetTitle(), post.Title)
	}

	_, err = rpc.GetPost(t.Context(), &appv1.GetPostRequest{Id: post.ID + 1})
	if got := status.Convert(err); got.Code() != codes.NotFound || got.Message() != "Not Found" {
		t.Errorf("GetPost of a missing post failed with %s %q, want NotFound \"Not Found\"", got.Code(), got.Message())
	}
	client.AssertNothingReported()
}

func TestGRPCUpdatesAPost(t *testing.T) {
	client, rpc := postService(t)
	post := client.Create(factories.Post)

	res, err := rpc.UpdatePost(t.Context(), &appv1.UpdatePostRequest{Id: post.ID, Title: "Renamed", Body: "Rewritten."})
	if err != nil {
		t.Fatalf("UpdatePost: %v", err)
	}
	if res.GetPost().GetTitle() != "Renamed" {
		t.Errorf("UpdatePost returned title %q, want Renamed", res.GetPost().GetTitle())
	}

	client.AssertDatabaseHas("posts", db.Values{"id": post.ID, "title": "Renamed", "body": "Rewritten."})
}

func TestGRPCDeletesAPost(t *testing.T) {
	client, rpc := postService(t)
	post := client.Create(factories.Post)

	if _, err := rpc.DeletePost(t.Context(), &appv1.DeletePostRequest{Id: post.ID}); err != nil {
		t.Fatalf("DeletePost: %v", err)
	}

	client.AssertDatabaseMissing("posts", db.Values{"id": post.ID})
}

func TestAPostCreatedOverGRPCIsServedOverHTTP(t *testing.T) {
	client, rpc := postService(t)

	res, err := rpc.CreatePost(t.Context(), &appv1.CreatePostRequest{Title: "Both ways", Body: "One model."})
	if err != nil {
		t.Fatalf("CreatePost: %v", err)
	}

	client.GetJSON(fmt.Sprintf("/api/posts/%d", res.GetPost().GetId())).AssertOK().AssertJSONPath("title", "Both ways")
}

func TestAnHTTPCursorPagesOverGRPC(t *testing.T) {
	client, rpc := postService(t)
	posts := client.CreateMany(16, factories.Post)

	cursor := client.GetJSON("/api/posts").AssertOK().JSON[struct {
		NextCursor string `json:"next_cursor"`
	}]().NextCursor

	res, err := rpc.ListPosts(t.Context(), &appv1.ListPostsRequest{PageToken: cursor})
	if err != nil {
		t.Fatalf("ListPosts with the HTTP cursor: %v", err)
	}
	assertPostIDs(t, res.GetPosts(), posts[0].ID)
}

func assertPostIDs(t *testing.T, posts []*appv1.Post, want ...int64) {
	t.Helper()

	var got []int64
	for _, post := range posts {
		got = append(got, post.GetId())
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("the page holds posts %v, want %v", got, want)
	}
}
