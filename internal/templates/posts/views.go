package posts

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"sjb_site/internal/format"
	"sjb_site/internal/store"
)

var (
	postsHTMLTagRegex  = regexp.MustCompile(`<[^>]*>`)
	postsWhitespaceReg = regexp.MustCompile(`\s+`)
)

// PostPreview strips HTML from post content and returns a plain-text excerpt.
func PostPreview(content string, limit int) string {
	text := postsHTMLTagRegex.ReplaceAllString(content, " ")
	text = html.UnescapeString(text)
	text = strings.TrimSpace(postsWhitespaceReg.ReplaceAllString(text, " "))
	if limit <= 0 {
		return text
	}
	return format.Truncate(text, limit)
}

type PostListView struct {
	Posts      []store.Post
	Page       int
	Total      int64
	TotalPages int
	Query      string
}

// PageURL returns the public posts URL for a page while preserving the search
// query.
func (v PostListView) PageURL(page int) string {
	values := url.Values{}
	if query := strings.TrimSpace(v.Query); query != "" {
		values.Set("q", query)
	}
	if page > 0 {
		values.Set("page", strconv.Itoa(page))
	}
	encoded := values.Encode()
	if encoded == "" {
		return "/posts"
	}
	return "/posts?" + encoded
}

func (v PostListView) HasPreviousPage() bool {
	return v.Page > 0
}

func (v PostListView) HasNextPage() bool {
	return v.Page+1 < v.TotalPages
}

func (v PostListView) ResultSummary() string {
	query := strings.TrimSpace(v.Query)
	if query != "" {
		if v.Total == 1 {
			return fmt.Sprintf("1 bericht gevonden voor “%s”", query)
		}
		return fmt.Sprintf("%d berichten gevonden voor “%s”", v.Total, query)
	}
	if v.Total == 1 {
		return "1 bericht"
	}
	return fmt.Sprintf("%d berichten", v.Total)
}

type AdminPostListView struct {
	Posts      []store.Post
	Total      int64
	Page       int
	TotalPages int
	Query      string
	DateMode   string
	Date       string
	Sort       string
}

func (v AdminPostListView) HasFilters() bool {
	return v.Query != "" || v.Date != ""
}

func adminPostsPageQuery(v AdminPostListView, page int) string {
	values := url.Values{}
	if v.Query != "" {
		values.Set("q", v.Query)
	}
	if v.Date != "" {
		values.Set("date", v.Date)
		values.Set("date_mode", v.DateMode)
	}
	if v.Sort == "oldest" {
		values.Set("sort", "oldest")
	}
	if page > 1 {
		values.Set("page", strconv.Itoa(page))
	}
	return values.Encode()
}

func adminPostsPageURL(v AdminPostListView, page int) string {
	encoded := adminPostsPageQuery(v, page)
	if encoded == "" {
		return "/admin/posts"
	}
	return "/admin/posts?" + encoded
}

func adminPostActionURL(base string, v AdminPostListView) string {
	encoded := adminPostsPageQuery(v, v.Page)
	if encoded == "" {
		return base
	}
	return base + "?" + encoded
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
