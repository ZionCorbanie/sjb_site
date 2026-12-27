package home

func updateKindLabel(kind string) string {
	switch kind {
	case "post":
		return "Nieuw bericht"
	case "album":
		return "Nieuw fotoalbum"
	case "bromtol":
		return "Nieuwe Bromtol"
	case "music":
		return "Nieuwe muziek"
	default:
		return "Nieuw"
	}
}

func updateKindIcon(kind string) string {
	switch kind {
	case "post":
		return "icon-[material-symbols-light--article-outline]"
	case "album":
		return "icon-[material-symbols-light--photo-library-outline]"
	case "bromtol":
		return "icon-[material-symbols-light--auto-stories-outline]"
	case "music":
		return "icon-[material-symbols-light--library-music-outline]"
	default:
		return "icon-[material-symbols-light--info-outline]"
	}
}
