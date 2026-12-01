package gwaccount

import (
	"strings"
	"testing"

	"github.com/erayadigitalsolusindo/erapay/services/api/internal/gateway"
)

func TestGatewaysForWorlds(t *testing.T) {
	s := NewService(nil, nil, "production")
	if _, ok := s.gatewaysFor("sandbox"); ok {
		t.Fatal("sandbox served before SetSandbox")
	}
	if _, ok := s.gatewaysFor("production"); !ok {
		t.Fatal("own environment must be served")
	}
	dev := NewService(nil, nil, "sandbox")
	dev.SetSandbox(nil)
	if _, ok := dev.gatewaysFor("production"); ok {
		t.Fatal("non-production server must not serve production")
	}
}

type codesOnly []string

func (c codesOnly) Get(code string) (gateway.Adapter, bool) {
	for _, x := range c {
		if x == code {
			return nil, true
		}
	}
	return nil, false
}
func (c codesOnly) Codes() []string { return c }

func TestCodesIncludeSandboxOnly(t *testing.T) {
	s := NewService(nil, codesOnly{"doku", "qrisgate"}, "production")
	s.SetSandbox(codesOnly{"dana", "doku"})
	if got := strings.Join(s.codes(), ","); got != "dana,doku,qrisgate" {
		t.Fatalf("codes = %s", got)
	}
	if _, ok := s.adapter("dana", "sandbox"); !ok {
		t.Fatal("sandbox-only gateway must resolve for a sandbox account")
	}
	if _, ok := s.adapter("dana", "production"); ok {
		t.Fatal("sandbox-only gateway must not resolve for a production account")
	}
	dev := NewService(nil, codesOnly{"doku"}, "sandbox")
	dev.SetSandbox(codesOnly{"dana"})
	if got := strings.Join(dev.codes(), ","); got != "doku" {
		t.Fatalf("non-production codes = %s", got)
	}
}
