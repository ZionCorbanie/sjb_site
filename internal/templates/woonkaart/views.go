package woonkaart

import (
	"encoding/json"
	"fmt"
	"sort"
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
}

// MapPoint is a marker rendered on the OpenStreetMap map. Points that share
// the same coordinates are combined into one marker: a house or Sint Jansbrug
// marker keeps its own name and link, while all members living at that address
// are listed under Residents. Shared residential addresses without a house get
// a single member marker with all residents.
type MapPoint struct {
	ID        string        `json:"id"`
	Kind      string        `json:"kind"`
	Name      string        `json:"name"`
	URL       string        `json:"url,omitempty"`
	Latitude  float64       `json:"lat"`
	Longitude float64       `json:"lng"`
	Residents []MapResident `json:"residents,omitempty"`
}

// MapResident is a member shown on a map pin.
type MapResident struct {
	Name string `json:"name"`
	URL  string `json:"url,omitempty"`
}

type mapMember struct {
	pointID  string
	resident MapResident
}

type mapGroup struct {
	latitude  float64
	longitude float64
	location  *MapPoint
	members   []mapMember
}

// coordinateKey groups coordinates at roughly centimetre precision, matching
// how geocoded addresses for the same location are stored.
func coordinateKey(latitude, longitude float64) string {
	return fmt.Sprintf("%.7f,%.7f", latitude, longitude)
}

func locationRank(kind string) int {
	switch kind {
	case PointKindSintJansbrug:
		return 4
	case PointKindAmbassadorHouse:
		return 3
	case PointKindHouse:
		return 2
	default:
		return 1
	}
}

func memberGroupID(members []mapMember) string {
	if len(members) == 0 {
		return "members"
	}
	if len(members) == 1 {
		return members[0].pointID
	}
	ids := make([]string, len(members))
	for i, member := range members {
		ids[i] = strings.TrimPrefix(member.pointID, "member-")
	}
	return "members-" + strings.Join(ids, "-")
}

func woonkaartProfileEditURL(user *store.User) string {
	if user == nil {
		return "/webalmanak/leden"
	}
	return fmt.Sprintf("/webalmanak/leden/%d/edit", user.ID)
}

// NewPublicPageView builds the marker list from current members and houses.
func NewPublicPageView(members []store.User, houses []store.Group, now time.Time) PublicPageView {
	view := PublicPageView{}
	groups := make(map[string]*mapGroup)
	order := make([]string, 0)

	groupFor := func(latitude, longitude float64) *mapGroup {
		key := coordinateKey(latitude, longitude)
		group, ok := groups[key]
		if !ok {
			group = &mapGroup{latitude: latitude, longitude: longitude}
			groups[key] = group
			order = append(order, key)
		}
		return group
	}

	sjbGroup := groupFor(SintJansbrugLatitude, SintJansbrugLongitude)
	sjbGroup.location = &MapPoint{
		ID:        "sint-jansbrug",
		Kind:      PointKindSintJansbrug,
		Name:      SintJansbrugName,
		URL:       SintJansbrugURL,
		Latitude:  SintJansbrugLatitude,
		Longitude: SintJansbrugLongitude,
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
			continue
		}
		kind := PointKindHouse
		if house.House.AmbassadorHouse {
			kind = PointKindAmbassadorHouse
			view.AmbassadorHouseCount++
		} else {
			view.HouseCount++
		}
		point := &MapPoint{
			ID:        fmt.Sprintf("house-%d", house.ID),
			Kind:      kind,
			Name:      name,
			URL:       format.GroupLink(house.ID),
			Latitude:  *house.House.Latitude,
			Longitude: *house.House.Longitude,
		}
		group := groupFor(point.Latitude, point.Longitude)
		if group.location == nil || locationRank(point.Kind) > locationRank(group.location.Kind) {
			group.location = point
		}
	}

	for _, member := range members {
		if !isCurrentMember(member, now) {
			continue
		}
		if !validCoordinates(member.Latitude, member.Longitude) {
			continue
		}
		name := format.PersonNameOr(member.FirstName, member.LastName, member.Username)
		if name == "" {
			name = fmt.Sprintf("Lid #%d", member.ID)
		}
		view.MemberCount++
		group := groupFor(*member.Latitude, *member.Longitude)
		group.members = append(group.members, mapMember{
			pointID: fmt.Sprintf("member-%d", member.ID),
			resident: MapResident{
				Name: name,
				URL:  format.UserLink("/webalmanak/leden/", member.ID),
			},
		})
	}

	for _, key := range order {
		group := groups[key]
		groupID := memberGroupID(group.members)
		members := append([]mapMember(nil), group.members...)
		sort.SliceStable(members, func(i, j int) bool {
			return strings.ToLower(members[i].resident.Name) < strings.ToLower(members[j].resident.Name)
		})
		residents := make([]MapResident, 0, len(members))
		for _, member := range members {
			residents = append(residents, member.resident)
		}

		if group.location != nil {
			point := *group.location
			if len(residents) > 0 {
				point.Residents = residents
			}
			view.Points = append(view.Points, point)
			continue
		}
		if len(members) == 0 {
			continue
		}

		names := make([]string, len(members))
		for i, member := range members {
			names[i] = member.resident.Name
		}
		point := MapPoint{
			ID:        groupID,
			Kind:      PointKindMember,
			Name:      strings.Join(names, ", "),
			Latitude:  group.latitude,
			Longitude: group.longitude,
			Residents: residents,
		}
		if len(members) == 1 {
			point.URL = members[0].resident.URL
		}
		view.Points = append(view.Points, point)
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
