package engine

import (
	"context"
	"errors"
	"io"
	"slices"
)

// ExternalSourceID identifies a candidate only within its discovery.
type ExternalSourceID struct{ token *byte }

// ExternalSource describes one eligible file. Path is absolute for callbacks.
type ExternalSource struct {
	ID   ExternalSourceID
	Path string
	Kind ExternalSourceKind
}

type ExternalSourceKind string

const (
	ExternalText       ExternalSourceKind = "text"
	ExternalJSON       ExternalSourceKind = "json"
	ExternalYAML       ExternalSourceKind = "yaml"
	ExternalExecutable ExternalSourceKind = "executable"
	ExternalPowerShell ExternalSourceKind = "powershell"
)

type ExternalSelector func(context.Context, []ExternalSource) ([]ExternalSourceID, error)
type ExternalExecutor func(context.Context, ExternalSource, io.Writer, io.Writer) error

type externalCandidate struct {
	ExternalSource
	dir int
}

// Stream by default. Only a selector requires a complete inventory before loading.
func (l externalFactLoader) sources(yield func(externalCandidate, error) bool) {
	if l.selector == nil {
		l.walk(yield)
		return
	}
	ctx := l.s.Context()
	var candidates []externalCandidate
	var view []ExternalSource
	seen := make(map[string]bool)
	var failures []error
	for candidate, err := range l.walk {
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if !seen[candidate.Path] {
			seen[candidate.Path] = true
			candidates = append(candidates, candidate)
			view = append(view, candidate.ExternalSource)
		}
	}
	if len(failures) > 0 {
		yield(externalCandidate{}, errors.Join(failures...))
		return
	}
	if ctx.Err() != nil {
		return
	}
	ids, err := l.selector(ctx, view)
	if err != nil {
		yield(externalCandidate{}, err)
		return
	}
	if ctx.Err() != nil {
		return
	}
	selected := make(map[ExternalSourceID]bool)
	for _, id := range ids {
		selected[id] = true
	}
	chosen := slices.DeleteFunc(candidates, func(c externalCandidate) bool { return !selected[c.ID] })
	if len(chosen) != len(ids) {
		yield(externalCandidate{}, errors.New("invalid or duplicate external source ID"))
		return
	}
	for _, candidate := range chosen {
		if ctx.Err() != nil || !yield(candidate, nil) {
			return
		}
	}
}
