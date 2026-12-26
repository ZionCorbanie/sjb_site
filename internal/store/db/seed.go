package db

import (
	"fmt"
	"log/slog"
	"sjb_site/internal/hash"
	"sjb_site/internal/store"
	"time"

	"gorm.io/gorm"
)

const (
	defaultUserImage  = "/static/img/placeholder-150x150.png"
	defaultGroupImage = "/static/img/placeholder-group.png"
)

// SeedDev fills a development database with sample data for every content
// table. Missing seed users and memberships are added even when other users
// already exist. It is safe to run on every startup because entries are looked
// up before they are created.
func SeedDev(db *gorm.DB, passwordHash hash.PasswordHash) error {
	now := time.Now()

	users, err := seedUsers(db, passwordHash, now)
	if err != nil {
		return err
	}

	groups, err := seedGroups(db, now)
	if err != nil {
		return err
	}

	if err := seedGroupUsers(db, groups, users); err != nil {
		return err
	}

	if err := seedRoles(db, groups); err != nil {
		return err
	}

	if err := seedParents(db, users); err != nil {
		return err
	}

	posts, err := seedPosts(db, users, now)
	if err != nil {
		return err
	}

	if err := seedComments(db, posts, users, now); err != nil {
		return err
	}

	if err := seedMenus(db, now); err != nil {
		return err
	}

	if err := seedPolls(db, users); err != nil {
		return err
	}

	if err := seedPromos(db, now); err != nil {
		return err
	}

	if err := seedCalendarItems(db, now); err != nil {
		return err
	}

	if err := seedAfschrijfResources(db); err != nil {
		return err
	}

	slog.Info("Development seed data is ready")
	return nil
}

