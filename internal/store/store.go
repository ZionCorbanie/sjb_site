package store

import (
	"errors"
	"time"
)

// ErrDebtorNumberInUse is returned when a debtor number is already linked to
// another member or group.
var ErrDebtorNumberInUse = errors.New("dit debiteurnummer is al in gebruik")

// ErrPasswordResetTokenInvalid is returned when a password-reset token does not
// exist, has expired, or has already been used.
var ErrPasswordResetTokenInvalid = errors.New("deze wachtwoordherstellink is ongeldig of verlopen")

type User struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Email        string    `json:"email" gorm:"type:varchar(255);not null"`
	Password     string    `json:"-" gorm:"type:varchar(255);not null"`
	Username     string    `json:"username" gorm:"type:varchar(255)"`
	FirstName    string    `json:"first_name" gorm:"type:varchar(255)"`
	LastName     string    `json:"last_name" gorm:"type:varchar(255)"`
	StartDate    time.Time `json:"start_date;default:current_timestamp;not null"`
	EndDate      time.Time `json:"end_date"`
	UserType     string    `json:"user_type" gorm:"type:enum('admin','lid','oud_lid');default:lid"`
	Adres        string    `json:"adres" gorm:"type:varchar(255)"`
	PostalCode   string    `json:"postal_code" gorm:"type:varchar(16)"`
	Street       string    `json:"street" gorm:"type:varchar(255)"`
	HouseNumber  string    `json:"house_number" gorm:"type:varchar(32)"`
	Latitude     *float64  `json:"latitude" gorm:"type:double"`
	Longitude    *float64  `json:"longitude" gorm:"type:double"`
	PhoneNumber  string    `json:"phone_number" gorm:"type:varchar(255)"`
	Image        string    `json:"image" gorm:"type:varchar(255);default:'/static/img/placeholder-150x150.png'"`
	DebtorNumber *uint     `gorm:"uniqueIndex" json:"debtor_number"`
	LastSeenAt   time.Time `json:"last_seen_at"`
	// ClearDebtorNumber is a form helper; it clears the nullable debtor number
	// in PatchUser without affecting other updates.
	ClearDebtorNumber bool `gorm:"-" json:"-"`
	// AddressPresent tells PatchUser to persist/clear the structured address
	// and coordinates, including empty values, without affecting partial
	// patches such as role-only updates.
	AddressPresent bool `gorm:"-" json:"-"`
}

type Session struct {
	ID        uint   `gorm:"primaryKey" json:"id"`
	SessionID string `json:"session_id" gorm:"type:varchar(255)"`
	UserID    uint   `json:"user_id"`
	User      User   `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user"`
}

// PasswordResetToken stores only the SHA-256 hash of a single-use reset token.
// The raw token is sent in the e-mail link and is never persisted.
type PasswordResetToken struct {
	ID        uint       `gorm:"primaryKey" json:"id"`
	UserID    uint       `gorm:"not null;index" json:"user_id"`
	User      User       `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user"`
	TokenHash string     `gorm:"type:varchar(64);not null;uniqueIndex" json:"-"`
	ExpiresAt time.Time  `gorm:"not null;index" json:"expires_at"`
	UsedAt    *time.Time `json:"used_at"`
	CreatedAt time.Time  `json:"created_at"`
}

type UserCohort struct {
	Year  int
	Users []User
}

type DirectoryEntry struct {
	User   User
	Groups []Group
}

type Group struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Name         string    `json:"name" gorm:"type:varchar(255);not null"`
	Email        string    `json:"email" gorm:"type:varchar(255)"`
	Website      string    `json:"website" gorm:"type:varchar(255)"`
	GroupType    string    `json:"group_type" gorm:"type:enum('barploeg','bestuur','commissie','dispuut','extra','gilde','huis','jaarclub','ondervereniging','overkoepelend','werkgroep')"`
	Hidden       bool      `json:"hidden" gorm:"not null;default:false"`
	StartDate    time.Time `json:"start_date;default:current_timestamp;not null"`
	EndDate      time.Time `json:"end_date"`
	Description  string    `json:"description" gorm:"type:varchar(2048)"`
	Image        string    `json:"image" gorm:"type:varchar(255);default:'/static/img/placeholder-group.png'"`
	Prefix       string    `json:"prefix" gorm:"type:varchar(20)"`
	DebtorNumber *uint     `gorm:"uniqueIndex" json:"debtor_number"`
	House        *House    `gorm:"foreignKey:GroupID" json:"house,omitempty"`
}

