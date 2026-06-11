package cmd

import (
	"testing"
	"time"
)

func mustDate(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		t.Fatalf("bad date %q: %v", s, err)
	}
	return d
}

func TestPatchWindowIncludes(t *testing.T) {
	w := newPatchWindow(mustDate(t, "2026-01-01"))

	cases := []struct {
		built string
		ok    bool
	}{
		{"2026-01-01", true},  // same day
		{"2026-01-20", true},  // inside
		{"2026-02-15", true},  // exactly day 45
		{"2026-02-16", false}, // day 46, outside
		{"2026-04-01", false}, // well outside
	}
	for _, tc := range cases {
		got := w.includes(mustDate(t, tc.built))
		if got != tc.ok {
			t.Errorf("includes(%s) = %v, want %v (deadline %s)", tc.built, got, tc.ok, w.Deadline.Format("2006-01-02"))
		}
	}
}

func TestValidateTarget(t *testing.T) {
	w := newPatchWindow(mustDate(t, "2026-01-01"))

	if err := w.validateTarget("v0.13.4-hotfix-aaaa.1", mustDate(t, "2026-01-30")); err != nil {
		t.Fatalf("expected in-window target to validate, got %v", err)
	}
	if err := w.validateTarget("v0.13.4-hotfix-aaaa.9", mustDate(t, "2026-03-01")); err == nil {
		t.Fatal("expected out-of-window target to be refused")
	}
}

func TestPatchWindowDeadline(t *testing.T) {
	w := newPatchWindow(mustDate(t, "2026-01-01"))
	want := mustDate(t, "2026-02-15")
	if !w.Deadline.Equal(want) {
		t.Fatalf("deadline = %s, want %s", w.Deadline.Format("2006-01-02"), want.Format("2006-01-02"))
	}
}
