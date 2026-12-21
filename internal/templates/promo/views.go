package promo

import (
	"fmt"
	"sort"
	"time"

	"sjb_site/internal/store"
)

func promoStatusLabel(promo store.Promo, now time.Time) string {
	if now.Before(promo.StartDate) {
		return "Gepland"
	}
	if now.After(promo.EndDate) {
		return "Afgelopen"
	}
	return "Actief"
}

func promoDateRange(promo store.Promo) string {
	return fmt.Sprintf("%s t/m %s", promo.StartDate.Format("02-01-2006"), promo.EndDate.Format("02-01-2006"))
}

func adminPromoStatusRank(promo store.Promo, now time.Time) int {
	switch promoStatusLabel(promo, now) {
	case "Actief":
		return 0
	case "Gepland":
		return 1
	default:
		return 2
	}
}

func adminPromoList(promos *[]store.Promo, now time.Time) []store.Promo {
	if promos == nil {
		return nil
	}
	list := append([]store.Promo(nil), (*promos)...)
	sort.SliceStable(list, func(i, j int) bool {
		ri, rj := adminPromoStatusRank(list[i], now), adminPromoStatusRank(list[j], now)
		if ri != rj {
			return ri < rj
		}
		if !list[i].StartDate.Equal(list[j].StartDate) {
			return list[i].StartDate.After(list[j].StartDate)
		}
		return list[i].ID > list[j].ID
	})
	return list
}

func adminPromoInactiveCount(promos *[]store.Promo, now time.Time) int {
	if promos == nil {
		return 0
	}
	count := 0
	for _, promo := range *promos {
		if now.After(promo.EndDate) {
			count++
		}
	}
	return count
}
