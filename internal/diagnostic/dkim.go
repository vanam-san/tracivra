package diagnostic

import (
	"context"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

// DNS cannot list selectors, so these are the names that common mail services use.
var commonSelectors = []string{
	"default", "dkim", "mail", "google", "selector1", "selector2", "k1", "k2", "k3",
	"s1", "s2", "mandrill", "protonmail", "fm1", "zoho",
}

const maxSelectors = 10

// ParseSelectors normalizes the DKIM selectors a user entered. It sends nothing.
func ParseSelectors(input []string) ([]string, error) {
	var selectors []string
	for _, value := range input {
		selector := strings.ToLower(strings.TrimSpace(value))
		if selector == "" || slices.Contains(selectors, selector) {
			continue
		}
		for _, label := range strings.Split(selector, ".") {
			if label == "" || len(label) > 63 || strings.ContainsFunc(label, func(r rune) bool {
				return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '_'
			}) {
				return nil, fmt.Errorf("%q is not a valid DKIM selector", value)
			}
		}
		if len(selector) > 100 {
			return nil, fmt.Errorf("DKIM selector is too long")
		}
		selectors = append(selectors, selector)
	}
	if len(selectors) > maxSelectors {
		return nil, fmt.Errorf("enter at most %d DKIM selectors", maxSelectors)
	}
	return selectors, nil
}

// dkimChecks tries the entered selectors and the common ones. Only an entered
// selector that is missing is a finding, because guesses are expected to miss.
func dkimChecks(ctx context.Context, resolver mailResolver, zone string, entered []string) []HealthCheck {
	add := checksIn(groupMail)
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	selectors := slices.Clone(entered)
	for _, selector := range commonSelectors {
		if !slices.Contains(selectors, selector) {
			selectors = append(selectors, selector)
		}
	}
	type answer struct {
		records []string
		err     error
	}
	answers := make([]answer, len(selectors))
	limit := make(chan struct{}, 4)
	var workers sync.WaitGroup
	for i, selector := range selectors {
		workers.Go(func() {
			limit <- struct{}{}
			defer func() { <-limit }()
			answers[i].records, answers[i].err = dkimRecords(ctx, resolver, selector+"._domainkey."+zone)
		})
	}
	workers.Wait()

	var working, revoked []string
	var problems []HealthCheck
	failed := 0
	for i, selector := range selectors {
		asked := i < len(entered)
		name, host := "DKIM "+selector, selector+"._domainkey."+zone
		records := answers[i].records
		switch {
		case answers[i].err != nil:
			failed++
			if asked {
				problems = append(problems, add(name, CheckUnavailable, "The system resolver could not read "+host))
			}
		case len(records) == 0:
			if asked {
				problems = append(problems, add(name, CheckReview, "No DKIM record at "+host,
					"Check the selector's spelling, or publish the record your mail provider gives you at this name."))
			}
		case len(records) > 1:
			problems = append(problems, add(name, CheckFail, "More than one DKIM record at "+host,
				"Keep only the record that matches your mail provider's current key."))
		default:
			status, detail, fix := dkimKey(records[0])
			switch {
			case status == CheckPass:
				working = append(working, fmt.Sprintf("%s (%s)", selector, detail))
			case status == CheckInfo && !asked:
				revoked = append(revoked, selector)
			case status == CheckInfo:
				problems = append(problems, add(name, CheckReview, detail, fix))
			default:
				problems = append(problems, add(name, status, detail, fix))
			}
		}
	}

	var checks []HealthCheck
	switch {
	case len(working) > 0:
		checks = append(checks, add("DKIM", CheckPass, "Usable keys: "+strings.Join(working, ", ")))
	case len(problems) > 0:
	case failed > 0:
		checks = append(checks, add("DKIM", CheckUnavailable, fmt.Sprintf("%d of %d selector lookups failed", failed, len(selectors))))
	case len(revoked) == 0:
		checks = append(checks, add("DKIM", CheckInfo, fmt.Sprintf(
			"No key found at %d common selectors. DNS cannot list selectors, so enter yours to check it.", len(selectors))))
	}
	checks = append(checks, problems...)
	if len(revoked) > 0 {
		checks = append(checks, add("DKIM revoked", CheckInfo, "Keys deliberately withdrawn: "+strings.Join(revoked, ", ")))
	}
	return checks
}

func dkimRecords(ctx context.Context, resolver mailResolver, name string) ([]string, error) {
	values, err := resolver.LookupTXT(ctx, name)
	if err != nil && !notFound(err) {
		return nil, err
	}
	var records []string
	for _, value := range values {
		_, hasKey := rawTag(value, "p")
		if version, hasVersion := rawTag(value, "v"); hasKey || hasVersion && strings.HasPrefix(strings.ToUpper(version), "DKIM") {
			records = append(records, value)
		}
	}
	return records, nil
}

// dkimKey judges one record. CheckInfo means the key was revoked on purpose.
func dkimKey(record string) (status, detail, fix string) {
	const replace = "Copy the DKIM record from your mail provider again, and publish it unchanged."
	if version, ok := rawTag(record, "v"); ok && version != "DKIM1" {
		return CheckFail, "The record's version is not DKIM1", replace
	}
	encoded, ok := rawTag(record, "p")
	if !ok {
		return CheckFail, "The record has no public key", replace
	}
	if encoded == "" {
		return CheckInfo, "This key has been revoked", "If you still send mail with this selector, publish a new key. Otherwise no change is needed."
	}
	key, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(encoded), ""))
	if err != nil {
		return CheckFail, "The public key is not valid base64", replace
	}
	kind := tagValue(record, "k")
	switch kind {
	case "ed25519":
		if len(key) != ed25519.PublicKeySize {
			return CheckFail, "The Ed25519 public key has the wrong length", replace
		}
		return CheckPass, "Ed25519", ""
	case "", "rsa":
		public := parseRSA(key)
		if public == nil {
			return CheckFail, "The RSA public key cannot be read", replace
		}
		bits := public.N.BitLen()
		const rotate = "Create a 2048-bit key at your mail provider, publish it under a new selector, then retire this one."
		if bits < 1024 {
			return CheckFail, fmt.Sprintf("The RSA key has %d bits, and receivers ignore keys under 1024", bits), rotate
		}
		if bits < 2048 {
			return CheckReview, fmt.Sprintf("The RSA key has %d bits, and 2048 is recommended", bits), rotate
		}
		return CheckPass, fmt.Sprintf("%d-bit RSA", bits), ""
	}
	return CheckReview, fmt.Sprintf("The key type %q is not recognised", kind), replace
}

// parseRSA accepts both encodings that DKIM signers publish.
func parseRSA(key []byte) *rsa.PublicKey {
	if parsed, err := x509.ParsePKIXPublicKey(key); err == nil {
		public, _ := parsed.(*rsa.PublicKey)
		return public
	}
	public, err := x509.ParsePKCS1PublicKey(key)
	if err != nil {
		return nil
	}
	return public
}
