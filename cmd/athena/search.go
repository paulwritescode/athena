package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/integrations"
)

const searchUsage = `usage: athena search <text> [--limit N] [--workspace slug] [--json]
       athena search --reindex <record-type> [--workspace slug]
  Full-text search over saved Records (title and plain text fields; fields behind a
  permission level are never indexed). Words under four characters match nothing on
  a default MariaDB install. The command line acts as the operator and sees every hit.
  --reindex rebuilds a Record Type's search rows from its saved Records.

Examples:
  athena search "blue shirt" --workspace demo
  athena search --reindex item --workspace demo`

const importUsage = `usage: athena import <record-type> --file path [--format csv|json] [--dry-run] [--workspace slug] [--json]
  Create Records from CSV (header row) or JSON (array of objects). Every row goes
  through the one Record write path, so field rules, Rules and Grants apply. An
  invalid file writes nothing and prints each issue by row and column; --dry-run
  prints the plan and writes nothing. The format defaults to the file extension.
  At most 5 MiB and 10000 rows; child Record Types import through their parent.

Examples:
  athena import item --file items.csv --dry-run --workspace demo
  athena import item --file items.csv --workspace demo`

const exportUsage = `usage: athena export <record-type> [--format csv|json] [--out path] [--workspace slug]
  Write every Record of a top-level Record Type, fields in definition order. The
  output reads back with athena import. Without --out it prints to standard output.

Examples:
  athena export item --workspace demo
  athena export item --format json --out items.json --workspace demo`

func searchCommand(args []string, out io.Writer) error {
	if isHelp(args) {
		fmt.Fprintln(out, searchUsage)
		return nil
	}
	flags := flag.NewFlagSet("search", flag.ContinueOnError)
	slug := flags.String("workspace", "", "workspace slug, when running from the home directory")
	asJSON := flags.Bool("json", false, "print JSON")
	limit := flags.Int("limit", 20, "hits returned, at most 100")
	reindex := flags.String("reindex", "", "rebuild the search rows of this Record Type")
	var query []string
	rest := args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		var err error
		if query, rest, err = leadingArgs(args, 1); err != nil {
			return fmt.Errorf("search: %w", err)
		}
	}
	if ok, err := parse(flags, rest); !ok {
		return err
	}
	if (*reindex == "") == (len(query) == 0) {
		return fmt.Errorf("search needs query text, or --reindex <record-type>")
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q; quote a query of several words", flags.Arg(0))
	}
	if *limit < 1 || *limit > 100 {
		return fmt.Errorf("search needs --limit between 1 and 100")
	}
	kernel, ctx, closeKernel, err := openKernel(*slug)
	if err != nil {
		return err
	}
	defer closeKernel()
	if *reindex != "" {
		count, err := kernel.Reindex(ctx, *reindex)
		if err != nil {
			return rpcError(err)
		}
		fmt.Fprintf(out, "indexed %d records\n", count)
		return nil
	}
	res, err := kernel.Integrations.Search(ctx, &athenav1.SearchRequest{Query: query[0], Limit: int32(*limit)})
	if err != nil {
		return rpcError(err)
	}
	if *asJSON {
		return writeProto(out, res)
	}
	for _, hit := range res.GetHits() {
		fmt.Fprintf(out, "%s\t%s\t%s\t%s\n", hit.GetRecordTypeKey(), hit.GetRecordId(), hit.GetTitle(), hit.GetSnippet())
	}
	return nil
}

// formatFor picks the transfer format: the flag, else the file extension.
func formatFor(format, path string) (string, error) {
	if format == "" {
		switch {
		case strings.HasSuffix(strings.ToLower(path), ".csv"):
			format = integrations.FormatCSV
		case strings.HasSuffix(strings.ToLower(path), ".json"):
			format = integrations.FormatJSON
		}
	}
	if format != integrations.FormatCSV && format != integrations.FormatJSON {
		return "", fmt.Errorf("pass --format csv or json")
	}
	return format, nil
}

