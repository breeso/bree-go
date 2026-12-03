<h1 align="center">bree-go</h1>

<h3 align="center">Bree's Luau business rules in Go, type checked and tested by go generate, evaluated in-process.</h3>

<p align="center">
  <a href="docs/getting-started.md"><b>Getting started</b></a> ·
  <a href="docs/laravel-go.md"><b>Laravel Go</b></a> ·
  <a href="docs/reference.md"><b>Reference</b></a> ·
  <a href="https://github.com/breeso/bree"><b>Bree</b></a>
</p>

<br>

```go
package rules

//go:generate go run github.com/breeso/bree-go/cmd/bree-gen
```

```go
engine, err := bree.Open(rules.Rules)
if err != nil {
	log.Fatal(err) // a rule that fails its tests never gets this far
}
defer engine.Close()

d, err := rules.ShipmentEligibility.Decide(engine, rules.ShipmentEligibilityInput{
	OriginPostalPrefix:      "M5V",
	DestinationPostalPrefix: "H2X",
	WeightGrams:             2500,
	Service:                 rules.ShipmentEligibilityServiceStandard,
	ServiceLimits:           limits,
})
fmt.Println(d.Output.Eligible, d.Output.Reason) // true eligible
```

<p align="center"><sub>The <code>shipment_eligibility</code> rule from <a href="examples/laravel-go">examples/laravel-go</a>, called with Go types generated from its Luau types.</sub></p>

## What is bree-go?

[Bree](https://github.com/breeso/bree) keeps business rules (eligibility, limits, pricing tiers, approvals) in small Luau files with their types and tests. bree-go brings them to Go. `go generate` runs `bree-gen`, which type checks every rule, runs every test, and writes Go types for each rule's `Input` and `Output`; it writes nothing if anything fails. Your program embeds the rules and evaluates them through the same Rust engine every Bree integration uses, linked in with cgo: no server, no network hop, about 0.14 ms a decision.

<table>
<tr>
<td width="50%" valign="middle">

### A wrong rule never gets generated

`bree-gen` refuses rules that do not type check or fail a test, and names each problem. The generated types come from the rule, so Go code that uses a field the rule no longer has fails `go build`.

[Getting started →](docs/getting-started.md)

</td>
<td width="50%">

```text
shipment_eligibility.test.luau:29: test "a parcel exactly at the weight limit ships" failed
    expected { eligible = true, reason = "eligible" }
         got { eligible = false, reason = "overweight" }

bree-gen: 1 problem; bree_rules.go was not written
exit status 1
```

</td>
</tr>
<tr>
<td width="50%">

```go
func Check(r *web.Request) *web.Response {
	body, err := r.JSON[json.RawMessage]()
	if err != nil {
		return web.Fail(err)
	}
	d, err := rules.ShipmentEligibility.DecideJSON(breelaravel.From(r), body)
	if err != nil {
		return breelaravel.Fail(err)
	}
	return web.JSON(Eligibility{Eligible: d.Output.Eligible, Reason: d.Output.Reason, Digest: d.Digest})
}
```

</td>
<td width="50%" valign="middle">

### Laravel Go, with validation errors

`breelaravel` installs the engine as a Laravel Go package, and refuses to start the application if the rules fail their checks. Input the rule rejects comes back as a 422 naming each field, like any failed validation.

[Laravel Go →](docs/laravel-go.md)

</td>
</tr>
</table>

## Features

<table>
<tr>
<td width="33%" valign="top">

**Generated code**
- Structs, string enums and constants per rule
- Luau comments become Go doc comments
- Rule sources embedded with `//go:embed`
- `bree-gen -check` for stale files in CI

</td>
<td width="33%" valign="top">

**Engine**
- The Bree engine, linked with cgo
- Typed `Decide`, or `DecideJSON` for request bodies
- Safe to share between goroutines
- Refuses rules whose types changed since generation

</td>
<td width="33%" valign="top">

**Laravel Go**
- A package for `laravel.Options.Packages`
- `invalid()` becomes a field validation error
- `BREE_RULES` to load and watch a directory
- Reloads and refusals logged through `slog`

</td>
</tr>
</table>

## Built with

<p>
  <img src="https://img.shields.io/badge/Go-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go">
  <img src="https://img.shields.io/badge/Rust-000000?style=for-the-badge&logo=rust&logoColor=white" alt="Rust">
  <img src="https://img.shields.io/badge/Luau-00A2FF?style=for-the-badge&logo=lua&logoColor=white" alt="Luau">
</p>

## Quick start

Requires Linux (amd64 or arm64), Go 1.24+, a C compiler, Rust 1.99+ and `objcopy`. There are no prebuilt engine libraries yet, so the first step builds one.

```bash
git clone https://github.com/breeso/bree ~/bree
export CGO_LDFLAGS="-L$(bash ~/bree/scripts/libbree.sh)"
go get github.com/breeso/bree-go@main
go generate ./...
```

Then [write a rule and call it](docs/getting-started.md).

## Learn more

| | |
|---|---|
| **Go** | [Getting started](docs/getting-started.md) · [Laravel Go](docs/laravel-go.md) · [Reference](docs/reference.md) |
| **Rules** | [Rules and types](https://github.com/breeso/bree/blob/main/docs/rules.md) · [Tests](https://github.com/breeso/bree/blob/main/docs/testing.md) · [Guarantees](https://github.com/breeso/bree/blob/main/docs/guarantees.md) · [Editor setup](https://github.com/breeso/bree/blob/main/docs/editors.md) |
| **Running** | [The runtime](https://github.com/breeso/bree/blob/main/docs/runtime.md) · [Reloading](https://github.com/breeso/bree/blob/main/docs/reloading.md) |

## License

bree-go is open-source software licensed under the [MIT license](LICENSE).
