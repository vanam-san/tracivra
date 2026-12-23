package target

import "testing"

func TestParse(t *testing.T) {
	tests := map[string]string{
		" https://EXAMPLE.com:443/a ": "example.com",
		"bücher.example.":             "xn--bcher-kva.example",
		"localhost:8080":              "localhost",
		"192.0.2.1":                   "192.0.2.1",
		"https://[2001:db8::1]/":      "2001:db8::1",
		"2001:db8::2":                 "2001:db8::2",
		"example..com":                "",
		"https://user@example.com":    "",
		"999.0.0.1":                   "",
		"example.com:65536":           "",
		"example.com\n":               "",
	}
	for input, want := range tests {
		t.Run(input, func(t *testing.T) {
			got, err := Parse(input)
			if want == "" {
				if err == nil {
					t.Fatal("expected invalid target")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			actual := got.Name
			if got.IP.IsValid() {
				actual = got.IP.String()
			}
			if actual != want {
				t.Errorf("got %q, want %q", actual, want)
			}
		})
	}
}