func seedAfschrijfResources(db *gorm.DB) error {
	var count int64
	if err := db.Model(&store.AfschrijfResource{}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	resources := []store.AfschrijfResource{
		{Name: "Achterzaal", Active: true},
		{Name: "Benedenzaal", Active: true},
		{Name: "Vergaderruimte", Active: true},
		{Name: "Keuken", Active: true},
		{Name: "Eetzaal", Active: true},
		{Name: "Achterzaaltap", Active: true},
		{Name: "Tapinstallatie benedenzaal", Active: true},
		{Name: "Beamer 1", Active: true},
		{Name: "Beamer 2", Active: true},
		{Name: "Busje", Active: true},
		{Name: "Speakers", Active: true},
	}
	return db.Create(&resources).Error
}

func float64Ptr(value float64) *float64 {
	return &value
}

func seedUsers(db *gorm.DB, passwordHash hash.PasswordHash, now time.Time) ([]store.User, error) {
	loc := now.Location()
	year := now.Year()

	accounts := []struct {
		username    string
		password    string
		email       string
		first       string
		last        string
		userType    string
		yearsAgo    int
		phone       string
		adres       string
		postalCode  string
		street      string
		houseNumber string
		latitude    float64
		longitude   float64
	}{
		{"admin", "admin123", "admin@sjb.local", "Beheerder", "Sint Jansbrug", "admin", 1, "06-11000001", "Schiekade 21, Delft", "2627 BL", "Schiekade", "21", 51.9919295, 4.3704446},
		{"lid", "lid123", "lid@sjb.local", "Jan", "Jansen", "lid", 1, "06-11000002", "Koornmarkt 12, Delft", "2611 EE", "Koornmarkt", "12", 52.0088796, 4.3599036},
		{"lotte", "lotte123", "lotte@sjb.local", "Lotte", "de Vries", "lid", 2, "06-11000003", "Wippolder 34, Delft", "2628 VC", "Wippolderstraat", "34", 52.0082618, 4.3780290},
		{"oudlid", "oudlid123", "oudlid@sjb.local", "Oud", "Lid", "oud_lid", 5, "06-11000004", "Voorstraat 17, Delft", "2611 JJ", "Voorstraat", "17", 52.0133739, 4.3559839},
		{"sanne.bakker", "lid123", "sanne.bakker@sjb.local", "Sanne", "Bakker", "lid", 0, "06-11000005", "Markt 5, Delft", "2611 GP", "Markt", "5", 52.0114288, 4.3579742},
		{"daan.visser", "lid123", "daan.visser@sjb.local", "Daan", "Visser", "lid", 0, "06-11000006", "Nieuwe Langendijk 8, Delft", "2611 VK", "Nieuwe Langendijk", "8", 52.0127639, 4.3624532},
		{"emma.smit", "lid123", "emma.smit@sjb.local", "Emma", "Smit", "lid", 0, "06-11000007", "Brabantse Turfmarkt 19, Delft", "2611 CL", "Brabantse Turfmarkt", "19", 52.0093958, 4.3609714},
		{"lucas.meijer", "lid123", "lucas.meijer@sjb.local", "Lucas", "Meijer", "lid", 0, "06-11000008", "Voldersgracht 4, Delft", "2611 ET", "Voldersgracht", "4", 52.0118271, 4.3580072},
		{"noa.deboer", "lid123", "noa.deboer@sjb.local", "Noa", "de Boer", "lid", 0, "06-11000009", "Choorstraat 11, Delft", "2611 JD", "Choorstraat", "11", 52.0128493, 4.3575837},
		{"sem.vandijk", "lid123", "sem.vandijk@sjb.local", "Sem", "van Dijk", "lid", 1, "06-11000010", "Burgwal 27, Delft", "2611 GG", "Burgwal", "27", 52.0110475, 4.3611937},
		{"fleur.jansen", "lid123", "fleur.jansen@sjb.local", "Fleur", "Jansen", "lid", 1, "06-11000011", "Oude Langendijk 15, Delft", "2611 GK", "Oude Langendijk", "15", 52.0111829, 4.3593274},
		{"thomas.mulder", "lid123", "thomas.mulder@sjb.local", "Thomas", "Mulder", "lid", 1, "06-11000012", "Hippolytusbuurt 9, Delft", "2611 HN", "Hippolytusbuurt", "9", 52.0121400, 4.3572389},
		{"iris.degroot", "lid123", "iris.degroot@sjb.local", "Iris", "de Groot", "lid", 1, "06-11000013", "Vlamingstraat 22, Delft", "2611 KW", "Vlamingstraat", "22", 52.0131631, 4.3610470},
		{"ruben.bos", "lid123", "ruben.bos@sjb.local", "Ruben", "Bos", "lid", 1, "06-11000014", "Kromstraat 6, Delft", "2611 ER", "Kromstraat", "6", 52.0105549, 4.3588239},
		{"floor.hendriks", "lid123", "floor.hendriks@sjb.local", "Floor", "Hendriks", "lid", 2, "06-11000015", "Papenstraat 3, Delft", "2611 JC", "Papenstraat", "3", 52.0127768, 4.3579451},
		{"jesse.vanleeuwen", "lid123", "jesse.vanleeuwen@sjb.local", "Jesse", "van Leeuwen", "lid", 2, "06-11000016", "Molslaan 40, Delft", "2611 RM", "Molslaan", "40", 52.0105875, 4.3618592},
		{"maaike.schouten", "lid123", "maaike.schouten@sjb.local", "Maaike", "Schouten", "lid", 2, "06-11000017", "Oude Delft 50-52, Delft", "2611 CD", "Oude Delft", "50-52", 52.0093828, 4.3580124},
		{"niels.kok", "lid123", "niels.kok@sjb.local", "Niels", "Kok", "lid", 2, "06-11000018", "Sint Agathaplein 2, Delft", "2611 HR", "Sint Agathaplein", "2", 52.0120805, 4.3548585},
		{"laura.willems", "lid123", "laura.willems@sjb.local", "Laura", "Willems", "lid", 3, "06-11000019", "Zuidwal 30, Delft", "2611 DD", "Zuidwal", "30", 52.0084932, 4.3642578},
		{"bram.vandenberg", "lid123", "bram.vandenberg@sjb.local", "Bram", "van den Berg", "lid", 3, "06-11000020", "Noordeinde 14, Delft", "2611 KH", "Noordeinde", "14", 52.0158324, 4.3530195},
		{"anna.dewit", "lid123", "anna.dewit@sjb.local", "Anna", "de Wit", "lid", 3, "06-11000021", "Oude Delft 50-52, Delft", "2611 CD", "Oude Delft", "50-52", 52.0093828, 4.3580124},
		{"koen.vermeulen", "lid123", "koen.vermeulen@sjb.local", "Koen", "Vermeulen", "lid", 3, "06-11000022", "Oude Delft 50-52, Delft", "2611 CD", "Oude Delft", "50-52", 52.0093828, 4.3580124},
		{"sophie.kuipers", "lid123", "sophie.kuipers@sjb.local", "Sophie", "Kuipers", "oud_lid", 4, "06-11000023", "Achterom 7, Delft", "2611 PM", "Achterom", "7", 52.0070215, 4.3622204},
		{"tim.vos", "lid123", "tim.vos@sjb.local", "Tim", "Vos", "oud_lid", 4, "06-11000024", "Oude Delft 50-52, Delft", "2611 CD", "Oude Delft", "50-52", 52.0093828, 4.3580124},
		{"eva.peters", "lid123", "eva.peters@sjb.local", "Eva", "Peters", "oud_lid", 4, "06-11000025", "Oude Delft 50-52, Delft", "2611 CD", "Oude Delft", "50-52", 52.0093828, 4.3580124},
		{"max.vandam", "lid123", "max.vandam@sjb.local", "Max", "van Dam", "oud_lid", 5, "06-11000026", "Kerkstraat 18, Delft", "2611 GX", "Kerkstraat", "18", 52.0126095, 4.3608546},
		{"julia.romeijn", "lid123", "julia.romeijn@sjb.local", "Julia", "Romeijn", "oud_lid", 5, "06-11000027", "Raamstraat 5, Delft", "2613 RV", "Raamstraat", "5", 52.0062160, 4.3549019},
	}

	passwordHashes := make(map[string]string)
	for _, account := range accounts {
		var existing store.User
		result := db.Where("username = ?", account.username).Limit(1).Find(&existing)
		if result.Error != nil {
			return nil, result.Error
		}
		if result.RowsAffected > 0 {
			// Fill the structured address and coordinates for development
			// databases seeded before the woonkaart fields existed.
			if existing.PostalCode == "" && existing.Street == "" && existing.HouseNumber == "" &&
				existing.Latitude == nil && existing.Longitude == nil &&
				existing.Adres == account.adres && account.street != "" {
				if err := db.Model(&store.User{}).Where("id = ?", existing.ID).Updates(map[string]any{
					"postal_code":  account.postalCode,
					"street":       account.street,
					"house_number": account.houseNumber,
					"latitude":     account.latitude,
					"longitude":    account.longitude,
				}).Error; err != nil {
					return nil, err
				}
			}
			continue
		}

		hashed, ok := passwordHashes[account.password]
		if !ok {
			generated, err := passwordHash.GenerateFromPassword(account.password)
			if err != nil {
				return nil, err
			}
			passwordHashes[account.password] = generated
			hashed = generated
		}

		startDate := time.Date(year-account.yearsAgo, time.October, 1, 0, 0, 0, 0, loc)
		user := store.User{
			Email:       account.email,
			Password:    hashed,
			Username:    account.username,
			FirstName:   account.first,
			LastName:    account.last,
			StartDate:   startDate,
			UserType:    account.userType,
			Adres:       account.adres,
			PostalCode:  account.postalCode,
			Street:      account.street,
			HouseNumber: account.houseNumber,
			Latitude:    float64Ptr(account.latitude),
			Longitude:   float64Ptr(account.longitude),
			PhoneNumber: account.phone,
			Image:       defaultUserImage,
		}
		if account.userType == "oud_lid" {
			user.EndDate = startDate.AddDate(4, 0, 0)
		}

		if err := db.Create(&user).Error; err != nil {
			return nil, err
		}
	}

	var users []store.User
	if err := db.Order("id ASC").Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

func ensureGroup(db *gorm.DB, group *store.Group) (*store.Group, error) {
	if group.Prefix == "" {
		group.Prefix = store.DefaultGroupPrefix(group.GroupType)
	}
	var existing store.Group
	result := db.Preload("House").Where("name = ? AND group_type = ?", group.Name, group.GroupType).Limit(1).Find(&existing)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected > 0 {
		if existing.Prefix == "" && group.Prefix != "" {
			if err := db.Model(&existing).Update("prefix", group.Prefix).Error; err != nil {
				return nil, err
			}
			existing.Prefix = group.Prefix
		}
		if group.GroupType == "huis" && group.House != nil {
			if existing.House == nil {
				house := *group.House
				house.GroupID = existing.ID
				if house.Latitude != nil {
					house.Latitude = float64Ptr(*house.Latitude)
				}
				if house.Longitude != nil {
					house.Longitude = float64Ptr(*house.Longitude)
				}
				if err := db.Create(&house).Error; err != nil {
					return nil, err
				}
				existing.House = &house
			} else if existing.House.PostalCode == "" && existing.House.Street == "" && existing.House.HouseNumber == "" {
				if err := db.Model(existing.House).Updates(map[string]any{
					"ambassador_house": group.House.AmbassadorHouse,
					"postal_code":      group.House.PostalCode,
					"street":           group.House.Street,
					"house_number":     group.House.HouseNumber,
					"latitude":         group.House.Latitude,
					"longitude":        group.House.Longitude,
				}).Error; err != nil {
					return nil, err
				}
				existing.House.AmbassadorHouse = group.House.AmbassadorHouse
				existing.House.PostalCode = group.House.PostalCode
				existing.House.Street = group.House.Street
				existing.House.HouseNumber = group.House.HouseNumber
				existing.House.Latitude = group.House.Latitude
				existing.House.Longitude = group.House.Longitude
			}
		}
		return &existing, nil
	}
	if err := db.Omit("House").Create(group).Error; err != nil {
		return nil, err
	}
	if group.GroupType == "huis" && group.House != nil {
		group.House.GroupID = group.ID
		if err := db.Omit("Group").Create(group.House).Error; err != nil {
			return nil, err
		}
	}
	return group, nil
}

func ensureParentGroup(db *gorm.DB, parentID, childID uint) error {
	var count int64
	if err := db.Model(&store.ParentGroup{}).
		Where("parent_id = ? AND child_id = ?", parentID, childID).
		Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	return db.Create(&store.ParentGroup{ParentID: parentID, ChildID: childID}).Error
}

func seedGroups(db *gorm.DB, now time.Time) (map[string]*store.Group, error) {
	loc := now.Location()
	year := now.Year()

	groupSpecs := []store.Group{
		{
			Name:        "Feestcommissie",
			GroupType:   "overkoepelend",
			StartDate:   now.AddDate(-2, 0, 0),
			Email:       "feest@sjb.local",
			Description: "Overkoepelende commissie voor alle feesten en borrels van Sint Jansbrug.",
			Image:       defaultGroupImage,
		},
		{
			Name:        "Feestcommissie 2025-2026",
			GroupType:   "commissie",
			StartDate:   now.AddDate(0, -3, 0),
			Email:       "feest@sjb.local",
			Website:     "https://sjb.local/feest",
			Description: "Wij organiseren de borrels, feestavonden en het lustrum van het jaar.",
			Image:       defaultGroupImage,
		},
		{
			Name:        "Feestcommissie 2024-2025",
			GroupType:   "commissie",
			StartDate:   now.AddDate(-1, -3, 0),
			EndDate:     now.AddDate(0, -3, 0),
			Email:       "feest@sjb.local",
			Description: "De vorige editie van de feestcommissie.",
			Image:       defaultGroupImage,
		},
		{
			Name:        "Activiteitencommissie",
			GroupType:   "commissie",
			StartDate:   now.AddDate(0, -4, 0),
			Email:       "activiteiten@sjb.local",
			Description: "Van pubquiz tot filmavond: wij zorgen voor afwisseling op de agenda.",
			Image:       defaultGroupImage,
		},
		{
			Name:        "Redactiecommissie",
			GroupType:   "commissie",
			StartDate:   now.AddDate(0, -2, 0),
			Email:       "redactie@sjb.local",
			Website:     "https://sjb.local/redactie",
			Description: "Wij schrijven de nieuwsberichten en houden de website up-to-date.",
			Image:       defaultGroupImage,
		},
		{
			Name:        "Bestuur 2026",
			GroupType:   "bestuur",
			StartDate:   now.AddDate(0, -6, 0),
			Email:       "bestuur@sjb.local",
			Description: "Het huidige bestuur van D.S.V. Sint Jansbrug.",
			Image:       defaultGroupImage,
		},
		{
			Name:        "Bestuur 2025",
			GroupType:   "bestuur",
			StartDate:   now.AddDate(-1, -6, 0),
			EndDate:     now.AddDate(0, -6, 0),
			Description: "Het vorige bestuur van D.S.V. Sint Jansbrug.",
			Image:       defaultGroupImage,
		},
		{
			Name:        "De Vroege Vogels",
			GroupType:   "jaarclub",
			StartDate:   time.Date(year-1, 9, 1, 0, 0, 0, 0, loc),
			Description: "Jaarclub van het studiejaar met de vroegste borrels.",
			Image:       defaultGroupImage,
		},
		{
			Name:        "De Late Uilen",
			GroupType:   "jaarclub",
			StartDate:   time.Date(year-1, 9, 1, 0, 0, 0, 0, loc),
			Description: "Jaarclub die pas na middernacht goed wakker wordt.",
			Image:       defaultGroupImage,
		},
		{
			Name:        "De Oude Garde",
			GroupType:   "jaarclub",
			StartDate:   time.Date(year-2, 9, 1, 0, 0, 0, 0, loc),
			Description: "Jaarclub van twee jaar geleden.",
			Image:       defaultGroupImage,
		},
		{
			Name:        "De Jonge Honden",
			GroupType:   "jaarclub",
			StartDate:   time.Date(year, 9, 1, 0, 0, 0, 0, loc),
			Description: "Jaarclub van de nieuwste lichting die altijd vooraan staat bij de borrel.",
			Image:       defaultGroupImage,
		},
		{
			Name:        "De Stille Genieters",
			GroupType:   "jaarclub",
			StartDate:   time.Date(year, 9, 1, 0, 0, 0, 0, loc),
			Description: "Jaarclub die vooral geniet van een rustige avond op Oele.",
			Image:       defaultGroupImage,
		},
		{
			Name:        "De Zwarte Zwanen",
			GroupType:   "jaarclub",
			StartDate:   time.Date(year-3, 9, 1, 0, 0, 0, 0, loc),
			Description: "Jaarclub van drie jaar geleden met een eigen traditie.",
			Image:       defaultGroupImage,
		},
		{
			Name:        "De Blauwe Reigers",
			GroupType:   "jaarclub",
			StartDate:   time.Date(year-4, 9, 1, 0, 0, 0, 0, loc),
			Description: "Jaarclub van vier jaar geleden die elkaar nog steeds ziet.",
			Image:       defaultGroupImage,
		},
		{
			Name:        "De Grijze Wolven",
			GroupType:   "jaarclub",
			StartDate:   time.Date(year-5, 9, 1, 0, 0, 0, 0, loc),
			Description: "Jaarclub van vijf jaar geleden en inmiddels oud-leden.",
			Image:       defaultGroupImage,
		},
		{
			Name:        "Gilde der Kroegtijgers",
			GroupType:   "gilde",
			StartDate:   now.AddDate(-2, 0, 0),
			Description: "Het gilde dat de mooiste verhalen uit het pand verzamelt.",
			Image:       defaultGroupImage,
		},
		{
			Name:        "Huis aan de Oude Delft",
			GroupType:   "huis",
			StartDate:   now.AddDate(-2, 0, 0),
			Description: "Bewoners van het huis aan de Oude Delft.",
			Image:       defaultGroupImage,
			House: &store.House{
				PostalCode:      "2611 BC",
				Street:          "Oude Delft",
				HouseNumber:     "71B",
				Latitude:        float64Ptr(52.0083074),
				Longitude:       float64Ptr(4.3583609),
				AmbassadorHouse: false,
			},
		},
		{
			Name:        "Fort Fox",
			GroupType:   "huis",
			StartDate:   now.AddDate(-2, 0, 0),
			Description: "Het bekende ambassadeurshuis naast de sociëteit.",
			Image:       defaultGroupImage,
			House: &store.House{
				PostalCode:      "2611 CD",
				Street:          "Oude Delft",
				HouseNumber:     "54",
				Latitude:        float64Ptr(52.0094827),
				Longitude:       float64Ptr(4.3579335),
				AmbassadorHouse: true,
			},
		},
		{
			Name:        "Werkgroep Website",
			GroupType:   "werkgroep",
			StartDate:   now.AddDate(-1, 0, 0),
			Description: "Wij bouwen en onderhouden de website van de vereniging.",
			Image:       defaultGroupImage,
		},
		{
			Name:        "Werkgroep Feest",
			GroupType:   "werkgroep",
			StartDate:   now.AddDate(0, -6, 0),
			Description: "Tijdelijke werkgroep voor de voorbereiding van het lustrumfeest.",
			Image:       defaultGroupImage,
		},
		{
			Name:        "Barploeg Vrijdag",
			GroupType:   "barploeg",
			StartDate:   now.AddDate(-1, 0, 0),
			Description: "De barploeg die op vrijdagavond achter de tap staat.",
			Image:       defaultGroupImage,
		},
		{
			Name:        "Leukotheia",
			GroupType:   "ondervereniging",
			StartDate:   now.AddDate(-2, 0, 0),
			Description: "De zeilondervereniging van Sint Jansbrug: trainingen, wedstrijden en gezellige zeilweekenden.",
			Image:       defaultGroupImage,
		},
		{
			Name:        "Rongo",
			GroupType:   "ondervereniging",
			StartDate:   now.AddDate(-1, 0, 0),
			Description: "Voetbalplezier voor elk niveau: van fanatieke wedstrijden tot de gezellige derde helft.",
			Image:       defaultGroupImage,
		},
		{
			Name:        "Valerius",
			GroupType:   "ondervereniging",
			StartDate:   now.AddDate(-1, -3, 0),
			Description: "Muziek maken, jammen en optreden met leden van de vereniging.",
			Image:       defaultGroupImage,
		},
	}

	groups := make(map[string]*store.Group, len(groupSpecs))
	for i := range groupSpecs {
		group, err := ensureGroup(db, &groupSpecs[i])
		if err != nil {
			return nil, err
		}
		groups[group.Name] = group
	}

	if err := ensureParentGroup(db, groups["Feestcommissie"].ID, groups["Feestcommissie 2025-2026"].ID); err != nil {
		return nil, err
	}
	if err := ensureParentGroup(db, groups["Feestcommissie"].ID, groups["Feestcommissie 2024-2025"].ID); err != nil {
		return nil, err
	}

	return groups, nil
}

func ensureGroupUser(db *gorm.DB, groupID, userID uint, status, title, function string) error {
	var count int64
	if err := db.Model(&store.GroupUser{}).
		Where("group_id = ? AND user_id = ?", groupID, userID).
		Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	groupUser := store.GroupUser{
		GroupID:  groupID,
		UserID:   userID,
		Status:   status,
		Title:    title,
		Function: function,
	}
	if function == "" {
		return db.Omit("Function").Create(&groupUser).Error
	}
	return db.Create(&groupUser).Error
}

func seedGroupUsers(db *gorm.DB, groups map[string]*store.Group, users []store.User) error {
	if len(users) == 0 || len(groups) == 0 {
		return nil
	}

	userByUsername := make(map[string]store.User, len(users))
	for _, user := range users {
		userByUsername[user.Username] = user
	}

	type membership struct {
		username string
		status   string
		title    string
		function string
	}

	memberships := map[string][]membership{
		"Feestcommissie 2025-2026": {
			{"sanne.bakker", "lid", "Voorzitter", "voorzitter"},
			{"daan.visser", "lid", "Secretaris", "secretaris"},
			{"sem.vandijk", "lid", "Penningmeester", "penningmeester"},
			{"fleur.jansen", "lid", "Lid", ""},
			{"thomas.mulder", "lid", "Lid", ""},
			{"noa.deboer", "meeloper", "Meeloper", ""},
		},
		"Feestcommissie 2024-2025": {
			{"iris.degroot", "oud_lid", "Voorzitter", "voorzitter"},
			{"ruben.bos", "oud_lid", "Secretaris", "secretaris"},
			{"floor.hendriks", "oud_lid", "Penningmeester", "penningmeester"},
			{"jesse.vanleeuwen", "oud_lid", "Lid", ""},
			{"maaike.schouten", "oud_lid", "Lid", ""},
		},
		"Activiteitencommissie": {
			{"niels.kok", "lid", "Voorzitter", "voorzitter"},
			{"laura.willems", "lid", "Secretaris", "secretaris"},
			{"bram.vandenberg", "lid", "Penningmeester", "penningmeester"},
			{"emma.smit", "lid", "Lid", ""},
			{"fleur.jansen", "lid", "Lid", ""},
			{"sophie.kuipers", "oud_lid", "Oud-lid", ""},
			{"koen.vermeulen", "meeloper", "Meeloper", ""},
		},
		"Redactiecommissie": {
			{"anna.dewit", "lid", "Voorzitter", "voorzitter"},
			{"noa.deboer", "lid", "Secretaris", "secretaris"},
			{"thomas.mulder", "lid", "Lid", ""},
			{"lucas.meijer", "lid", "Lid", ""},
			{"oudlid", "oud_lid", "Oud-redacteur", ""},
			{"julia.romeijn", "oud_lid", "Oud-redacteur", ""},
			{"eva.peters", "meeloper", "Meeloper", ""},
		},
		"Bestuur 2026": {
			{"lotte", "lid", "Voorzitter", "voorzitter"},
			{"fleur.jansen", "lid", "Secretaris", "secretaris"},
			{"sem.vandijk", "lid", "Penningmeester", "penningmeester"},
			{"koen.vermeulen", "lid", "Commissaris", ""},
			{"jesse.vanleeuwen", "lid", "Commissaris", ""},
		},
		"Bestuur 2025": {
			{"floor.hendriks", "oud_lid", "Voorzitter", "voorzitter"},
			{"niels.kok", "oud_lid", "Secretaris", "secretaris"},
			{"laura.willems", "oud_lid", "Penningmeester", "penningmeester"},
			{"bram.vandenberg", "oud_lid", "Commissaris", ""},
			{"maaike.schouten", "oud_lid", "Commissaris", ""},
		},
		"De Vroege Vogels": {
			{"admin", "lid", "Lid", ""},
			{"lid", "lid", "Lid", ""},
			{"sem.vandijk", "lid", "Lid", ""},
			{"thomas.mulder", "lid", "Lid", ""},
		},
		"De Late Uilen": {
			{"fleur.jansen", "lid", "Lid", ""},
			{"iris.degroot", "lid", "Lid", ""},
			{"ruben.bos", "lid", "Lid", ""},
		},
		"De Oude Garde": {
			{"lotte", "lid", "Lid", ""},
			{"floor.hendriks", "lid", "Lid", ""},
			{"jesse.vanleeuwen", "lid", "Lid", ""},
			{"maaike.schouten", "lid", "Lid", ""},
			{"niels.kok", "lid", "Lid", ""},
		},
		"De Jonge Honden": {
			{"sanne.bakker", "lid", "Lid", ""},
			{"daan.visser", "lid", "Lid", ""},
			{"emma.smit", "lid", "Lid", ""},
		},
		"De Stille Genieters": {
			{"lucas.meijer", "lid", "Lid", ""},
			{"noa.deboer", "lid", "Lid", ""},
		},
		"De Zwarte Zwanen": {
			{"laura.willems", "lid", "Lid", ""},
			{"bram.vandenberg", "lid", "Lid", ""},
			{"anna.dewit", "lid", "Lid", ""},
			{"koen.vermeulen", "lid", "Lid", ""},
		},
		"De Blauwe Reigers": {
			{"sophie.kuipers", "oud_lid", "Oud-lid", ""},
			{"tim.vos", "oud_lid", "Oud-lid", ""},
			{"eva.peters", "oud_lid", "Oud-lid", ""},
		},
		"De Grijze Wolven": {
			{"oudlid", "oud_lid", "Oud-lid", ""},
			{"max.vandam", "oud_lid", "Oud-lid", ""},
			{"julia.romeijn", "oud_lid", "Oud-lid", ""},
		},
		"Gilde der Kroegtijgers": {
			{"bram.vandenberg", "lid", "Voorzitter", "voorzitter"},
			{"koen.vermeulen", "lid", "Secretaris", "secretaris"},
			{"daan.visser", "lid", "Lid", ""},
			{"jesse.vanleeuwen", "lid", "Lid", ""},
			{"max.vandam", "oud_lid", "Oud-gildebroeder", ""},
			{"tim.vos", "oud_lid", "Oud-lid", ""},
		},
		"Huis aan de Oude Delft": {
			{"anna.dewit", "lid", "Huisoudste", ""},
			{"maaike.schouten", "lid", "Bewoner", ""},
			{"koen.vermeulen", "lid", "Bewoner", ""},
			{"tim.vos", "oud_lid", "Oud-bewoner", ""},
			{"eva.peters", "lid", "Bewoner", ""},
		},
		"Fort Fox": {
			{"sanne.bakker", "lid", "Huisoudste", ""},
			{"daan.visser", "lid", "Bewoner", ""},
			{"emma.smit", "lid", "Bewoner", ""},
			{"lucas.meijer", "lid", "Bewoner", ""},
		},
		"Werkgroep Website": {
			{"noa.deboer", "lid", "Lid", ""},
			{"lucas.meijer", "lid", "Lid", ""},
			{"anna.dewit", "lid", "Lid", ""},
			{"sanne.bakker", "lid", "Lid", ""},
		},
		"Werkgroep Feest": {
			{"emma.smit", "lid", "Lid", ""},
			{"daan.visser", "lid", "Lid", ""},
			{"fleur.jansen", "lid", "Lid", ""},
			{"noa.deboer", "lid", "Lid", ""},
		},
		"Barploeg Vrijdag": {
			{"thomas.mulder", "lid", "Barmedewerker", ""},
			{"ruben.bos", "lid", "Barmedewerker", ""},
			{"niels.kok", "lid", "Barmedewerker", ""},
			{"jesse.vanleeuwen", "lid", "Barmedewerker", ""},
		},
		"Leukotheia": {
			{"lotte", "lid", "Voorzitter", "voorzitter"},
			{"ruben.bos", "lid", "Lid", ""},
			{"eva.peters", "oud_lid", "Oud-lid", ""},
		},
		"Rongo": {
			{"daan.visser", "lid", "Voorzitter", "voorzitter"},
			{"thomas.mulder", "lid", "Lid", ""},
			{"sem.vandijk", "meeloper", "Meeloper", ""},
		},
		"Valerius": {
			{"noa.deboer", "lid", "Voorzitter", "voorzitter"},
			{"iris.degroot", "lid", "Lid", ""},
		},
	}

	groupOrder := []string{
		"Feestcommissie 2025-2026",
		"Feestcommissie 2024-2025",
		"Activiteitencommissie",
		"Redactiecommissie",
		"Bestuur 2026",
		"Bestuur 2025",
		"De Vroege Vogels",
		"De Late Uilen",
		"De Oude Garde",
		"De Jonge Honden",
		"De Stille Genieters",
		"De Zwarte Zwanen",
		"De Blauwe Reigers",
		"De Grijze Wolven",
		"Gilde der Kroegtijgers",
		"Huis aan de Oude Delft",
		"Fort Fox",
		"Werkgroep Website",
		"Werkgroep Feest",
		"Barploeg Vrijdag",
		"Leukotheia",
		"Rongo",
		"Valerius",
	}

	for _, groupName := range groupOrder {
		group := groups[groupName]
		if group == nil {
			continue
		}
		for _, member := range memberships[groupName] {
			user, ok := userByUsername[member.username]
			if !ok {
				return fmt.Errorf("seed group user: unknown user %q for group %q", member.username, groupName)
			}
			if err := ensureGroupUser(db, group.ID, user.ID, member.status, member.title, member.function); err != nil {
				return err
			}
		}
	}
	return nil
}

func seedRoles(db *gorm.DB, groups map[string]*store.Group) error {
	var role store.Role
	result := db.Where("name = ?", "Bestuur").Limit(1).Find(&role)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		role = store.Role{
			Name:        "Bestuur",
			Description: "Bestuursleden met toegang tot beheer en formulieren.",
		}
		if err := db.Create(&role).Error; err != nil {
			return err
		}
	}
	for _, permission := range []string{store.PermissionAdminAccess, store.PermissionFormsManage} {
		var count int64
		if err := db.Model(&store.RolePermission{}).
			Where("role_id = ? AND permission = ?", role.ID, permission).
			Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			if err := db.Create(&store.RolePermission{RoleID: role.ID, Permission: permission}).Error; err != nil {
				return err
			}
		}
	}

	group := groups["Bestuur 2026"]
	if group == nil {
		return nil
	}
	var count int64
	if err := db.Model(&store.GroupRole{}).
		Where("group_id = ? AND role_id = ?", group.ID, role.ID).
		Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return db.Create(&store.GroupRole{GroupID: group.ID, RoleID: role.ID}).Error
	}
	return nil
}

