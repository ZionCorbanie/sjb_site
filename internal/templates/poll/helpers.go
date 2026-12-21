package poll

import (
	"fmt"

	"sjb_site/internal/store"
)

func votePercent(votes, total int) string {
	if total <= 0 {
		return "0.00"
	}
	return fmt.Sprintf("%.2f", (float64(votes)/float64(total))*100)
}

func voteCountLabel(count int) string {
	if count == 1 {
		return "1 stem"
	}
	return fmt.Sprintf("%d stemmen", count)
}

func voteShareLabel(votes, total int) string {
	if total <= 0 {
		return "0%"
	}
	return fmt.Sprintf("%.0f%%", (float64(votes)/float64(total))*100)
}

func pollAnswerCountLabel(count int) string {
	if count == 1 {
		return "1 antwoord"
	}
	return fmt.Sprintf("%d antwoorden", count)
}

func pollOptionValues(poll *store.Poll) []string {
	if poll == nil {
		return []string{"", ""}
	}
	if len(poll.Options) == 0 {
		return []string{""}
	}
	values := make([]string, len(poll.Options))
	for i, option := range poll.Options {
		values[i] = option.Option
	}
	return values
}
