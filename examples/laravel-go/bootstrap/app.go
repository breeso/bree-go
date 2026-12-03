package bootstrap

import (
	laravel "go.laravel.com"

	breelaravel "github.com/breeso/bree-go/laravel"

	"app/routes"
	"app/rules"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			API:    routes.API,
			Health: "/up",
		},
		// Type checks the rules and runs their tests at startup, and refuses
		// to start if either fails.
		Packages: []laravel.Package{breelaravel.New(rules.Rules)},
	}
}
