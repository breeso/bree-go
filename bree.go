// Package bree evaluates business rules written in Luau, in-process.
//
// Rules live in a rules directory: one .luau file per rule, exporting its
// Input and Output types, with tests beside it in .test.luau files. Run
// bree-gen with go generate to type check the rules, run their tests and
// generate Go types for them, then open an engine and decide:
//
//	//go:generate go run github.com/breeso/bree-go/cmd/bree-gen
//
//	engine, err := bree.Open(rules.Rules)
//	decision, err := rules.ShipmentEligibility.Decide(engine, rules.ShipmentEligibilityInput{...})
//
// The engine is the Rust engine of github.com/breeso/bree, linked in with
// cgo. Every evaluation runs in a fresh sandboxed Luau VM, within limits on
// steps, memory and time. An Engine is safe for concurrent use.
package bree

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"strings"
	"sync"
	"time"
)

// Version is the version of the linked engine, such as "0.1.0".
var Version = libraryVersion()

// HeaderVersion is the engine version that include/bree.h, the declarations
// this package was compiled against, belongs to.
var HeaderVersion = headerVersion()

// errVersion is set when the linked library is not the one the header
// describes. Every call into the library refuses to run then.
var errVersion = checkVersions(HeaderVersion, Version)

// checkVersions fails unless the library and the header are the same
// version of the engine.
func checkVersions(header, library string) error {
	if header == library {
		return nil
	}
	return fmt.Errorf("bree: the linked libbree is version %s, but this bree-go was written for %s (include/bree.h); build libbree from the github.com/breeso/bree release that matches, then run go clean -cache", library, header)
}

// Bundle is a set of rule sources and the types the program was built
// against. bree-gen generates one, named Rules, with the sources embedded.
type Bundle struct {
	// Root is the rules directory as the program refers to it, such as
	// "rules". Files are read from under it, and problems name it.
	Root string
	// Files holds the rules directory at Root.
	Files fs.FS
	// Rules are the rules the program was generated for. Opening refuses
	// rules that are missing or whose Input or Output types changed.
	Rules []RuleSpec
}

// RuleSpec names a rule and the fingerprint of its Input and Output types.
type RuleSpec struct {
	Name        string `json:"name"`
	Fingerprint string `json:"fingerprint"`
}

// Manifest lists the rules a program was built with and the fingerprint
// of each one's types. Written to a file as JSON, it lets
// `bree check --expect <file>` say before a deploy whether the program
// would load a rules directory.
type Manifest struct {
	// Bree is the engine version that computed the fingerprints.
	Bree  string     `json:"bree"`
	Rules []RuleSpec `json:"rules"`
}

// Expected returns the bundle's manifest: the rules bree-gen generated
// types for, and their fingerprints.
func (b Bundle) Expected() Manifest {
	rules := make([]RuleSpec, len(b.Rules))
	copy(rules, b.Rules)
	return Manifest{Bree: Version, Rules: rules}
}

// Limits bound one evaluation. A zero field keeps the engine's default:
// 1,000,000 steps, 16 MiB and 1 second.
type Limits struct {
	MaxSteps       uint64
	MaxMemoryBytes uint64
	Timeout        time.Duration
}

type options struct {
	dir    string
	reload time.Duration
	logger *slog.Logger
	limits Limits
}

// Option configures Open.
type Option func(*options)

// WithDir loads the rules from a directory on disk instead of the bundle's
// files, keeping the bundle's types. Combined with WithReload, edits to the
// directory reach a running program without a rebuild.
func WithDir(dir string) Option { return func(o *options) { o.dir = dir } }

// WithReload looks for changes in the WithDir directory this often. A
// change is used once it type checks, passes its tests and keeps the types
// the program was built with; until then the previous rules keep serving,
// and the logger says why.
func WithReload(interval time.Duration) Option { return func(o *options) { o.reload = interval } }

// WithLogger sets where reloads are logged. The default is slog.Default().
func WithLogger(logger *slog.Logger) Option { return func(o *options) { o.logger = logger } }

// WithLimits changes the limits of every evaluation.
func WithLimits(limits Limits) Option { return func(o *options) { o.limits = limits } }

