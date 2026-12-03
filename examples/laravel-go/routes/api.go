package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/shipments"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Post("/shipments/eligibility", shipments.Eligibility)
}
