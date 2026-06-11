package components

import "testing"

func TestResolveCanonical(t *testing.T) {
	c, err := Resolve("Fleet")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.Name != "fleet" {
		t.Fatalf("expected canonical name fleet, got %q", c.Name)
	}
	if c.Repository != "rancher/fleet" {
		t.Fatalf("expected repository rancher/fleet, got %q", c.Repository)
	}
}

func TestResolveUnsupported(t *testing.T) {
	if _, err := Resolve("does-not-exist"); err == nil {
		t.Fatal("expected error for unsupported component")
	}
}

func TestRancherIsExperimental(t *testing.T) {
	c, err := Resolve("rancher")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !c.Experimental {
		t.Fatal("expected rancher component to be experimental")
	}
}

func TestSupportedSorted(t *testing.T) {
	got := Supported()
	if len(got) == 0 {
		t.Fatal("expected at least one supported component")
	}
	for i := 1; i < len(got); i++ {
		if got[i-1] > got[i] {
			t.Fatalf("Supported() not sorted: %v", got)
		}
	}
}

func TestSameComponent(t *testing.T) {
	if !SameComponent("Fleet", "fleet") {
		t.Fatal("expected Fleet and fleet to match")
	}
	if SameComponent("fleet", "rancher") {
		t.Fatal("did not expect fleet and rancher to match")
	}
}
