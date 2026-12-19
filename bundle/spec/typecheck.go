package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Compile a valid control first. A missing compiler, import, or language
// extension must never count as a successful negative test.
func checkSelectors(tmp string) error {
	const header = `{-# LANGUAGE OverloadedLabels, DataKinds #-}
module Probe where
import Prelude hiding ((.))
import Language
import Schema
data Row
instance Has "each" Row Int
field :: Path 'One Row Int
field = #each
test :: Rule
test = `
	const job = "#resources . #jobs . each . "
	for i, rule := range []string{
		"#resources . #jobs . key \"each\" . #max_concurrent_runs `defaultsTo` lit 1",
		job + "#max_concurrent_runs `defaultsTo` lit True",
		job + "#max_concurrent_rums `defaultsTo` lit (1 :: Int)",
		"#resources . #jobs . #max_concurrent_runs `defaultsTo` lit (1 :: Int)",
		"#presets . #jobs_max_concurrent_runs `defaultsTo` from (" + job + "#max_concurrent_runs)",
	} {
		if err := os.WriteFile(filepath.Join(tmp, "Probe.hs"), []byte(header+rule+"\n"), 0o600); err != nil {
			return err
		}
		cmd := exec.Command("ghc", "-XGHC2021", "-v0", "-fno-code", "-c", "-i.", "Probe.hs")
		cmd.Dir = tmp
		out, err := cmd.CombinedOutput()
		if err != nil {
			if exit, ok := errors.AsType[*exec.ExitError](err); i > 0 && ok && exit.ExitCode() == 1 {
				continue
			}
			return fmt.Errorf("typecheck: %w\n%s", err, out)
		}
		if i > 0 {
			return fmt.Errorf("typechecked invalid rule %s", rule)
		}
	}
	return nil
}
