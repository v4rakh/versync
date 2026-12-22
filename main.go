// Command versync checks and raises the version that several files of a repository hold.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"git.myservermanager.com/varakh/versync/internal/meta"
	"git.myservermanager.com/varakh/versync/internal/versioning"
)

const usage = `usage: versync [-config path] <command>
       versync -version

commands:
  check                print the version
  bump <step>          raise the version by a step of its type, keeping the qualifier
  qualify <qualifier>  set the qualifier, such as SNAPSHOT
  unqualify            remove the qualifier`

const (
	cmdCheck     = "check"
	cmdBump      = "bump"
	cmdQualify   = "qualify"
	cmdUnqualify = "unqualify"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run returns 2 for wrong usage, such as an unknown step or an invalid qualifier, and 1 for any other failure.
func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("versync", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprintln(stderr, usage) }
	config := flags.String("config", versioning.ConfigFile, "path of the configuration file; the files it lists are relative to its directory")
	showVersion := flags.Bool("version", false, "print the version of versync")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Fprintln(stdout, meta.Name, meta.Version)
		return 0
	}
	args = flags.Args()
	dir := filepath.Dir(*config)

	var cmd, arg string
	switch {
	case len(args) == 1 && (args[0] == cmdCheck || args[0] == cmdUnqualify):
		cmd = args[0]
	case len(args) == 2 && (args[0] == cmdBump || args[0] == cmdQualify) && args[1] != "":
		cmd, arg = args[0], args[1]
	default:
		fmt.Fprintln(stderr, usage)
		return 2
	}

	c, err := versioning.LoadConfig(*config)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if cmd == cmdBump && !slices.Contains(c.Scheme.Steps(), arg) {
		fmt.Fprintf(stderr, "%s has no step %q, want one of %s\n", c.Type, arg, strings.Join(c.Scheme.Steps(), ", "))
		return 2
	}
	v, err := versioning.Current(dir, c)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	next := v
	switch cmd {
	case cmdBump:
		next, err = c.Scheme.Bump(v, arg)
	case cmdQualify:
		if next, err = c.Scheme.Qualify(v, arg); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	case cmdUnqualify:
		next, err = c.Scheme.Qualify(v, "")
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if next != v {
		if err := versioning.Set(dir, c, next); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	fmt.Fprintln(stdout, next)
	return 0
}
