// Package rules is the application's business rules: one .luau file per
// rule, with its tests beside it. go generate type checks them, runs the
// tests and writes bree_rules.go.
package rules

//go:generate go run github.com/breeso/bree-go/cmd/bree-gen
