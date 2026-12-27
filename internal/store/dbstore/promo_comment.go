package dbstore

import (
	"sjb_site/internal/store"

	"gorm.io/gorm"
)

type PromoCommentStore struct {
	db *gorm.DB
}

type NewPromoCommentStoreParams struct {
	DB *gorm.DB
}

func NewPromoCommentStore(params NewPromoCommentStoreParams) *PromoCommentStore {
	return &PromoCommentStore{
		db: params.DB,
	}
}

func (s *PromoCommentStore) CreatePromoComment(comment *store.PromoComment) error {
	return s.db.Create(comment).Error
}

func (s *PromoCommentStore) GetPromoComments(promoId string) (*[]store.PromoComment, error) {
	var comments []store.PromoComment
	err := s.db.Preload("Author").Where("promo_id = ?", promoId).Order("date ASC, id ASC").Find(&comments).Error

	return &comments, err
}

func (s *PromoCommentStore) GetPromoComment(commentId string) (*store.PromoComment, error) {
	var comment store.PromoComment
	err := s.db.Preload("Author").First(&comment, commentId).Error

	return &comment, err
}

func (s *PromoCommentStore) DeletePromoComment(commentId string) error {
	return s.db.Delete(&store.PromoComment{}, commentId).Error
}
