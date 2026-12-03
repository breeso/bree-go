package shipments

import (
	"encoding/json"

	"go.laravel.com/web"

	breelaravel "github.com/breeso/bree-go/laravel"

	"app/rules"
)

// Eligibility answers POST /api/shipments/eligibility, whose body is the
// rule's input, with whether the parcel can ship.
//
// The body goes to Bree as JSON, so the rule's Input type (not this
// handler) decides what a valid request is. Bad input comes back as a 422
// naming each field, like any failed validation.
func Eligibility(r *web.Request) *web.Response {
	body, err := r.JSON[json.RawMessage]()
	if err != nil {
		return web.Fail(err)
	}
	d, err := rules.ShipmentEligibility.DecideJSON(breelaravel.From(r), body)
	if err != nil {
		return breelaravel.Fail(err)
	}
	return web.JSON(map[string]any{
		"eligible": d.Output.Eligible,
		"reason":   d.Output.Reason,
		// Which version of the rule decided: a digest of its source.
		"digest": d.Digest,
	})
}
