package main

import (
	"errors"
	"flag"
	"fmt"
	"io"

	v1 "athena-erp/gen/athena/v1"
)

const scopeUsage = `usage: athena workspace scope show | set [--type record-type-key] [--workspace slug]
Examples:
  athena workspace scope show --workspace demo
  athena workspace scope set --type client --workspace demo
  athena workspace scope set --workspace demo   (no --type clears the view scope)`

// scopeCommand shows or sets the Record Type the Desk uses as its view scope
// (ADR-0036, Proposed).
func scopeCommand(args []string, out io.Writer) error {
	if isHelp(args) {
		fmt.Fprintln(out, scopeUsage)
		return nil
	}
	verb, args := args[0], args[1:]
	f := flag.NewFlagSet("workspace scope "+verb, flag.ContinueOnError)
	slug := f.String("workspace", "", "Workspace slug")
	var recordType string
	switch verb {
	case "show":
	case "set":
		f.StringVar(&recordType, "type", "", "Record Type key to use as the view scope; empty clears it")
	default:
		return errors.New(scopeUsage)
	}
	if ok, err := parse(f, args); !ok {
		return err
	}
	if f.NArg() != 0 {
		return errors.New(scopeUsage)
	}
	k, ctx, close, err := openKernel(*slug)
	if err != nil {
		return err
	}
	defer close()
	if verb == "show" {
		result, err := k.Workspace.GetViewScope(ctx, &v1.GetViewScopeRequest{})
		if err != nil {
			return err
		}
		return writeJSON(out, result)
	}
	result, err := k.Workspace.SetViewScope(ctx, &v1.SetViewScopeRequest{RecordTypeKey: recordType})
	if err != nil {
		return err
	}
	return writeJSON(out, result)
}
