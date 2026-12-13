package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/iuv-ai/iuv-probe"
)

// CLI IDs are qualified so names printed by list can be copied unambiguously.
func qualified(protocol probe.Protocol, check probe.Check) string {
	return string(protocol) + "." + string(check)
}

func selectChecks(protocol probe.Protocol, include *string) ([]probe.Check, error) {
	available := probe.AllChecks(protocol)
	if include == nil {
		return available, nil
	}
	var checks []probe.Check
	for value := range strings.SplitSeq(*include, ",") {
		id := strings.TrimSpace(value)
		if id == "" {
			return nil, errors.New("include must not contain empty check IDs")
		}
		prefix, name, ok := strings.Cut(id, ".")
		if !ok || prefix == "" || name == "" {
			return nil, fmt.Errorf("unknown check %q", id)
		}
		if prefix != string(protocol) {
			return nil, fmt.Errorf("check %q belongs to an unselected protocol", id)
		}
		check := probe.Check(name)
		if !slices.Contains(available, check) {
			return nil, fmt.Errorf("unknown check %q", id)
		}
		checks = append(checks, check)
	}
	return checks, nil
}
