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

// ExternalFormat controls executable stdout only. Static files keep their formats.
type ExternalFormat = engine.ExternalFormat

const (
	// ExternalAuto retains the default YAML mapping and key-value detection.
	ExternalAuto = engine.ExternalAuto
	// JSONOnly requires one JSON object followed only by whitespace.
	JSONOnly = engine.JSONOnly
)

// WithExternalFormat selects a policy for built-in and custom executors.
// Repeating a policy is harmless. Conflicting or unknown policies fail at New.
// Built-in executable caches are separate for each policy.
func WithExternalFormat(format ExternalFormat) Option {
	return func(cfg *engine.EngineConfig) error {
		if format != ExternalAuto && format != JSONOnly {
			return errors.New("facts: invalid external format")
		}
		if cfg.ExternalFormat != "" && cfg.ExternalFormat != format {
			return errors.New("facts: conflicting external formats")
		}
		cfg.ExternalFormat = format
		return nil
	}
}

// ExternalError identifies the failure Kind and the source basename when
// available. Use errors.As for details and errors.Is to inspect joined errors.
// Callback and parser messages are omitted to avoid exposing external data.
// Parent cancellation and deadlines remain inspectable as context errors.
type ExternalError = engine.ExternalError

var (
	// ErrNoExternalSource can be returned by a selector requiring a source.
	ErrNoExternalSource = engine.ErrNoExternalSource
	// ErrExternalSelection indicates rejection or an invalid set of IDs.
	ErrExternalSelection = engine.ErrExternalSelection
	// ErrExternalExecution indicates a command failure.
	ErrExternalExecution = engine.ErrExternalExecution
	// ErrExternalTimeout indicates the command's own time limit expired.
	ErrExternalTimeout = engine.ErrExternalTimeout
	// ErrExternalOutputLimit indicates excessive output or an oversized file.
	ErrExternalOutputLimit = engine.ErrExternalFactTooLarge
	// ErrExternalDecode indicates a reported parse or fact validation failure.
	ErrExternalDecode = engine.ErrExternalDecode
)