// House holds the extra data that only house groups have: the structured
// address used for the woonkaart, geocoded coordinates and whether the house
// is an ambassador house. Keeping it separate avoids adding these columns to
// every non-house group.
type House struct {
	GroupID         uint     `gorm:"primaryKey;autoIncrement:false" json:"group_id"`
	Group           Group    `gorm:"foreignKey:GroupID;constraint:OnDelete:CASCADE" json:"-"`
	AmbassadorHouse bool     `json:"ambassador_house" gorm:"not null;default:false"`
	PostalCode      string   `json:"postal_code" gorm:"type:varchar(16)"`
	Street          string   `json:"street" gorm:"type:varchar(255)"`
	HouseNumber     string   `json:"house_number" gorm:"type:varchar(32)"`
	Latitude        *float64 `json:"latitude" gorm:"type:double"`
	Longitude       *float64 `json:"longitude" gorm:"type:double"`
}

// IsPubliclyVisible reports whether a group may appear in the public
// Webalmanak. Extra groups are always hidden, regardless of the hidden flag.
func (g Group) IsPubliclyVisible() bool {
	return !g.Hidden && g.GroupType != "extra"
}

// FilterPublicGroups returns only groups that may appear in the public
// Webalmanak.
func FilterPublicGroups(groups []Group) []Group {
	visible := make([]Group, 0, len(groups))
	for _, group := range groups {
		if group.IsPubliclyVisible() {
			visible = append(visible, group)
		}
	}
	return visible
}

// DefaultGroupPrefix returns the fallback prefix shown before a group name
// when no explicit prefix was chosen.
func DefaultGroupPrefix(groupType string) string {
	switch groupType {
	case "jaarclub":
		return "J.C."
	case "gilde":
		return "Gilde"
	case "commissie":
		return "Com"
	case "dispuut":
		return "Dispuut"
	case "extra":
		return "Extra"
	case "bestuur":
		return "Bestuur"
	case "ondervereniging":
		return "Ondervereniging"
	case "huis":
		return "Huize"
	case "werkgroep":
		return "WG"
	case "barploeg":
		return "Barploeg"
	default:
		return ""
	}
}

type GroupUser struct {
	GroupID  uint   `json:"group_id" gorm:"primaryKey;autoIncrement:false"`
	Group    Group  `gorm:"foreignKey:GroupID;constraint:OnDelete:CASCADE;" json:"group"`
	UserID   uint   `json:"user_id" gorm:"primaryKey;autoIncrement:false"`
	User     User   `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE;" json:"user"`
	Status   string `json:"status" gorm:"type:enum('lid','oud_lid','meeloper')"`
	Title    string `json:"title" gorm:"type:varchar(255)"`
	Function string `json:"function" gorm:"type:enum('voorzitter','secretaris','penningmeester')"`
}

type ParentGroup struct {
	ParentID uint  `json:"parent_id"`
	Parent   Group `gorm:"foreignKey:ParentID" json:"parent"`
	ChildID  uint  `json:"child_id"`
	Child    Group `gorm:"foreignKey:ChildID" json:"child"`
}

type Parent struct {
	UserID      uint   `json:"user_id"`
	User        User   `gorm:"foreignKey:UserID" json:"user"`
	Title       string `json:"title" gorm:"type:varchar(255)"`
	Adres       string `json:"adres" gorm:"type:varchar(255)"`
	PhoneNumber string `json:"phone_number" gorm:"type:varchar(255)"`
}

type Post struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Title     string    `json:"title" gorm:"type:varchar(255)"`
	Content   string    `json:"content"`
	Image     string    `json:"image" gorm:"type:varchar(255);default:'/static/img/placeholder-group.png'"`
	Date      time.Time `json:"date"`
	AuthorID  uint      `json:"author_id"`
	Author    User      `gorm:"foreignKey:AuthorID" json:"author"`
	Published bool      `gorm:"default:False" json:"public"`
	External  bool      `gorm:"default:False" json:"external"`
	Comments  []Comment `gorm:"foreignKey:PostID;constraint:OnDelete:CASCADE;" json:"comments"`
}

type PostFilter struct {
	Search        string
	SearchContent bool
	PublishedOnly bool
	ExternalOnly  bool
	DateMode      string
	Date          time.Time
	Sort          string
	Page          int
	PerPage       int
}

