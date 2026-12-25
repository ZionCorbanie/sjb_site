package store

import "time"

const (
	ReservationStatusPending   = "pending"
	ReservationStatusApproved  = "approved"
	ReservationStatusRejected  = "rejected"
	ReservationStatusCancelled = "cancelled"
)

// AfschrijfResource is a bookable object or space in the afschrijfmap.
type AfschrijfResource struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"type:varchar(255);not null" json:"name"`
	Active    bool      `gorm:"not null;default:true" json:"active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (AfschrijfResource) TableName() string    { return "afschrijf_resources" }
func (AfschrijfReservation) TableName() string { return "afschrijf_reservations" }
func (AfschrijfReservationResource) TableName() string {
	return "afschrijf_reservation_resources"
}
func (AfschrijfBlock) TableName() string { return "afschrijf_blocks" }

// AfschrijfReservation is a request to use one or more resources on an
// operational day (10:00 until 10:00 the next morning).
type AfschrijfReservation struct {
	ID          uint                `gorm:"primaryKey" json:"id"`
	UserID      uint                `gorm:"not null;index" json:"user_id"`
	User        User                `gorm:"foreignKey:UserID" json:"user"`
	Grouping    string              `gorm:"type:varchar(150);not null" json:"grouping"`
	Title       string              `gorm:"type:varchar(150);not null" json:"title"`
	Description string              `gorm:"type:varchar(1000)" json:"description"`
	Date        string              `gorm:"type:varchar(10);not null;index" json:"date"`
	StartSlot   int                 `gorm:"not null" json:"start_slot"`
	EndSlot     int                 `gorm:"not null" json:"end_slot"`
	Status      string              `gorm:"type:enum('pending','approved','rejected','cancelled');not null;default:'pending';index" json:"status"`
	SeriesID    string              `gorm:"type:varchar(64);index" json:"series_id"`
	CreatedAt   time.Time           `json:"created_at"`
	UpdatedAt   time.Time           `json:"updated_at"`
	Resources   []AfschrijfResource `gorm:"-" json:"resources"`
}

// AfschrijfReservationResource links reservations to their resources.
type AfschrijfReservationResource struct {
	ReservationID uint `gorm:"primaryKey"`
	ResourceID    uint `gorm:"primaryKey"`
}

// AfschrijfBlock blocks one resource for a period on an operational day.
type AfschrijfBlock struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	ResourceID uint      `gorm:"not null;index" json:"resource_id"`
	Title      string    `gorm:"type:varchar(150)" json:"title"`
	Date       string    `gorm:"type:varchar(10);not null;index" json:"date"`
	StartSlot  int       `gorm:"not null" json:"start_slot"`
	EndSlot    int       `gorm:"not null" json:"end_slot"`
	SeriesID   string    `gorm:"type:varchar(64);index" json:"series_id"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type AfschrijfStore interface {
	ListResources() (*[]AfschrijfResource, error)
	ListActiveResources() (*[]AfschrijfResource, error)
	GetResource(id uint) (*AfschrijfResource, error)
	CreateResource(resource *AfschrijfResource) error
	UpdateResource(resource *AfschrijfResource) error
	DeleteResource(id uint) error

	ListActiveReservationsBetween(startDate, endDate string) (*[]AfschrijfReservation, error)
	ListReservationsByUser(userID uint) (*[]AfschrijfReservation, error)
	ListPendingReservations() (*[]AfschrijfReservation, error)
	ListApprovedReservationsFrom(date string) (*[]AfschrijfReservation, error)
	GetReservation(id uint) (*AfschrijfReservation, error)
	CreateReservations(reservations []*AfschrijfReservation, resourceIDs []uint) error
	UpdateReservation(reservation *AfschrijfReservation, resourceIDs []uint) error
	UpdateReservationStatus(id uint, status string) error
	DeleteStaleReservations(cutoff time.Time) (int64, error)
	HasReservationConflict(resourceIDs []uint, date string, startSlot, endSlot int, excludeReservationID uint) (bool, error)

	ListBlocksBetween(startDate, endDate string) (*[]AfschrijfBlock, error)
	ListAllBlocks() (*[]AfschrijfBlock, error)
	GetBlock(id uint) (*AfschrijfBlock, error)
	CreateBlocks(blocks []*AfschrijfBlock) error
	DeleteBlock(id uint) error
	DeleteBlockSeries(seriesID string) error
	HasBlockConflict(resourceIDs []uint, date string, startSlot, endSlot int) (bool, error)
}
