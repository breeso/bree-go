package bree

import (
	"encoding/json"
	"fmt"
	"go/format"
)

// GenerateGo type checks rule sources, runs their tests and, if both pass,
// returns Go source for them in package pkg: a Rules bundle that embeds
// root, and types and a Rule value for each rule. root is the rules
// directory relative to the generated file. bree-gen calls this; it fails
// with a *LoadError listing every problem.
func GenerateGo(root, pkg string, files map[string]string) ([]byte, error) {
	if errVersion != nil {
		return nil, errVersion
	}
	answer := cGenerateGo(map[string]any{"root": root, "package": pkg, "files": files})
	var result struct {
		Code *string `json:"code"`
		LoadError
	}
	if err := json.Unmarshal(answer, &result); err != nil {
		return nil, fmt.Errorf("bree: unreadable answer from the generator: %w", err)
	}
	if result.Code == nil {
		return nil, &result.LoadError
	}
	code, err := format.Source([]byte(*result.Code))
	if err != nil {
		return nil, fmt.Errorf("bree: the generated Go does not parse, which is a bug in bree: %w", err)
	}
	return code, nil
}
