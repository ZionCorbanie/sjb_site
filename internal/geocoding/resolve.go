package geocoding

import (
	"context"
	"errors"
	"log/slog"

	"sjb_site/internal/address"
)

// Locate geocodes addr and returns nullable coordinates for storage.
func Locate(ctx context.Context, geocoder Geocoder, addr address.Address) (*float64, *float64, error) {
	if geocoder == nil {
		return nil, nil, ErrGeocoderUnavailable
	}
	if !addr.Complete() {
		return nil, nil, ErrIncompleteAddress
	}
	coordinates, err := geocoder.Geocode(ctx, addr)
	if err != nil {
		return nil, nil, err
	}
	latitude := coordinates.Latitude
	longitude := coordinates.Longitude
	return &latitude, &longitude, nil
}

// Resolve keeps stored coordinates when the address did not change, clears
// them when the address is emptied or incomplete, and geocodes when a complete
// address changed. Geocoding failures are logged but do not block saving.
func Resolve(ctx context.Context, geocoder Geocoder, previous address.Address, previousLatitude, previousLongitude *float64, next address.Address) (*float64, *float64) {
	if next == previous && previousLatitude != nil && previousLongitude != nil {
		return previousLatitude, previousLongitude
	}
	if !next.Complete() {
		return nil, nil
	}
	if geocoder == nil {
		return nil, nil
	}
	latitude, longitude, err := Locate(ctx, geocoder, next)
	if err != nil {
		if !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrGeocoderUnavailable) && !errors.Is(err, context.Canceled) {
			slog.Warn("Adres geocoderen mislukt", slog.String("postcode", next.PostalCode), slog.Any("err", err))
		}
		return nil, nil
	}
	return latitude, longitude
}
