//go:build danauat

// Command-line runner for Adapter.RunUAT ("Skenario Functional Test - QRIS MPM", DANA sandbox, core mode). The same
// scenarios run from the platform panel (Gateway → DANA → Uji UAT). It is not part of `go test ./...`.
//
// Credentials: the dana/sandbox row of the LOCAL database, opened with ERAPAY_DATABASE_URL and ERAPAY_ENCRYPTION_KEY
// from the repo .env. Run from services/api:
//
//	go test -tags danauat -run TestUAT -v -count=1 -timeout 30m ./internal/gateway/dana/
//
// DANA_UAT_PAY=1 adds the paid scenarios: the runner prints a QR string, waits up to 10 minutes for a manual payment
// (18.17), then refunds it (18.22, 18.21). Evidence goes to DANA_UAT_OUT (default: a new temp dir) as one .md file.
package dana

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/erayadigitalsolusindo/erapay/services/api/internal/gateway"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/gwcred"
	"github.com/erayadigitalsolusindo/erapay/services/api/internal/secretbox"
)

func TestUAT(t *testing.T) {
	a := uatAdapter(t)
	dir := os.Getenv("DANA_UAT_OUT")
	if dir == "" {
		dir, _ = os.MkdirTemp("", "dana-uat-*")
	}
	out, err := os.Create(filepath.Join(dir, "uat-"+time.Now().Format("20060102-150405")+".md"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { out.Close(); fmt.Println("UAT evidence:", out.Name()) }()
	fmt.Fprintf(out, "# DANA QRIS MPM UAT (sandbox, core) %s\n\n", time.Now().Format(time.RFC3339))
	ctx := context.Background()
	run := func(action, ref string) []gateway.UATStep {
		steps, err := a.RunUAT(ctx, action, ref)
		if err != nil {
			t.Fatal(err)
		}
		return steps
	}
	write := func(steps []gateway.UATStep) {
		for _, s := range steps {
			verdict := "PASS"
			if !s.OK {
				verdict = "FAIL"
			}
			t.Logf("%-5s %-50s want %s got %s  %s", s.No, s.Name, s.Expected, s.Got, verdict)
			fmt.Fprintf(out, "## %s %s\n\nExpected: `%s`, got: `%s` → **%s**\n\nURL: `%s`\n\nRequest:\n```\n%s\n```\nResponse:\n```\n%s\n```\n\n",
				s.No, s.Name, s.Expected, s.Got, verdict, s.URL, s.Request, s.Response)
		}
	}
	write(run("auto", ""))

	if os.Getenv("DANA_UAT_PAY") != "1" {
		t.Log("DANA_UAT_PAY != 1: paid scenarios 18.17, 18.21, 18.22 skipped")
		return
	}
	qr := run("qr", "")[0]
	fmt.Printf("\n=== BAYAR QR INI (partnerReferenceNo %s) ===\n%s\n=== menunggu maks 10 menit ===\n\n", qr.Ref, qr.QR)
	var paid []gateway.UATStep
	for deadline := time.Now().Add(10 * time.Minute); time.Now().Before(deadline); time.Sleep(5 * time.Second) {
		if paid = run("paid", qr.Ref); paid[0].OK {
			break
		}
	}
	write(paid)
	if !paid[0].OK {
		t.Fatal("QR not paid within 10 minutes; refund scenarios skipped")
	}
	write(run("refund", qr.Ref))
}

// uatAdapter builds the core-mode adapter from the local database's DANA sandbox credentials.
func uatAdapter(t *testing.T) *Adapter {
	loadDotEnv(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("ERAPAY_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	key, err := secretbox.ParseKey(os.Getenv("ERAPAY_ENCRYPTION_KEY"))
	if err != nil {
		t.Fatal(err)
	}
	box, err := secretbox.New(key)
	if err != nil {
		t.Fatal(err)
	}
	c, ok, err := gwcred.NewService(pool, box, "sandbox", nil, nil).Load(ctx, Code, "sandbox")
	if err != nil || !ok {
		t.Fatalf("no DANA sandbox credentials in the local database (ok=%v err=%v)", ok, err)
	}
	a, err := New(Config{BaseURL: SandboxURL, MerchantID: c["merchant_id"], ClientID: c["client_id"], StoreID: c["store_id"],
		ChannelID: c["channel_id"], PrivateKeyPEM: c["private_key"], Mode: c["mode"]})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// loadDotEnv reads KEY=VALUE lines of the nearest .env upwards into the process env (existing vars win).
func loadDotEnv(t *testing.T) {
	dir, _ := os.Getwd()
	for ; ; dir = filepath.Dir(dir) {
		f, err := os.Open(filepath.Join(dir, ".env"))
		if err == nil {
			defer f.Close()
			sc := bufio.NewScanner(f)
			sc.Buffer(make([]byte, 1<<20), 1<<20)
			for sc.Scan() {
				k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
				k = strings.TrimSpace(k)
				if ok && !strings.HasPrefix(k, "#") && os.Getenv(k) == "" {
					os.Setenv(k, strings.Trim(strings.TrimSpace(v), `"'`))
				}
			}
			return
		}
		if filepath.Dir(dir) == dir {
			t.Fatal(".env not found")
		}
	}
}