func importCommand(args []string, out io.Writer) error {
	if isHelp(args) {
		fmt.Fprintln(out, importUsage)
		return nil
	}
	positional, rest, err := leadingArgs(args, 1)
	if err != nil {
		return fmt.Errorf("import: %w", err)
	}
	flags := flag.NewFlagSet("import", flag.ContinueOnError)
	slug := flags.String("workspace", "", "workspace slug, when running from the home directory")
	asJSON := flags.Bool("json", false, "print JSON")
	file := flags.String("file", "", "local CSV or JSON file")
	format := flags.String("format", "", "csv or json (default: from the file extension)")
	dryRun := flags.Bool("dry-run", false, "check the file and write nothing")
	if ok, err := parse(flags, rest); !ok {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	if *file == "" {
		return fmt.Errorf("import needs --file")
	}
	chosen, err := formatFor(*format, *file)
	if err != nil {
		return fmt.Errorf("import: %w", err)
	}
	data, err := os.ReadFile(*file)
	if err != nil {
		return err
	}
	kernel, ctx, closeKernel, err := openKernel(*slug)
	if err != nil {
		return err
	}
	defer closeKernel()
	res, err := kernel.Integrations.ImportRecords(ctx, &athenav1.ImportRecordsRequest{RecordTypeKey: positional[0], Format: chosen, Data: data, DryRun: *dryRun})
	if err != nil {
		return rpcError(err)
	}
	if *asJSON {
		return writeProto(out, res)
	}
	failed := 0
	for _, row := range res.GetRows() {
		for _, issue := range row.GetIssues() {
			if issue.GetRow() == 0 {
				fmt.Fprintf(out, "file: %s\n", issue.GetMessage())
			} else {
				fmt.Fprintf(out, "row %d, %s: %s\n", issue.GetRow(), issue.GetColumn(), issue.GetMessage())
			}
		}
	}
	for _, outcome := range res.GetOutcomes() {
		if outcome.GetError() != "" {
			failed++
			fmt.Fprintf(out, "row %d: not created: %s\n", outcome.GetRow(), outcome.GetError())
		}
	}
	rows := 0
	for _, row := range res.GetRows() {
		if row.GetRow() > 0 {
			rows++
		}
	}
	switch {
	case !res.GetValid():
		return fmt.Errorf("the file has issues; nothing was written")
	case *dryRun:
		fmt.Fprintf(out, "dry run: %d rows are valid; nothing was written\n", rows)
	default:
		fmt.Fprintf(out, "created %d of %d rows\n", len(res.GetOutcomes())-failed, rows)
		if failed > 0 {
			return fmt.Errorf("%d rows were not created; rows before them stay created", failed)
		}
	}
	return nil
}

func exportCommand(args []string, out io.Writer) error {
	if isHelp(args) {
		fmt.Fprintln(out, exportUsage)
		return nil
	}
	positional, rest, err := leadingArgs(args, 1)
	if err != nil {
		return fmt.Errorf("export: %w", err)
	}
	flags := flag.NewFlagSet("export", flag.ContinueOnError)
	slug := flags.String("workspace", "", "workspace slug, when running from the home directory")
	format := flags.String("format", "", "csv or json (default: from --out, else csv)")
	outPath := flags.String("out", "", "local file to write")
	if ok, err := parse(flags, rest); !ok {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	if *format == "" && *outPath == "" {
		*format = integrations.FormatCSV
	}
	chosen, err := formatFor(*format, *outPath)
	if err != nil {
		return fmt.Errorf("export: %w", err)
	}
	kernel, ctx, closeKernel, err := openKernel(*slug)
	if err != nil {
		return err
	}
	defer closeKernel()
	res, err := kernel.Integrations.ExportRecords(ctx, &athenav1.ExportRecordsRequest{RecordTypeKey: positional[0], Format: chosen})
	if err != nil {
		return rpcError(err)
	}
	if *outPath == "" {
		_, err = out.Write(res.GetData())
		return err
	}
	if err := os.WriteFile(*outPath, res.GetData(), 0o600); err != nil {
		return err
	}
	fmt.Fprintf(out, "wrote %d rows to %s\n", res.GetRowCount(), *outPath)
	return nil
}
