package commands

import (
	"testing"
)

func TestParse_MemSearch(t *testing.T) {
	cmd, err := Parse(`/mem search "fix auth bug"`)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Group != "mem" {
		t.Errorf("group = %q, want mem", cmd.Group)
	}
	if cmd.Subcommand != "search" {
		t.Errorf("subcommand = %q, want search", cmd.Subcommand)
	}
	if len(cmd.Args) != 1 || cmd.Args[0] != "fix auth bug" {
		t.Errorf("args = %v, want [fix auth bug]", cmd.Args)
	}
}

func TestParse_MemSearchWithFlags(t *testing.T) {
	cmd, err := Parse(`/mem search query --limit 20 --session sess-1`)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Args[0] != "query" {
		t.Errorf("args[0] = %q, want query", cmd.Args[0])
	}
	if cmd.Flags["limit"] != "20" {
		t.Errorf("flags[limit] = %q, want 20", cmd.Flags["limit"])
	}
	if cmd.Flags["session"] != "sess-1" {
		t.Errorf("flags[session] = %q, want sess-1", cmd.Flags["session"])
	}
}

func TestParse_MemRecall(t *testing.T) {
	cmd, err := Parse(`/mem recall 4h`)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Subcommand != "recall" {
		t.Errorf("subcommand = %q, want recall", cmd.Subcommand)
	}
	if len(cmd.Args) != 1 || cmd.Args[0] != "4h" {
		t.Errorf("args = %v, want [4h]", cmd.Args)
	}
}

func TestParse_MemForget(t *testing.T) {
	cmd, err := Parse(`/mem forget obs-abc-123`)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Subcommand != "forget" {
		t.Errorf("subcommand = %q", cmd.Subcommand)
	}
	if cmd.Args[0] != "obs-abc-123" {
		t.Errorf("args[0] = %q", cmd.Args[0])
	}
}

func TestParse_MemStatus(t *testing.T) {
	cmd, err := Parse(`/mem status`)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Subcommand != "status" {
		t.Errorf("subcommand = %q", cmd.Subcommand)
	}
}

func TestParse_MemPurge(t *testing.T) {
	cmd, err := Parse(`/mem purge --project`)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Subcommand != "purge" {
		t.Errorf("subcommand = %q", cmd.Subcommand)
	}
	if cmd.Flags["project"] != "true" {
		t.Errorf("flags[project] = %q, want true", cmd.Flags["project"])
	}
}

func TestParse_IndexBuild(t *testing.T) {
	cmd, err := Parse(`/index build pageindex --full`)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Group != "index" {
		t.Errorf("group = %q", cmd.Group)
	}
	if cmd.Subcommand != "build" {
		t.Errorf("subcommand = %q", cmd.Subcommand)
	}
	if cmd.Args[0] != "pageindex" {
		t.Errorf("args[0] = %q", cmd.Args[0])
	}
	if cmd.Flags["full"] != "true" {
		t.Errorf("flags[full] = %q", cmd.Flags["full"])
	}
}

func TestParse_IndexQuery(t *testing.T) {
	cmd, err := Parse(`/index query pageindex "auth handler" --limit 5`)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Args[0] != "pageindex" {
		t.Errorf("args[0] = %q", cmd.Args[0])
	}
	if cmd.Args[1] != "auth handler" {
		t.Errorf("args[1] = %q", cmd.Args[1])
	}
	if cmd.Flags["limit"] != "5" {
		t.Errorf("flags[limit] = %q", cmd.Flags["limit"])
	}
}

func TestParse_PageIndexSearch(t *testing.T) {
	cmd, err := Parse(`/pageindex search "main function" --ext .go --limit 10`)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Group != "pageindex" {
		t.Errorf("group = %q", cmd.Group)
	}
	if cmd.Subcommand != "search" {
		t.Errorf("subcommand = %q", cmd.Subcommand)
	}
	if cmd.Args[0] != "main function" {
		t.Errorf("args[0] = %q", cmd.Args[0])
	}
	if cmd.Flags["ext"] != ".go" {
		t.Errorf("flags[ext] = %q", cmd.Flags["ext"])
	}
}

func TestParse_PageIndexOpen(t *testing.T) {
	cmd, err := Parse(`/pageindex open page-abc`)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Subcommand != "open" {
		t.Errorf("subcommand = %q", cmd.Subcommand)
	}
	if cmd.Args[0] != "page-abc" {
		t.Errorf("args[0] = %q", cmd.Args[0])
	}
}

func TestParse_InvalidNoSlash(t *testing.T) {
	_, err := Parse(`mem search query`)
	if err == nil {
		t.Error("expected error for missing /")
	}
}

func TestParse_InvalidGroup(t *testing.T) {
	_, err := Parse(`/unknown search query`)
	if err == nil {
		t.Error("expected error for unknown group")
	}
}

func TestParse_InvalidSubcommand(t *testing.T) {
	_, err := Parse(`/mem invalid`)
	if err == nil {
		t.Error("expected error for invalid subcommand")
	}
}

func TestParse_MissingSubcommand(t *testing.T) {
	_, err := Parse(`/mem`)
	if err == nil {
		t.Error("expected error for missing subcommand")
	}
}

func TestParse_FlagWithEquals(t *testing.T) {
	cmd, err := Parse(`/mem search query --limit=25`)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Flags["limit"] != "25" {
		t.Errorf("flags[limit] = %q, want 25", cmd.Flags["limit"])
	}
}
