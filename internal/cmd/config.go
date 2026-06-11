package cmd

import (
	"fmt"
	"os"

	"github.com/cwayne18/rancher-patcher/internal/components"
	"github.com/cwayne18/rancher-patcher/internal/kube"
	"github.com/cwayne18/rancher-patcher/internal/registry"
)

// runConfig prints effective configuration values, mirroring `rke2-patcher --config`.
func runConfig() error {
	registryHost := os.Getenv(registry.RegistryEnv)
	source := "default"
	if registryHost == "" {
		registryHost = registry.DefaultRegistryHost
	} else {
		source = registry.RegistryEnv
	}

	fmt.Println("rancher-patcher configuration")
	fmt.Println("-----------------------------")
	fmt.Printf("%-22s %-28s (%s)\n", "registry", registryHost, source)
	fmt.Printf("%-22s %-28s (%s)\n", "patch-window-days", fmt.Sprintf("%d", patchWindowDays), "built-in")
	fmt.Printf("%-22s %-28s (%s)\n", "cve-scanner", "trivy (local)", "built-in")
	fmt.Printf("%-22s %-28t (%s)\n", "kubectl-available", kube.Available(), "detected")
	fmt.Println()
	fmt.Println("supported components:")
	for _, name := range components.Supported() {
		c, _ := components.Resolve(name)
		flag := ""
		if c.Experimental {
			flag = "  [experimental]"
		}
		fmt.Printf("  %-16s -> %s%s\n", name, c.Repository, flag)
		if c.Notes != "" {
			fmt.Printf("      %s\n", c.Notes)
		}
	}
	return nil
}
