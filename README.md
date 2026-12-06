<h1 align="center">bree-go</h1>

<h3 align="center">Bree's Luau business rules in Go: type checked and tested by go generate, evaluated in your process.</h3>

<p align="center">
  <a href="https://bree.so/docs/go/getting-started/"><b>Getting started</b></a> ·
  <a href="docs/laravel-go.md"><b>Laravel Go</b></a> ·
  <a href="docs/reference.md"><b>Reference</b></a> ·
  <a href="https://github.com/breeso/bree"><b>Bree</b></a>
</p>

<p align="center">
  <a href="https://github.com/breeso/bree-go/actions/workflows/ci.yml"><img src="https://github.com/breeso/bree-go/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT license"></a>
</p>

[Bree](https://github.com/breeso/bree) keeps business rules (eligibility, limits, pricing tiers, approvals) in small Luau files with their own types and tests. bree-go brings them to Go:

```go
// rules/rules.go
package rules

//go:generate go run github.com/breeso/bree-go/cmd/bree-gen
```

`go generate ./...` type checks every rule in `rules/`, runs its tests, and writes Go types for each rule's `Input` and `Output`. If anything fails, it names the file and line and writes nothing. Then:

```go
engine, err := bree.Open(rules.Rules)
if err != nil {
	log.Fatal(err)
}
defer engine.Close()

d, err := rules.FreeShipping.Decide(engine, rules.FreeShippingInput{
	OrderTotalCents: 8000,
	Country:         rules.FreeShippingCountryCA,
})
if err != nil {
	log.Fatal(err)
}
fmt.Println(d.Output.Free) // true
```

The engine is Bree's Rust engine, linked in with cgo: no server, no network hop, about 0.14 ms a decision.

## Quick start

Requires Linux (amd64 or arm64), Go 1.24+ with cgo and a C compiler, and Rust 1.99+ with a C++ compiler and `objcopy`. There are no prebuilt engine libraries yet, so the first step builds one (a few minutes the first time):

```bash
git clone https://github.com/breeso/bree ~/bree
export CGO_LDFLAGS="-L$(bash ~/bree/scripts/libbree.sh)"   # add this to your shell profile
```

In your module:

```bash
go get github.com/breeso/bree-go@main
mkdir rules   # then add rules/rules.go as above, and your first rule
go generate ./...
```

[Getting started](docs/getting-started.md) walks through a first rule, its tests, and what each mistake looks like.

## Laravel Go

`breelaravel` installs the engine as a [Laravel Go](docs/laravel-go.md) package. The application refuses to start if the rules fail their checks, and input a rule rejects comes back as a 422 naming each field, like any failed validation:

```go
d, err := rules.ShipmentEligibility.DecideJSON(breelaravel.From(r), body)
if err != nil {
	return breelaravel.Fail(err)
}
```

[examples/laravel-go](examples/laravel-go) is a complete application with its rule, tests, and HTTP tests.

## What you get

- **Generated code:** a struct per `Input` and `Output`, string enums with constants, Luau comments as Go doc comments, and the rule sources embedded with `//go:embed`.
- **Checks in CI:** `bree-gen -check` fails when the generated file is stale.
- **A typed engine:** `Decide` with Go values, or `DecideJSON` for request bodies. Safe to share between goroutines. It refuses rules whose types changed since you generated.
- **Optional reloading:** set `BREE_RULES` in Laravel Go to watch a directory. A change is used only once it passes, and reloads are logged through `slog`.

## Documentation

| | |
| --- | --- |
| Go | [Getting started](docs/getting-started.md) · [Laravel Go](docs/laravel-go.md) · [Reference](docs/reference.md) |
| Rules | [Rules and types](https://github.com/breeso/bree/blob/main/docs/rules.md) · [Tests](https://github.com/breeso/bree/blob/main/docs/testing.md) · [Guarantees](https://github.com/breeso/bree/blob/main/docs/guarantees.md) · [Editor setup](https://github.com/breeso/bree/blob/main/docs/editors.md) |
| Running | [The runtime](https://github.com/breeso/bree/blob/main/docs/runtime.md) · [Reloading](https://github.com/breeso/bree/blob/main/docs/reloading.md) |

## Status

bree-go is at 0.1, on Linux only, and builds the engine from source. Build the library from the same commit of `breeso/bree` as the bree-go version you use, and run `go clean -cache` after rebuilding it: Go's build cache does not notice a changed C library. If the library and bree-go's header are from different versions of the engine, `bree.Open` and `bree-gen` say so and stop.

## Contributing

Bug reports and pull requests are welcome. Report security issues privately, as described in [SECURITY.md](SECURITY.md).

## License

bree-go is open-source software licensed under the [MIT license](LICENSE).
