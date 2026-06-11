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

func TestRancherAgentIsExperimental(t *testing.T) {
	c, err := Resolve("rancher-agent")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !c.Experimental {
		t.Fatal("expected rancher-agent component to be experimental")
	}
}

func TestOperatorsArePreWired(t *testing.T) {
	for _, name := range []string{
		"backup-restore-operator", "rancher-webhook", "cis-operator",
		"aks-operator", "eks-operator", "gke-operator",
		"system-upgrade-controller", "neuvector-controller",
	} {
		c, err := Resolve(name)
		if err != nil {
			t.Fatalf("expected %q to be supported: %v", name, err)
		}
		if c.Repository == "" || c.Workload.Namespace == "" || c.Workload.Name == "" {
			t.Errorf("component %q is missing repository/workload coordinates", name)
		}
		if c.Experimental {
			t.Errorf("operator %q should not be experimental", name)
		}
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
