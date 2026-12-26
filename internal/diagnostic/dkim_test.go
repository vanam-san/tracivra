package diagnostic

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"math/big"
	"net"
	"slices"
	"strings"
	"testing"
)

// rsaRecord holds a public key of the given size. Nothing is ever signed with it.
func rsaRecord(bits uint) string {
	modulus := new(big.Int).Lsh(big.NewInt(1), bits-1)
	key := x509.MarshalPKCS1PublicKey(&rsa.PublicKey{N: modulus.Add(modulus, big.NewInt(1)), E: 65537})
	return "v=DKIM1; k=rsa; p=" + base64.StdEncoding.EncodeToString(key)
}

func TestDKIMKey(t *testing.T) {
	ed := base64.StdEncoding.EncodeToString(make([]byte, 32))
	for record, want := range map[string]string{
		rsaRecord(2048): CheckPass,
		strings.TrimPrefix(rsaRecord(2048), "v=DKIM1; k=rsa; "): CheckPass,
		rsaRecord(1024):               CheckReview,
		rsaRecord(512):                CheckFail,
		"v=DKIM1; k=ed25519; p=" + ed: CheckPass,
		"v=DKIM1; k=ed25519; p=AAAA":  CheckFail,
		"v=DKIM1; k=new; p=AAAA":      CheckReview,
		"v=DKIM1; p=":                 CheckInfo,
		"v=DKIM1; k=rsa":              CheckFail,
		"v=DKIM1; p=not base64!":      CheckFail,
		"v=DKIM1; p=AAAA":             CheckFail,
		"v=DKIM2; p=AAAA":             CheckFail,
	} {
		if status, detail, _ := dkimKey(record); status != want {
			t.Errorf("%.40s = %s (%s), want %s", record, status, detail, want)
		}
	}
}

func TestDKIMChecks(t *testing.T) {
	const suffix = "._domainkey.example.test"
	tests := []struct {
		name    string
		entered []string
		txt     map[string][]string
		want    map[string]string
	}{
		{"nothing found is not a problem", nil, nil, map[string]string{"DKIM": CheckInfo}},
		{"entered selector is missing", []string{"mine"}, nil, map[string]string{"DKIM mine": CheckReview}},
		{"common and entered keys", []string{"mine"}, map[string][]string{
			"google" + suffix: {rsaRecord(2048)}, "mine" + suffix: {rsaRecord(2048)}, "k1" + suffix: {rsaRecord(1024)},
		}, map[string]string{"DKIM": CheckPass, "DKIM k1": CheckReview}},
		{"revoked common key", nil, map[string][]string{"s1" + suffix: {"v=DKIM1; p="}}, map[string]string{"DKIM revoked": CheckInfo}},
		{"revoked entered key", []string{"s1"}, map[string][]string{"s1" + suffix: {"v=DKIM1; p="}}, map[string]string{"DKIM s1": CheckReview}},
		{"two records", nil, map[string][]string{"s1" + suffix: {rsaRecord(2048), rsaRecord(2048)}}, map[string]string{"DKIM s1": CheckFail}},
		{"unrelated wildcard TXT", nil, map[string][]string{"s1" + suffix: {"v=spf1 -all"}}, map[string]string{"DKIM": CheckInfo}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			checks := dkimChecks(t.Context(), fakeMail{txt: test.txt}, "example.test", test.entered)
			got := statuses(checks)
			if len(checks) != len(test.want) {
				t.Fatalf("%+v", checks)
			}
			for name, status := range test.want {
				if got[name] != status {
					t.Errorf("%s = %q, want %s", name, got[name], status)
				}
			}
			requireFixes(t, checks)
		})
	}
}

type brokenTXT struct{ fakeMail }

func (brokenTXT) LookupTXT(context.Context, string) ([]string, error) {
	return nil, &net.DNSError{IsTimeout: true}
}

func TestDKIMLookupFailureIsNotAProblem(t *testing.T) {
	checks := dkimChecks(t.Context(), brokenTXT{}, "example.test", []string{"mine"})
	if len(checks) != 1 || checks[0].Status != CheckUnavailable || checks[0].Name != "DKIM mine" {
		t.Fatalf("%+v", checks)
	}
	checks = dkimChecks(t.Context(), brokenTXT{}, "example.test", nil)
	if len(checks) != 1 || checks[0].Status != CheckUnavailable {
		t.Fatalf("%+v", checks)
	}
}

func TestParseSelectors(t *testing.T) {
	got, err := ParseSelectors([]string{" S1 ", "s1", "", "mail_2026.eu"})
	if err != nil || !slices.Equal(got, []string{"s1", "mail_2026.eu"}) {
		t.Fatal(got, err)
	}
	for _, invalid := range [][]string{{"a b"}, {"a..b"}, {"é"}, {strings.Repeat("a", 64)}, strings.Split("a,b,c,d,e,f,g,h,i,j,k", ",")} {
		if _, err := ParseSelectors(invalid); err == nil {
			t.Errorf("accepted %q", invalid)
		}
	}
}

func TestSPFPolicy(t *testing.T) {
	for policy, want := range map[string]string{
		"v=spf1 mx -all":                   CheckPass,
		"v=spf1 ip4:192.0.2.0/24 ?all":     CheckPass,
		"v=spf1 redirect=spf.test":         CheckPass,
		"v=spf1 mx":                        CheckReview,
		"v=spf1 include:missing.test -all": CheckReview,
		"v=spf1 +all":                      CheckFail,
		"v=spf1 mx ALL":                    CheckFail,
	} {
		mail := fakeMail{txt: map[string][]string{"example.test": {policy}, "spf.test": {"v=spf1 -all"}}}
		checks := mailChecks(t.Context(), mail, "example.test")
		if got := statuses(checks)["SPF"]; got != want {
			t.Errorf("%s = %s, want %s", policy, got, want)
		}
		requireFixes(t, checks)
	}
}
