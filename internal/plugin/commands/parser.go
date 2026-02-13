package commands

import (
	"fmt"
	"strings"
)

// Command represents a parsed slash command.
type Command struct {
	Group      string            // "mem", "index", "pageindex"
	Subcommand string            // "search", "status", etc.
	Args       []string          // positional arguments
	Flags      map[string]string // --key=value or --key value flags
}

// Parse parses a raw slash command string into a Command.
// Expected format: /<group> <subcommand> [args...] [--flags...]
func Parse(input string) (*Command, error) {
	input = strings.TrimSpace(input)
	if !strings.HasPrefix(input, "/") {
		return nil, fmt.Errorf("command must start with /")
	}
	input = input[1:] // strip leading /

	tokens := tokenize(input)
	if len(tokens) < 1 {
		return nil, fmt.Errorf("empty command")
	}

	cmd := &Command{
		Group: tokens[0],
		Flags: make(map[string]string),
	}

	if len(tokens) < 2 {
		return nil, fmt.Errorf("missing subcommand for /%s", cmd.Group)
	}
	cmd.Subcommand = tokens[1]

	// Parse remaining tokens as positional args or flags.
	i := 2
	for i < len(tokens) {
		tok := tokens[i]
		if strings.HasPrefix(tok, "--") {
			key := strings.TrimPrefix(tok, "--")
			if idx := strings.Index(key, "="); idx >= 0 {
				cmd.Flags[key[:idx]] = key[idx+1:]
			} else if i+1 < len(tokens) && !strings.HasPrefix(tokens[i+1], "--") {
				cmd.Flags[key] = tokens[i+1]
				i++
			} else {
				// Boolean flag (e.g., --full, --project).
				cmd.Flags[key] = "true"
			}
		} else {
			cmd.Args = append(cmd.Args, tok)
		}
		i++
	}

	if err := validate(cmd); err != nil {
		return nil, err
	}

	return cmd, nil
}

// tokenize splits input respecting quoted strings.
func tokenize(input string) []string {
	var tokens []string
	var current strings.Builder
	inQuote := false
	quoteChar := byte(0)

	for i := 0; i < len(input); i++ {
		ch := input[i]
		if inQuote {
			if ch == quoteChar {
				inQuote = false
			} else {
				current.WriteByte(ch)
			}
		} else if ch == '"' || ch == '\'' {
			inQuote = true
			quoteChar = ch
		} else if ch == ' ' || ch == '\t' {
			if current.Len() > 0 {
				tokens = append(tokens, current.String())
				current.Reset()
			}
		} else {
			current.WriteByte(ch)
		}
	}
	if current.Len() > 0 {
		tokens = append(tokens, current.String())
	}
	return tokens
}

// validCommands defines the allowed group → subcommand mappings.
var validCommands = map[string][]string{
	"mem":       {"search", "recall", "forget", "status", "purge"},
	"index":     {"list", "status", "build", "query", "get", "compact", "purge"},
	"pageindex": {"build", "search", "open", "status"},
}

func validate(cmd *Command) error {
	subs, ok := validCommands[cmd.Group]
	if !ok {
		return fmt.Errorf("unknown command group: %s", cmd.Group)
	}
	for _, s := range subs {
		if s == cmd.Subcommand {
			return nil
		}
	}
	return fmt.Errorf("unknown subcommand /%s %s (valid: %s)", cmd.Group, cmd.Subcommand, strings.Join(subs, ", "))
}
