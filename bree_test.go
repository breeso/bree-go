package bree_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/breeso/bree-go"
	"github.com/breeso/bree-go/internal/testrules"
)

func open(t *testing.T, opts ...bree.Option) *bree.Engine {
	t.Helper()
	engine, err := bree.Open(testrules.Rules, opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { engine.Close() })
	return engine
}

func parcel(weight int64) testrules.ShipmentEligibilityInput {
	return testrules.ShipmentEligibilityInput{
		OriginPostalPrefix:      "M5V",
		DestinationPostalPrefix: "H2X",
		WeightGrams:             weight,
		Service:                 testrules.ShipmentEligibilityServiceStandard,
		ServiceLimits: []testrules.ShipmentEligibilityServiceLimit{{
			Service:             testrules.ShipmentEligibilityServiceStandard,
			MaxWeightGrams:      30000,
			OriginPrefixes:      []string{"M"},
			DestinationPrefixes: []string{"H"},
		}},
	}
}

func TestDecideWithGeneratedTypes(t *testing.T) {
	engine := open(t)

	d, err := testrules.ShipmentEligibility.Decide(engine, parcel(1200))
	if err != nil {
		t.Fatal(err)
	}
	if !d.Output.Eligible || d.Output.Reason != testrules.ShipmentEligibilityReasonEligible {
		t.Fatalf("got %+v", d.Output)
	}
	if d.Rule != "shipment_eligibility" || !strings.HasPrefix(d.Digest, "sha256:") {
		t.Fatalf("got rule %q digest %q", d.Rule, d.Digest)
	}
	if d.Fingerprint != testrules.ShipmentEligibility.Fingerprint {
		t.Fatalf("got fingerprint %q, want %q", d.Fingerprint, testrules.ShipmentEligibility.Fingerprint)
	}

	d, err = testrules.ShipmentEligibility.Decide(engine, parcel(30001))
	if err != nil {
		t.Fatal(err)
	}
	if d.Output.Reason != testrules.ShipmentEligibilityReasonOverweight {
		t.Fatalf("got %+v", d.Output)
	}
}

func TestANilSliceIsSentAsEmpty(t *testing.T) {
	engine := open(t)
	input := parcel(1200)
	input.ServiceLimits = nil
	d, err := testrules.ShipmentEligibility.Decide(engine, input)
	if err != nil {
		t.Fatal(err)
	}
	if d.Output.Reason != testrules.ShipmentEligibilityReasonServiceUnavailable {
		t.Fatalf("got %+v", d.Output)
	}
}

func TestInvalidInputListsEveryViolation(t *testing.T) {
	engine := open(t)

	_, err := testrules.ShipmentEligibility.DecideJSON(engine, []byte(`{"origin_postal_prefix":"M5V","destination_postal_prefix":"H2X",
		"weight_grams":1.5,"service":"teleport","service_limits":[],"weight":5}`))
	var e *bree.Error
	if !errors.As(err, &e) || e.Code != bree.InvalidInput {
		t.Fatalf("got %v", err)
	}
	var fields []string
	for _, v := range e.Violations {
		fields = append(fields, v.Field)
	}
	if strings.Join(fields, ",") != "weight_grams,service,weight" {
		t.Fatalf("got %v", e.Violations)
	}
	if e.Code.HTTPStatus() != 422 {
		t.Fatal(e.Code.HTTPStatus())
	}

	// A value the rule rejects with invalid() names its field too.
	_, err = testrules.ShipmentEligibility.Decide(engine, parcel(0))
	if !errors.As(err, &e) || e.Violations[0] != (bree.Violation{Field: "weight_grams", Message: "must be at least 1 gram"}) {
		t.Fatalf("got %v", err)
	}
}

func TestEvaluateByName(t *testing.T) {
	engine := open(t)
	input, _ := json.Marshal(parcel(1200))
	d, err := engine.Evaluate("shipment_eligibility", input)
	if err != nil {
		t.Fatal(err)
	}
	if string(d.Output) != `{"eligible":true,"reason":"eligible"}` {
		t.Fatalf("got %s", d.Output)
	}
	if d.Fingerprint != testrules.ShipmentEligibility.Fingerprint {
		t.Fatalf("got fingerprint %q", d.Fingerprint)
	}

	_, err = engine.Evaluate("nope", []byte(`{}`))
	var e *bree.Error
	if !errors.As(err, &e) || e.Code != bree.RuleNotFound {
		t.Fatalf("got %v", err)
	}

	rules := engine.Rules()
	if len(rules) != 1 || rules[0].Name != "shipment_eligibility" || rules[0].Fingerprint != testrules.ShipmentEligibility.Fingerprint {
		t.Fatalf("got %+v", rules)
	}
}