func seedParents(db *gorm.DB, users []store.User) error {
	var count int64
	if err := db.Model(&store.Parent{}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 || len(users) == 0 {
		return nil
	}

	return db.Create(&store.Parent{
		UserID:      users[0].ID,
		Title:       "Ouder van " + users[0].FirstName + " " + users[0].LastName,
		Adres:       "Voorbeeldstraat 1, Delft",
		PhoneNumber: "015-7654321",
	}).Error
}

func ensurePost(db *gorm.DB, post *store.Post) (*store.Post, error) {
	var existing store.Post
	result := db.Where("title = ?", post.Title).Limit(1).Find(&existing)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected > 0 {
		return &existing, nil
	}
	if err := db.Create(post).Error; err != nil {
		return nil, err
	}
	return post, nil
}

func seedPosts(db *gorm.DB, users []store.User, now time.Time) (map[string]*store.Post, error) {
	if len(users) == 0 {
		return map[string]*store.Post{}, nil
	}

	posts := []store.Post{
		{
			Title:     "Welkom op de nieuwe SJB-site",
			Content:   "<p>Welkom op de gloednieuwe website van D.S.V. Sint Jansbrug! Neem een kijkje bij de eettafel, de agenda en het prikbord.</p>",
			Image:     defaultGroupImage,
			Date:      now.Add(-2 * time.Hour),
			AuthorID:  users[0].ID,
			Published: true,
			External:  true,
		},
		{
			Title:     "Borrel deze vrijdag",
			Content:   "<p>Deze vrijdag is er weer een borrel in de sociëteit. Kom gezellig langs vanaf 17:00!</p>",
			Image:     defaultGroupImage,
			Date:      now.Add(-24 * time.Hour),
			AuthorID:  users[0].ID,
			Published: true,
			External:  true,
		},
		{
			Title:     "Eettafel: weekmenu online",
			Content:   "<p>Het weekmenu staat weer online. Kijk snel wat er deze week op tafel komt te staan.</p>",
			Image:     defaultGroupImage,
			Date:      now.Add(-48 * time.Hour),
			AuthorID:  users[0].ID,
			Published: true,
			External:  false,
		},
		{
			Title:     "Algemene ledenvergadering",
			Content:   "<p>Binnenkort vindt de algemene ledenvergadering plaats. De stukken staan in de bijlage.</p>",
			Image:     defaultGroupImage,
			Date:      now.Add(-72 * time.Hour),
			AuthorID:  users[0].ID,
			Published: true,
			External:  false,
		},
		{
			Title:     "Lustrumfeest: save the date",
			Content:   "<p>Het lustrumfeest komt eraan! Zet de datum alvast in je agenda en houd de site in de gaten.</p>",
			Image:     defaultGroupImage,
			Date:      now.Add(-96 * time.Hour),
			AuthorID:  users[0].ID,
			Published: true,
			External:  true,
		},
		{
			Title:     "Concept: nieuwe aanmeldingen",
			Content:   "<p>Deze post is nog een concept en alleen zichtbaar voor beheerders.</p>",
			Image:     defaultGroupImage,
			Date:      now.Add(-1 * time.Hour),
			AuthorID:  users[0].ID,
			Published: false,
			External:  false,
		},
	}

	result := make(map[string]*store.Post, len(posts))
	for i := range posts {
		if i > 0 && i < 5 {
			posts[i].AuthorID = users[i%len(users)].ID
		}
		post, err := ensurePost(db, &posts[i])
		if err != nil {
			return nil, err
		}
		result[post.Title] = post
	}
	return result, nil
}

func ensureComment(db *gorm.DB, postID, authorID uint, content string, date time.Time) error {
	var count int64
	if err := db.Model(&store.Comment{}).
		Where("post_id = ? AND content = ?", postID, content).
		Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	return db.Create(&store.Comment{
		Content:  content,
		Date:     date,
		AuthorID: authorID,
		PostID:   postID,
	}).Error
}

func seedComments(db *gorm.DB, posts map[string]*store.Post, users []store.User, now time.Time) error {
	if len(users) == 0 {
		return nil
	}
	post := posts["Welkom op de nieuwe SJB-site"]
	if post == nil {
		return nil
	}

	comments := []string{
		"Ziet er goed uit!",
		"Wat een mooie nieuwe site.",
	}
	for i, content := range comments {
		author := users[(i+1)%len(users)]
		if err := ensureComment(db, post.ID, author.ID, content, now.Add(-time.Duration(i+1)*time.Hour)); err != nil {
			return err
		}
	}
	return nil
}

func seedMenus(db *gorm.DB, now time.Time) error {
	todayID := int(now.Unix() / 86400)
	today := time.Unix(int64(todayID)*86400, 0)
	weekday := int(today.Weekday())
	offset := 1 - weekday
	if weekday == 6 {
		offset += 7
	}
	mondayID := todayID + offset

	dishes := []store.Menu{
		{Name: "Spaghetti Bolognese", Basis: "Pasta", Vlees: "Rundergehakt", Vega: "Vegetarisch gehakt", Toe: "Tiramisu"},
		{Name: "Groene curry", Basis: "Rijst", Vlees: "Kip", Vega: "Kikkererwten", Toe: "Brownie"},
		{Name: "Lasagne", Basis: "Pasta", Vlees: "Gehakt", Vega: "Spinazie-ricotta", Toe: "Vla"},
		{Name: "Stamppot boerenkool", Basis: "Aardappel", Vlees: "Rookworst", Vega: "Wortel", Toe: "Appelmoes"},
		{Name: "Pizza-avond", Basis: "Pizzadeeg", Vlees: "Pepperoni", Vega: "Margherita", Toe: "Gelato"},
		{Name: "Nasi goreng", Basis: "Rijst", Vlees: "Kip", Vega: "Tofu", Toe: "Banaan"},
		{Name: "Bloemkoolcurry", Basis: "Rijst", Vlees: "Kalkoen", Vega: "Bloemkool", Toe: "Yoghurt"},
		{Name: "Pasta pesto", Basis: "Penne", Vlees: "Spekjes", Vega: "Courgette", Toe: "Panna cotta"},
		{Name: "Hachee", Basis: "Aardappelpuree", Vlees: "Rundvlees", Vega: "Paddenstoelen", Toe: "Rode vla"},
		{Name: "Burrito's", Basis: "Tortilla", Vlees: "Gehakt", Vega: "Zwarte bonen", Toe: "Churros"},
	}

	for i := range dishes {
		dayID := mondayID + i
		if i >= 5 {
			dayID = mondayID + 7 + (i - 5)
		}

		var existing store.Menu
		result := db.Limit(1).Find(&existing, uint(dayID))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected > 0 {
			continue
		}

		menu := dishes[i]
		menu.ID = uint(dayID)
		menu.Date = time.Unix(int64(dayID)*86400, 0)
		if err := db.Create(&menu).Error; err != nil {
			return err
		}
	}
	return nil
}

func seedPolls(db *gorm.DB, users []store.User) error {
	var count int64
	if err := db.Model(&store.Poll{}).Count(&count).Error; err != nil {
		return err
	}

	if count == 0 {
		activePoll := store.Poll{
			Title:  "Wat is je favoriete borrelhapje?",
			Active: true,
			Options: []store.PollOption{
				{Option: "Bitterballen"},
				{Option: "Vlammetjes"},
				{Option: "Kaasblokjes"},
			},
		}
		if err := db.Create(&activePoll).Error; err != nil {
			return err
		}

		inactivePoll := store.Poll{
			Title:  "Welke kleur krijgt het nieuwe bestuursshirt?",
			Active: false,
			Options: []store.PollOption{
				{Option: "Rood"},
				{Option: "Wit"},
			},
		}
		if err := db.Create(&inactivePoll).Error; err != nil {
			return err
		}
	}

	var voteCount int64
	if err := db.Model(&store.PollVote{}).Count(&voteCount).Error; err != nil {
		return err
	}
	if voteCount > 0 || len(users) == 0 {
		return nil
	}

	var poll store.Poll
	result := db.Where("active = 1").Preload("Options").Limit(1).Find(&poll)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return nil
	}
	for i, option := range poll.Options {
		if i >= len(users) {
			break
		}
		if err := db.Create(&store.PollVote{
			UserID:   users[i].ID,
			OptionID: option.ID,
			PollID:   poll.ID,
		}).Error; err != nil {
			return err
		}
	}
	return nil
}

