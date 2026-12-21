package format

import (
	"fmt"
	"strings"

	"sjb_site/internal/store"
)

// PersonName returns the full name of a person, trimmed. It returns an empty
// string when both parts are empty.
func PersonName(firstName, lastName string) string {
	return strings.TrimSpace(strings.TrimSpace(firstName) + " " + strings.TrimSpace(lastName))
}

// PersonNameOr returns the full name of a person, falling back to fallback when
// no name is known.
func PersonNameOr(firstName, lastName, fallback string) string {
	if name := PersonName(firstName, lastName); name != "" {
		return name
	}
	return strings.TrimSpace(fallback)
}

// GroupName returns the display name of a group including its optional prefix.
func GroupName(group *store.Group) string {
	if group == nil {
		return ""
	}
	name := strings.TrimSpace(group.Name)
	if prefix := strings.TrimSpace(group.Prefix); prefix != "" {
		return prefix + " " + name
	}
	return name
}

// Truncate shortens value to at most max runes, adding an ellipsis when
// truncated. The ellipsis counts towards max.
func Truncate(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	if max <= 3 {
		return string(runes[:max])
	}
	return string(runes[:max-3]) + "..."
}

func UserLink(prefix string, id uint) string {
	return fmt.Sprintf("%s%d", prefix, id)
}

func GroupLink(id uint) string {
	return fmt.Sprintf("/webalmanak/groep/%d", id)
}

func PostLink(id uint) string {
	return fmt.Sprintf("/post/%d", id)
}
