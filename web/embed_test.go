//go:build embedweb

package web

import (
	"io/fs"
	"strings"
	"testing"
)

func TestEmbeddedDistContainsIndexHTML(t *testing.T) {
	if !Embedded() {
		t.Fatal("expected Embedded() == true with embedweb tag")
	}
	sub, err := DistFS()
	if err != nil {
		t.Fatalf("DistFS() error: %v", err)
	}
	data, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		t.Fatalf("read embedded index.html: %v", err)
	}
	if !strings.Contains(string(data), "waygate") {
		t.Fatalf("embedded index.html does not reference waygate")
	}
}
