# Changelog

## Unreleased

### Added

- `field_binder=message.FullName=import/path;Func[=swagger-type]` names a function
  of the project that reads the `FORM` fields of a message type, such as an
  uploaded file. Needs a protoc-gen-sphere-binding that accepts such a field.

### Changed

- **BREAKING**: the Swagger docs name a `HEADER` parameter as
  protoc-gen-sphere-binding now binds it: `last_event_id` is documented as
  `last-event-id`. A `header:"..."` tag in `(sphere.binding.tags)` replaces that
  name; it used to be ignored here, so the docs named a header the handler did
  not read. Upgrade both generators together.
- **BREAKING**: a `map` or `message` field bound to `FORM` fails generation,
  unless a `field_binder` reads the message; the
  form decoder of `stdx` no longer reads nested keys. Flatten the fields, or use
  `JSON`. `bytes` stays allowed. The shared `scalar_bindability` table changes
  with protoc-gen-sphere-binding.

### Fixed

- The errors for a parameter without a name (`/v1/:`, `/v1/::x`) describe what
  the current httpx adapters do with it. `stdx` panics on `/v1/:`; the message
  said it registers the route.

## v0.0.7 (2026-11-19)

### Added

- Tests run the route grammar fixture shared with httpx
  (`generate/http/testdata/golden/route_grammar.golden`, byte-identical to
  httpx's `testdata/route_grammar.golden`) through `RouteViolations`.

## v0.0.6 (2026-10-08)

### Changed

- **BREAKING**: a request message that contains a real `oneof`, directly or in
  a nested message, fails generation. Generated handlers decode the JSON body
  with `encoding/json`, which ignores oneof fields, so the value was silently
  dropped. Use proto3 `optional` fields instead. Replaces the warning for
  non-JSON locations declared on a oneof.
- **BREAKING**: well-known types (`Timestamp`, `Duration`, `wrapperspb.*Value`)
  bound to `QUERY`, `URI` or `HEADER` fail generation; the httpx decoders never
  read them from a single token, so the parameter was silently dropped. The
  shared `scalar_bindability` table changes with protoc-gen-sphere-binding.
- **BREAKING**: a `FORM` field on `GET`, `HEAD`, `DELETE` or `OPTIONS` fails
  generation; `stdx` does not read form values from the query string. Use
  `QUERY`.
- **BREAKING**: a `body` or `response_body` that is a nested path or not a field
  of the message fails generation instead of generating a handler that panics
  or binds the whole message.
- Generated handlers return a validation failure as
  `httpx.BadRequestError(err)` (400) instead of the raw error (500). Error
  parsers that match `*protovalidate.ValidationError` with `errors.As` still
  see it.
- With `body: "*"` and no JSON-located request field (every field is `URI`,
  `QUERY` or `HEADER`, or the message is empty), generated handlers no longer
  call `BindJSON` and the Swagger docs no longer declare a request body, so an
  empty body is accepted on every adapter.
- Generated handlers that do bind a JSON body accept an empty one (`io.EOF`
  from `BindJSON`) and leave the body fields at their zero values, as
  grpc-gateway does. `fiberx` reports an empty body with an error other than
  `io.EOF`, so it still rejects one.
- With `body: "field"`, every other request field left in the JSON body is
  reported as a warning (an error with `fail_on_warn`): it is never bound.
