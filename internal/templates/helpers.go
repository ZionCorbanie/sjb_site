package templates

import (
	"fmt"
	"os"
)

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
