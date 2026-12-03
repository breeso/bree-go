// Command bree-gen type checks a rules directory, runs its tests and, if
// both pass, writes Go types for the rules. Run it with go generate:
//
//	//go:generate go run github.com/breeso/bree-go/cmd/bree-gen
//
// It reads the .luau files in the package directory (and its
// subdirectories; set -rules to read a subdirectory instead) and writes
// bree_rules.go in the same package, embedding them. It exits 1 and names each
// problem (file, line, message) when a rule does not type check or a test
// fails, so a broken rule never gets as far as a build.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"

	"github.com/breeso/bree-go"
)

func main() {
	rules := flag.String("rules", ".", "the rules directory, relative to the package")
	pkg := flag.String("package", os.Getenv("GOPACKAGE"), "the package of the generated file (default: the package go generate runs in, or of the Go files in this directory)")
	out := flag.String("out", "bree_rules.go", "the file to write")
	check := flag.Bool("check", false, "write nothing; exit 1 if the file is missing or out of date")
	flag.Parse()

	if err := run(*rules, *pkg, *out, *check); err != nil {
		var load *bree.LoadError
		if errors.As(err, &load) && len(load.Problems) > 0 {
			for _, p := range load.Problems {
				fmt.Fprintln(os.Stderr, p)
			}
			n := len(load.Problems)
			fmt.Fprintf(os.Stderr, "\nbree-gen: %d problem%s; %s was not written\n", n, plural(n), *out)
		} else {
			fmt.Fprintf(os.Stderr, "bree-gen: %v\n", err)
		}
		os.Exit(1)
	}
}

func run(rules, pkg, out string, check bool) error {
	if pkg == "" {
		pkg = packageHere(out)
	}
	if pkg == "" {
		return errors.New("no package: run bree-gen from go generate, or pass -package")
	}
	root := filepath.ToSlash(filepath.Clean(rules))
	if filepath.IsAbs(rules) || root == ".." || strings.HasPrefix(root, "../") {
		return fmt.Errorf("-rules %s must be inside the package directory, because //go:embed cannot reach outside it", rules)
	}
	files, err := bree.ReadFiles(os.DirFS("."), root)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("%s has no .luau files", root)
	}
	code, err := bree.GenerateGo(root, pkg, files)
	if err != nil {
		return err
	}
	current, _ := os.ReadFile(out)
	if bytes.Equal(current, code) {
		return nil
	}
	if check {
		return fmt.Errorf("%s is out of date; run go generate", out)
	}
	return os.WriteFile(out, code, 0o644)
}

// packageHere is the package of the Go files in the current directory,
// for running bree-gen by hand, outside go generate.
func packageHere(out string) string {
	names, _ := filepath.Glob("*.go")
	for _, name := range names {
		if name == out || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.PackageClauseOnly)
		if err == nil {
			return f.Name.Name
		}
	}
	return ""
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
