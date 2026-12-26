package geocoding

import (
	"context"
	"errors"
	"testing"

	"sjb_site/internal/address"
)

type fakeGeocoder struct {
	calls []address.Address
	coord Coordinates
	err   error
}

func (f *fakeGeocoder) Geocode(ctx context.Context, addr address.Address) (Coordinates, error) {
	f.calls = append(f.calls, addr)
	if f.err != nil {
		return Coordinates{}, f.err
	}
	return f.coord, nil
}

func float64Pair(lat, lon float64) (*float64, *float64) {
	return &lat, &lon
}

func TestResolvePreservesUnchangedCoordinates(t *testing.T) {
	addr := address.FromFields("2611 CD", "Oude Delft", "54")
	lat, lon := float64Pair(52.0, 4.3)
	geocoder := &fakeGeocoder{}
	gotLat, gotLon := Resolve(context.Background(), geocoder, addr, lat, lon, addr)
	if gotLat != lat || gotLon != lon {
		t.Fatalf("expected existing coordinates to be preserved")
	}
	if len(geocoder.calls) != 0 {
		t.Fatalf("unchanged address should not be geocoded")
	}
}

func TestResolveGeocodesChangedCompleteAddress(t *testing.T) {
	addr := address.FromFields("2611 CD", "Oude Delft", "54")
	geocoder := &fakeGeocoder{coord: Coordinates{Latitude: 52.0094827, Longitude: 4.3579335}}
	lat, lon := Resolve(context.Background(), geocoder, address.Address{}, nil, nil, addr)
	if lat == nil || lon == nil || *lat != 52.0094827 || *lon != 4.3579335 {
		t.Fatalf("unexpected coordinates: lat=%v lon=%v", lat, lon)
	}
	if len(geocoder.calls) != 1 || geocoder.calls[0] != addr {
		t.Fatalf("unexpected geocoder calls: %+v", geocoder.calls)
	}
}

func TestResolveClearsWhenAddressIncompleteOrEmpty(t *testing.T) {
	addr := address.FromFields("2611 CD", "Oude Delft", "54")
	lat, lon := float64Pair(52.0, 4.3)
	geocoder := &fakeGeocoder{coord: Coordinates{Latitude: 52.1, Longitude: 4.4}}
	for _, next := range []address.Address{{}, address.FromFields("2611 CD", "", "")} {
		gotLat, gotLon := Resolve(context.Background(), geocoder, addr, lat, lon, next)
		if gotLat != nil || gotLon != nil {
			t.Fatalf("expected coordinates to be cleared for %+v", next)
		}
	}
	if len(geocoder.calls) != 0 {
		t.Fatalf("incomplete address should not call geocoder")
	}
}

func TestResolveIgnoresGeocoderFailure(t *testing.T) {
	addr := address.FromFields("2611 CD", "Oude Delft", "54")
	geocoder := &fakeGeocoder{err: errors.New("nominatim down")}
	lat, lon := Resolve(context.Background(), geocoder, address.Address{}, nil, nil, addr)
	if lat != nil || lon != nil {
		t.Fatalf("expected nil coordinates after geocoder failure, got %v,%v", lat, lon)
	}
	if len(geocoder.calls) != 1 {
		t.Fatalf("expected geocoder to be called once")
	}
}

func TestResolveWithoutGeocoderReturnsNil(t *testing.T) {
	addr := address.FromFields("2611 CD", "Oude Delft", "54")
	lat, lon := Resolve(context.Background(), nil, address.Address{}, nil, nil, addr)
	if lat != nil || lon != nil {
		t.Fatalf("expected nil coordinates without geocoder")
	}
}

func TestLocateIncompleteAddress(t *testing.T) {
	geocoder := &fakeGeocoder{}
	if _, _, err := Locate(context.Background(), geocoder, address.Address{}); !errors.Is(err, ErrIncompleteAddress) {
		t.Fatalf("Locate error = %v, want ErrIncompleteAddress", err)
	}
}
