package auth

import (
	"path/filepath"
	"testing"
)

func TestExtractFromCurl(t *testing.T) {
	curl := `curl 'https://myteam.slack.com/api/client.counts' \
  -H 'authorization: Bearer xoxc-1234567890-abcdef123456' \
  -b 'b=.abc; d=xoxd-abc%2Fdef%2B123%3D; lc=123'`

	tok, cookie, err := ExtractFromCurl(curl)
	if err != nil {
		t.Fatalf("ExtractFromCurl failed: %v", err)
	}
	if tok != "xoxc-1234567890-abcdef123456" {
		t.Fatalf("unexpected token: %q", tok)
	}
	if cookie != "xoxd-abc/def+123=" {
		t.Fatalf("unexpected cookie: %q", cookie)
	}
}

func TestNormalizeCookie(t *testing.T) {
	got, err := NormalizeCookie("foo=1; d=xoxd-hello123; bar=2")
	if err != nil {
		t.Fatalf("NormalizeCookie failed: %v", err)
	}
	if got != "xoxd-hello123" {
		t.Fatalf("got %q, want xoxd-hello123", got)
	}
}

func TestFileStoreCRUD(t *testing.T) {
	p := filepath.Join(t.TempDir(), "credentials.json")
	s := NewFileStore(p)

	creds := WorkspaceCredentials{
		TeamID:   "T123",
		TeamName: "Acme",
		UserID:   "U456",
		Token:    "xoxc-test-token",
		Cookie:   "xoxd-test-cookie",
	}
	if err := s.Save(creds); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := s.Get("T123")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Token != creds.Token || got.Cookie != creds.Cookie {
		t.Fatalf("mismatch: %+v", got)
	}
	list, err := s.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("List: %v len=%d", err, len(list))
	}
	if err := s.Delete("T123"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	list, err = s.List()
	if err != nil || len(list) != 0 {
		t.Fatalf("List after delete: %v len=%d", err, len(list))
	}
}
