package brand

import (
	"regexp"
	"testing"
)

func TestBrand(t *testing.T) {
	// ID ends up in service, pipe, registry and file names.
	if !regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{1,31}$`).MatchString(ID) {
		t.Fatalf("ID %q must be letters and digits only", ID)
	}
	if !regexp.MustCompile(`^[\w.-]+/[\w.-]+$`).MatchString(Repo) {
		t.Fatalf("REPO %q must be owner/name", Repo)
	}
	if Name == "" || Publisher == "" {
		t.Fatal("NAME and PUBLISHER must be set")
	}
}
