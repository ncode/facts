package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"unicode/utf8"
)

type ExternalFormat string

const (
	ExternalAuto ExternalFormat = "auto"
	JSONOnly     ExternalFormat = "json"
)

var (
	commandDeadline      = errors.New("external command deadline")
	streamOverflow       = errors.New("external stream overflow")
	ErrNoExternalSource  = errors.New("no eligible external source")
	ErrExternalSelection = errors.New("external source selection failed")
	ErrExternalExecution = errors.New("executable external fact failed")
	ErrExternalTimeout   = errors.New("external command timed out")
	ErrExternalDecode    = errors.New("external fact decoding failed")
)

// ExternalError retains only a source basename, a category and safe causes.
type ExternalError struct {
	Source string
	Kind   error
	cause  error
}

func (e *ExternalError) Error() string {
	if e.Kind == nil {
		return "external fact failure"
	}
	if e.Source == "" {
		return e.Kind.Error()
	}
	return fmt.Sprintf("%s: %q", e.Kind, e.Source)
}

func (e *ExternalError) Is(target error) bool { return target == e.Kind }
func (e *ExternalError) Unwrap() error        { return e.cause }

func selectionError(err error) error {
	kind := ErrExternalSelection
	if errors.Is(err, ErrNoExternalSource) {
		kind = ErrNoExternalSource
	}
	return &ExternalError{Kind: kind}
}

func sourceError(path string, err error) error {
	failure := &ExternalError{Source: filepath.Base(path), Kind: ErrExternalDecode}
	switch {
	case errors.Is(err, ErrExternalFactTooLarge):
		failure.Kind = ErrExternalFactTooLarge
	case errors.Is(err, ErrExternalTimeout):
		failure.Kind = ErrExternalTimeout
	case errors.Is(err, ErrExternalExecution):
		failure.Kind = ErrExternalExecution
	case errors.Is(err, ErrNullByte):
		failure.cause = ErrNullByte
	}
	return failure
}

func (l externalFactLoader) strictSource(kind ExternalSourceKind) bool {
	return l.format == JSONOnly && (kind == ExternalExecutable || kind == ExternalPowerShell)
}

func decodeExternalJSON(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, ErrExternalDecode
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, ErrExternalDecode
	}
	return value, nil
}

func strictExternalFacts(out []byte) ([]ResolvedFact, error) {
	if !utf8.Valid(out) {
		return nil, ErrExternalDecode
	}
	// A duplicate member can overwrite an invalid string before map validation.
	if bytes.Contains(out, []byte(`\u0000`)) {
		decoder := json.NewDecoder(bytes.NewReader(out))
		decoder.UseNumber()
		for {
			token, err := decoder.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, ErrExternalDecode
			}
			if text, ok := token.(string); ok && validateExternalString(text) != nil {
				return nil, ErrNullByte
			}
		}
	}
	value, err := decodeExternalJSON(out)
	if err != nil {
		return nil, err
	}
	values, ok := value.(map[string]any)
	if !ok {
		return nil, ErrExternalDecode
	}
	return externalFactsFromMap(values)
}
