package breelaravel_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/breeso/bree-go"
	"github.com/breeso/bree-go/internal/testrules"
	breelaravel "github.com/breeso/bree-go/laravel"
)

func eligibility(r *web.Request) *web.Response {
	var input testrules.ShipmentEligibilityInput
	if err := r.JSONInto(&input); err != nil {
		return web.Fail(err)
	}
	d, err := testrules.ShipmentEligibility.Decide(breelaravel.From(r), input)
	if err != nil {
		return breelaravel.Fail(err)
	}
	return web.JSON(map[string]any{"eligible": d.Output.Eligible, "reason": d.Output.Reason, "digest": d.Digest})
}

func byName(r *web.Request) *web.Response {
	body, err := r.JSON[map[string]any]()
	if err != nil {
		return web.Fail(err)
	}
	raw, _ := jsonMarshal(body)
	d, err := testrules.ShipmentEligibility.DecideJSON(breelaravel.From(r), raw)
	if err != nil {
		return breelaravel.Fail(err)
	}
	return web.JSON(d.Output)
}

func newApp(t testing.TB, pkg *breelaravel.Bree, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{pkg},
		Routes: laravel.Routes{API: func(route *routing.Router, cfg *config.Config) {
			route.Post("/eligibility", eligibility)
			route.Post("/raw", byName)
		}},
	}, with...)
}

func parcel(weight int) map[string]any {
	return map[string]any{
		"origin_postal_prefix":      "M5V",
		"destination_postal_prefix": "H2X",
		"weight_grams":              weight,
		"service":                   "standard",
		"service_limits": []map[string]any{{
			"service": "standard", "max_weight_grams": 30000,
			"origin_prefixes": []string{"M"}, "destination_prefixes": []string{"H"},
		}},
	}
}

func TestHandlersDecideWithTheInstalledEngine(t *testing.T) {
	client := newApp(t, breelaravel.New(testrules.Rules))

	client.PostJSON("/api/eligibility", parcel(1200)).AssertOK().
		AssertJSONPath("eligible", true).
		AssertJSONPath("reason", "eligible")
	client.PostJSON("/api/eligibility", parcel(30001)).AssertOK().
		AssertJSONPath("reason", "overweight")
}

func TestARejectedValueIsAValidationError(t *testing.T) {
	client := newApp(t, breelaravel.New(testrules.Rules))

	client.PostJSON("/api/eligibility", parcel(0)).AssertStatus(422).
		AssertJSONPath("errors.weight_grams.0", "must be at least 1 gram")

	body := parcel(1200)
	body["service"] = "teleport"
	body["weight"] = 5
	client.PostJSON("/api/raw", body).AssertStatus(422).
		AssertJSONPath("errors.service.0", `must be one of "standard", "express", "overnight"`).
		AssertJSONPath("errors.weight.0", "is not a field of this type")
}

func TestTheAppRefusesToStartWithBrokenRules(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"shipment_eligibility.luau", "shipment_eligibility.test.luau"} {
		text, err := os.ReadFile(filepath.Join("..", "internal", "testrules", name))
		if err != nil {
			t.Fatal(err)
		}
		source := strings.Replace(string(text), "input.weight_grams > limit.max_weight_grams", "input.weight_grams >= limit.max_weight_grams", 1)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, err := laravel.New(laravel.Options{
		Packages: []laravel.Package{breelaravel.New(testrules.Rules, func(cfg *breelaravel.Config) { cfg.Dir = dir })},
	})
	if err == nil || !strings.Contains(err.Error(), `test "a parcel exactly at the weight limit ships" failed`) {
		t.Fatalf("got %v", err)
	}
}

func TestStaleTypesAreRefusedAtStartup(t *testing.T) {
	bundle := testrules.Rules
	bundle.Rules = []bree.RuleSpec{{Name: "shipment_eligibility", Fingerprint: "0000000000000000"}}
	_, err := laravel.New(laravel.Options{Packages: []laravel.Package{breelaravel.New(bundle)}})
	if err == nil || !strings.Contains(err.Error(), "changed its Input or Output types") {
		t.Fatalf("got %v", err)
	}
}

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }
