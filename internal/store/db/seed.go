package db

import (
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

// SeedDev fills an empty development database with sample data for every
// content table. It is safe to run on every startup because entries are looked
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

	slog.Info("Development seed data is ready")
	return nil
}

func seedUsers(db *gorm.DB, passwordHash hash.PasswordHash, now time.Time) ([]store.User, error) {
	var count int64
	if err := db.Model(&store.User{}).Count(&count).Error; err != nil {
		return nil, err
	}

	if count == 0 {
		accounts := []struct {
			username string
			password string
			email    string
			first    string
			last     string
			userType string
		}{
			{"admin", "admin123", "admin@sjb.local", "Beheerder", "Sint Jansbrug", "admin"},
			{"lid", "lid123", "lid@sjb.local", "Jan", "Jansen", "lid"},
			{"lotte", "lotte123", "lotte@sjb.local", "Lotte", "de Vries", "lid"},
			{"oudlid", "oudlid123", "oudlid@sjb.local", "Oud", "Lid", "oud_lid"},
		}

		for _, account := range accounts {
			hashed, err := passwordHash.GenerateFromPassword(account.password)
			if err != nil {
				return nil, err
			}

			user := store.User{
				Email:       account.email,
				Password:    hashed,
				Username:    account.username,
				FirstName:   account.first,
				LastName:    account.last,
				StartDate:   now.AddDate(-2, 0, 0),
				UserType:    account.userType,
				Adres:       "Oude Delft 50-52, Delft",
				PhoneNumber: "015-1234567",
				Image:       defaultUserImage,
			}
			if account.userType == "oud_lid" {
				user.EndDate = now.AddDate(-1, 0, 0)
			}

			if err := db.Create(&user).Error; err != nil {
				return nil, err
			}
		}
	}

	var users []store.User
	if err := db.Order("id ASC").Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

func ensureGroup(db *gorm.DB, group *store.Group) (*store.Group, error) {
	var existing store.Group
	result := db.Where("name = ? AND group_type = ?", group.Name, group.GroupType).Limit(1).Find(&existing)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected > 0 {
		return &existing, nil
	}
	if err := db.Create(group).Error; err != nil {
		return nil, err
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
	return db.Create(&store.GroupUser{
		GroupID:  groupID,
		UserID:   userID,
		Status:   status,
		Title:    title,
		Function: function,
	}).Error
}

func seedGroupUsers(db *gorm.DB, groups map[string]*store.Group, users []store.User) error {
	if len(users) == 0 || len(groups) == 0 {
		return nil
	}

	orderedGroups := []string{
		"Feestcommissie",
		"Feestcommissie 2025-2026",
		"Feestcommissie 2024-2025",
		"Activiteitencommissie",
		"Redactiecommissie",
		"Bestuur 2026",
		"Bestuur 2025",
		"De Vroege Vogels",
		"De Late Uilen",
		"De Oude Garde",
		"Gilde der Kroegtijgers",
		"Huis aan de Oude Delft",
		"Werkgroep Website",
		"Werkgroep Feest",
		"Barploeg Vrijdag",
	}
	roles := []string{"voorzitter", "secretaris", "penningmeester"}
	titles := []string{"Voorzitter", "Secretaris", "Penningmeester"}

	for groupIndex, name := range orderedGroups {
		group := groups[name]
		if group == nil {
			continue
		}

		status := "lid"
		if !group.EndDate.IsZero() {
			status = "oud_lid"
		}

		memberCount := len(users)
		if memberCount > len(roles) {
			memberCount = len(roles)
		}
		for i := 0; i < memberCount; i++ {
			user := users[(groupIndex+i)%len(users)]
			if err := ensureGroupUser(db, group.ID, user.ID, status, titles[i], roles[i]); err != nil {
				return err
			}
		}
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
