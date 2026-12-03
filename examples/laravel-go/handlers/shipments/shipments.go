package shipments

import (
	"encoding/json"

	"go.laravel.com/web"

	breelaravel "github.com/breeso/bree-go/laravel"

	"app/rules"
)

// Eligibility is the answer to POST /api/shipments/eligibility.
type Eligibility struct {
	Eligible bool                            `json:"eligible"`
	Reason   rules.ShipmentEligibilityReason `json:"reason"`
	// Which version of the rule decided: a digest of its source.
	Digest string `json:"digest"`
}

// Check answers POST /api/shipments/eligibility, whose body is the rule's
// input, with whether the parcel can ship.
//
// The body goes to Bree as JSON, so the rule's Input type (not this
// handler) decides what a valid request is. Bad input comes back as a 422
// naming each field, like any failed validation.
func Check(r *web.Request) *web.Response {
	body, err := r.JSON[json.RawMessage]()
	if err != nil {
		return web.Fail(err)
	}
	d, err := rules.ShipmentEligibility.DecideJSON(breelaravel.From(r), body)
	if err != nil {
		return breelaravel.Fail(err)
	}
	return web.JSON(Eligibility{
		Eligible: d.Output.Eligible,
		Reason:   d.Output.Reason,
		Digest:   d.Digest,
	})
}
