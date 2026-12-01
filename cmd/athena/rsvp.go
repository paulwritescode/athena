package main

import (
	"flag"
	"fmt"
	"io"
	"time"

	"athena-erp/internal/secrets"
)

const rsvpUsage = `usage: athena rsvp link <invitation-id> [--expires YYYY-MM-DD] [--key-dir dir] [--workspace slug] [--json]
  link <invitation-id>          print the signed public RSVP path for one invitation,
                                for example /rsvp/v1.<id>.<expiry>.<mac>. It is signed
                                with the rsvp_links secrets key (register it with
                                athena secrets save and athena secrets rotate first)
                                and expires at the end of the event's start day, or
                                on --expires if earlier. The key directory defaults
                                to the secrets.dir setting; the server reads the
                                same directory to verify links
Examples:
  athena rsvp link 01a2... --workspace circle_space
  athena rsvp link 01a2... --expires 2026-12-10 --workspace circle_space`

func rsvpCommand(args []string, out io.Writer) error {
	if isHelp(args) {
		fmt.Fprintln(out, rsvpUsage)
		return nil
	}
	if args[0] != "link" {
		return fmt.Errorf("unknown rsvp command %q; use link", args[0])
	}
	positional, rest, err := leadingArgs(args[1:], 1)
	if err != nil {
		return fmt.Errorf("rsvp link: %w", err)
	}
	flags := flag.NewFlagSet("rsvp link", flag.ContinueOnError)
	slug := flags.String("workspace", "", "workspace slug, when running from the home directory")
	asJSON := flags.Bool("json", false, "print JSON")
	expiresFlag := flags.String("expires", "", "last day the link works, YYYY-MM-DD (default: the event's start day)")
	keyDir := flags.String("key-dir", "", "key directory (defaults to the secrets.dir setting)")
	if ok, err := parse(flags, rest); !ok {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	dir, err := resolveKeyDir(*slug, *keyDir)
	if err != nil {
		return err
	}
	if dir == "" {
		return fmt.Errorf("rsvp link needs --key-dir or the secrets.dir setting (athena config set secrets.dir)")
	}
	var expires time.Time
	if *expiresFlag != "" {
		day, err := time.Parse(time.DateOnly, *expiresFlag)
		if err != nil {
			return fmt.Errorf("--expires must be YYYY-MM-DD")
		}
		expires = day.Add(24*time.Hour - time.Second)
	}
	kernel, ctx, release, err := openKernel(*slug)
	if err != nil {
		return err
	}
	defer release()
	path, until, err := kernel.RSVPLink(ctx, secrets.NewFileProvider(dir), positional[0], expires)
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSON(out, map[string]any{"path": path, "expires_at": until.Format(time.RFC3339)})
	}
	fmt.Fprintf(out, "%s\nexpires %s\n", path, until.Format(time.RFC3339))
	return nil
}