// Engine evaluates rules. Open one per program and share it.
type Engine struct {
	// mu guards ptr: evaluations hold it for reading, Close for writing.
	mu        sync.RWMutex
	ptr       enginePtr
	root      string
	stop      chan struct{}
	done      chan struct{}
	closeOnce sync.Once
	logger    *slog.Logger
}

// Open loads a bundle's rules, type checks them, runs their tests, and
// checks that each rule still has the types the program was generated with.
// It fails with a *LoadError listing every problem.
func Open(bundle Bundle, opts ...Option) (*Engine, error) {
	if errVersion != nil {
		return nil, errVersion
	}
	o := options{}
	for _, opt := range opts {
		opt(&o)
	}
	request := map[string]any{}
	root := bundle.Root
	if o.dir != "" {
		request["dir"] = o.dir
		root = o.dir
		if o.reload > 0 {
			request["reload_ms"] = max(o.reload.Milliseconds(), 1)
		}
	} else {
		if bundle.Files == nil {
			return nil, errors.New("bree: the bundle has no files; pass one that bree-gen generated, or use WithDir")
		}
		files, err := ReadFiles(bundle.Files, bundle.Root)
		if err != nil {
			return nil, err
		}
		request["root"] = bundle.Root
		request["files"] = files
	}
	expect := make([]map[string]string, 0, len(bundle.Rules))
	for _, r := range bundle.Rules {
		expect = append(expect, map[string]string{"name": r.Name, "fingerprint": r.Fingerprint})
	}
	request["expect"] = expect
	if o.limits != (Limits{}) {
		limits := map[string]uint64{}
		if o.limits.MaxSteps > 0 {
			limits["max_steps"] = o.limits.MaxSteps
		}
		if o.limits.MaxMemoryBytes > 0 {
			limits["max_memory_bytes"] = o.limits.MaxMemoryBytes
		}
		if o.limits.Timeout > 0 {
			limits["timeout_ms"] = uint64(max(o.limits.Timeout.Milliseconds(), 1))
		}
		request["limits"] = limits
	}
	body, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	ptr, failure := cOpen(body)
	if ptr == nil {
		var le LoadError
		if err := json.Unmarshal(failure, &le); err != nil || le.Message == "" {
			return nil, fmt.Errorf("bree: could not load the rules: %s", failure)
		}
		return nil, &le
	}
	e := &Engine{ptr: ptr, root: root, logger: o.logger}
	if o.dir != "" && o.reload > 0 {
		e.stop, e.done = make(chan struct{}), make(chan struct{})
		go e.watch(o.reload)
	}
	return e, nil
}

// OpenDir loads a rules directory with no generated types to check against.
// For tools and for programs that only use Evaluate.
func OpenDir(dir string, opts ...Option) (*Engine, error) {
	return Open(Bundle{Root: dir}, append([]Option{WithDir(dir)}, opts...)...)
}

// ReadFiles reads the .luau files under root in fsys, keyed by their path
// relative to root.
func ReadFiles(fsys fs.FS, root string) (map[string]string, error) {
	files := map[string]string{}
	err := fs.WalkDir(fsys, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".luau") {
			return nil
		}
		text, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(p, path.Clean(root)+"/")
		if root == "." {
			rel = p
		}
		files[rel] = string(text)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("bree: reading the rules: %w", err)
	}
	return files, nil
}

// Close stops the reload loop and frees the engine, once evaluations in
// progress have finished. Evaluations after Close fail. Close is safe to
// call from several goroutines and more than once: every call returns
// after the engine is closed.
func (e *Engine) Close() error {
	e.closeOnce.Do(func() {
		if e.stop != nil {
			// The loop logs what is left and exits; it never runs again.
			close(e.stop)
			<-e.done
		}
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.ptr != nil {
			cClose(e.ptr)
			e.ptr = nil
		}
	})
	return nil
}

// Decision is a rule's answer: its output, and which rule and source made it.
type Decision[O any] struct {
	// Rule is the rule's name, such as "shipment_eligibility".
	Rule string `json:"rule"`
	// Digest identifies the source that decided: a SHA-256 over the rule
	// and the modules it requires.
	Digest string `json:"digest"`
	// Fingerprint identifies the rule's Input and Output types: the
	// contract the decision was made under.
	Fingerprint string `json:"fingerprint"`
	Output      O      `json:"output"`
}

