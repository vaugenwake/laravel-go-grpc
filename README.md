# gRPC on Laravel Go

This application serves the same domain over HTTP and gRPC. One binary runs both servers. Both transports share the models, the validation rules, the database, the services, logging, and error reporting.

The `Post` resource is the worked example. It has full create, read, update, and delete operations on both transports.

- [Quick start](#quick-start)
- [Usage](#usage)
- [How it works](#how-it-works)
- [Making gRPC a first-party transport](#making-grpc-a-first-party-transport)

## Quick start

You need Go, Node, and Docker with Compose. You don't need buf or `protoc` on your machine.

1. Run the migrations and seed 25 posts.

	```shell
	laravel migrate:fresh --seed
	```

2. Start the HTTP server, the gRPC server, the queue worker, and Vite together.

	```shell
	npm run dev
	```

	The gRPC server prints its address:

	```text
	[grpc] gRPC server running at `127.0.0.1:9090`. Press Ctrl+C to stop.
	```

3. List the posts over HTTP.

	```shell
	curl -H 'Accept: application/json' http://127.0.0.1:8000/api/posts
	```

4. List the same posts over gRPC. buf runs in a container and reaches your machine as `host.docker.internal`. On Linux, set `GRPC_ADDRESS=0.0.0.0:9090` in `.env` first, because the container can't reach `127.0.0.1` there.

	```shell
	docker compose run --rm buf curl --protocol grpc --http2-prior-knowledge --schema proto \
		-d '{"page_size": 2}' \
		http://host.docker.internal:9090/app.v1.PostService/ListPosts
	```

## Usage

### Generate code from `.proto` files

Protobuf definitions live in `proto/`, which is the buf module root. buf runs inside the `bufbuild/buf:1.75.0` image from `compose.yaml`. It never needs a local install.

```shell
npm run proto
```

The script runs `buf lint` with the `STANDARD` rules, then `buf generate`. The generated Go code goes to `gen/`. Commit `gen/` so that `go build` works without Docker. Don't edit files in `gen/` by hand.

| File | Purpose |
| --- | --- |
| `buf.yaml` | The module (`proto/`), lint rules, and breaking-change rules |
| `buf.gen.yaml` | The Go and gRPC plugins, and the `app/gen` Go package prefix |
| `compose.yaml` | The `buf` service, in the `tools` profile, run as your user |

On Linux, export `UID` and `GID` before you run buf, so the generated files belong to you. zsh doesn't export `UID`, and the service falls back to `1000:1000`.

### Run the gRPC server

```shell
laravel grpc:serve
```

The server listens on `GRPC_ADDRESS`, which defaults to `127.0.0.1:9090`. To listen somewhere else for one run, pass `--address`.

```shell
laravel grpc:serve --address 0.0.0.0:9443
```

When you press Ctrl+C or the process gets `SIGTERM`, the server stops taking new calls. It then waits up to `SERVER_SHUTDOWN_TIMEOUT` for the calls in progress, as `serve` does for requests.

In production, run the same binary twice from one image:

```shell
./app serve
./app grpc:serve
```

### Call the post service

The `app.v1.PostService` in `proto/app/v1/post.proto` mirrors the HTTP resource:

| gRPC method | HTTP route |
| --- | --- |
| `ListPosts` | `GET /api/posts` |
| `CreatePost` | `POST /api/posts` |
| `GetPost` | `GET /api/posts/{post}` |
| `UpdatePost` | `PUT /api/posts/{post}` |
| `DeletePost` | `DELETE /api/posts/{post}` |

The following Go client creates a post and reads the first page:

```go
package main

import (
	"context"
	"fmt"
	"log"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	appv1 "app/gen/app/v1"
)

func main() {
	conn, err := grpc.NewClient("127.0.0.1:9090", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	posts := appv1.NewPostServiceClient(conn)
	ctx := context.Background()

	created, err := posts.CreatePost(ctx, &appv1.CreatePostRequest{Title: "Hello", Body: "First post."})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("created post", created.GetPost().GetId())

	page, err := posts.ListPosts(ctx, &appv1.ListPostsRequest{PageSize: 10})
	if err != nil {
		log.Fatal(err)
	}
	for _, post := range page.GetPosts() {
		fmt.Println(post.GetId(), post.GetTitle())
	}
}
```

To read the next page, send the response's `next_page_token` as `page_token`. A `page_size` of `0` means 15, and the server caps it at 100. A `next_page_token` and an HTTP `next_cursor` use the same encoding, so a cursor from either transport works on the other.

### Add a gRPC service

1. Write the service in `proto/app/v1/`. Name each request `<Method>Request` and each response `<Method>Response`, because the `STANDARD` lint rules require it.
2. Run `npm run proto`.
3. Create a package for the service under `rpc/`, such as `rpc/comments`. Embed the generated `Unimplemented...Server` type.
4. Register the service in `routes/grpc.go`.

	```go
	func GRPC(server grpc.ServiceRegistrar) {
		healthpb.RegisterHealthServer(server, health.NewServer())
		appv1.RegisterVersionServiceServer(server, versions.Server{})
		appv1.RegisterPostServiceServer(server, posts.Server{})
		appv1.RegisterCommentServiceServer(server, comments.Server{})
	}
	```

5. Add a feature test in `tests/feature/`, as the next section shows.

Write a service method as you write a handler. Read the input, validate it with the input struct that the HTTP handler uses, call the shared function in `actions/`, and return. Return model and framework errors unchanged. The server turns them into gRPC statuses.

```go
// rpc/posts/posts.go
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
```

The HTTP handler for the same operation:

```go
// handlers/posts/posts.go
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
```

The `ctx` in a service method carries the application, as `r` does in a handler. `services.From(ctx)`, `config.From(ctx)`, queries, `slog.InfoContext(ctx, ...)`, and `laravel.Report(ctx, err)` all work.

### Return errors

The server turns each error that a method returns into a gRPC status. It follows the rules that `web.Fail` uses for HTTP.

| The method returns | The client gets | Reported |
| --- | --- | --- |
| A `*web.InputError`, such as from `rpc.Validate` | `InvalidArgument`, the HTTP message, and a `google.rpc.BadRequest` violation for each field | No |
| A `*db.NotFoundError`, such as from `model.Find` | `NotFound` with the message `Not Found` | No |
| Another error with a 4xx `StatusCode()`, such as `&web.Error{Status: 403, Message: "..."}` | The matching code (403 becomes `PermissionDenied`) and the error's public message | No |
| A `status.Error(...)` | That status, unchanged | No |
| A canceled or expired context | `Canceled` or `DeadlineExceeded` | No |
| Any other error, or a panic | `Internal` with the message `internal error` | Yes |

The mapping from HTTP status to gRPC code is the `grpcCodes` table in `rpc/server.go`. A 4xx status that the table doesn't list becomes `FailedPrecondition`.

### Test a gRPC service

`tests.GRPC` serves the test application over an in-memory connection and returns a client connection. The calls run against the same database transaction as `client`, so `client.Create`, `AssertDatabaseHas`, and `AssertReported` see the gRPC side's writes and reports.

```go
func TestGRPCGetsAPost(t *testing.T) {
	client := tests.New(t)
	rpc := appv1.NewPostServiceClient(tests.GRPC(t, client, routes.GRPC))
	post := client.Create(factories.Post)

	res, err := rpc.GetPost(t.Context(), &appv1.GetPostRequest{Id: post.ID})
	if err != nil {
		t.Fatalf("GetPost: %v", err)
	}
	if res.GetPost().GetTitle() != post.Title {
		t.Errorf("GetPost returned title %q, want %q", res.GetPost().GetTitle(), post.Title)
	}
}
```

Run the tests with `go test ./...`.

## How it works

### The pieces

| Path | Role |
| --- | --- |
| `commands/grpc_serve.go` | The `grpc:serve` command. It registers the services, listens, and shuts down gracefully. |
| `services/services.go` | Builds the `*grpc.Server` with `rpc.NewServer(app)`, and reads `GRPC_ADDRESS` |
| `rpc/server.go` | Gives each call the application's context, and handles errors, panics, logs, and trace spans |
| `rpc/validate.go` | `rpc.Validate`, the gRPC counterpart of `r.Validate` |
| `rpc/posts`, `rpc/versions` | The service implementations, one package for each service |
| `routes/grpc.go` | Registers the services, as `routes/api.go` registers routes |
| `actions/posts.go` | `PostInput` and its rules, plus `ListPosts`, `CreatePost`, and `UpdatePost`, which both transports call |
| `tests/tests.go` | `tests.GRPC`, the in-memory test connection |

### Why a separate command

The framework doesn't let an application add a server to `serve`. `serve` is a built-in command, and the framework refuses an application command with the same name. Ticks are the only hook that runs inside `serve`. A tick's context is canceled only when the shutdown timeout runs out, so a gRPC server in a tick would keep taking calls after `SIGTERM` and would never drain.

The framework already runs its other servers as separate commands from the same binary, such as `reverb:start` and `queue:work`. `grpc:serve` follows that pattern.

### What each call gets

grpc-go gives a service method a context that knows nothing about Laravel. The interceptors in `rpc/server.go` do for each call what the HTTP kernel does for each request:

- `app.Context(ctx)` attaches the application, so services, config, the database, and logging work.
- `db.TrackWrites` gives each call its own write tracker. Without it, a write in one call could send another call's reads to the primary database.
- `tracing.Start` opens a span for each call. Queries in the call become its children. The span is marked as an error when the call fails.
- A deferred `recover` turns a panic into `Internal`. A panic fails one call and never stops the server.
- Each call writes a log record in the same shape as the HTTP request log. The dev console prints it as a request line, with the gRPC code shown as the matching HTTP status:

	```text
	[grpc] GRPC    200  /app.v1.PostService/CreatePost  1.2ms
	[grpc] GRPC    400  /app.v1.PostService/CreatePost  0.3ms
	[grpc] GRPC    404  /app.v1.PostService/GetPost  0.3ms
	```

	Calls log at info level when `APP_ENV=local` and at debug level elsewhere, as HTTP requests do. Health checks always log at debug level, as `/up` does.

- An unknown method goes through the same interceptors, so it logs as `501` and answers `Unimplemented`.

`services.New` builds the gRPC server because it is the only place in the application that receives the `*laravel.App`. The service implementations import `services`, so `grpc:serve` registers them on the server, not `services.New`. Registering them there would create an import cycle.

### Validation stays at the edge

The framework's validation error, `*web.InputError`, lives in the `web` package. The shared functions in `actions/` don't validate, so they stay free of HTTP types. Each transport validates `actions.PostInput` at its own edge: HTTP with `r.Validate`, and gRPC with `rpc.Validate`. One change to `PostInput.Rules` changes both transports.

## Making gRPC a first-party transport

This application works around the framework in a few places. If `go.laravel.com` supported gRPC directly, the application code in `rpc/server.go`, `rpc/validate.go`, `commands/grpc_serve.go`, and `tests.GRPC` could go away. This section lists each workaround and the framework change that would remove it.

### The target

An application would register gRPC services next to its routes, and `serve` would run both servers:

```go
// bootstrap/app.go
Routes: laravel.Routes{
	Web:      routes.Web,
	API:      routes.API,
	GRPC:     routes.GRPC,
	Channels: routes.Channels,
	Health:   "/up",
},
```

```shell
laravel serve
```

```text
Server running at `http://127.0.0.1:8000`. Press Ctrl+C to stop.
gRPC server running at `127.0.0.1:9090`.
```

### What the framework would need

| Today, in this application | Framework change |
| --- | --- |
| `grpc:serve` is a second process, because `serve` can't run another server | `serve` starts a gRPC listener when `Routes.GRPC` is set. It shares one signal handler, one `SERVER_SHUTDOWN_TIMEOUT`, and one wait for background work and shutdown ticks with the HTTP server. Packages would need the same hook, such as a `Registrar.Server` method. |
| `GRPC_ADDRESS` is read in `services.New` | `config.Server` gains `GRPCHost` and `GRPCPort`, read from the environment as `SERVER_HOST` and `SERVER_PORT` are, plus `--grpc-port` on `serve` |
| The server is built in `services.New`, because only that function receives the `*laravel.App` | The framework builds the server and owns it. Nothing in the application touches the `*laravel.App`. |
| `rpc/server.go` repeats the HTTP kernel's per-request setup: scope, write tracking, span, recovery, reporting, and the log line | The framework exports one "unit of work" entry point that both kernels use, so that a gRPC call gets everything an HTTP request gets. That includes a request ID, which gRPC calls lack today. |
| `rpc/server.go` restates `web.PublicMessage`, because that function takes a `*web.Request` | `web.PublicMessage` and the status lookup take a `context.Context` and an `error`, so any transport can use them |
| `rpc.Validate` returns `*web.InputError`, so gRPC code imports the `web` package | The validation failure becomes a `validation` package type, such as `*validation.Error` with a `StatusCode` of 422. `web` renders it for HTTP, and the gRPC kernel turns it into `InvalidArgument` with field violations. |
| The gRPC log line copies the HTTP log message format so that the console prints it as a request line | The request log format becomes a documented record shape with a transport field. The console prints the gRPC code itself, such as `NotFound`, not an HTTP status. |
| Incoming trace context in gRPC metadata is ignored, so a call starts a new trace | The framework reads `traceparent` from gRPC metadata, as it reads the HTTP header, with the application's tracer provider |
| There is no gRPC middleware | Interceptor stacks sit beside `Middleware.Web` and `Middleware.API`, in a `Middleware.GRPC` stack, with the same `Append`, `Prepend`, and `Replace` methods |
| Authentication reads sessions and HTTP headers | An auth guard reads a bearer token from gRPC metadata and sets `auth.User`, so policies and `auth.Authorize` work unchanged |
| `tests.GRPC` builds a `bufconn` server in this application | `laraveltest.Client` gains a `GRPC()` method that returns a `*grpc.ClientConn` to the test application |
| `laravel dev` and `route:list` know nothing about gRPC | `route:list` lists gRPC methods, and `laravel dev` restarts the gRPC listener with the HTTP server, because they would share one process |
| The health service is registered by hand in `routes/grpc.go` | `Routes.Health` also registers the standard `grpc.health.v1.Health` service |

### Dependency cost

A first-party transport adds `google.golang.org/grpc` to the framework's direct dependencies. The framework already pulls in grpc-go indirectly, through its OpenTelemetry exporters. To keep grpc-go out of applications that don't use it, the transport could live in an optional `go.laravel.com/grpc` package that is installed through `Options.Packages`. That route still needs the server and unit-of-work hooks in the table above, because a package can't start a server inside `serve` today either.

### What stays in the application

Even with first-party support, these parts stay application code:

- The `.proto` files and the buf setup in `buf.yaml`, `buf.gen.yaml`, and `compose.yaml`
- The service implementations in `rpc/`
- The shared input structs and actions in `actions/`
- The conversion from models to protobuf messages, such as `toProto` in `rpc/posts/posts.go`

## License

This application is open-sourced software licensed under the [MIT license](https://opensource.org/licenses/MIT).
