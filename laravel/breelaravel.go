// Package breelaravel installs Bree in a Laravel Go application.
//
// List the package in bootstrap/app.go with the Rules bundle bree-gen
// generated, and decide in handlers with the engine it opens:
//
//	Packages: []laravel.Package{breelaravel.New(rules.Rules)},
//
//	func Eligibility(r *web.Request) *web.Response {
//		input, err := r.JSON[rules.ShipmentEligibilityInput]()
//		...
//		d, err := rules.ShipmentEligibility.Decide(breelaravel.From(r), input)
//		if err != nil {
//			return breelaravel.Fail(err)
//		}
//		return web.JSON(d.Output)
//	}
//
// The application refuses to start if a rule does not type check, fails a
// test, or no longer has the types bree-gen generated. Rules evaluate
// in-process, in a sandbox, with no server to run.
//
// Settings:
//
//	BREE_RULES               a rules directory to load and watch instead of the
//	                         rules embedded in the binary (default: empty, embedded)
//	BREE_RELOAD_INTERVAL_MS  how often to look for changes in BREE_RULES
//	                         (default 1000; 0 loads them once)
package breelaravel

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"github.com/breeso/bree-go"
)

// Config is the package's settings, read from the environment.
type Config struct {
	// Dir loads the rules from this directory instead of the binary, and
	// watches it for changes. BREE_RULES sets it. A change is used once it
	// type checks, passes its tests and keeps the generated types; refused
	// changes are logged with the reason.
	Dir string
	// ReloadInterval is how often to look for changes in Dir.
	// BREE_RELOAD_INTERVAL_MS sets it, in milliseconds; 0 loads once.
	ReloadInterval time.Duration
	// Limits bound each evaluation. Zero fields keep Bree's defaults.
	Limits bree.Limits
}

// Bree is the package, and the service handlers reach through From.
type Bree struct {
	bundle    bree.Bundle
	configure []func(*Config)

	mu     sync.Mutex
	engine *bree.Engine
	opened Config
}

// New returns the package for a bundle that bree-gen generated. Each
// configure function changes the settings after they are read from the
// environment.
func New(bundle bree.Bundle, configure ...func(*Config)) *Bree {
	return &Bree{bundle: bundle, configure: configure}
}

// Register opens the engine and registers the package as a service. It
// fails, and the application does not start, if the rules do not load.
func (b *Bree) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Dir:            env.String("BREE_RULES", ""),
		ReloadInterval: time.Duration(env.Int("BREE_RELOAD_INTERVAL_MS", 1000)) * time.Millisecond,
	}
	for _, change := range b.configure {
		change(&cfg)
	}
	if err := b.open(cfg); err != nil {
		return err
	}
	app.Services(b)
	return nil
}

// open loads the rules, or keeps the engine an earlier Register call
// opened with the same settings: Laravel may register a package more than
// once.
func (b *Bree) open(cfg Config) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.engine != nil && b.opened == cfg {
		return nil
	}
	opts := []bree.Option{bree.WithLimits(cfg.Limits)}
	if cfg.Dir != "" {
		opts = append(opts, bree.WithDir(cfg.Dir), bree.WithReload(cfg.ReloadInterval))
	}
	engine, err := bree.Open(b.bundle, opts...)
	if err != nil {
		return err
	}
	if b.engine != nil {
		b.engine.Close()
	}
	b.engine, b.opened = engine, cfg
	return nil
}

// Engine is the engine the package opened.
func (b *Bree) Engine() *bree.Engine {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.engine
}

// From returns the engine of the application ctx belongs to, such as a
// *web.Request or a job's context.
func From(ctx context.Context) *bree.Engine {
	return laravel.ServicesOf[*Bree](ctx).Engine()
}

// Fail turns an error from Decide into a response, the way Laravel answers
// any other failure:
//
//   - invalid_input becomes a validation error on each field, as a failed
//     r.Validate does: a 422 with the messages for JSON requests, and the
//     messages beside each form field for forms and Inertia pages;
//   - invalid_request (input that is not JSON) is a 400;
//   - everything else is a server error that Laravel logs and reports,
//     because it means a rule failed or the deploy is out of step.
func Fail(err error) *web.Response {
	var e *bree.Error
	if !errors.As(err, &e) {
		return web.Fail(fmt.Errorf("bree: %w", err))
	}
	switch e.Code {
	case bree.InvalidInput:
		var fields validation.Errors
		for _, v := range e.Violations {
			fields.Add(v.Field, v.Message)
		}
		if len(fields) == 0 {
			fields.Add("input", e.Message)
		}
		return web.InvalidErrors(fields)
	case bree.InvalidRequest:
		return web.Fail(&web.Error{Status: http.StatusBadRequest, Message: e.Message})
	default:
		return web.Fail(fmt.Errorf("bree: %w", err))
	}
}
