package http

import (
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-sphere/protoc-gen-sphere/generate/internal/testutil"
	"google.golang.org/protobuf/compiler/protogen"
)

var updateGolden = flag.Bool("update-golden", false, "update golden files")

// goldenPluginVersion is injected as Config.PluginVersion for every golden
// case so the header line it produces is pinned: bumping the plugin's release
// version in main.go must not churn the golden files.
const goldenPluginVersion = "v0.0.0-golden"

type goldenCase struct {
	name       string
	pbFile     string // testdata/pb/<name>.pb
	protoName  string // proto path inside the descriptor set
	wantFile   bool   // whether a generated file is expected
	goldenFile string // testdata/golden/<name>.sphere.pb.go (empty when wantFile is false)
	config     func() *Config
}

func goldenCases() []goldenCase {
	return []goldenCase{
		{
			name:       "basic",
			pbFile:     "testdata/pb/basic.pb",
			protoName:  "basic.proto",
			wantFile:   true,
			goldenFile: "testdata/golden/basic.sphere.pb.go",
		},
		{
			name:       "complex",
			pbFile:     "testdata/pb/complex.pb",
			protoName:  "complex.proto",
			wantFile:   true,
			goldenFile: "testdata/golden/complex.sphere.pb.go",
		},
		{
			name:       "binding",
			pbFile:     "testdata/pb/binding.pb",
			protoName:  "binding.proto",
			wantFile:   true,
			goldenFile: "testdata/golden/binding.sphere.pb.go",
		},
		{
			// Comprehensive cross-plugin fixture: nested message + map +
			// well-known type in the JSON body, a multipart form upload, optional
			// scalars bound as query params, and a oneof in a response.
			name:       "integration",
			pbFile:     "testdata/pb/integration.pb",
			protoName:  "integration.proto",
			wantFile:   true,
			goldenFile: "testdata/golden/integration.sphere.pb.go",
		},
		{
			name:       "validate",
			pbFile:     "testdata/pb/validate.pb",
			protoName:  "validate.proto",
			wantFile:   true,
			goldenFile: "testdata/golden/validate.sphere.pb.go",
		},
		{
			name:       "no_body",
			pbFile:     "testdata/pb/no_body.pb",
			protoName:  "no_body.proto",
			wantFile:   true,
			goldenFile: "testdata/golden/no_body.sphere.pb.go",
		},
		{
			// Wildcard path segments: {path=**} -> /*path, {name=*} -> /:name,
			// and {path=assets/**} -> /assets/*path.
			name:       "wildcard",
			pbFile:     "testdata/pb/wildcard.pb",
			protoName:  "wildcard.proto",
			wantFile:   true,
			goldenFile: "testdata/golden/wildcard.sphere.pb.go",
		},
		{
			// Server-streaming methods (GET with URI/query/header bindings and
			// POST with a JSON body) generate SSE handlers alongside a unary
			// method; the client-streaming method is skipped with a warning.
			name:       "streaming",
			pbFile:     "testdata/pb/streaming.pb",
			protoName:  "streaming.proto",
			wantFile:   true,
			goldenFile: "testdata/golden/streaming.sphere.pb.go",
		},
		{
			// Swagger-annotation edge cases: no-body POST, form fields on GET,
			// repeated wildcard path param, map/scalar/list response_body,
			// enum and repeated-enum query params.
			name:       "swag_edge",
			pbFile:     "testdata/pb/swag_edge.pb",
			protoName:  "swag_edge.proto",
			wantFile:   true,
			goldenFile: "testdata/golden/swag_edge.sphere.pb.go",
		},
		{
			// google.api.http custom-method style paths ('/v1/reports:generate')
			// are literal URL suffixes.
			name:       "custom_verb",
			pbFile:     "testdata/pb/custom_verb.pb",
			protoName:  "custom_verb.proto",
			wantFile:   true,
			goldenFile: "testdata/golden/custom_verb.sphere.pb.go",
		},
		{
			// FORM fields of a message type, read by a configured function.
			name:       "field_binder",
			pbFile:     "testdata/pb/field_binder.pb",
			protoName:  "field_binder.proto",
			wantFile:   true,
			goldenFile: "testdata/golden/field_binder.sphere.pb.go",
			config: func() *Config {
				c := DefaultConfig()
				c.FieldBinders["testdata.upload.v1.File"] = FieldBinder{
					Func:        protogen.GoIdent{GoName: "Bind", GoImportPath: "github.com/example/app/formfile"},
					SwaggerType: "file",
				}
				return c
			},
		},
		{
			name:      "no_http",
			pbFile:    "testdata/pb/no_http.pb",
			protoName: "no_http.proto",
			wantFile:  false,
		},
		{
			// Same proto as no_http, but with omit-empty disabled so each method
			// gets a default POST route.
			name:       "default_post",
			pbFile:     "testdata/pb/no_http.pb",
			protoName:  "no_http.proto",
			wantFile:   true,
			goldenFile: "testdata/golden/default_post.sphere.pb.go",
			config: func() *Config {
				c := DefaultConfig()
				c.OmitEmpty = false
				return c
			},
		},
	}
}

