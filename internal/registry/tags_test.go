package registry

import (
	"os"
	"testing"
)

func TestParseTagKinds(t *testing.T) {
	cases := []struct {
		tag  string
		ok   bool
		base string
		kind TagKind
	}{
		{"v0.13.4", true, "v0.13.4", KindRelease},
		{"v2.9.7", true, "v2.9.7", KindRelease},
		{"v0.13.4-hotfix-05d1.7", true, "v0.13.4", KindHotfix},
		{"v0.3.10-security1", true, "v0.3.10", KindSecurity},
		{"v0.13.0-rc.4", true, "v0.13.0", KindPreRelease},
		{"v0.13.0-alpha.6", true, "v0.13.0", KindPreRelease},
		{"v0.13.4-linux-amd64", true, "v0.13.4", KindArchVariant},
		{"v2.9.4-hotfix-b465.1-linux-arm64", true, "v2.9.4", KindArchVariant},
		{"latest", false, "", KindUnknown},
		{"sha256-abc.sig", false, "", KindUnknown},
		{"not-a-version", false, "", KindUnknown},
	}
	for _, tc := range cases {
		got, ok := ParseTag(tc.tag)
		if ok != tc.ok {
			t.Fatalf("ParseTag(%q) ok=%v want %v", tc.tag, ok, tc.ok)
		}
		if !ok {
			continue
		}
		if got.Base != tc.base {
			t.Errorf("ParseTag(%q) base=%q want %q", tc.tag, got.Base, tc.base)
		}
		if got.Kind != tc.kind {
			t.Errorf("ParseTag(%q) kind=%v want %v", tc.tag, got.Kind, tc.kind)
		}
	}
}

func TestIsPatchCandidate(t *testing.T) {
	candidate := []string{"v0.13.4", "v0.13.4-hotfix-05d1.7", "v0.3.10-security1"}
	notCandidate := []string{"v0.13.0-rc.4", "v0.13.4-linux-amd64"}
	for _, tag := range candidate {
		p, _ := ParseTag(tag)
		if !p.IsPatchCandidate() {
			t.Errorf("expected %q to be a patch candidate", tag)
		}
	}
	for _, tag := range notCandidate {
		p, _ := ParseTag(tag)
		if p.IsPatchCandidate() {
			t.Errorf("did not expect %q to be a patch candidate", tag)
		}
	}
}

func TestSameBase(t *testing.T) {
	a, _ := ParseTag("v0.13.4")
	b, _ := ParseTag("v0.13.4-hotfix-05d1.7")
	c, _ := ParseTag("v0.13.6")
	if !SameBase(a, b) {
		t.Error("expected v0.13.4 and its hotfix to share a base")
	}
	if SameBase(a, c) {
		t.Error("did not expect v0.13.4 and v0.13.6 to share a base")
	}
}

func TestSameMinor(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"v0.13.4", "v0.13.4-hotfix-05d1.7", true}, // rebuild of same patch
		{"v0.13.4", "v0.13.6", true},               // patch bump within minor
		{"v2.9.7", "v2.9.10-security1", true},      // patch bump + security
		{"v0.13.4", "v0.14.0", false},              // minor bump -> upgrade
		{"v2.9.7", "v2.10.1", false},               // minor bump -> upgrade
		{"v1.0.0", "v2.0.0", false},                // major bump -> upgrade
	}
	for _, tc := range cases {
		a, _ := ParseTag(tc.a)
		b, _ := ParseTag(tc.b)
		if got := SameMinor(a, b); got != tc.want {
			t.Errorf("SameMinor(%q, %q) = %v want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestSameMinorVsSameBase(t *testing.T) {
	// A patch bump shares a minor line but NOT a base.
	a, _ := ParseTag("v0.13.4")
	b, _ := ParseTag("v0.13.6")
	if SameBase(a, b) {
		t.Error("v0.13.4 and v0.13.6 must not share a base")
	}
	if !SameMinor(a, b) {
		t.Error("v0.13.4 and v0.13.6 must share a minor line")
	}
}

func TestResolveRegistryRefusesDockerHub(t *testing.T) {
	for _, host := range []string{"docker.io", "registry-1.docker.io", "https://index.docker.io"} {
		t.Setenv(RegistryEnv, host)
		if _, err := resolveRegistryBaseURL(); err == nil {
			t.Errorf("expected refusal for docker hub host %q", host)
		}
	}
}

func TestResolveRegistryDefault(t *testing.T) {
	os.Unsetenv(RegistryEnv)
	got, err := resolveRegistryBaseURL()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "https://"+DefaultRegistryHost {
		t.Fatalf("default base url = %q", got)
	}
}

func TestNextPagePath(t *testing.T) {
	link := `</v2/rancher/fleet/tags/list?n=200&last=v0.9.9>; rel="next"`
	got, err := nextPagePath(link)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "/v2/rancher/fleet/tags/list?n=200&last=v0.9.9"
	if got != want {
		t.Fatalf("nextPagePath = %q want %q", got, want)
	}
	if empty, _ := nextPagePath(""); empty != "" {
		t.Fatalf("expected empty next path, got %q", empty)
	}
}