func ensurePromo(db *gorm.DB, promo *store.Promo) error {
	var count int64
	if err := db.Model(&store.Promo{}).Where("title = ?", promo.Title).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	return db.Create(promo).Error
}

func seedPromos(db *gorm.DB, now time.Time) error {
	promos := []store.Promo{
		{
			Title:       "Borreltijd!",
			Description: "Elke vrijdag vanaf 17:00 in de sociëteit. De eerste ronde is voor de barcommissie.",
			Image:       defaultGroupImage,
			StartDate:   now.Add(-24 * time.Hour),
			EndDate:     now.Add(7 * 24 * time.Hour),
		},
		{
			Title:       "Lustrumfeest",
			Description: "Save the date voor het lustrumfeest van Sint Jansbrug. Meer info volgt snel!",
			Image:       defaultGroupImage,
			StartDate:   now.Add(-48 * time.Hour),
			EndDate:     now.Add(30 * 24 * time.Hour),
		},
		{
			Title:       "Oud nieuws",
			Description: "Deze promo is verlopen en staat alleen nog in het beheeroverzicht.",
			Image:       defaultGroupImage,
			StartDate:   now.Add(-30 * 24 * time.Hour),
			EndDate:     now.Add(-10 * 24 * time.Hour),
		},
	}

	for i := range promos {
		if err := ensurePromo(db, &promos[i]); err != nil {
			return err
		}
	}
	return nil
}

