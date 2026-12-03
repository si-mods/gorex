package rex

import "testing"

func TestParseSSHTCP(t *testing.T) {
	ok, yes := parseSSHTCP([]byte(`{"port":7465,"token":"abc"}`))
	if !yes || ok.Port != 7465 || ok.Token != "abc" {
		t.Errorf("valid file: %+v, %v", ok, yes)
	}
	for _, bad := range []string{
		``, `{}`, `{"port":0,"token":"a"}`, `{"port":70000,"token":"a"}`,
		`{"port":7465}`, `{"port":7465,"token":""}`, `not json at all`,
	} {
		if _, yes := parseSSHTCP([]byte(bad)); yes {
			t.Errorf("%q parsed", bad)
		}
	}
}
