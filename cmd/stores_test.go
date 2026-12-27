package main

import "testing"

func TestNewAppStoresInitialisesUpdatesStore(t *testing.T) {
	stores := newAppStores(nil, nil)
	if stores.updates == nil {
		t.Fatal("expected updates store to be initialised")
	}
}
