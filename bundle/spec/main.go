// Command spec compiles the DAB initialization rules from the repository root.
// Only the two Go outputs are checked in. The schema and reference tests are temporary.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

const destination = "bundle/internal/initplan"

func main() {
	check := flag.Bool("check", false, "reject stale Go and compare with the Haskell reference")
	compare := flag.Bool("review", false, "compare fixture observations against the checked-in Go")
	demo := flag.Bool("demo", false, "try a development limit of 8 in a temporary build")
	flag.Parse()
	if err := generate(*check, *compare || *demo, *demo); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func compile(tmp string) error {
	schema := exec.Command("go", "run", "./bundle/spec/schema")
	schema.Stderr = os.Stderr
	data, err := schema.Output()
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, "Schema.hs"), data, 0o600); err != nil {
		return err
	}
	compiler := filepath.Join(tmp, "compile")
	if runtime.GOOS == "windows" {
		compiler += ".exe"
	}
	if err := run("ghc", "-v0", "-Wall", "-XGHC2021", "-i"+tmp, "-ibundle/spec", "-outputdir", tmp,
		"bundle/spec/Main.hs", "-o", compiler); err != nil {
		return err
	}
	return run(compiler, tmp)
}

func generate(check, compare, demo bool) error {
	if check && compare {
		return errors.New("choose either -check or -review")
	}
	tmp, err := os.MkdirTemp("", "initplan-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if demo {
		if err := prepareDemo(tmp); err != nil {
			return err
		}
	}
	if err := compile(tmp); err != nil {
		return err
	}
	if check {
		if err := checkSelectors(tmp); err != nil {
			return err
		}
	}

	// Test exactly the bytes to be installed. No transient writes to the
	// checkout, even when testing a deliberate policy change.
	replace := make(map[string]string)
	for _, name := range []string{"defaults", "variables"} {
		file := name + "_gen.go"
		path := filepath.Join(tmp, file)
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		data, err = format.Source(data)
		if err != nil {
			return err
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			return err
		}
		dst := filepath.Join(destination, file)
		if check {
			current, err := os.ReadFile(dst)
			if err != nil {
				return err
			}
			if !bytes.Equal(current, data) {
				return fmt.Errorf("%s is stale, run ./task generate-init", dst)
			}
		}
		replace[dst] = path
		ref := name + "_ref_test.go"
		replace[filepath.Join(destination, ref)] = filepath.Join(tmp, ref)
	}
	overlay := filepath.Join(tmp, "overlay.json")
	data, err := json.Marshal(map[string]any{"Replace": replace})
	if err != nil {
		return err
	}
	if err := os.WriteFile(overlay, data, 0o600); err != nil {
		return err
	}
	args := []string{
		"-run", "^(TestInitPlan.*|TestDefault.*|TestVariable.*|TestOverlay.*)$",
		"./" + destination, "./bundle/phases", "./bundle/direct/dresources",
	}
	if compare {
		return review(overlay, args)
	}
	if err := run("go", append([]string{"test", "-count=1", "-overlay=" + overlay}, args...)...); err != nil {
		return err
	}
	if check {
		return nil
	}
	for _, name := range []string{"defaults_gen.go", "variables_gen.go"} {
		src, err := os.ReadFile(filepath.Join(tmp, name))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(destination, name), src, 0o644); err != nil {
			return err
		}
	}
	return nil
}