type ActivityLog struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	CreatedAt  time.Time `gorm:"index" json:"created_at"`
	ActorID    uint      `gorm:"index" json:"actor_id"`
	ActorName  string    `gorm:"type:varchar(255);not null" json:"actor_name"`
	EntityType string    `gorm:"type:varchar(32);index;not null" json:"entity_type"`
	EntityID   uint      `json:"entity_id"`
	Action     string    `gorm:"type:varchar(32);not null" json:"action"`
	Summary    string    `gorm:"type:varchar(255);not null" json:"summary"`
}

type ActivityFilter struct {
	Search     string
	EntityType string
	Page       int
	PerPage    int
}

// Sjaarsch van de dag
type SjaarschState struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	Day           string    `gorm:"type:varchar(10);not null" json:"day"`
	CurrentUserID uint      `gorm:"not null" json:"current_user_id"`
	RemainingIDs  string    `gorm:"type:text;not null" json:"remaining_ids"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type DailySjaarsch struct {
	User     *User
	Jaarclub *Group
}

type AdminStats struct {
	Users    int64
	Groups   int64
	Posts    int64
	Comments int64
	Polls    int64
	Promos   int64
}

type Comment struct {
	ID       uint      `gorm:"primaryKey" json:"id"`
	Content  string    `json:"content" gorm:"type:varchar(255);not null"`
	Date     time.Time `json:"date"`
	AuthorID uint      `json:"author_id"`
	Author   User      `gorm:"foreignKey:AuthorID;constraint:OnDelete:CASCADE;" json:"author"`
	PostID   uint      `json:"post_id"`
}

// PromoComment is a reaction placed in a promo popup. Promo comments live in
// their own table because post comments have a required foreign key to posts.
type PromoComment struct {
	ID       uint      `gorm:"primaryKey" json:"id"`
	Content  string    `json:"content" gorm:"type:varchar(128);not null"`
	Date     time.Time `json:"date"`
	AuthorID uint      `json:"author_id"`
	Author   User      `gorm:"foreignKey:AuthorID;constraint:OnDelete:CASCADE;" json:"author"`
	PromoID  uint      `json:"promo_id"`
	Promo    Promo     `gorm:"foreignKey:PromoID;constraint:OnDelete:CASCADE;" json:"-"`
}

type Menu struct {
	ID    uint      `gorm:"primaryKey" json:"id"`
	Date  time.Time `json:"date"`
	Name  string    `json:"name" gorm:"type:varchar(255)"`
	Basis string    `json:"basis" gorm:"type:varchar(255)"`
	Vlees string    `json:"vlees" gorm:"type:varchar(255)"`
	Vega  string    `json:"vega" gorm:"type:varchar(255)"`
	Toe   string    `json:"toe" gorm:"type:varchar(255)"`
}

type Poll struct {
	ID      uint         `gorm:"primaryKey" json:"id"`
	Title   string       `json:"title" gorm:"type:varchar(255)"`
	Options []PollOption `gorm:"foreignKey:PollID;constraint:OnDelete:CASCADE;" json:"options"`
	Active  bool         `json:"active" gorm:"default:False"`
}

type PollOption struct {
	ID        uint       `gorm:"primaryKey" json:"id"`
	PollID    uint       `json:"poll_id"`
	Poll      Poll       `gorm:"foreignKey:PollID" json:"poll"`
	Option    string     `json:"option" gorm:"type:varchar(255)"`
	Votes     []PollVote `gorm:"foreignKey:OptionID;constraint:OnDelete:CASCADE;" json:"votes"`
	VoteCount int        `json:"vote_count" gorm:"-"`
}

type PollVote struct {
	ID       uint       `gorm:"primaryKey" json:"id"`
	UserID   uint       `json:"user_id"`
	User     User       `gorm:"foreignKey:UserID" json:"user"`
	OptionID uint       `json:"option_id"`
	Option   PollOption `gorm:"foreignKey:OptionID" json:"option"`
	PollID   uint       `json:"poll_id"`
	Poll     Poll       `gorm:"foreignKey:PollID" json:"poll"`
}

type CalendarItem struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Title       string    `json:"title" gorm:"type:varchar(255)"`
	Description string    `json:"description" gorm:"type:varchar(255)"`
	StartDate   time.Time `json:"start_date"`
	EndDate     time.Time `json:"end_date"`
	Location    string    `json:"location" gorm:"type:varchar(255)"`
	GroupID     *uint     `gorm:"index" json:"group_id,omitempty"`
	Group       *Group    `gorm:"foreignKey:GroupID;constraint:OnDelete:SET NULL" json:"group,omitempty"`

	// AttendanceCounts and UserAttendance are calculated in the handler and not
	// stored in the database.
	GoingCount     int    `gorm:"-" json:"-"`
	MaybeCount     int    `gorm:"-" json:"-"`
	NotGoingCount  int    `gorm:"-" json:"-"`
	UserAttendance string `gorm:"-" json:"-"`
}

const (
	AttendanceGoing    = "going"
	AttendanceMaybe    = "maybe"
	AttendanceNotGoing = "not_going"
)

func ValidAttendanceStatus(status string) bool {
	switch status {
	case AttendanceGoing, AttendanceMaybe, AttendanceNotGoing:
		return true
	default:
		return false
	}
}

type CalendarAttendanceCounts struct {
	Going    int
	Maybe    int
	NotGoing int
}

type CalendarAttendance struct {
	CalendarItemID uint      `gorm:"primaryKey" json:"calendar_item_id"`
	UserID         uint      `gorm:"primaryKey" json:"user_id"`
	User           User      `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user"`
	Status         string    `gorm:"type:varchar(16);not null" json:"status"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type CalendarComment struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	CalendarItemID uint      `gorm:"index;not null" json:"calendar_item_id"`
	AuthorID       uint      `gorm:"not null" json:"author_id"`
	Author         User      `gorm:"foreignKey:AuthorID;constraint:OnDelete:CASCADE" json:"author"`
	Content        string    `gorm:"type:varchar(512);not null" json:"content"`
	Date           time.Time `json:"date"`
}

type CalendarReminder struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	CalendarItemID uint      `gorm:"uniqueIndex:idx_calendar_reminder;not null" json:"calendar_item_id"`
	UserID         uint      `gorm:"uniqueIndex:idx_calendar_reminder;not null" json:"user_id"`
	Kind           string    `gorm:"type:varchar(16);uniqueIndex:idx_calendar_reminder;not null" json:"kind"`
	SentAt         time.Time `json:"sent_at"`
}

type Promo struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Title       string    `json:"title" gorm:"type:varchar(255)"`
	Description string    `json:"description" gorm:"type:varchar(255)"`
	Image       string    `json:"image" gorm:"type:varchar(255);default:'/static/img/placeholder-group.png'"`
	StartDate   time.Time `json:"start_date"`
	EndDate     time.Time `json:"end_date"`
}

type UserStore interface {
	CreateUser(username string, password string) error
	GetUser(username string) (*User, error)
	GetUserById(userId string) (*User, error)
	SearchUsers(search string) (*[]User, error)
	SearchDirectory(search string) (*[]DirectoryEntry, error)
	GetUsersByJaarlaag(index int) (*UserCohort, error)
	PatchUser(user User) error
	DeleteUser(userId string) error
}

type SessionStore interface {
	CreateSession(session *Session) (*Session, error)
	GetUserFromSession(sessionID string, userID string) (*User, error)
}

type PasswordResetStore interface {
	CreatePasswordResetToken(userID uint, tokenHash string, expiresAt time.Time) error
	ValidatePasswordResetToken(tokenHash string) error
	ConsumePasswordResetToken(tokenHash string, newPasswordHash string) error
}

type GroupStore interface {
	CreateGroup(group *Group) error
	GetGroupsByType(groupType string) (*[]Group, error)
	GetGroup(groupId string) (*Group, error)
	GetJaarclubs(jaarlaag int) (*[]Group, error)
	GetCommissies() (*[]Group, error)
	GetSimilarGroups(group *Group) (*[]Group, string, error)
	GetAllGroups() (*[]Group, error)
	GetParentGroups() (*[]ParentGroup, error)
	GetParentGroup(childID uint) (*Group, error)
	GetChildGroups(parentID uint) (*[]Group, error)
	SaveGroup(group *Group, parentID uint) error
	DeleteGroup(groupId string) error
}

type GroupUserStore interface {
	AddUserToGroup(userId uint, groupId uint) error
	GetUsersByGroup(groupId string) (*[]User, error)
	GetGroupsByUser(userId string) (*[]Group, error)
	GetGroupUserByUser(userId string) (*[]GroupUser, error)
	GetGroupUserByGroup(groupId string) (*[]GroupUser, error)
	GetGroupUser(groupID uint, userID uint) (*GroupUser, error)
	CreateGroupUser(member *GroupUser) error
	UpdateGroupUser(member *GroupUser) error
	DeleteGroupUser(groupID uint, userID uint) error
	IsGroupChair(groupID uint, userID uint) (bool, error)
	IsGroupTreasurer(groupID uint, userID uint) (bool, error)
}

type MenuStore interface {
	GetMenu(id string) *Menu
	GetMenuRange(start int, length int) (*[]Menu, error)
	CreateMenu(menu *Menu) error
}

type PostStore interface {
	CreatePost(post *Post) error
	GetPost(id string) (*Post, error)
	GetPostsRange(start int, length int, admin bool, external bool) (*[]Post, error)
	GetAdminPosts(filter PostFilter) (*[]Post, int64, error)
	PatchPost(post Post) error
	SetPostVisibility(postId string, published bool, external bool) error
	DeletePost(postId string) error
}

type SjaarschStore interface {
	GetDailySjaarsch(day time.Time) (*DailySjaarsch, error)
	ResetDailySjaarsch(day time.Time) (*DailySjaarsch, error)
}

type ActivityStore interface {
	LogActivity(entry *ActivityLog) error
	GetActivities(filter ActivityFilter) (*[]ActivityLog, int64, error)
	GetRecentActivities(limit int) (*[]ActivityLog, error)
}

type StatsStore interface {
	GetAdminStats() (AdminStats, error)
}

type RecentComment struct {
	ID        uint      `json:"id"`
	Content   string    `json:"content"`
	Date      time.Time `json:"date"`
	AuthorID  uint      `json:"author_id"`
	FirstName string    `json:"first_name"`
	LastName  string    `json:"last_name"`
	Username  string    `json:"username"`
	PostID    uint      `json:"post_id"`
	PostTitle string    `json:"post_title"`
}

type CommentStore interface {
	CreateComment(comment *Comment) error
	GetCommentsByPost(postId string) (*[]Comment, error)
	GetRecentComments(limit int) (*[]RecentComment, error)
	GetComment(commentId string) (*Comment, error)
	DeleteComment(commentId string) error
}

type PromoCommentStore interface {
	CreatePromoComment(comment *PromoComment) error
	GetPromoComments(promoId string) (*[]PromoComment, error)
	GetPromoComment(commentId string) (*PromoComment, error)
	DeletePromoComment(commentId string) error
}

type PollStore interface {
	CreatePoll(poll *Poll) error
	GetPoll(pollId string) (*Poll, error)
	GetPolls() (*[]Poll, error)
	DeletePoll(pollId string) error
	PutPoll(poll Poll) error
	VotePoll(pollId uint, optionId uint, userId uint) error
	GetPollVotes(pollID uint, userID uint) (*Poll, bool)
	DeletePollVote(pollId uint, userId uint) error
	Activate(pollId string) error
	GetActivePoll() (*Poll, error)
}

type CalendarStore interface {
	CreateCalendarItem(item *CalendarItem) error
	UpdateCalendarItem(item *CalendarItem) error
	DeleteCalendarItem(id uint) error
	ListCalendarItems(limit int) ([]CalendarItem, error)
	GetCalendarItems(day int) (*[]CalendarItem, error)
	GetCalendarItem(id string) (*CalendarItem, error)
	GetUpcomingCalendarItems(from time.Time, limit int) ([]CalendarItem, error)
	GetCalendarItemsStartingBetween(from, to time.Time) ([]CalendarItem, error)
	GetCalendarItemsOverlapping(from, to time.Time) ([]CalendarItem, error)

	SetCalendarAttendance(eventID, userID uint, status string) error
	GetCalendarAttendances(eventID uint) (*[]CalendarAttendance, error)
	GetCalendarAttendanceCounts(eventIDs []uint) (map[uint]CalendarAttendanceCounts, error)
	GetCalendarAttendees(eventID uint) ([]User, error)

	CreateCalendarComment(comment *CalendarComment) error
	GetCalendarComments(eventID string) (*[]CalendarComment, error)
	GetCalendarComment(commentID string) (*CalendarComment, error)
	DeleteCalendarComment(commentID string) error

	HasCalendarReminder(eventID, userID uint, kind string) (bool, error)
	RecordCalendarReminder(reminder *CalendarReminder) error
}

type PromoStore interface {
	SavePromo(promo *Promo) error
	GetActivePromos() (*[]Promo, error)
	GetAllPromos() (*[]Promo, error)
	GetPromo(promoId string) (*Promo, error)
	PatchPromo(promo Promo) error
	DeletePromo(promoId string) error
	DeleteInactivePromos() error
}