// Evaluate runs a rule on JSON input and returns its output as JSON. The
// input is checked against the rule's Input type first. Errors are *Error.
func (e *Engine) Evaluate(rule string, input []byte) (Decision[json.RawMessage], error) {
	return e.evaluate(rule, "", input)
}

func (e *Engine) evaluate(rule, fingerprint string, input []byte) (Decision[json.RawMessage], error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.ptr == nil {
		return Decision[json.RawMessage]{}, &Error{Code: InvalidRequest, Message: "the engine is closed"}
	}
	answer := cEvaluate(e.ptr, rule, fingerprint, input)
	var result struct {
		Decision[json.RawMessage]
		Error *Error `json:"error"`
	}
	if err := json.Unmarshal(answer, &result); err != nil {
		return Decision[json.RawMessage]{}, fmt.Errorf("bree: unreadable answer from the engine: %w", err)
	}
	if result.Error != nil {
		return Decision[json.RawMessage]{}, result.Error
	}
	return result.Decision, nil
}

// RuleSummary describes a loaded rule.
type RuleSummary struct {
	Name        string `json:"name"`
	Digest      string `json:"digest"`
	Fingerprint string `json:"fingerprint"`
}

// Rules lists the loaded rules.
func (e *Engine) Rules() []RuleSummary {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.ptr == nil {
		return nil
	}
	var rules []RuleSummary
	_ = json.Unmarshal(cRules(e.ptr), &rules)
	return rules
}

// Rule is a rule with generated Go types for its Input and Output.
// bree-gen generates one per rule.
type Rule[I, O any] struct {
	Name        string
	Fingerprint string
}

// Decide evaluates the rule. It fails with a *Error whose Code is
// TypesMismatch if the loaded rule's types are no longer the ones this
// program was generated with.
func (r Rule[I, O]) Decide(e *Engine, input I) (Decision[O], error) {
	body, err := json.Marshal(input)
	if err != nil {
		return Decision[O]{}, &Error{Code: InvalidInput, Message: err.Error()}
	}
	return r.DecideJSON(e, body)
}

// DecideJSON is Decide for input you have as JSON, such as a request body.
// The input is checked against the rule's Input type; the output is typed.
func (r Rule[I, O]) DecideJSON(e *Engine, input []byte) (Decision[O], error) {
	d, err := e.evaluate(r.Name, r.Fingerprint, input)
	if err != nil {
		return Decision[O]{}, err
	}
	var out O
	dec := json.NewDecoder(bytes.NewReader(d.Output))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return Decision[O]{}, &Error{Code: InvalidOutput, Message: fmt.Sprintf("the output of %s does not fit its Go type: %v", r.Name, err)}
	}
	return Decision[O]{Rule: d.Rule, Digest: d.Digest, Fingerprint: d.Fingerprint, Output: out}, nil
}

func (e *Engine) log() *slog.Logger {
	if e.logger != nil {
		return e.logger
	}
	return slog.Default()
}

func (e *Engine) watch(interval time.Duration) {
	defer close(e.done)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-e.stop:
			e.report()
			return
		case <-ticker.C:
			e.report()
		}
	}
}

// report logs the reloads the engine made since the last call.
func (e *Engine) report() {
	e.mu.RLock()
	if e.ptr == nil {
		e.mu.RUnlock()
		return
	}
	raw := cTakeEvents(e.ptr)
	e.mu.RUnlock()
	var events []struct {
		Kind    string        `json:"kind"`
		Changed []RuleSummary `json:"changed"`
		Removed []string      `json:"removed"`
		Message string        `json:"message"`
	}
	if err := json.Unmarshal(raw, &events); err != nil {
		return
	}
	for _, ev := range events {
		switch ev.Kind {
		case "loaded":
			for _, r := range ev.Changed {
				e.log().Info("bree: loaded "+r.Name, "rule", r.Name, "digest", r.Digest)
			}
			for _, name := range ev.Removed {
				e.log().Info("bree: removed "+name, "rule", name)
			}
		case "refused":
			e.log().Warn("bree: kept the previous rules because " + ev.Message)
		}
	}
}
