package templates

import (
	"fmt"
	"os"
	"sjb_site/internal/store"
	"strings"
)

func GroupDisplayName(group *store.Group) string {
	if group == nil {
		return ""
	}
	name := strings.TrimSpace(group.Name)
	if prefix := strings.TrimSpace(group.Prefix); prefix != "" {
		return prefix + " " + name
	}
	return name
}

func stylesheetHref() string {
	href := "/static/css/style.css"
	path := "static/css/style.css"
	if os.Getenv("env") == "production" {
		href = "/static/css/style.min.css"
		path = "static/css/style.min.css"
	}
	info, err := os.Stat(path)
	if err != nil {
		return href
	}
	return fmt.Sprintf("%s?v=%d", href, info.ModTime().UnixNano())
}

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

func adminPostStatusLabel(post store.Post) string {
	if !post.Published {
		return "Concept"
	}
	if post.External {
		return "Publiek"
	}
	return "Alleen leden"
}

func cohortYearLabel(year int) string {
	if year <= 1 {
		return "Onbekend"
	}
	return fmt.Sprintf("%d", year)
}

func memberCountLabel(count int) string {
	if count == 1 {
		return "1 lid"
	}
	return fmt.Sprintf("%d leden", count)
}

func searchResultCountLabel(count int) string {
	if count == 1 {
		return "1 lid gevonden"
	}
	return fmt.Sprintf("%d leden gevonden", count)
}

func directoryEntryCount(entries *[]store.DirectoryEntry) int {
	if entries == nil {
		return 0
	}
	return len(*entries)
}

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
