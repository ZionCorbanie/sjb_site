package woonkaart

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"sjb_site/internal/format"
	"sjb_site/internal/store"
)

const (
	SintJansbrugName      = "Sint Jansbrug"
	SintJansbrugURL       = "/pand"
	SintJansbrugLatitude  = 52.0093828
	SintJansbrugLongitude = 4.3580124

	PointKindMember          = "member"
	PointKindHouse           = "house"
	PointKindAmbassadorHouse = "ambassador_house"
	PointKindSintJansbrug    = "sint_jansbrug"
)

// PublicPageView contains everything the woonkaart page needs.
type PublicPageView struct {
	Points               []MapPoint
	PointsJSON           string
	MemberCount          int
	HouseCount           int
	AmbassadorHouseCount int
	UnlocatedMemberCount int
	UnlocatedHouseCount  int
}

// MapPoint is a marker rendered on the OpenStreetMap map.
type MapPoint struct {
	ID        string  `json:"id"`
	Kind      string  `json:"kind"`
	Name      string  `json:"name"`
	URL       string  `json:"url,omitempty"`
	Latitude  float64 `json:"lat"`
	Longitude float64 `json:"lng"`
}

// NewPublicPageView builds the marker list from current members and houses.
func NewPublicPageView(members []store.User, houses []store.Group, now time.Time) PublicPageView {
	view := PublicPageView{
		Points: []MapPoint{{
			ID:        "sint-jansbrug",
			Kind:      PointKindSintJansbrug,
			Name:      SintJansbrugName,
			URL:       SintJansbrugURL,
			Latitude:  SintJansbrugLatitude,
			Longitude: SintJansbrugLongitude,
		}},
	}

	for _, house := range houses {
		if house.GroupType != "huis" {
			continue
		}
		name := strings.TrimSpace(house.Name)
		if name == "" {
			name = "Huis"
		}
		if house.House == nil || !validCoordinates(house.House.Latitude, house.House.Longitude) {
			view.UnlocatedHouseCount++
			continue
		}
		kind := PointKindHouse
		if house.House.AmbassadorHouse {
			kind = PointKindAmbassadorHouse
			view.AmbassadorHouseCount++
		} else {
			view.HouseCount++
		}
		view.Points = append(view.Points, MapPoint{
			ID:        fmt.Sprintf("house-%d", house.ID),
			Kind:      kind,
			Name:      name,
			URL:       format.GroupLink(house.ID),
			Latitude:  *house.House.Latitude,
			Longitude: *house.House.Longitude,
		})
	}

	for _, member := range members {
		if !isCurrentMember(member, now) {
			continue
		}
		if !validCoordinates(member.Latitude, member.Longitude) {
			view.UnlocatedMemberCount++
			continue
		}
		name := format.PersonNameOr(member.FirstName, member.LastName, member.Username)
		if name == "" {
			name = fmt.Sprintf("Lid #%d", member.ID)
		}
		view.MemberCount++
		view.Points = append(view.Points, MapPoint{
			ID:        fmt.Sprintf("member-%d", member.ID),
			Kind:      PointKindMember,
			Name:      name,
			URL:       format.UserLink("/webalmanak/leden/", member.ID),
			Latitude:  *member.Latitude,
			Longitude: *member.Longitude,
		})
	}

	encoded, err := json.Marshal(view.Points)
	if err != nil {
		encoded = []byte("[]")
	}
	view.PointsJSON = string(encoded)
	return view
}

// isCurrentMember keeps current members and excludes old members and members
// whose membership has already ended.
func isCurrentMember(member store.User, now time.Time) bool {
	if member.UserType == "oud_lid" {
		return false
	}
	if !member.EndDate.IsZero() && !member.EndDate.After(now) {
		return false
	}
	return true
}

func validCoordinates(latitude, longitude *float64) bool {
	if latitude == nil || longitude == nil {
		return false
	}
	lat, lon := *latitude, *longitude
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return false
	}
	return lat != 0 || lon != 0
}

// MissingAddressDescription explains which members and houses cannot be
// placed on the map yet.
func (v PublicPageView) MissingAddressDescription() string {
	parts := make([]string, 0, 2)
	if v.UnlocatedMemberCount == 1 {
		parts = append(parts, "1 lid")
	} else if v.UnlocatedMemberCount > 1 {
		parts = append(parts, fmt.Sprintf("%d leden", v.UnlocatedMemberCount))
	}
	if v.UnlocatedHouseCount == 1 {
		parts = append(parts, "1 huis")
	} else if v.UnlocatedHouseCount > 1 {
		parts = append(parts, fmt.Sprintf("%d huizen", v.UnlocatedHouseCount))
	}
	if len(parts) == 0 {
		return ""
	}
	return "Nog niet alle adressen zijn bekend: " + strings.Join(parts, " en ") + " zonder volledig adres met coördinaten. Vul postcode, straatnaam en huisnummer in via je profiel of het groepsbeheer."
}
