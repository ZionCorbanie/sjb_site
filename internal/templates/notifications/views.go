package notifications

import (
	"fmt"

	"sjb_site/internal/store"
)

func notificationKindLabel(kind string) string {
	switch kind {
	case store.NotificationKindAgenda:
		return "Agenda"
	case store.NotificationKindAfschrijfmap:
		return "Afschrijfmap"
	case store.NotificationKindComment:
		return "Reactie"
	default:
		return "Melding"
	}
}

func notificationKindIcon(kind string) string {
	switch kind {
	case store.NotificationKindAgenda:
		return "icon-[material-symbols-light--calendar-month-outline]"
	case store.NotificationKindAfschrijfmap:
		return "icon-[material-symbols-light--receipt-long-outline]"
	case store.NotificationKindComment:
		return "icon-[material-symbols-light--chat-bubble-outline]"
	default:
		return "icon-[material-symbols-light--notifications-outline]"
	}
}

func notificationUnreadLabel(count int64) string {
	if count == 1 {
		return "1 ongelezen melding"
	}
	if count == 0 {
		return "Geen ongelezen meldingen"
	}
	return fmt.Sprintf("%d ongelezen meldingen", count)
}
