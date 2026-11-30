package main

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"athena-erp/internal/sample"
)

const sampleUsage = `usage: athena sample update --sample event-management [--workspace slug] [--dry-run]
  update  bring an existing Workspace up to the sample's current Record Types without
          touching its records: new fields are added optional, a new total (rollup) fills
          from existing submitted records, and the Rules, saved lists and view scope the
          Workspace lacks are added. --dry-run prints the plan and writes nothing. An update
          that would delete stored values or need values for existing records is refused
          before anything is written. Take a database dump first.
Examples:
  athena sample update --sample event-management --workspace demo --dry-run
  athena sample update --sample event-management --workspace demo`

// sampleCommand runs sample maintenance. Applying a sample to a new Workspace
// stays with athena new --sample.
func sampleCommand(args []string, out io.Writer) error {
	if len(args) == 0 || isHelp(args) {
		fmt.Fprintln(out, sampleUsage)
		return nil
	}
	if args[0] != "update" {
		return errors.New(sampleUsage)
	}
	f := flag.NewFlagSet("sample update", flag.ContinueOnError)
	slug := f.String("workspace", "", "Workspace slug, when running from the home directory")
	name := f.String("sample", "", "sample to update from (event-management)")
	dryRun := f.Bool("dry-run", false, "print what would change and write nothing")
	if ok, err := parse(f, args[1:]); !ok {
		return err
	}
	if f.NArg() != 0 || *name == "" {
		return errors.New(sampleUsage)
	}
	s, err := sample.Load(*name)
	if err != nil {
		return err
	}
	k, ctx, closeKernel, err := openKernel(*slug)
	if err != nil {
		return err
	}
	defer closeKernel()
	report, err := sample.Update(ctx, k, s, *dryRun)
	printUpdate(out, report)
	return err
}

func printUpdate(out io.Writer, r sample.UpdateReport) {
	verb := "Updated"
	if r.DryRun {
		verb = "Would update"
	}
	fmt.Fprintf(out, "%s: %d Record Types to create, %d to change, %d unchanged.\n", verb, len(r.Created), len(r.Changed), len(r.Unchanged))
	for _, key := range r.Created {
		fmt.Fprintf(out, "  create %s\n", key)
	}
	for _, step := range r.Steps {
		fmt.Fprintf(out, "  %s\n", step)
	}
	for _, key := range r.Rules {
		fmt.Fprintf(out, "  add Rule %s\n", key)
	}
	for _, name := range r.Lists {
		fmt.Fprintf(out, "  add list %q\n", name)
	}
	if r.ViewScope != "" {
		fmt.Fprintf(out, "  set the view scope to %s\n", r.ViewScope)
	}
	for _, note := range r.Notes {
		fmt.Fprintf(out, "  note: %s\n", note)
	}
}
