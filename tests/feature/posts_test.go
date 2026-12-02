package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/tests"
)

func TestPostsAreListedNewestFirstAPageAtATime(t *testing.T) {
	client := tests.New(t)
	posts := client.CreateMany(16, factories.Post)

	first := client.GetJSON("/api/posts").AssertOK().
		AssertJSONCount("data", 15).
		AssertJSONPath("data.0.id", posts[15].ID)

	cursor := first.JSON[struct {
		NextCursor string `json:"next_cursor"`
	}]().NextCursor

	client.GetJSON("/api/posts?cursor="+cursor).AssertOK().
		AssertJSONCount("data", 1).
		AssertJSONPath("data.0.id", posts[0].ID)
}

func TestAPostCanBeCreated(t *testing.T) {
	client := tests.New(t)

	client.PostJSON("/api/posts", map[string]any{"title": "Hello", "body": "First post."}).
		AssertCreated().
		AssertJSONPath("title", "Hello")

	client.AssertDatabaseHas("posts", db.Values{"title": "Hello", "body": "First post."})
}

func TestAPostNeedsATitleAndABody(t *testing.T) {
	client := tests.New(t)

	client.PostJSON("/api/posts", map[string]any{"title": ""}).
		AssertUnprocessable().
		AssertInvalid("title", "body")

	client.AssertDatabaseEmpty("posts")
}

func TestAPostCanBeShown(t *testing.T) {
	client := tests.New(t)
	post := client.Create(factories.Post)

	client.GetJSON(fmt.Sprintf("/api/posts/%d", post.ID)).AssertOK().AssertJSONPath("title", post.Title)
	client.GetJSON(fmt.Sprintf("/api/posts/%d", post.ID+1)).AssertNotFound()
}

func TestAPostCanBeUpdated(t *testing.T) {
	client := tests.New(t)
	post := client.Create(factories.Post)

	client.PutJSON(fmt.Sprintf("/api/posts/%d", post.ID), map[string]any{"title": "Renamed", "body": "Rewritten."}).
		AssertOK().
		AssertJSONPath("title", "Renamed")

	client.AssertDatabaseHas("posts", db.Values{"id": post.ID, "title": "Renamed", "body": "Rewritten."})
}

func TestAPostCanBeDeleted(t *testing.T) {
	client := tests.New(t)
	post := client.Create(factories.Post)

	client.DeleteJSON(fmt.Sprintf("/api/posts/%d", post.ID), nil).AssertNoContent()

	client.AssertDatabaseMissing("posts", db.Values{"id": post.ID})
}
