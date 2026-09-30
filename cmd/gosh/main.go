	// Copyright (c) 2017, Daniel Martí <mvdan@mvdan.cc>
// See LICENSE for licensing information

// gosh is a proof of concept shell built on top of [interp].
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"mvdan.cc/sh/v3/interp"
	"mvdan.cc/sh/v3/syntax"
)

var command = flag.String("c", "", "command to be executed")

// glibc's system() and popen() run `/bin/sh -c -- CMD`, and POSIX says `--`
// ends the options so that the first operand after it is the command string.
// Go's flag package has no notion of that: it hands "--" to -c as its value
// and the caller gets `"--": executable file not found in $PATH`. Drop a `--`
// that sits between a bare -c and the command it would otherwise swallow.
func dropOptionTerminatorAfterC(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == "--" && i > 0 && args[i-1] == "-c" {
			continue
		}
		out = append(out, args[i])
	}
	return out
}

func main() {
	os.Args = append(os.Args[:1], dropOptionTerminatorAfterC(os.Args[1:])...)
	flag.Parse()
	err := runAll()
	if e, ok := interp.IsExitStatus(err); ok {
		os.Exit(int(e))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runAll() error {

	if *command != "" {
		r, err := interp.New(interp.Interactive(true), interp.StdIO(os.Stdin, os.Stdout, os.Stderr))
		if err != nil {
			return err
		}
		return run(r, strings.NewReader(*command), "")
	}
	if flag.NArg() == 0 {
		r, err := interp.New(interp.Interactive(true), interp.StdIO(os.Stdin, os.Stdout, os.Stderr))
		if err != nil {
			return err
		}
		if term.IsTerminal(int(os.Stdin.Fd())) {
			return runInteractive(r, os.Stdin, os.Stdout, os.Stderr)
		}
		return run(r, os.Stdin, "")
	}

	params := []string{}
	if len(flag.Args()) > 1 {
		params = flag.Args()[1:]
	}

	if os.Getenv("GOSH_DEBUG") != "" {
		fmt.Fprintln(os.Stderr, "gosh: script mode, args:", flag.Args())
	}
	os.Setenv("BASH_SOURCE", flag.Args()[0])

	r, err := interp.New(interp.Interactive(true), interp.StdIO(os.Stdin, os.Stdout, os.Stderr), interp.Params(append([]string{"--"}, params...)...))
	if err != nil {
		return err
	}
	if os.Getenv("GOSH_DEBUG") != "" {
		fmt.Fprintln(os.Stderr, "gosh: interp ready, running", flag.Args()[0])
	}
	return runPath(r, flag.Args()[0]);
}

func run(r *interp.Runner, reader io.Reader, name string) error {
	prog, err := syntax.NewParser().Parse(reader, name)
	if err != nil {
		return err
	}
	if os.Getenv("GOSH_DEBUG") != "" {
		fmt.Fprintln(os.Stderr, "gosh: parsed", name)
	}
	r.Reset()
	ctx := context.Background()
	return r.Run(ctx, prog)
}

func runPath(r *interp.Runner, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if os.Getenv("GOSH_DEBUG") != "" {
		fmt.Fprintln(os.Stderr, "gosh: opened", path)
	}
	return run(r, f, path)
}

func runInteractive(r *interp.Runner, stdin io.Reader, stdout, stderr io.Writer) error {
	parser := syntax.NewParser()
	fmt.Fprintf(stdout, "$ ")
	var runErr error
	fn := func(stmts []*syntax.Stmt) bool {
		if parser.Incomplete() {
			fmt.Fprintf(stdout, "> ")
			return true
		}
		ctx := context.Background()
		for _, stmt := range stmts {
			runErr = r.Run(ctx, stmt)
			if r.Exited() {
				return false
			}
		}
		fmt.Fprintf(stdout, "$ ")
		return true
	}
	if err := parser.Interactive(stdin, fn); err != nil {
		return err
	}
	return runErr
}
