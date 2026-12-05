package handler

import "testing"

func TestCSVSafeNeutralisesFormulas(t *testing.T) {
	for _, in := range []string{"=SUM(1)", "+1", "-1", "@cmd"} {
		if got := csvSafe(in); got[0] != '\'' {
			t.Errorf("csvSafe(%q) = %q, want a leading quote", in, got)
		}
	}
	if csvSafe("Alice") != "Alice" || csvSafe("") != "" {
		t.Error("normal text must be left alone")
	}
}

func TestClientIPOnlyTrustsProxyHeadersWhenAsked(t *testing.T) {
	r := newReq("10.0.0.5:1234", "203.0.113.9")
	if got := clientIP(r, false); got != "10.0.0.5" {
		t.Errorf("without trust the connection address is used, got %s", got)
	}
	if got := clientIP(r, true); got != "203.0.113.9" {
		t.Errorf("with trust the proxy header is used, got %s", got)
	}
}
