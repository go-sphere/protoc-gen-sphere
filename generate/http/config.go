package http

import (
	"errors"
	"fmt"
	"go/token"
	"slices"
	"strings"
	"unicode"

	"github.com/go-sphere/protoc-gen-sphere/generate/internal/parser"
	"github.com/go-sphere/protoc-gen-sphere/generate/internal/template"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const (
	defaultHTTPxPackage = "github.com/go-sphere/httpx"
	defaultHTTPzPackage = "github.com/go-sphere/sphere/server/httpz"

	// DefaultOmitEmpty controls whether methods without google.api.http rules are
	// omitted.
	DefaultOmitEmpty = true
	// DefaultOmitEmptyPrefix is the route prefix for synthesized default routes.
	DefaultOmitEmptyPrefix = ""
	// DefaultFailOnWarn controls whether generation warnings become errors.
	DefaultFailOnWarn = false

	// DefaultSwaggerAuthHeader is the default swagger auth header comment.
	DefaultSwaggerAuthHeader = `// @Param Authorization header string false "Bearer token"`
	// DefaultContextLoadFunc is the default context load func expression.
	DefaultContextLoadFunc = ".Context()"

	// Default GoIdent flag values, in "import/path;Ident" format. These are the
	// single source of truth shared by main.go's flag defaults and DefaultConfig.
	DefaultRouterType        = defaultHTTPxPackage + ";Router"
	DefaultContextType       = defaultHTTPxPackage + ";Context"
	DefaultHandlerType       = defaultHTTPxPackage + ";Handler"
	DefaultErrorRespType     = defaultHTTPzPackage + ";ErrorResponse"
	DefaultDataRespType      = defaultHTTPzPackage + ";DataResponse"
	DefaultServerHandlerFunc = defaultHTTPzPackage + ";WithJson"
	DefaultStreamHandlerFunc = defaultHTTPzPackage + ";WithSSE"
	DefaultStreamType        = defaultHTTPzPackage + ";SSEStream"
)

// FieldBinder names the function that reads one message field of a request and
// the Swagger type that documents it. See ParseFieldBinder.
type FieldBinder = parser.FieldBinder

// Config controls HTTP server code generation.
type Config struct {
	OmitEmpty       bool
	OmitEmptyPrefix string
	SwaggerAuth     string
	TemplateFile    string
	// FailOnWarn promotes generation warnings (streaming methods that are
	// skipped, GET/DELETE requests declaring a body, missing body declarations,
	// routes outside the path grammar httpx promises) into hard errors so
	// `buf generate` fails instead of silently emitting a partial result.
	// Defaults to false to preserve existing behavior.
	FailOnWarn bool

	RouterType    protogen.GoIdent
	ContextType   protogen.GoIdent
	HandlerType   protogen.GoIdent
	ErrorRespType protogen.GoIdent
	DataRespType  protogen.GoIdent

	ServerHandlerFunc protogen.GoIdent
	// StreamHandlerFunc wraps server-streaming handlers (default
	// httpz.WithSSE). It must accept a two-phase prepare function returning
	// (StreamType[T], error).
	StreamHandlerFunc protogen.GoIdent
	// StreamType is the generic stream type returned by the prepare phase of
	// a streaming handler (default httpz.SSEStream).
	StreamType      protogen.GoIdent
	ContextLoadFunc string

	// FieldBinders holds the function that reads a FORM field of a message
	// type, by the full name of the message. A message without one cannot be
	// bound to FORM.
	FieldBinders map[protoreflect.FullName]FieldBinder

	// PluginVersion is recorded in the generated file header
	// ("// - protoc-gen-sphere <PluginVersion>"). main.go sets it from the
	// binary's version; an empty value renders as "(unknown)". It does not
	// affect anything but the header.
	PluginVersion string
}

// fileConfig holds the per-file generation state derived from Config. It is
// internal to the package and scoped to a single generated file.
type fileConfig struct {
	omitEmpty       bool
	omitEmptyPrefix string
	swaggerAuth     string
	failOnWarn      bool
	packageDesc     *template.PackageDesc
	// serverHandlerFunc is the already-qualified unary wrapper; the stream
	// idents stay unqualified until a server-streaming method needs them, so
	// their imports are only added to files that use them.
	serverHandlerFunc string
	streamHandlerFunc protogen.GoIdent
	streamType        protogen.GoIdent
	fieldBinders      map[protoreflect.FullName]FieldBinder
	// methodSets tracks the per-file duplicate count for each method GoName so
	// MethodDesc.Num stays deterministic. It is scoped to a single generated file
	// (created in generateFileContent) instead of a package global.
	methodSets map[string]int
}

// ParseGoIdent parses an "import/path;Ident" string into a protogen.GoIdent.
func ParseGoIdent(raw string) (protogen.GoIdent, error) {
	importPath, goName, ok := strings.Cut(raw, ";")
	if !ok || importPath == "" || goName == "" || strings.Contains(goName, ";") {
		return protogen.GoIdent{}, errors.New("invalid GoIdent format, expected 'import/path;Ident'")
	}
	if strings.ContainsFunc(importPath, unicode.IsSpace) || strings.ContainsAny(importPath, "\"`") {
		return protogen.GoIdent{}, fmt.Errorf("invalid import path %q in GoIdent", importPath)
	}
	if !token.IsIdentifier(goName) || token.Lookup(goName).IsKeyword() {
		return protogen.GoIdent{}, fmt.Errorf("invalid Go identifier %q in GoIdent", goName)
	}
	return protogen.GoIdent{
		GoName:       goName,
		GoImportPath: protogen.GoImportPath(importPath),
	}, nil
}

// fieldBinderSwaggerTypes are the types swag accepts for one form field.
var fieldBinderSwaggerTypes = []string{"file", "string", "integer", "number", "boolean"}

// ParseFieldBinder parses "message.FullName=import/path;Func", optionally
// followed by "=swagger-type" (default "string"; "file" for an upload).
func ParseFieldBinder(raw string) (protoreflect.FullName, FieldBinder, error) {
	message, rest, ok := strings.Cut(raw, "=")
	name := protoreflect.FullName(message)
	if !ok || !name.IsValid() {
		return "", FieldBinder{}, fmt.Errorf("invalid field_binder %q, expected 'message.FullName=import/path;Func[=swagger-type]'", raw)
	}
	ident, swaggerType, ok := strings.Cut(rest, "=")
	if !ok {
		swaggerType = "string"
	}
	if !slices.Contains(fieldBinderSwaggerTypes, swaggerType) {
		return "", FieldBinder{}, fmt.Errorf("invalid field_binder %q: swagger type %q is not one of %s", raw, swaggerType, strings.Join(fieldBinderSwaggerTypes, ", "))
	}
	fn, err := ParseGoIdent(ident)
	if err != nil {
		return "", FieldBinder{}, fmt.Errorf("invalid field_binder %q: %w", raw, err)
	}
	return name, FieldBinder{Func: fn, SwaggerType: swaggerType}, nil
}

// Validate checks that all required generator identifiers are configured.
func (c *Config) Validate() error {
	if c == nil {
		return errors.New("config is required")
	}
	required := []struct {
		name  string
		ident protogen.GoIdent
	}{
		{name: "router_type", ident: c.RouterType},
		{name: "context_type", ident: c.ContextType},
		{name: "handler_type", ident: c.HandlerType},
		{name: "error_resp_type", ident: c.ErrorRespType},
		{name: "data_resp_type", ident: c.DataRespType},
		{name: "server_handler_func", ident: c.ServerHandlerFunc},
		{name: "stream_handler_func", ident: c.StreamHandlerFunc},
		{name: "stream_type", ident: c.StreamType},
	}
	for _, field := range required {
		if field.ident.GoImportPath == "" || field.ident.GoName == "" {
			return fmt.Errorf("%s is required (format: 'import/path;Ident')", field.name)
		}
	}
	return nil
}

// DefaultConfig returns a Config populated with the plugin's default values. It
// is used by main.go (as the basis for flag parsing) and by tests so generated
// output matches real plugin output without re-stating every default.
func DefaultConfig() *Config {
	mustIdent := func(raw string) protogen.GoIdent {
		id, err := ParseGoIdent(raw)
		if err != nil {
			panic(err)
		}
		return id
	}
	return &Config{
		OmitEmpty:         DefaultOmitEmpty,
		OmitEmptyPrefix:   DefaultOmitEmptyPrefix,
		FailOnWarn:        DefaultFailOnWarn,
		SwaggerAuth:       DefaultSwaggerAuthHeader,
		RouterType:        mustIdent(DefaultRouterType),
		ContextType:       mustIdent(DefaultContextType),
		HandlerType:       mustIdent(DefaultHandlerType),
		ErrorRespType:     mustIdent(DefaultErrorRespType),
		DataRespType:      mustIdent(DefaultDataRespType),
		ServerHandlerFunc: mustIdent(DefaultServerHandlerFunc),
		StreamHandlerFunc: mustIdent(DefaultStreamHandlerFunc),
		StreamType:        mustIdent(DefaultStreamType),
		ContextLoadFunc:   DefaultContextLoadFunc,
		FieldBinders:      map[protoreflect.FullName]FieldBinder{},
	}
}
