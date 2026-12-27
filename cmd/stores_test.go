package main

import "testing"

func TestNewAppStoresInitialisesUpdatesStore(t *testing.T) {
	stores := newAppStores(nil, nil)
	if stores.updates == nil {
		t.Fatal("expected updates store to be initialised")
	}
	if stores.notifications == nil {
		t.Fatal("expected notifications store to be initialised")
	}
	if stores.mediaReactions == nil {
		t.Fatal("expected media reactions store to be initialised")
	}
}
