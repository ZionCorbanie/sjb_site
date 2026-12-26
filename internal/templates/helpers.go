package templates

import (
	"fmt"
	"os"

	"github.com/a-h/templ"
)

// PrintPortalURL is the externally hosted print portal that controls the
// printer in the building. It is linked from the member navigation and hub.
const PrintPortalURL = "https://print.sintjansbrug.nl"

func newTabAttributes(openInNewTab bool) templ.Attributes {
	if !openInNewTab {
		return templ.Attributes{}
	}
	return templ.Attributes{"target": "_blank", "rel": "noopener noreferrer"}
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
