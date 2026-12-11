// Command check runs the provider-independent contributor checks from the repository root.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
	quick := flag.Bool("quick", false, "check formatting, vet, and test gateway packages or the supplied package patterns")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: go run ./tools/check [--quick [package ...]]")
		flag.PrintDefaults()
	}
	flag.Parse()
	if !*quick && flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := check(*quick, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "check:", err)
		os.Exit(1)
	}
}

func check(quick bool, packages []string) error {
	if _, err := os.Stat("api/generate.go"); err != nil {
		return fmt.Errorf("run from the repository root: %w", err)
	}
	fmt.Println("== Formatting ==")
	output, err := exec.Command("gofmt", "-l", "api", "cmd", "internal", "tools").CombinedOutput()
	if err != nil {
		return fmt.Errorf("gofmt: %w\n%s", err, output)
	}
	if len(output) != 0 {
		return fmt.Errorf("run go fmt ./... to format:\n%s", output)
	}
	var failures []error
	for _, step := range goChecks(quick, packages) {
		fmt.Printf("== %s ==\n", step.name)
		if err := runGo("", step.args...); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", step.name, err))
		}
	}
	if !quick {
		fmt.Println("== Generated OpenAPI types ==")
		if err := checkGenerated(); err != nil {
			failures = append(failures, fmt.Errorf("generated OpenAPI types: %w", err))
		}
	}
	return errors.Join(failures...)
}

type goCheck struct {
	name string
	args []string
}

func goChecks(quick bool, packages []string) []goCheck {
	if !quick {
		packages = []string{"./..."}
	} else if len(packages) == 0 {
		packages = []string{"./cmd/...", "./internal/..."}
	}
	checks := []goCheck{
		{"Go vet", append([]string{"vet"}, packages...)},
		{"Go tests", append([]string{"test"}, packages...)},
	}
	if quick {
		return checks
	}
	return append(checks,
		goCheck{"OpenAPI document", []string{"run", "github.com/getkin/kin-openapi/cmd/validate@v0.133.0", "--", "api/openapi.json"}},
		goCheck{"Pinned upstream OpenAPI projection", []string{"test", "-count=1", "-run", "^TestPinnedUpstreamProjection$", "./tools/project-openapi"}},
	)
}

func runGo(dir string, args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func checkGenerated() error {
	temp, err := os.MkdirTemp("", "harness-gateway-openapi-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	apiDir := filepath.Join(temp, "api")
	if err := os.Mkdir(apiDir, 0700); err != nil {
		return err
	}
	// Reuse the repository's exact generator directive and configuration in a
	// temporary tree so a failed drift check leaves the checkout untouched.
	for _, name := range []string{"generate.go", "oapi-codegen.yaml", "openapi.json"} {
		data, err := os.ReadFile(filepath.Join("api", name))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(apiDir, name), data, 0600); err != nil {
			return err
		}
	}
	if err := runGo(apiDir, "generate", "generate.go"); err != nil {
		return err
	}
	path := filepath.Join("internal", "adapters", "inbound", "openai", "types.gen.go")
	generated, err := os.ReadFile(filepath.Join(temp, path))
	if err != nil {
		return err
	}
	checkedIn, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(generated, bytes.ReplaceAll(checkedIn, []byte("\r\n"), []byte("\n"))) {
		return fmt.Errorf("%s differs from generated output; run go generate ./api", path)
	}
	return nil
}
