package tests

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/bootstrap"
)

func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":   "testing",
			"APP_DEBUG": "true",
			// Use the rules compiled into the binary, not a directory.
			"BREE_RULES": "",
		}),
	}, with...)

	return laraveltest.New(t, bootstrap.Options(), with...)
}
