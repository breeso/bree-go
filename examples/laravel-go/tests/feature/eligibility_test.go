package feature_test

import (
	"testing"

	"app/tests"
)

func parcel(weight int) map[string]any {
	return map[string]any{
		"origin_postal_prefix":      "M5V",
		"destination_postal_prefix": "H2X",
		"weight_grams":              weight,
		"service":                   "standard",
		"service_limits": []map[string]any{{
			"service": "standard", "max_weight_grams": 30000,
			"origin_prefixes": []string{"M", "K"}, "destination_prefixes": []string{"H", "M", "K"},
		}},
	}
}

func TestAParcelUnderTheLimitShips(t *testing.T) {
	tests.New(t).PostJSON("/api/shipments/eligibility", parcel(1200)).
		AssertOK().
		AssertJSONPath("eligible", true).
		AssertJSONPath("reason", "eligible")
}

func TestAParcelOverTheLimitDoesNot(t *testing.T) {
	tests.New(t).PostJSON("/api/shipments/eligibility", parcel(30001)).
		AssertOK().
		AssertJSONPath("eligible", false).
		AssertJSONPath("reason", "overweight")
}

func TestBadInputIsA422NamingEachField(t *testing.T) {
	body := parcel(1200)
	body["service"] = "teleport"
	body["weight"] = 5
	tests.New(t).PostJSON("/api/shipments/eligibility", body).
		AssertStatus(422).
		AssertJSONPath("errors.service.0", `must be one of "standard", "express", "overnight"`).
		AssertJSONPath("errors.weight.0", "is not a field of this type")
}

func TestARejectedValueNamesTheField(t *testing.T) {
	tests.New(t).PostJSON("/api/shipments/eligibility", parcel(0)).
		AssertStatus(422).
		AssertJSONPath("errors.weight_grams.0", "must be at least 1 gram")
}
