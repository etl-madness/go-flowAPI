package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnmarshalOptionsXMLSecurity(t *testing.T) {
	t.Run("accepts valid options XML", func(t *testing.T) {
		var opts CliOptionsXML
		raw := []byte(`<options><file>sample.xml</file><format>json</format></options>`)
		if err := unmarshalOptionsXML(raw, &opts); err != nil {
			t.Fatalf("expected valid options XML to succeed, got error: %v", err)
		}
		if opts.File == nil || *opts.File != "sample.xml" || opts.Format == nil || *opts.Format != "json" {
			t.Fatalf("unexpected decoded options: %+v", opts)
		}
	})

	t.Run("rejects DOCTYPE declaration", func(t *testing.T) {
		var opts CliOptionsXML
		raw := []byte(`<!DOCTYPE foo [<!ENTITY xxe SYSTEM "file:///etc/passwd">]><options><file>&xxe;</file></options>`)
		if err := unmarshalOptionsXML(raw, &opts); err == nil {
			t.Fatalf("expected DOCTYPE/ENTITY payload to be rejected")
		}
	})

	t.Run("rejects lowercase entity declaration", func(t *testing.T) {
		var opts CliOptionsXML
		raw := []byte(`<!entity test "value"><options><file>a.xml</file></options>`)
		if err := unmarshalOptionsXML(raw, &opts); err == nil {
			t.Fatalf("expected lowercase ENTITY payload to be rejected")
		}
	})

	t.Run("rejects oversized payload", func(t *testing.T) {
		var opts CliOptionsXML
		oversized := []byte("<options><file>" + strings.Repeat("a", maxOptionsXMLBytes) + "</file></options>")
		if err := unmarshalOptionsXML(oversized, &opts); err == nil {
			t.Fatalf("expected oversized options XML to be rejected")
		}
	})
}

func TestSanitizeSQLIdentifier(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"dbo.flow_api_users", "dbo.flow_api_users"},
		{"  flow_template_content  ", "flow_template_content"},
		{"dbo.users; DROP TABLE users--", "dbo.usersDROPTABLEusers"},
		{"schema_1.tbl_2' OR '1'='1", "schema_1.tbl_2OR11"},
	}
	for _, tc := range cases {
		if got := sanitizeSQLIdentifier(tc.in); got != tc.want {
			t.Errorf("sanitizeSQLIdentifier(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSanitizeLogString(t *testing.T) {
	in := ":8080\r\nFAKE LOG ENTRY\x00\x7f"
	want := ":8080FAKE LOG ENTRY"
	if got := sanitizeLogString(in); got != want {
		t.Fatalf("sanitizeLogString(%q) = %q, want %q", in, got, want)
	}
}

func TestJobWorkspaceOSRootConfinement(t *testing.T) {
	dataDir := t.TempDir()
	ws, err := NewJobWorkspace(dataDir, "tester", "run-root-test")
	if err != nil {
		t.Fatalf("NewJobWorkspace failed: %v", err)
	}
	defer ws.Cleanup()

	if err := ws.WriteFile("sub/input.txt", []byte("hello"), 0600); err != nil {
		t.Fatalf("WriteFile inside workspace failed: %v", err)
	}
	got, err := ws.ReadFile("sub/input.txt")
	if err != nil || string(got) != "hello" {
		t.Fatalf("ReadFile inside workspace = (%q, %v), want (%q, nil)", string(got), err, "hello")
	}

	if _, err := ws.ReadFile("../escape.txt"); err == nil {
		t.Fatalf("expected traversal read to fail")
	}

	outsideFile := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("top-secret"), 0600); err != nil {
		t.Fatalf("failed creating outside file: %v", err)
	}
	linkPath := filepath.Join(ws.Dir, "escape_link.txt")
	if err := os.Symlink(outsideFile, linkPath); err != nil {
		t.Skipf("skipping symlink escape test (os.Symlink unavailable without privilege): %v", err)
	}
	if _, err := ws.ReadFile("escape_link.txt"); err == nil {
		t.Fatalf("expected os.Root to reject reading symlink pointing outside workspace")
	}
}