// generate runs the plugin for a single case and returns the formatted content,
// or nil when no file was generated.
func (tt goldenCase) generate(t *testing.T) []byte {
	t.Helper()
	set := testutil.LoadDescriptorSet(t, tt.pbFile)
	plugin := testutil.MustCreatePlugin(t, set, tt.protoName)
	file := testutil.FileToGenerate(t, plugin)

	cfg := DefaultConfig()
	if tt.config != nil {
		cfg = tt.config()
	}
	cfg.PluginVersion = goldenPluginVersion

	genFile, err := GenerateFile(plugin, file, cfg)
	if err != nil {
		t.Fatalf("GenerateFile(%s) failed: %v", tt.name, err)
	}
	if genFile == nil {
		return nil
	}
	content, err := genFile.Content()
	if err != nil {
		t.Fatalf("Content(%s) failed: %v", tt.name, err)
	}
	return content
}

func TestGolden(t *testing.T) {
	for _, tt := range goldenCases() {
		t.Run(tt.name, func(t *testing.T) {
			content := tt.generate(t)

			if !tt.wantFile {
				if content != nil {
					t.Fatalf("expected no generated file, got %d bytes", len(content))
				}
				return
			}
			if content == nil {
				t.Fatal("expected a generated file, got nil")
			}
			mustParseGo(t, tt.goldenFile, content)

			if *updateGolden {
				if err := os.MkdirAll(filepath.Dir(tt.goldenFile), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(tt.goldenFile, content, 0o644); err != nil {
					t.Fatal(err)
				}
				t.Logf("updated golden file: %s", tt.goldenFile)
				return
			}

			expected, err := os.ReadFile(tt.goldenFile)
			if err != nil {
				t.Fatalf("failed to read golden file (run `make update-golden` to create): %v", err)
			}
			if diff := firstDiff(string(expected), string(content)); diff != "" {
				t.Errorf("generated content mismatch for %s (run `make update-golden` to refresh):\n%s", tt.name, diff)
			}
		})
	}
}

// TestGoldenDeterministic guards against non-deterministic output (e.g. map
// iteration order leaking into the import block) by generating twice and
// comparing bytes.
func TestGoldenDeterministic(t *testing.T) {
	for _, tt := range goldenCases() {
		if !tt.wantFile {
			continue
		}
		t.Run(tt.name, func(t *testing.T) {
			first := tt.generate(t)
			second := tt.generate(t)
			if string(first) != string(second) {
				t.Errorf("non-deterministic output for %s:\n%s", tt.name, firstDiff(string(first), string(second)))
			}
		})
	}
}

// mustParseGo fails the test when content is not syntactically valid Go, so a
// template regression is reported as a syntax error rather than surfacing only
// as a golden mismatch (or being written by -update-golden unnoticed).
func mustParseGo(t *testing.T, name string, content []byte) {
	t.Helper()
	if _, err := parser.ParseFile(token.NewFileSet(), name, content, parser.ParseComments); err != nil {
		t.Fatalf("generated file %s is not valid Go: %v", name, err)
	}
}

// firstDiff returns a human-readable description of the first differing line
// between want and got, or "" when they are equal. It avoids pulling in
// github.com/google/go-cmp as a module dependency.
func firstDiff(want, got string) string {
	if want == got {
		return ""
	}
	wl := strings.Split(want, "\n")
	gl := strings.Split(got, "\n")
	for i := 0; i < len(wl) && i < len(gl); i++ {
		if wl[i] != gl[i] {
			return fmt.Sprintf("first difference at line %d:\n  want: %q\n  got:  %q", i+1, wl[i], gl[i])
		}
	}
	return fmt.Sprintf("line count differs: want %d lines, got %d lines", len(wl), len(gl))
}
