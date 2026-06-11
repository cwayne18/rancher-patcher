package cmd

import (
	"os"
	"os/exec"
)

func trivyAvailable() bool {
	_, err := exec.LookPath("trivy")
	return err == nil
}

// runTrivy runs a local trivy scan against the image reference, streaming output.
func runTrivy(image string) error {
	cmd := exec.Command("trivy", "image", "--scanners", "vuln", image)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
