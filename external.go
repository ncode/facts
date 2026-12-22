package facts

import (
	"errors"

	"github.com/ncode/facts/internal/engine"
)

// ExternalSource describes an eligible file by ID, absolute Path and Kind.
// Identity refers to a path. Callers must trust the directory and its contents.
type ExternalSource = engine.ExternalSource

// ExternalSourceID is opaque and valid only during the current discovery.
type ExternalSourceID = engine.ExternalSourceID

// ExternalSourceKind identifies the loader chosen by Facts.
type ExternalSourceKind = engine.ExternalSourceKind

const (
	ExternalText       = engine.ExternalText
	ExternalJSON       = engine.ExternalJSON
	ExternalYAML       = engine.ExternalYAML
	ExternalExecutable = engine.ExternalExecutable
	ExternalPowerShell = engine.ExternalPowerShell
)

// ExternalSelector chooses IDs from its private candidate slice.
type ExternalSelector = engine.ExternalSelector

// ExternalExecutor writes command output and returns a non-nil error on failure.
type ExternalExecutor = engine.ExternalExecutor

// WithExternalSelector calls selectFiles once before directory facts are read
// or executed, including on cache hits and when no files qualify. Disabled
// external loading skips selection. Candidates follow configured directory order
// and descending filename order. Repeated absolute paths appear only once.
// Selected IDs run in that order. An error, unknown ID, duplicate ID or incomplete
// enumeration rejects all directory sources while preserving unrelated facts.
// The callback must honor cancellation and support concurrent discoveries.
// Set this option at most once. It does not enable any sources.
func WithExternalSelector(selectFiles ExternalSelector) Option {
	return func(cfg *engine.EngineConfig) error {
		if selectFiles == nil || cfg.ExternalSelector != nil {
			return errors.New("facts: expected one non-nil external selector")
		}
		cfg.ExternalSelector = selectFiles
		return nil
	}
}

// WithExternalExecutor replaces command execution for eligible executables
// and PowerShell scripts. Static files and decoding stay with Facts. Custom
// commands bypass persistent caches. Facts supplies a 30-second context bounded
// by discovery and cancels it if stdout or stderr individually exceeds 1 MiB.
// The executor must honor cancellation, prevent recursive execution, reap
// children and bound pipe draining, reporting incomplete output as failure.
// Serialize writes to each stream and finish them before returning.
// Do not retain or close the writers.
// The callback must support concurrent discoveries. Set this option at most
// once. It does not enable any sources.
func WithExternalExecutor(run ExternalExecutor) Option {
	return func(cfg *engine.EngineConfig) error {
		if run == nil || cfg.ExternalExecutor != nil {
			return errors.New("facts: expected one non-nil external executor")
		}
		cfg.ExternalExecutor = run
		return nil
	}
}
