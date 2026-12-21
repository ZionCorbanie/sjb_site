package posts

import (
	"net/url"
	"strconv"

	"sjb_site/internal/store"
)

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
