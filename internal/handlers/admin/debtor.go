package admin

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"sjb_site/internal/store"
)

// parseDebtorNumber reads the optional debtor_number form field. When the
// field is absent the existing value is preserved; an empty value clears it.
func parseDebtorNumber(r *http.Request, existing *uint) (*uint, bool, error) {
	values, present := r.Form["debtor_number"]
	if !present {
		values, present = r.PostForm["debtor_number"]
	}
	if !present {
		return existing, false, nil
	}
	raw := ""
	if len(values) > 0 {
		raw = strings.TrimSpace(values[0])
	}
	if raw == "" {
		return nil, true, nil
	}
	parsed, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || parsed == 0 || parsed > uint64(^uint(0)) {
		return nil, false, errors.New("Voer een geldig debiteurnummer in.")
	}
	number := uint(parsed)
	return &number, true, nil
}

func debtorNumberErrorMessage(err error) string {
	if errors.Is(err, store.ErrDebtorNumberInUse) {
		return "Dit debiteurnummer is al in gebruik bij een ander lid of een andere groep."
	}
	return err.Error()
}
