package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/integrations"
	"athena-erp/internal/secrets"
	"athena-erp/internal/store"
)

const providerInboxUsage = `usage: athena inbox ingest|list [--workspace slug] [--json]
  ingest --provider name --event-id id --key name --body-file path
         (--signature hex | --signature-file path) [--key-dir dir] [--window-hours N]
                               verify a provider webhook's HMAC-SHA256 signature
                               with the secrets key (the previous key verifies
                               for the rotation window, 72 hours by default),
                               check its merchant, amount and identity claims,
                               and record it once. A redelivery prints the same
                               Operation_ID and records nothing. The key
                               directory defaults to the secrets.dir setting. There is
                               no "mark paid" path from a callback.
  list [--provider name] [--limit N] [--page token]
                               list recorded provider events, newest first

Examples:
  athena inbox list --provider acme-pay --workspace demo
  athena inbox ingest --provider acme-pay --event-id evt_1 --key webhook --body-file body.json --signature-file sig.txt --workspace demo`

func inboxCommand(args []string, out io.Writer) error {
	if isHelp(args) {
		fmt.Fprintln(out, providerInboxUsage)
		return nil
	}
	sub, rest := args[0], args[1:]
	if sub != "ingest" && sub != "list" {
		return fmt.Errorf("unknown inbox command %q; use ingest or list", sub)
	}
	flags := flag.NewFlagSet("inbox "+sub, flag.ContinueOnError)
	slug := flags.String("workspace", "", "workspace slug, when running from the home directory")
	asJSON := flags.Bool("json", false, "print JSON")
	provider := flags.String("provider", "", "provider name")
	eventID := flags.String("event-id", "", "provider event id (ingest)")
	key := flags.String("key", "", "secrets key name holding the HMAC keys (ingest)")
	bodyFile := flags.String("body-file", "", "file holding the raw webhook body (ingest)")
	signature := flags.String("signature", "", "hex HMAC-SHA256 of the body, optionally prefixed sha256= (ingest)")
	signatureFile := flags.String("signature-file", "", "file holding the signature (ingest)")
	keyDir := flags.String("key-dir", "", "key directory (ingest, defaults to the secrets.dir setting)")
	window := flags.Int("window-hours", 0, "previous-key window in hours (ingest, default 72)")
	limit := flags.Int("limit", 0, "rows listed (list)")
	page := flags.String("page", "", "next page token from the previous page (list)")
	if ok, err := parse(flags, rest); !ok {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	if *limit < 0 || *limit > 100 {
		return fmt.Errorf("inbox %s needs --limit between 0 and 100", sub)
	}
	if *window < 0 {
		return fmt.Errorf("inbox ingest needs a non-negative --window-hours")
	}
	kernel, ctx, closeKernel, err := openKernel(*slug)
	if err != nil {
		return err
	}
	defer closeKernel()
	if sub == "list" {
		res, err := kernel.Integrations.ListProviderEvents(ctx, &athenav1.ListProviderEventsRequest{Provider: *provider, PageSize: int32(*limit), PageToken: *page})
		if err != nil {
			return rpcError(err)
		}
		if *asJSON {
			return writeProto(out, res)
		}
		for _, event := range res.GetEvents() {
			fmt.Fprintf(out, "%s\t%s\t%s\t%s\tkey v%d\t%s\n", event.GetId(), event.GetProvider(), event.GetProviderEventId(),
				event.GetOperationId(), event.GetKeyVersion(), event.GetCreatedAt())
		}
		if res.GetNextPageToken() != "" {
			fmt.Fprintf(out, "next page token: %s\n", res.GetNextPageToken())
		}
		return nil
	}
	if *provider == "" || *eventID == "" || *key == "" || *bodyFile == "" {
		return fmt.Errorf("inbox ingest needs --provider, --event-id, --key and --body-file")
	}
	if (*signature == "") == (*signatureFile == "") {
		return fmt.Errorf("inbox ingest needs one of --signature or --signature-file")
	}
	dir, err := resolveKeyDir(*slug, *keyDir)
	if err != nil {
		return err
	}
	if dir == "" {
		return fmt.Errorf("inbox ingest needs --key-dir or the secrets.dir setting (athena config set secrets.dir)")
	}
	body, err := os.ReadFile(*bodyFile)
	if err != nil {
		return fmt.Errorf("inbox ingest: read the body file: %w", err)
	}
	signed := strings.TrimSpace(*signature)
	if *signatureFile != "" {
		raw, err := os.ReadFile(*signatureFile)
		if err != nil {
			return fmt.Errorf("inbox ingest: read the signature file: %w", err)
		}
		signed = strings.TrimSpace(string(raw))
	}
	inbox := &integrations.Inbox{Secrets: secrets.NewFileProvider(dir), Window: time.Duration(*window) * time.Hour}
	operationID, duplicate, err := inbox.Ingest(ctx, kernel.Users.DB, store.MariaDB{}, integrations.IngestRequest{
		Provider: *provider, EventID: *eventID, KeyName: *key, Body: body, Signature: signed,
	})
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSON(out, map[string]any{"operation_id": operationID, "duplicate": duplicate})
	}
	if duplicate {
		fmt.Fprintf(out, "already recorded; operation %s\n", operationID)
		return nil
	}
	fmt.Fprintf(out, "recorded; operation %s\n", operationID)
	return nil
}
