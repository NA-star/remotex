package orgs

import "testing"

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"Acme Corp":     "acme-corp",
		"  Foo & Bar  ": "foo-bar",
		"!!!":           "org",
		"":              "org",
		"Very Very Long Name That Exceeds The Limit Of Forty Characters": "very-very-long-name-that-exceeds-the-lim",
	}
	for in, want := range cases {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}
