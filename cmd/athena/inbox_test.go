package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"athena-erp/internal/testdb"
)

func TestInboxIngestAndList(t *testing.T) {
	_, cfg := testdb.NewWithConfig(t)
	t.Setenv("ATHENA_DATABASE_URL", cfg.FormatDSN())
	t.Chdir(t.TempDir())
	run := func(command func([]string, io.Writer) error, args ...string) (string, error) {
		var out bytes.Buffer
		err := command(args, &out)
		return out.String(), err
	}
	if _, err := run(migrateCommand, "up"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(secretsCommand, "save", "--key", "payhook", "--ref", "payhook"); err != nil {
		t.Fatal(err)
	}
	keyDir := t.TempDir()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	keyFile := filepath.Join(t.TempDir(), "key.bin")
	if err := os.WriteFile(keyFile, key, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := run(secretsCommand, "rotate", "--key", "payhook", "--from", keyFile, "--key-dir", keyDir); err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"merchant":"m1","identity":"cust-9","amount":"100.00"}`)
	bodyFile := filepath.Join(t.TempDir(), "body.json")
	if err := os.WriteFile(bodyFile, body, 0o600); err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(body)
	signature := hex.EncodeToString(mac.Sum(nil))
	ingest := func(sig string) (string, error) {
		return run(inboxCommand, "ingest", "--provider", "acme-pay", "--event-id", "evt-1", "--key", "payhook",
			"--body-file", bodyFile, "--signature", sig, "--key-dir", keyDir)
	}
	out, err := ingest(signature)
	if err != nil || !strings.HasPrefix(out, "recorded; operation inbox-") {
		t.Fatalf("ingest = %q, %v", out, err)
	}
	again, err := ingest("sha256=" + signature)
	if err != nil || !strings.HasPrefix(again, "already recorded; operation inbox-") {
		t.Fatalf("redelivery = %q, %v", again, err)
	}
	if _, err := run(inboxCommand, "ingest", "--provider", "acme-pay", "--event-id", "evt-2", "--key", "payhook",
		"--body-file", bodyFile, "--signature", strings.Repeat("0", 64), "--key-dir", keyDir); err == nil {
		t.Fatal("a bad signature was accepted")
	}
	listed, err := run(inboxCommand, "list")
	if err != nil || strings.Count(listed, "\n") != 1 || !strings.Contains(listed, "evt-1") || strings.Contains(listed, "evt-2") {
		t.Fatalf("list = %q, %v", listed, err)
	}
	if strings.Contains(listed, "cust-9") {
		t.Fatal("the list printed the raw body")
	}
}
