package gcd_test

import (
	"testing"

	"github.com/tamnd/gcd-cli/gcd"
)

func TestDomainInfo(t *testing.T) {
	info := gcd.Domain{}.Info()
	if info.Scheme != "gcd" {
		t.Errorf("Scheme = %q, want gcd", info.Scheme)
	}
	found := false
	for _, h := range info.Hosts {
		if h == "www.comics.org" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("Hosts %v does not contain www.comics.org", info.Hosts)
	}
	if info.Identity.Binary != "gcd" {
		t.Errorf("Identity.Binary = %q, want gcd", info.Identity.Binary)
	}
	if info.Identity.Short == "" {
		t.Error("Identity.Short is empty")
	}
}

func TestDomainAliases(t *testing.T) {
	info := gcd.Domain{}.Info()
	if len(info.Aliases) == 0 {
		t.Error("expected at least one alias")
	}
}
