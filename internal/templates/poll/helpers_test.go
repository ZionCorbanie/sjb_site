package poll

import (
	"testing"

	"sjb_site/internal/store"
)

func TestVoteLabels(t *testing.T) {
	if got := voteCountLabel(0); got != "0 stemmen" {
		t.Fatalf("expected 0 stemmen, got %q", got)
	}
	if got := voteCountLabel(1); got != "1 stem" {
		t.Fatalf("expected 1 stem, got %q", got)
	}
	if got := voteCountLabel(3); got != "3 stemmen" {
		t.Fatalf("expected 3 stemmen, got %q", got)
	}

	if got := voteShareLabel(0, 0); got != "0%" {
		t.Fatalf("expected 0%% without votes, got %q", got)
	}
	if got := voteShareLabel(1, 4); got != "25%" {
		t.Fatalf("expected 25%%, got %q", got)
	}
	if got := voteShareLabel(2, 3); got != "67%" {
		t.Fatalf("expected 67%%, got %q", got)
	}

	if got := pollAnswerCountLabel(1); got != "1 antwoord" {
		t.Fatalf("expected 1 antwoord, got %q", got)
	}
	if got := pollAnswerCountLabel(2); got != "2 antwoorden" {
		t.Fatalf("expected 2 antwoorden, got %q", got)
	}
}

func TestPollOptionValues(t *testing.T) {
	if got := pollOptionValues(nil); len(got) != 2 || got[0] != "" || got[1] != "" {
		t.Fatalf("expected two empty answers for nil poll, got %#v", got)
	}

	if got := pollOptionValues(&store.Poll{}); len(got) != 1 || got[0] != "" {
		t.Fatalf("expected one empty answer for poll without options, got %#v", got)
	}

	poll := &store.Poll{Options: []store.PollOption{
		{Option: "Ja"},
		{Option: "Nee"},
		{Option: "Misschien"},
	}}
	got := pollOptionValues(poll)
	if len(got) != 3 || got[0] != "Ja" || got[1] != "Nee" || got[2] != "Misschien" {
		t.Fatalf("unexpected option values %#v", got)
	}
}