func source(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("internal/testrules", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func TestOpenRefusesAFailingTest(t *testing.T) {
	rule := strings.Replace(source(t, "shipment_eligibility.luau"), "input.weight_grams > limit.max_weight_grams", "input.weight_grams >= limit.max_weight_grams", 1)
	files := fstest.MapFS{
		"rules/shipment_eligibility.luau":      {Data: []byte(rule)},
		"rules/shipment_eligibility.test.luau": {Data: []byte(source(t, "shipment_eligibility.test.luau"))},
	}
	_, err := bree.Open(bree.Bundle{Root: "rules", Files: files})
	var le *bree.LoadError
	if !errors.As(err, &le) || len(le.Problems) != 1 {
		t.Fatalf("got %v", err)
	}
	got := le.Problems[0].String()
	if !strings.HasPrefix(got, `rules/shipment_eligibility.test.luau:29: test "a parcel exactly at the weight limit ships" failed`) {
		t.Fatalf("got %q", got)
	}
}

func TestOpenRefusesChangedTypes(t *testing.T) {
	bundle := testrules.Rules
	bundle.Rules = []bree.RuleSpec{{Name: "shipment_eligibility", Fingerprint: "0000000000000000"}}
	_, err := bree.Open(bundle)
	if err == nil || !strings.Contains(err.Error(), "changed its Input or Output types since this application was built") {
		t.Fatalf("got %v", err)
	}
}

type logs struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logs) Write(p []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.buf.Write(p) }
func (l *logs) String() string              { l.mu.Lock(); defer l.mu.Unlock(); return l.buf.String() }

func TestReloadPicksUpChangesAndLogsRefusals(t *testing.T) {
	dir := t.TempDir()
	rule, test := source(t, "shipment_eligibility.luau"), source(t, "shipment_eligibility.test.luau")
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("shipment_eligibility.luau", rule)
	write("shipment_eligibility.test.luau", test)

	var out logs
	engine := open(t, bree.WithDir(dir), bree.WithReload(20*time.Millisecond), bree.WithLogger(slog.New(slog.NewTextHandler(&out, nil))))
	express := parcel(22000)
	express.Service = testrules.ShipmentEligibilityServiceExpress
	express.ServiceLimits[0].Service = express.Service

	reason := func() testrules.ShipmentEligibilityReason {
		d, err := testrules.ShipmentEligibility.Decide(engine, express)
		if err != nil {
			t.Fatal(err)
		}
		return d.Output.Reason
	}
	waitFor := func(what string, ok func() bool) {
		deadline := time.Now().Add(10 * time.Second)
		for !ok() {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s; logs:\n%s", what, out.String())
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	if reason() != testrules.ShipmentEligibilityReasonOverweight {
		t.Fatal("express over 20 kg should be overweight")
	}

	// Raising the express cap breaks a test: refused and logged.
	raised := strings.Replace(rule, "local EXPRESS_MAX_GRAMS = 20000", "local EXPRESS_MAX_GRAMS = 25000", 1)
	write("shipment_eligibility.luau", raised)
	waitFor("the refusal to be logged", func() bool { return strings.Contains(out.String(), "kept the previous rules") })
	if reason() != testrules.ShipmentEligibilityReasonOverweight {
		t.Fatal("a refused change was used")
	}

	// Updating the test too: picked up.
	write("shipment_eligibility.test.luau", strings.Replace(test, "input.weight_grams = 22000", "input.weight_grams = 26000", 1))
	waitFor("the change to be used", func() bool { return reason() == testrules.ShipmentEligibilityReasonEligible })
	waitFor("the reload to be logged", func() bool { return strings.Contains(out.String(), "bree: loaded shipment_eligibility") })
}

func TestConcurrentDecisions(t *testing.T) {
	engine := open(t)
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for i := range 64 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d, err := testrules.ShipmentEligibility.Decide(engine, parcel(int64(29990+i)))
			if err != nil {
				errs <- err
				return
			}
			if want := 29990+i <= 30000; d.Output.Eligible != want {
				errs <- errors.New("wrong decision")
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

func TestTheGeneratedFileIsUpToDate(t *testing.T) {
	files, err := bree.ReadFiles(os.DirFS("internal/testrules"), ".")
	if err != nil {
		t.Fatal(err)
	}
	code, err := bree.GenerateGo(".", "testrules", files)
	if err != nil {
		t.Fatal(err)
	}
	current, err := os.ReadFile("internal/testrules/bree_rules.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(code, current) {
		t.Fatal("internal/testrules/bree_rules.go is out of date; run go generate ./...")
	}
}

func TestClosedEngine(t *testing.T) {
	engine, err := bree.Open(testrules.Rules)
	if err != nil {
		t.Fatal(err)
	}
	engine.Close()
	engine.Close()
	if _, err := engine.Evaluate("shipment_eligibility", []byte(`{}`)); err == nil {
		t.Fatal("a closed engine evaluated")
	}
}

func TestCloseIsSafeConcurrentlyAndDuringReloads(t *testing.T) {
	dir := t.TempDir()
	rule, test := source(t, "shipment_eligibility.luau"), source(t, "shipment_eligibility.test.luau")
	if err := os.WriteFile(filepath.Join(dir, "shipment_eligibility.luau"), []byte(rule), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "shipment_eligibility.test.luau"), []byte(test), 0o644); err != nil {
		t.Fatal(err)
	}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))

	for round := range 20 {
		engine, err := bree.Open(testrules.Rules, bree.WithDir(dir), bree.WithReload(time.Millisecond), bree.WithLogger(quiet))
		if err != nil {
			t.Fatal(err)
		}
		// Keep the reload loop busy with changes while everything closes.
		edits := make(chan struct{})
		go func() {
			defer close(edits)
			for i := range 5 {
				text := strings.Replace(rule, "local EXPRESS_MAX_GRAMS = 20000", fmt.Sprintf("local EXPRESS_MAX_GRAMS = %d", 20000+i%2), 1)
				_ = os.WriteFile(filepath.Join(dir, "shipment_eligibility.luau"), []byte(text), 0o644)
				time.Sleep(time.Millisecond)
			}
		}()

		var wg sync.WaitGroup
		start := make(chan struct{})
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				if err := engine.Close(); err != nil {
					t.Error(err)
				}
				// After Close returns, the engine is closed for everyone.
				if _, err := engine.Evaluate("shipment_eligibility", []byte(`{}`)); err == nil {
					t.Error("evaluated after Close returned")
				}
			}()
		}
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, err := testrules.ShipmentEligibility.Decide(engine, parcel(1200))
				var e *bree.Error
				if err != nil && !(errors.As(err, &e) && e.Message == "the engine is closed") {
					t.Errorf("round %d: %v", round, err)
				}
				engine.Rules()
			}()
		}
		time.Sleep(time.Duration(round%4) * time.Millisecond)
		close(start)
		wg.Wait()
		<-edits
		if err := engine.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTheBundleWritesItsManifest(t *testing.T) {
	m := testrules.Rules.Expected()
	if m.Bree != bree.Version || len(m.Rules) != 1 || m.Rules[0] != (bree.RuleSpec{Name: "shipment_eligibility", Fingerprint: testrules.ShipmentEligibility.Fingerprint}) {
		t.Fatalf("got %+v", m)
	}
	body, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf(`{"bree":%q,"rules":[{"name":"shipment_eligibility","fingerprint":%q}]}`, bree.Version, testrules.ShipmentEligibility.Fingerprint)
	if string(body) != want {
		t.Fatalf("got %s\nwant %s", body, want)
	}
	// The manifest is a copy: changing it leaves the bundle alone.
	m.Rules[0].Name = "changed"
	if testrules.Rules.Rules[0].Name != "shipment_eligibility" {
		t.Fatal("the manifest shares the bundle's rules")
	}
}

func TestTheLibraryAndHeaderVersionsMatch(t *testing.T) {
	if bree.Version != bree.HeaderVersion {
		t.Fatalf("libbree %s, include/bree.h %s", bree.Version, bree.HeaderVersion)
	}
}
