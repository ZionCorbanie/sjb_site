package dbstore

import (
	"sjb_site/internal/store"

	"gorm.io/gorm"
)

type PostStore struct {
	db *gorm.DB
}

type NewPostStoreParams struct {
	DB *gorm.DB
}

func NewPostStore(params NewPostStoreParams) *PostStore {
	return &PostStore{
		db: params.DB,
	}
}

func (s *PostStore) CreatePost(post *store.Post) error {
	return s.db.Save(post).Error
}

func (s *PostStore) GetPost(postId string) (*store.Post, error) {
	var post store.Post
	err := s.db.Preload("Author").Where("id = ?", postId).First(&post).Error

	if err != nil {
		return nil, err
	}
	return &post, err
}

func (s *PostStore) GetPostsRange(start int, length int, admin bool, external bool) (*[]store.Post, error) {
	var posts []store.Post
	db := s.db.Preload("Author")

	if !admin {
		if external {
			db = db.Where("external = True")
		}
		db = db.Where("published = True")
	}

	err := db.Order("date desc").Offset(start).Limit(length).Find(&posts).Error

	return &posts, err
}

func (s *PostStore) GetAdminPosts(filter store.PostFilter) (*[]store.Post, int64, error) {
	base := func() *gorm.DB {
		query := s.db.Model(&store.Post{})
		if filter.PublishedOnly {
			query = query.Where("published = ?", true)
		}
		if filter.ExternalOnly {
			query = query.Where("external = ?", true)
		}
		if filter.Search != "" {
			pattern := "%" + filter.Search + "%"
			if filter.SearchContent {
				query = query.Where("title LIKE ? OR content LIKE ?", pattern, pattern)
			} else {
				query = query.Where("title LIKE ?", pattern)
			}
		}
		if !filter.Date.IsZero() {
			if filter.DateMode == "before" {
				query = query.Where("date < ?", filter.Date.AddDate(0, 0, 1))
			} else {
				query = query.Where("date >= ?", filter.Date)
			}
		}
		return query
	}

	var total int64
	if err := base().Count(&total).Error; err != nil {
		return nil, 0, err
	}

	perPage := filter.PerPage
	if perPage <= 0 {
		perPage = 10
	}
	page := filter.Page
	if page < 0 {
		page = 0
	}
	order := "date DESC, id DESC"
	if filter.Sort == "oldest" {
		order = "date ASC, id ASC"
	}

	var posts []store.Post
	err := base().Preload("Author").Order(order).Offset(page * perPage).Limit(perPage).Find(&posts).Error
	return &posts, total, err
}

func (s *PostStore) PatchPost(post store.Post) error {
	updateData := map[string]interface{}{
		"Title":     post.Title,
		"Content":   post.Content,
		"Image":     post.Image,
		"Published": post.Published,
		"External":  post.External,
	}

	return s.db.Model(&store.Post{}).Where("id = ?", post.ID).Updates(updateData).Error
}

func (s *PostStore) SetPostVisibility(postId string, published bool, external bool) error {
	return s.db.Model(&store.Post{}).Where("id = ?", postId).Updates(map[string]interface{}{
		"Published": published,
		"External":  external,
	}).Error
}

func (s *PostStore) DeletePost(postId string) error {
	return s.db.Delete(&store.Post{}, postId).Error
}
