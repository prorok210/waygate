// Package oapirt provides minimal stdlib-only runtime helpers for oapi-codegen
// generated strict HTTP server adapters without adding external runtime dependencies.
package oapirt

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const maxJSONBodyBytes = 1 << 20 // 1 MiB matching Waygate Admin API contract.

// ParamLocation identifies the HTTP location of a bound OpenAPI parameter.
type ParamLocation int

const (
	// ParamLocationPath binds a parameter from the URL path.
	ParamLocationPath ParamLocation = iota
	// ParamLocationQuery binds a parameter from the URL query string.
	ParamLocationQuery
)

// BindStyledParameterOptions configures path parameter binding.
type BindStyledParameterOptions struct {
	ParamLocation    ParamLocation
	Explode          bool
	Required         bool
	Type             string
	Format           string
	ValueIsUnescaped bool
}

// BindQueryParameterOptions configures query parameter binding.
type BindQueryParameterOptions struct {
	Type   string
	Format string
}

// RequiredParameterError reports a missing required OpenAPI parameter.
type RequiredParameterError struct {
	ParamName string
}

func (e *RequiredParameterError) Error() string {
	return fmt.Sprintf("parameter %q is required", e.ParamName)
}

// BindStyledParameterWithOptions parses a styled path parameter into dest.
func BindStyledParameterWithOptions(_, name, raw string, dest any, opts BindStyledParameterOptions) error {
	val := strings.TrimSpace(raw)
	if val == "" {
		if opts.Required {
			return &RequiredParameterError{ParamName: name}
		}
		return nil
	}
	return assignScalar(name, val, dest)
}

// BindQueryParameterWithOptions parses a query parameter into dest.
func BindQueryParameterWithOptions(_ string, _, required bool, name string, values url.Values, dest any, _ BindQueryParameterOptions) error {
	rawVals, ok := values[name]
	if !ok || len(rawVals) == 0 {
		if required {
			return &RequiredParameterError{ParamName: name}
		}
		return nil
	}
	if len(rawVals) > 1 {
		return fmt.Errorf("duplicate query parameter %q", name)
	}
	if strings.TrimSpace(rawVals[0]) == "" {
		if required {
			return &RequiredParameterError{ParamName: name}
		}
		return nil
	}
	return assignScalar(name, rawVals[0], dest)
}

func assignScalar(name, raw string, dest any) error {
	switch d := dest.(type) {
	case *string:
		*d = raw
		return nil
	case **string:
		v := raw
		*d = &v
		return nil
	case *int64:
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return fmt.Errorf("invalid integer parameter %q", name)
		}
		*d = n
		return nil
	case **int64:
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return fmt.Errorf("invalid integer parameter %q", name)
		}
		*d = &n
		return nil
	case *int:
		n, err := strconv.Atoi(raw)
		if err != nil {
			return fmt.Errorf("invalid integer parameter %q", name)
		}
		*d = n
		return nil
	case **int:
		n, err := strconv.Atoi(raw)
		if err != nil {
			return fmt.Errorf("invalid integer parameter %q", name)
		}
		*d = &n
		return nil
	default:
		return fmt.Errorf("unsupported parameter target for %q", name)
	}
}

// JSONMarshalWrite encodes v as JSON into w.
func JSONMarshalWrite(w io.Writer, v any) error {
	return json.NewEncoder(w).Encode(v)
}

// ErrBodyTooLarge is returned when a JSON request body exceeds the maximum allowed size.
var ErrBodyTooLarge = errors.New("request body too large")

// BindJSONBody decodes a strict, size-bounded JSON request body into dest.
func BindJSONBody(r *http.Request, dest any) error {
	if r == nil || r.Body == nil {
		return errors.New("request body is required")
	}
	defer func() { _ = r.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBodyBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > maxJSONBodyBytes {
		return ErrBodyTooLarge
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dest); err != nil {
		return err
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return errors.New("unexpected trailing JSON content")
	}
	return nil
}
