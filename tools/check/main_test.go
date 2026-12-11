package main

import (
	"slices"
	"testing"
)

func TestGoChecks(t *testing.T) {
	tests := []struct {
		name        string
		quick       bool
		packages    []string
		wantTargets []string
		wantSteps   []string
	}{
		{
			name:        "full",
			wantTargets: []string{"./..."},
			wantSteps:   []string{"Go vet", "Go tests", "OpenAPI document", "Pinned upstream OpenAPI projection"},
		},
		{
			name:        "quick default",
			quick:       true,
			wantTargets: []string{"./cmd/...", "./internal/..."},
			wantSteps:   []string{"Go vet", "Go tests"},
		},
		{
			name:        "quick scoped",
			quick:       true,
			packages:    []string{"./internal/application", "./tools/check"},
			wantTargets: []string{"./internal/application", "./tools/check"},
			wantSteps:   []string{"Go vet", "Go tests"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			steps := goChecks(tt.quick, tt.packages)
			var names []string
			for _, step := range steps {
				names = append(names, step.name)
			}
			if !slices.Equal(names, tt.wantSteps) {
				t.Fatalf("check steps = %v, want %v", names, tt.wantSteps)
			}
			for i, command := range []string{"vet", "test"} {
				want := append([]string{command}, tt.wantTargets...)
				if got := steps[i].args; !slices.Equal(got, want) {
					t.Errorf("Go arguments = %v, want %v", got, want)
				}
			}
		})
	}
}
