package main

import (
	"strings"
	"testing"
)

func TestUsageBannerShowsProductAndVersion(t *testing.T) {
	banner := usageBanner()
	if !strings.Contains(banner, "Athena ERP "+version) {
		t.Fatalf("banner %q names neither the product nor %s", banner, version)
	}
}

func TestVersionBannerIsTheBareVersion(t *testing.T) {
	if got := versionBanner(); got != version {
		t.Fatalf("version banner = %q, want %q", got, version)
	}
}
