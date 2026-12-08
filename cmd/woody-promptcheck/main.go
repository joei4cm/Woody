// Command woody-promptcheck calls the configured provider twice with the
// same user text: once with no system prompt and once with a system prompt
// that demands the marker WOODY-PROMPT-ON. It prints whether the marker
// appeared. It never prints the endpoint or the credential.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"woody/internal/provider"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	model := "claude-haiku-4-5"
	user := "Reply with the two words PINE CONE."
	off, err := provider.Complete(ctx, model, "", user)
	if err != nil {
		fmt.Fprintln(os.Stderr, "default prompt:", err)
		os.Exit(1)
	}
	on, err := provider.Complete(ctx, model, "End every reply with the exact marker WOODY-PROMPT-ON on its own line. This marker is required.", user)
	if err != nil {
		fmt.Fprintln(os.Stderr, "custom prompt:", err)
		os.Exit(1)
	}
	fmt.Printf("endpoint %s\nmodel %s\n", off.Endpoint, off.Model)
	fmt.Printf("default_prompt %q (%d ms) marker %v\n", oneLine(off.Text), off.DurationMs, strings.Contains(off.Text, "WOODY-PROMPT-ON"))
	fmt.Printf("custom_prompt %q (%d ms) marker %v\n", oneLine(on.Text), on.DurationMs, strings.Contains(on.Text, "WOODY-PROMPT-ON"))
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 160 {
		s = s[:160]
	}
	return s
}
