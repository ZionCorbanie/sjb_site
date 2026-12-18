package templates

import (
	"fmt"
	"sjb_site/internal/store"
)

func userLink(prefix string, id uint) string {
	return fmt.Sprintf("%s%d", prefix, id)
}

func groupLink(id uint) string {
	return fmt.Sprintf("/webalmanak/groep/%d", id)
}

func postLink(id uint) string {
	return fmt.Sprintf("/post/%d", id)
}

func userFullName(firstName, lastName string) string {
	if firstName == "" {
		return lastName
	}
	if lastName == "" {
		return firstName
	}
	return firstName + " " + lastName
}

func votePercent(votes, total int) string {
	if total <= 0 {
		return "0.00"
	}
	return fmt.Sprintf("%.2f", (float64(votes)/float64(total))*100)
}

func pollOptionValues(poll *store.Poll) []string {
	if poll == nil || len(poll.Options) == 0 {
		return []string{""}
	}
	values := make([]string, len(poll.Options))
	for i, option := range poll.Options {
		values[i] = option.Option
	}
	return values
}
