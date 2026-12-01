package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"text/tabwriter"

	athenav1 "athena-erp/gen/athena/v1"
)

const attachmentsUsage = `usage: athena attachments list|add|get|rm <record-type> <record-id|attachment-id> [--workspace slug] [--json]
  Images (PNG, JPEG, WebP) kept with a Record: content-addressed, each upload an
  immutable version of its file name, metadata stripped. The command line acts as
  the operator, so it applies no Grants.
  list <record-type> <record-id> [--name file]
                               list the latest version of each file; --name lists
                               every version of that file
  add <record-type> <record-id> --file path [--name file-name]
                               attach an image as the next version of the name
                               (default: the file's name)
  get <record-type> <attachment-id> [--out path]
                               write the bytes to --out (default: the file name
                               in the current directory)
  rm <record-type> <attachment-id> --yes
                               remove one version; its bytes go when no other
                               version holds them

Examples:
  athena attachments list item <record-id> --workspace demo
  athena attachments add item <record-id> --file photo.png --workspace demo`

func attachmentsCommand(args []string, out io.Writer) error {
	if isHelp(args) {
		fmt.Fprintln(out, attachmentsUsage)
		return nil
	}
	sub, rest := args[0], args[1:]
	if sub != "list" && sub != "add" && sub != "get" && sub != "rm" {
		return fmt.Errorf("unknown attachments command %q; use list, add, get or rm", sub)
	}
	positional, rest, err := leadingArgs(rest, 2)
	if err != nil {
		return fmt.Errorf("attachments %s: %w", sub, err)
	}
	flags := flag.NewFlagSet("attachments "+sub, flag.ContinueOnError)
	slug := flags.String("workspace", "", "workspace slug, when running from the home directory")
	asJSON := flags.Bool("json", false, "print JSON")
	name := flags.String("name", "", "file name (list, add)")
	file := flags.String("file", "", "local image file (add)")
	outPath := flags.String("out", "", "local path to write (get)")
	yes := flags.Bool("yes", false, "confirm the removal (rm)")
	if ok, err := parse(flags, rest); !ok {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	if sub == "rm" && !*yes {
		return fmt.Errorf("attachments rm removes the attachment; pass --yes to confirm")
	}
	var content []byte
	if sub == "add" {
		if *file == "" {
			return fmt.Errorf("attachments add needs --file")
		}
		if content, err = os.ReadFile(*file); err != nil {
			return err
		}
		if *name == "" {
			*name = filepath.Base(*file)
		}
	}
	kernel, ctx, closeKernel, err := openKernel(*slug)
	if err != nil {
		return err
	}
	defer closeKernel()
	recordType, target := positional[0], positional[1]
	switch sub {
	case "list":
		res, err := kernel.Integrations.ListAttachments(ctx, &athenav1.ListAttachmentsRequest{RecordTypeKey: recordType, RecordId: target, FileName: *name})
		if err != nil {
			return rpcError(err)
		}
		if *asJSON {
			return writeProto(out, res)
		}
		w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		for _, a := range res.GetAttachments() {
			fmt.Fprintf(w, "%s\t%s\tv%d\t%s\t%d\t%s\t%s\n", a.GetId(), a.GetFileName(), a.GetVersion(), a.GetMediaType(), a.GetSizeBytes(), a.GetDigest()[:12], a.GetCreatedAt())
		}
		return w.Flush()
	case "add":
		res, err := kernel.Integrations.UploadAttachment(ctx, &athenav1.UploadAttachmentRequest{RecordTypeKey: recordType, RecordId: target, FileName: *name, Content: content})
		if err != nil {
			return rpcError(err)
		}
		if *asJSON {
			return writeProto(out, res)
		}
		a := res.GetAttachment()
		fmt.Fprintf(out, "attached %s as version %d (%s)\n", a.GetFileName(), a.GetVersion(), a.GetId())
		return nil
	case "get":
		res, err := kernel.Integrations.DownloadAttachment(ctx, &athenav1.DownloadAttachmentRequest{RecordTypeKey: recordType, Id: target})
		if err != nil {
			return rpcError(err)
		}
		dest := *outPath
		if dest == "" {
			dest = res.GetAttachment().GetFileName()
		}
		if err := os.WriteFile(dest, res.GetContent(), 0o600); err != nil {
			return err
		}
		fmt.Fprintf(out, "wrote %d bytes to %s\n", len(res.GetContent()), dest)
		return nil
	}
	if _, err := kernel.Integrations.DeleteAttachment(ctx, &athenav1.DeleteAttachmentRequest{RecordTypeKey: recordType, Id: target}); err != nil {
		return rpcError(err)
	}
	fmt.Fprintln(out, "removed")
	return nil
}
