# protoc-gen-sphere

`protoc-gen-sphere` is a protoc plugin that generates HTTP server code from `.proto` files. It is designed to inspect
service definitions within your protobuf files and automatically generate corresponding HTTP handlers based on Google
API annotations and a specified template. Inspired
by [protoc-gen-go-http](https://github.com/go-kratos/kratos/tree/main/cmd/protoc-gen-go-http).


## Installation

To install `protoc-gen-sphere`, use the following command:

```bash
go install github.com/go-sphere/protoc-gen-sphere@latest
```


## Flags

The behavior of `protoc-gen-sphere` can be customized with the following parameters. Type flags use the
`import/path;Identifier` format.

| Flag                  | Description                                                                                                             | Default                                                     |
|-----------------------|-----------------------------------------------------------------------------------------------------------------------|-------------------------------------------------------------|
| `version`             | Print the current plugin version and exit.                                                                            | `false`                                                     |
| `omitempty`           | Skip methods without a `google.api.http` rule instead of synthesizing a default `POST` route for them; a file whose services all lack a rule emits nothing. | `true`                                                      |
| `omitempty_prefix`    | Path prefix for synthesized default routes (`<prefix>/<fully.qualified.Service>/<Method>`, also used when a rule declares no path). | `""`                                                        |
| `fail_on_warn`        | Treat generation warnings (skipped client/bidirectional streams, ignored streaming `response_body`, invalid body declarations, request fields left unbound by a `body: "field"` selector, routes outside the httpx path grammar) as hard errors. | `false`                                        |
| `template_file`       | Path to a custom Go template file. When empty the embedded default template is used.                                 | `""`                                                        |
| `swagger_auth_header` | The comment injected as the authorization header in generated Swagger documentation.                                 | `// @Param Authorization header string false "Bearer token"` |
| `router_type`         | Fully qualified Go type for the router.                                                                               | `github.com/go-sphere/httpx;Router`                         |
| `context_type`        | Fully qualified Go type for the request context.                                                                     | `github.com/go-sphere/httpx;Context`                        |
| `handler_type`        | Fully qualified Go type returned by each generated handler.                                                          | `github.com/go-sphere/httpx;Handler`                        |
| `context_load_func`   | Expression appended to the context value to obtain a `context.Context` (e.g. `ctx.Context()`).                       | `.Context()`                                                |
| `data_resp_type`      | Fully qualified Go type for the data response model; must support generics.                                          | `github.com/go-sphere/sphere/server/httpz;DataResponse`     |
| `error_resp_type`     | Fully qualified Go type for the error response model.                                                                | `github.com/go-sphere/sphere/server/httpz;ErrorResponse`    |
| `server_handler_func` | Wrapper function that adapts the generated handler to the response model; must support generics.                    | `github.com/go-sphere/sphere/server/httpz;WithJson`         |
| `stream_handler_func` | Wrapper function for server-streaming (SSE) handlers; must support generics.                                        | `github.com/go-sphere/sphere/server/httpz;WithSSE`          |
| `stream_type`         | Generic stream type returned by the prepare phase of a streaming handler.                                            | `github.com/go-sphere/sphere/server/httpz;SSEStream`        |
| `field_binder`        | Function that reads the `FORM` fields of a message type, as `message.FullName=import/path;Func[=swagger-type]`. Repeatable; see [Field Binders](#field-binders-and-file-uploads). | none |

> Request binding no longer uses standalone `parse_*_func` flags. Binding is performed through methods on the
> configured `context_type` (`BindJSON` / `BindQuery` / `BindURI` / `BindHeader` / `BindForm`), so customizing the
> binding behavior is done via `context_type`, or via `field_binder` for the `FORM` fields of a message type.


## Usage with Buf

To use `protoc-gen-sphere` with `buf`, you can configure it in your `buf.gen.yaml` file. Here is an example configuration:

```yaml
version: v2
managed:
  enabled: true
  disable:
    - file_option: go_package_prefix
      module: buf.build/googleapis/googleapis
    - file_option: go_package_prefix
      module: buf.build/bufbuild/protovalidate
    - file_option: go_package_prefix
      module: buf.build/go-sphere/binding
  override:
    - file_option: go_package_prefix
      value: github.com/go-sphere/sphere-layout/api
plugins:
  - local: protoc-gen-go
    out: api
    opt: paths=source_relative
  - local: protoc-gen-sphere
    out: api
    opt:
      - paths=source_relative
      - swagger_auth_header=// @Security ApiKeyAuth
```

## Prerequisites

You need to have the following protobuf dependencies in your `buf.yaml`:

```yaml
deps:
  - buf.build/googleapis/googleapis
  - buf.build/bufbuild/protovalidate
  - buf.build/go-sphere/binding
```

With the default type flags, the generated `.sphere.pb.go` code imports the following Go runtime packages in your Go module:

- `github.com/go-sphere/httpx` (`Router`, `Context`, `Handler`, and `BadRequestError`)
- `github.com/go-sphere/sphere/server/httpz` (from module `github.com/go-sphere/sphere`: `DataResponse`, `ErrorResponse`, `WithJson`, `WithSSE`, `SSEStream`)
- `buf.build/go/protovalidate` (imported when generated handlers validate requests with `buf.validate`)

If you override the type flags (`router_type`, `context_type`, `handler_type`, `data_resp_type`, `error_resp_type`, `server_handler_func`, `stream_handler_func`, `stream_type`), replace the corresponding runtime packages with your own.

## Proto Definition Example

Here's how to define services with HTTP annotations in your `.proto` files:

```protobuf
syntax = "proto3";

package shared.v1;

import "buf/validate/validate.proto";
import "google/api/annotations.proto";
import "sphere/binding/binding.proto";

service TestService {
  rpc RunTest(RunTestRequest) returns (RunTestResponse) {
    option (google.api.http) = {
      post: "/api/test/{path_test1}/second/{path_test2}"
      body: "*"
    };
  }

  // test comment line1
  // test comment line2
  // test comment line3
  rpc BodyPathTest(BodyPathTestRequest) returns (BodyPathTestResponse) {
    option (google.api.http) = {
      post: "/api/test/body_path_test"
      body: "request"
      response_body: "response"
    };
  }
}

message RunTestRequest {
  string field_test1 = 1;
  int64 field_test2 = 2;
  string path_test1 = 3 [(sphere.binding.location) = BINDING_LOCATION_URI];
  int64 path_test2 = 4 [(sphere.binding.location) = BINDING_LOCATION_URI];
  string query_test1 = 5 [
    (buf.validate.field).required = true,
    (sphere.binding.location) = BINDING_LOCATION_QUERY
  ];
  int64 query_test2 = 6 [(sphere.binding.location) = BINDING_LOCATION_QUERY];
  optional string optional_query = 7 [(sphere.binding.location) = BINDING_LOCATION_QUERY]; // Will be marked as optional in Swagger
}

message RunTestResponse {
  string field_test1 = 1;
  int64 field_test2 = 2;
  string path_test1 = 3;
  int64 path_test2 = 4;
  string query_test1 = 5;
  int64 query_test2 = 6;
}
```

## Generated Code

The plugin generates Go code with HTTP handlers, route registration, and Swagger documentation. Here's what gets generated:

### HTTP Handler Functions

```go
// @Summary RunTest
// @Tags shared.v1,shared.v1.TestService
// @Accept json
// @Produce json
// @Security ApiKeyAuth
// @Param path_test1 path string true "path_test1"
// @Param path_test2 path integer true "path_test2"
// @Param query_test1 query string true "query_test1"
// @Param query_test2 query integer false "query_test2"
// @Param request body RunTestRequest true "request body"
// @Success 200 {object} httpz.DataResponse[RunTestResponse]
// @Failure 400,401,403,500,default {object} httpz.ErrorResponse
// @Router /api/test/{path_test1}/second/{path_test2} [post]
func _TestService_RunTest0_HTTP_Handler(srv TestServiceHTTPServer) httpx.Handler {
    return httpz.WithJson(func(ctx httpx.Context) (*RunTestResponse, error) {
        var in RunTestRequest
        if err := ctx.BindJSON(&in); err != nil && !errors.Is(err, io.EOF) {
            return nil, err
        }
        if err := ctx.BindQuery(&in); err != nil {
            return nil, err
        }
        if err := ctx.BindURI(&in); err != nil {
            return nil, err
        }
        if err := protovalidate.Validate(&in); err != nil {
            return nil, httpx.BadRequestError(err)
        }
        out, err := srv.RunTest(ctx.Context(), &in)
        if err != nil {
            return nil, err
        }
        return out, nil
    })
}
```

### Service Interface

```go
type TestServiceHTTPServer interface {
    // BodyPathTest test comment line1
    // test comment line2
    // test comment line3
    BodyPathTest(context.Context, *BodyPathTestRequest) (*BodyPathTestResponse, error)
    RunTest(context.Context, *RunTestRequest) (*RunTestResponse, error)
}
```

### Route Registration

```go
func RegisterTestServiceHTTPServer(route httpx.Router, srv TestServiceHTTPServer) {
    r := route.Group("/")
    r.Handle("POST", "/api/test/:path_test1/second/:path_test2", _TestService_RunTest0_HTTP_Handler(srv))
    r.Handle("POST", "/api/test/body_path_test", _TestService_BodyPathTest0_HTTP_Handler(srv))
}
```

### Constants and Endpoints

```go
const OperationTestServiceRunTest = "/shared.v1.TestService/RunTest"
const OperationTestServiceBodyPathTest = "/shared.v1.TestService/BodyPathTest"

var EndpointsTestService = [...][3]string{
    {OperationTestServiceRunTest, "POST", "/api/test/:path_test1/second/:path_test2"},
    {OperationTestServiceBodyPathTest, "POST", "/api/test/body_path_test"},
}
```

## Usage in Code

### Implementing the Service

```go
type testService struct {
    // your dependencies
}

func (s *testService) RunTest(ctx context.Context, req *sharedv1.RunTestRequest) (*sharedv1.RunTestResponse, error) {
    // your business logic
    return &sharedv1.RunTestResponse{
        FieldTest1: req.FieldTest1,
        FieldTest2: req.FieldTest2,
        PathTest1:  req.PathTest1,
        PathTest2:  req.PathTest2,
        QueryTest1: req.QueryTest1,
        QueryTest2: req.QueryTest2,
    }, nil
}

func (s *testService) BodyPathTest(ctx context.Context, req *sharedv1.BodyPathTestRequest) (*sharedv1.BodyPathTestResponse, error) {
    // your business logic
    return &sharedv1.BodyPathTestResponse{
        Response: []*sharedv1.BodyPathTestResponse_Response{
            {
                FieldTest1: req.Request.FieldTest1,
                FieldTest2: req.Request.FieldTest2,
            },
        },
    }, nil
}
```

### Registering Routes

The generated `Register...HTTPServer` accepts an `httpx.Router`. Any `httpx.Engine` implementation works; the example
below uses the Gin-backed engine (`github.com/go-sphere/httpx/ginx`). Swap it for `echox`, `fiberx` or `hertzx` to
target another framework.

```go
func main() {
    engine := ginx.New()

    srv := &testService{}
    sharedv1.RegisterTestServiceHTTPServer(engine.Group("/"), srv)

    _ = engine.Start()
}
```

## Features

- **Automatic HTTP Handler Generation**: Creates `httpx` handlers from protobuf service definitions
- **Request Binding**: Automatically binds JSON body, query parameters, and URI parameters
- **Validation Integration**: Integrates with `protovalidate` for request validation
- **Proto3 Optional Support**: Correctly handles `optional` keyword for query, header, and form parameters in Swagger documentation (path parameters are always `required=true` per OpenAPI 2.0)
- **Swagger Documentation**: Generates Swagger/OpenAPI comments for each endpoint with accurate required/optional field markers
- **Response Body Customization**: Supports custom top-level response body fields via `response_body` option, including repeated, map, and `optional` fields
- **Flexible Binding**: Works with sphere binding annotations for fine-grained control
- **Error Handling**: Integrates with sphere error handling framework with proper error propagation
- **Route Constants**: Generates operation constants and endpoint arrays for easy reference
- **Server Streaming (SSE)**: `rpc Watch(Req) returns (stream Resp)` generates a Server-Sent Events endpoint

Swagger annotations are synthesized through a typed intermediate representation
(`generate/internal/swagspec`) that validates each operation before rendering:
a POST/PUT/PATCH without a declared `body` documents no request body, `body` and
`formData` are rejected on `GET`/`DELETE`/`HEAD`/`OPTIONS`, and parameter arrays
stay within swag's primitive-array grammar — repeated enums render as
`[]integer` so the docs never depend on swag being able to resolve the enum's Go
package.

## Server-Streaming Methods

A method declared with a `stream` reply generates an SSE handler instead of a
unary one:

```proto
rpc Chat(ChatRequest) returns (stream ChatResponse) {
  option (google.api.http) = {
    post: "/api/chat"
    body: "*"
  };
}
```

The generated server interface takes a push callback:

```go
Chat(ctx context.Context, req *ChatRequest, send func(*ChatResponse) error) error
```

Implement it as a producer and stop as soon as the context is canceled or
`send` returns an error:

```go
func (s *chatService) Chat(
    ctx context.Context,
    req *ChatRequest,
    send func(*ChatResponse) error,
) error {
    for _, delta := range tokenize(req.Prompt) {
        select {
        case <-ctx.Done():
            return ctx.Err()
        default:
        }
        if err := send(&ChatResponse{Delta: delta}); err != nil {
            return err
        }
    }
    return nil
}
```

With the default `httpz.WithSSE` wrapper, every sent message is delivered as
an unnamed SSE `data:` event using the same JSON encoding as unary responses.
A successful stream ends with a `done` event; a failure after the stream is
committed ends with an `error` event containing the standard `ErrorResponse`:

```text
data: {"delta":"hello"}

event: done
data: {}

```

Request binding and validation run in the prepare phase, before the stream
commits, so those failures return regular JSON error statuses. After the stream
commits, the default wrapper keeps it alive with comment frames. Producers must
not write through `httpx.Context`; only capture the standard `context.Context`,
the bound request, and ordinary dependencies.

Notes:

- Client-streaming and bidirectional methods have no HTTP/1.1 mapping and are
  skipped with a warning (an error with `fail_on_warn`).
- `response_body` is ignored on streaming methods (warned): events carry whole
  reply messages.
- A producer error before the first message can still become a regular JSON
  error response. After the first message, the HTTP status is already 200 and
  the failure is represented by the terminal `error` event.
- The default wrapper commits lazily on the first message. For a push endpoint
  that may wait indefinitely before sending, provide a custom
  `stream_handler_func` that calls `httpz.WithSSE` with
  `httpz.WithSSEEagerCommit()`.
- Browser `EventSource` only opens GET requests. Use a streaming `fetch` client
  (or another SSE parser) for POST-based streams such as the chat example.
- If the same proto is also compiled with `protoc-gen-go-grpc`, that plugin
  generates a genuine gRPC streaming stub for the method — usually the desired
  behavior, but the two transports are independent.
- The default `httpz.WithSSE` wrapper does not emit SSE `id:` fields. If resume
  is required, define cursor semantics in the reply, bind `Last-Event-ID` (or a
  query cursor) into the request, and use a custom `stream_handler_func` when
  transport-level SSE IDs are required.

## HTTP Annotations Support

The plugin supports the following Google API HTTP annotations:

- `get`, `post`, `put`, `patch`, `delete`: HTTP methods
- `body`: Specifies the request body field (`*` for entire message). It must name a top-level field of the request;
  a nested path or unknown name is a generation error. With a single field selected, every other field needs a
  `QUERY`, `URI` or `HEADER` location: a field left in the JSON body is never bound and is reported as a warning.
  With `body: "*"` and no JSON-located request field, the handler does not read the body at all and the Swagger docs
  declare none. Otherwise an empty request body is accepted (the JSON fields keep their zero values), as in
  grpc-gateway, on every adapter except `fiberx`; validation then decides whether the request is acceptable, and a
  validation failure is returned as `httpx.BadRequestError` (400).
- `response_body`: Specifies the response body field; it must name a top-level field of the response
- Path parameters: `{field_name}` in the URL path
- Additional bindings: Multiple HTTP rules for the same RPC
- Custom verbs: a `:verb` suffix on the last path segment (e.g. `post: "/v1/reports:generate"`) is kept as a literal part of the route; only a segment-leading `:` is treated as a gin-style parameter (see [Route grammar warnings](#route-grammar-warnings))

## Route grammar warnings

`httpx` promises exactly three path shapes — a static segment, a `:name`
parameter filling one segment, and a single `*name` wildcard as the **final**
segment — and `stdx` is the reference implementation. Anything else gets no
restriction and no promise: it may panic at registration, match requests it
should not, or collide with a sibling route, and the five adapters disagree
about which. The contract is stated on `httpx.Registrar` and enforced for
wildcards by `httpx.ValidateWildcardPath`.

Some `google.api.http` patterns convert to routes outside that grammar, so the
generator warns about every one it emits and names the consequence. It does not
refuse: the route is generated unchanged, mirroring the upstream policy. Set
`fail_on_warn` to turn the warnings into build failures.

| Converted route | What happens |
|-----------------|--------------|
| `/v1/*path/more`, `/v1/*a/x/*b` | A wildcard that is not final, or a second wildcard: **every adapter panics at registration**. |
| `/v1/files/*` | An unnamed wildcard: every adapter panics at registration. |
| `/v1/users/:id:activate` | A colon after a parameter: `ginx` and `hertzx` panic at registration, `echox` and `stdx` capture one parameter named `id:activate`, `fiberx` splits the segment in two. No adapter serves it as written. |
| `/v1/files/*path:archive` | A colon after a wildcard: `ginx` panics at registration, and the other four name the wildcard `path:archive`, so `path` is unreachable. |
| `/v1/reports:generate` | A colon after a static segment: `stdx` matches it literally; `ginx`, `echox`, `fiberx` and `hertzx` read `:generate` as a parameter, so `/v1/reportsXYZ` matches too. Two such routes under one prefix panic on `ginx` and `hertzx` and silently collide on `echox` and `fiberx`. |

The custom-method form in the last row is the one worth planning around: it is
what `google.api.http` prescribes for custom verbs, and it is portable only on
`stdx`. Prefer a static segment (`/v1/reports/generate`) where the route has to
run on every adapter.

## Binding Locations

Fields can be bound to different parts of the HTTP request using sphere binding annotations:

- `BINDING_LOCATION_JSON`: JSON request body (default)
- `BINDING_LOCATION_QUERY`: Query parameters
- `BINDING_LOCATION_URI`: Path parameters
- `BINDING_LOCATION_HEADER`: HTTP headers. The header name is the field name with hyphens for underscores
  (`last_event_id` reads `Last-Event-ID`); a `header:"..."` tag in `(sphere.binding.tags)` replaces it
- `BINDING_LOCATION_FORM`: Form / multipart form data; only on methods with a body (`FORM` on `GET`, `HEAD`,
  `DELETE` or `OPTIONS` is a generation-time error, because not every httpx adapter reads form values from the query
  string; use `QUERY` there)

> `QUERY`, `URI` and `HEADER` bind a value from a single string token, so only scalar and enum fields may use them.
> Marking a `map`, `bytes` or `message` field with one of these locations is a generation-time error, well-known types
> such as `Timestamp`, `Duration` and `wrapperspb.*Value` included: the httpx query/uri/header decoders cannot read
> them from a single token. Use a scalar (for example `int64` Unix seconds or a proto3 `optional` scalar), or `JSON`
> (or `FORM` for `bytes`). `FORM` accepts scalar, enum and `bytes` fields, and a singular `message` field with a
> [field binder](#field-binders-and-file-uploads). A `bytes` field takes the text of a form value; it does not receive
> an uploaded file.

### Field Binders and File Uploads

A `field_binder` names a function of your project that reads the `FORM` fields of one message type. This is how a
handler takes an uploaded file, without a change to the generator:

```protobuf
package upload.v1;

message File {
  string filename = 1;
  string content_type = 2; // as the client declares it: do not trust it
  bytes content = 3;
}
```

```protobuf
message UploadAvatarRequest {
  option (sphere.binding.default_location) = BINDING_LOCATION_FORM;

  upload.v1.File avatar = 1 [(buf.validate.field).required = true];
  string caption = 2;
}
```

```go
package formfile

// Bind reads the first file of the form field name; it returns nil when there
// is none.
func Bind(ctx httpx.Context, name string) (*uploadv1.File, error) {
	form, err := ctx.MultipartForm()
	if err != nil {
		return nil, err
	}
	files := form.File[name]
	if len(files) == 0 {
		return nil, nil
	}
	f, err := files[0].Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	content, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	return &uploadv1.File{
		Filename:    files[0].Filename,
		ContentType: files[0].Header.Get("Content-Type"),
		Content:     content,
	}, nil
}
```

```yaml
  - local: protoc-gen-sphere
    out: api
    opt:
      - paths=source_relative
      - field_binder=upload.v1.File=github.com/example/app/internal/pkg/formfile;Bind=file
```

- The function is `func(ctx httpx.Context, name string) (*T, error)`, where `name` is the proto field name. It runs
  after `BindForm` and before `BindURI` and validation, so `buf.validate` rules apply to its result.
- Its error is returned as it is. Wrap a fault of the client in `httpx.BadRequestError`; an error without a status
  answers 500. The errors of `ctx.MultipartForm` have one.
- The Swagger type is `file`, `string` (default), `integer`, `number` or `boolean`.
- Keep the message in a proto package without services. The generated handlers import the function, and the function
  imports the message, so sharing a Go package with the handlers is an import cycle.
- Only a singular field can have a binder. For several files, wrap them in a message of their own.
- The file is held in memory, bounded by the body limit of the engine (`WithMaxBodySize`). Send large files straight
  to the storage, or write the route by hand with `httpz.WithFormFileReader`.
- `protoc-gen-sphere-binding` has to be a version that accepts a message bound to `FORM`.

### Oneof Fields

A request message that contains a real `oneof`, directly or in a nested message, is a generation-time error. No
generated handler can bind one: the JSON body is decoded with `encoding/json`, which ignores the interface-typed field
`protoc-gen-go` emits for a oneof, and the query, URI, header and form binders skip oneof members. Replace the oneof
with separate proto3 `optional` fields (their synthetic oneof is not a real oneof) and, if exactly one must be set,
enforce it with a validation rule. Response messages may contain oneofs.

### Optional Fields

The plugin correctly handles proto3 `optional` keyword:

- **Query/Header/Form parameters**: `optional` fields are marked as `required=false` in Swagger (default behavior)
- **Path parameters**: always marked as `required=true` in Swagger (OpenAPI 2.0 requires path parameters to be mandatory, even when the proto field uses `optional`)
- **Validation integration**: Works seamlessly with `buf.validate` constraints - if a field has `(buf.validate.field).required = true`, it will be marked as required regardless of the `optional` keyword

Example:
```protobuf
optional string optional_field = 1 [(sphere.binding.location) = BINDING_LOCATION_QUERY];
string required_field = 2 [
  (buf.validate.field).required = true,
  (sphere.binding.location) = BINDING_LOCATION_QUERY
];
```

In the generated Swagger documentation:
- `optional_field` → `@Param optional_field query string false "optional_field"`
- `required_field` → `@Param required_field query string true "required_field"`

## Customization Options

All the configuration flags allow you to customize the generated code to work with different frameworks and response types. The default configuration is optimized for the sphere framework with Gin router.

## License

**protoc-gen-sphere** is released under the MIT license. [See LICENSE](LICENSE) for details.
