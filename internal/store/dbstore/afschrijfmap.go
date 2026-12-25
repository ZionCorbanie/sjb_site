package dbstore

import (
	"errors"
	"strings"
	"time"

	"sjb_site/internal/store"

	"gorm.io/gorm"
)

type AfschrijfStore struct {
	db *gorm.DB
}

type AfschrijfStoreParams struct {
	DB *gorm.DB
}

func NewAfschrijfStore(params AfschrijfStoreParams) *AfschrijfStore {
	return &AfschrijfStore{db: params.DB}
}

func (s *AfschrijfStore) ListResources() (*[]store.AfschrijfResource, error) {
	var resources []store.AfschrijfResource
	if err := s.db.Order("id ASC").Find(&resources).Error; err != nil {
		return nil, err
	}
	return &resources, nil
}

func (s *AfschrijfStore) ListActiveResources() (*[]store.AfschrijfResource, error) {
	var resources []store.AfschrijfResource
	if err := s.db.Where("active = ?", true).Order("id ASC").Find(&resources).Error; err != nil {
		return nil, err
	}
	return &resources, nil
}

func (s *AfschrijfStore) GetResource(id uint) (*store.AfschrijfResource, error) {
	var resource store.AfschrijfResource
	if err := s.db.First(&resource, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &resource, nil
}

func (s *AfschrijfStore) CreateResource(resource *store.AfschrijfResource) error {
	return s.db.Create(resource).Error
}

func (s *AfschrijfStore) UpdateResource(resource *store.AfschrijfResource) error {
	return s.db.Model(&store.AfschrijfResource{}).
		Where("id = ?", resource.ID).
		Updates(map[string]any{
			"name":   resource.Name,
			"active": resource.Active,
		}).Error
}

func (s *AfschrijfStore) DeleteResource(id uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var reservationIDs []uint
		if err := tx.Model(&store.AfschrijfReservationResource{}).
			Where("resource_id = ?", id).
			Pluck("reservation_id", &reservationIDs).Error; err != nil {
			return err
		}
		if err := tx.Where("resource_id = ?", id).Delete(&store.AfschrijfReservationResource{}).Error; err != nil {
			return err
		}
		if err := tx.Where("resource_id = ?", id).Delete(&store.AfschrijfBlock{}).Error; err != nil {
			return err
		}
		if err := tx.Delete(&store.AfschrijfResource{}, id).Error; err != nil {
			return err
		}
		for _, reservationID := range reservationIDs {
			var remaining int64
			if err := tx.Model(&store.AfschrijfReservationResource{}).
				Where("reservation_id = ?", reservationID).
				Count(&remaining).Error; err != nil {
				return err
			}
			if remaining == 0 {
				if err := tx.Delete(&store.AfschrijfReservation{}, reservationID).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (s *AfschrijfStore) loadResourcesForReservations(reservations []store.AfschrijfReservation) error {
	if len(reservations) == 0 {
		return nil
	}
	reservationIDs := make([]uint, 0, len(reservations))
	for _, reservation := range reservations {
		reservationIDs = append(reservationIDs, reservation.ID)
	}
	var links []store.AfschrijfReservationResource
	if err := s.db.Where("reservation_id IN ?", reservationIDs).Find(&links).Error; err != nil {
		return err
	}
	resourceIDSet := map[uint]bool{}
	resourceIDs := make([]uint, 0)
	for _, link := range links {
		if !resourceIDSet[link.ResourceID] {
			resourceIDSet[link.ResourceID] = true
			resourceIDs = append(resourceIDs, link.ResourceID)
		}
	}
	resourcesByID := map[uint]store.AfschrijfResource{}
	if len(resourceIDs) > 0 {
		var resources []store.AfschrijfResource
		if err := s.db.Where("id IN ?", resourceIDs).Order("id ASC").Find(&resources).Error; err != nil {
			return err
		}
		for _, resource := range resources {
			resourcesByID[resource.ID] = resource
		}
	}
	resourcesByReservation := map[uint][]store.AfschrijfResource{}
	for _, link := range links {
		if resource, ok := resourcesByID[link.ResourceID]; ok {
			resourcesByReservation[link.ReservationID] = append(resourcesByReservation[link.ReservationID], resource)
		}
	}
	for index := range reservations {
		reservations[index].Resources = resourcesByReservation[reservations[index].ID]
	}
	return nil
}

func (s *AfschrijfStore) ListActiveReservationsBetween(startDate, endDate string) (*[]store.AfschrijfReservation, error) {
	var reservations []store.AfschrijfReservation
	if err := s.db.Preload("User").
		Where("date >= ? AND date <= ? AND status IN ?", startDate, endDate, []string{store.ReservationStatusPending, store.ReservationStatusApproved}).
		Order("date ASC, start_slot ASC, id ASC").
		Find(&reservations).Error; err != nil {
		return nil, err
	}
	if err := s.loadResourcesForReservations(reservations); err != nil {
		return nil, err
	}
	return &reservations, nil
}

func (s *AfschrijfStore) ListReservationsByUser(userID uint) (*[]store.AfschrijfReservation, error) {
	var reservations []store.AfschrijfReservation
	if err := s.db.Preload("User").
		Where("user_id = ?", userID).
		Order("date ASC, start_slot ASC, id ASC").
		Find(&reservations).Error; err != nil {
		return nil, err
	}
	if err := s.loadResourcesForReservations(reservations); err != nil {
		return nil, err
	}
	return &reservations, nil
}

func (s *AfschrijfStore) ListPendingReservations() (*[]store.AfschrijfReservation, error) {
	var reservations []store.AfschrijfReservation
	if err := s.db.Preload("User").
		Where("status = ?", store.ReservationStatusPending).
		Order("date ASC, start_slot ASC, id ASC").
		Find(&reservations).Error; err != nil {
		return nil, err
	}
	if err := s.loadResourcesForReservations(reservations); err != nil {
		return nil, err
	}
	return &reservations, nil
}

func (s *AfschrijfStore) ListApprovedReservationsFrom(date string) (*[]store.AfschrijfReservation, error) {
	var reservations []store.AfschrijfReservation
	if err := s.db.Preload("User").
		Where("status = ? AND date >= ?", store.ReservationStatusApproved, date).
		Order("date ASC, start_slot ASC, id ASC").
		Find(&reservations).Error; err != nil {
		return nil, err
	}
	if err := s.loadResourcesForReservations(reservations); err != nil {
		return nil, err
	}
	return &reservations, nil
}

func (s *AfschrijfStore) GetReservation(id uint) (*store.AfschrijfReservation, error) {
	var reservation store.AfschrijfReservation
	if err := s.db.Preload("User").First(&reservation, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	list := []store.AfschrijfReservation{reservation}
	if err := s.loadResourcesForReservations(list); err != nil {
		return nil, err
	}
	return &list[0], nil
}

func (s *AfschrijfStore) CreateReservations(reservations []*store.AfschrijfReservation, resourceIDs []uint) error {
	if len(reservations) == 0 {
		return nil
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		for _, reservation := range reservations {
			if err := tx.Create(reservation).Error; err != nil {
				return err
			}
			for _, resourceID := range resourceIDs {
				if err := tx.Create(&store.AfschrijfReservationResource{
					ReservationID: reservation.ID,
					ResourceID:    resourceID,
				}).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (s *AfschrijfStore) UpdateReservation(reservation *store.AfschrijfReservation, resourceIDs []uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&store.AfschrijfReservation{}).
			Where("id = ?", reservation.ID).
			Updates(map[string]any{
				"grouping":    reservation.Grouping,
				"title":       reservation.Title,
				"description": reservation.Description,
				"date":        reservation.Date,
				"start_slot":  reservation.StartSlot,
				"end_slot":    reservation.EndSlot,
			}).Error; err != nil {
			return err
		}
		if err := tx.Where("reservation_id = ?", reservation.ID).Delete(&store.AfschrijfReservationResource{}).Error; err != nil {
			return err
		}
		for _, resourceID := range resourceIDs {
			if err := tx.Create(&store.AfschrijfReservationResource{
				ReservationID: reservation.ID,
				ResourceID:    resourceID,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *AfschrijfStore) UpdateReservationStatus(id uint, status string) error {
	return s.db.Model(&store.AfschrijfReservation{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":     status,
			"updated_at": time.Now(),
		}).Error
}

func (s *AfschrijfStore) DeleteStaleReservations(cutoff time.Time) (int64, error) {
	var deleted int64
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var ids []uint
		if err := tx.Model(&store.AfschrijfReservation{}).
			Where("status IN ? AND updated_at < ?", []string{store.ReservationStatusRejected, store.ReservationStatusCancelled}, cutoff).
			Pluck("id", &ids).Error; err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		if err := tx.Where("reservation_id IN ?", ids).Delete(&store.AfschrijfReservationResource{}).Error; err != nil {
			return err
		}
		result := tx.Where("id IN ?", ids).Delete(&store.AfschrijfReservation{})
		if result.Error != nil {
			return result.Error
		}
		deleted = result.RowsAffected
		return nil
	})
	return deleted, err
}

func (s *AfschrijfStore) HasReservationConflict(resourceIDs []uint, date string, startSlot, endSlot int, excludeReservationID uint) (bool, error) {
	if len(resourceIDs) == 0 {
		return false, nil
	}
	var count int64
	err := s.db.Model(&store.AfschrijfReservation{}).
		Joins("JOIN afschrijf_reservation_resources ON afschrijf_reservation_resources.reservation_id = afschrijf_reservations.id").
		Where("afschrijf_reservation_resources.resource_id IN ?", resourceIDs).
		Where("afschrijf_reservations.status IN ?", []string{store.ReservationStatusPending, store.ReservationStatusApproved}).
		Where("afschrijf_reservations.date = ?", date).
		Where("afschrijf_reservations.start_slot < ? AND afschrijf_reservations.end_slot > ?", endSlot, startSlot).
		Where("afschrijf_reservations.id <> ?", excludeReservationID).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (s *AfschrijfStore) ListBlocksBetween(startDate, endDate string) (*[]store.AfschrijfBlock, error) {
	var blocks []store.AfschrijfBlock
	if err := s.db.
		Where("date >= ? AND date <= ?", startDate, endDate).
		Order("date ASC, start_slot ASC, resource_id ASC, id ASC").
		Find(&blocks).Error; err != nil {
		return nil, err
	}
	return &blocks, nil
}

func (s *AfschrijfStore) ListAllBlocks() (*[]store.AfschrijfBlock, error) {
	var blocks []store.AfschrijfBlock
	if err := s.db.Order("date ASC, start_slot ASC, resource_id ASC, id ASC").Find(&blocks).Error; err != nil {
		return nil, err
	}
	return &blocks, nil
}

func (s *AfschrijfStore) GetBlock(id uint) (*store.AfschrijfBlock, error) {
	var block store.AfschrijfBlock
	if err := s.db.First(&block, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &block, nil
}

func (s *AfschrijfStore) CreateBlocks(blocks []*store.AfschrijfBlock) error {
	if len(blocks) == 0 {
		return nil
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		for _, block := range blocks {
			if err := tx.Create(block).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *AfschrijfStore) DeleteBlock(id uint) error {
	return s.db.Delete(&store.AfschrijfBlock{}, id).Error
}

func (s *AfschrijfStore) DeleteBlockSeries(seriesID string) error {
	seriesID = strings.TrimSpace(seriesID)
	if seriesID == "" {
		return nil
	}
	return s.db.Where("series_id = ?", seriesID).Delete(&store.AfschrijfBlock{}).Error
}

func (s *AfschrijfStore) HasBlockConflict(resourceIDs []uint, date string, startSlot, endSlot int) (bool, error) {
	if len(resourceIDs) == 0 {
		return false, nil
	}
	var count int64
	err := s.db.Model(&store.AfschrijfBlock{}).
		Where("resource_id IN ? AND date = ? AND start_slot < ? AND end_slot > ?", resourceIDs, date, endSlot, startSlot).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}
