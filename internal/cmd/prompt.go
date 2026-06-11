package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// confirm prompts the user for a yes/no answer. When autoApprove is true it
// returns true without prompting (for CI / non-interactive use).
func confirm(prompt string, autoApprove bool) bool {
	if autoApprove {
		return true
	}
	fmt.Printf("%s [y/N]: ", prompt)
	reader := bufio.NewReader(os.Stdin)
	answer, err := reader.ReadString('\n')
	if err != nil {
		return false
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes"
}