func ensureCalendarItem(db *gorm.DB, item *store.CalendarItem) error {
	var count int64
	if err := db.Model(&store.CalendarItem{}).Where("title = ?", item.Title).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	return db.Create(item).Error
}

func seedCalendarItems(db *gorm.DB, now time.Time) error {
	loc := now.Location()
	base := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)

	events := []store.CalendarItem{
		{
			Title:       "Borrel",
			Description: "Gezellige borrel in de sociëteit.",
			StartDate:   base.Add(17 * time.Hour),
			EndDate:     base.Add(20 * time.Hour),
			Location:    "Sociëteit",
		},
		{
			Title:       "Algemene ledenvergadering",
			Description: "Algemene ledenvergadering voor alle leden.",
			StartDate:   base.AddDate(0, 0, 2).Add(19 * time.Hour),
			EndDate:     base.AddDate(0, 0, 2).Add(21 * time.Hour),
			Location:    "Sociëteit",
		},
		{
			Title:       "Feestavond",
			Description: "Feestavond met muziek en dans tot in de late uurtjes.",
			StartDate:   base.AddDate(0, 0, 4).Add(21 * time.Hour),
			EndDate:     base.AddDate(0, 0, 5).Add(2 * time.Hour),
			Location:    "Sociëteit",
		},
		{
			Title:       "Studieborrel",
			Description: "Even ontspannen tussen de tentamens door.",
			StartDate:   base.AddDate(0, 0, 7).Add(17 * time.Hour),
			EndDate:     base.AddDate(0, 0, 7).Add(19 * time.Hour),
			Location:    "Sociëteit",
		},
		{
			Title:       "Lustrumfeest",
			Description: "Het grote lustrumfeest van het jaar.",
			StartDate:   base.AddDate(0, 0, 14).Add(20 * time.Hour),
			EndDate:     base.AddDate(0, 0, 15).Add(1 * time.Hour),
			Location:    "Grote zaal",
		},
	}

	for i := range events {
		if err := ensureCalendarItem(db, &events[i]); err != nil {
			return err
		}
	}
	return nil
}
