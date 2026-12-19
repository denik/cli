package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Each row comes from the same fixture run against the checked-in and candidate
// evaluators. Keep generated Go, compilation noise and whole HTTP bodies out of the diff.
func observations(args []string) ([]string, error) {
	cmd := exec.Command("go", append([]string{"test", "-count=1", "-v"}, args...)...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		fmt.Fprint(os.Stderr, string(out))
		return nil, err
	}
	var rows []string
	for line := range strings.SplitSeq(string(out), "\n") {
		if _, row, ok := strings.Cut(line, ": observe "); ok {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func review(overlay string, args []string) error {
	before, err := observations(args)
	if err != nil {
		return err
	}
	after, err := observations(append([]string{"-overlay=" + overlay}, args...))
	if err != nil {
		return err
	}
	if len(before) != len(after) || len(before) == 0 {
		return fmt.Errorf("incomplete observations (%d before, %d after)", len(before), len(after))
	}
	for i, row := range before {
		if row == after[i] {
			fmt.Println(" ", row)
		} else {
			fmt.Println("-", row)
			fmt.Println("+", after[i])
		}
	}
	return nil
}

// GHC searches this temporary directory before the checkout. The compiler
// itself always receives typed rules, including in the example edit.
func prepareDemo(tmp string) error {
	const file = "Rules/Defaults.hs"
	src, err := os.ReadFile(filepath.Join("bundle/spec", file))
	if err != nil {
		return err
	}
	old := []byte(`"development" (lit 4)`)
	if bytes.Count(src, old) != 1 {
		return errors.New("demo expects one development default of 4")
	}
	if err := os.Mkdir(filepath.Join(tmp, "Rules"), 0o700); err != nil {
		return err
	}
	src = bytes.Replace(src, old, []byte(`"development" (lit 8)`), 1)
	if err := os.WriteFile(filepath.Join(tmp, file), src, 0o600); err != nil {
		return err
	}
	return nil
}
