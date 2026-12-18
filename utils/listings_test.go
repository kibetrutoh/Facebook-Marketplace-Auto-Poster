package utils

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGetListingsRoutesCaseInsensitiveListingTypes(t *testing.T) {
	root := t.TempDir()
	writeListingFixture(t, root, "phone", `LISTING_TYPE: ItEm
title: Pixel phone
price: 25000
category: Electronics
condition: Used
description: Phone in good condition
tags: android, pixel,
`)
	writeListingFixture(t, root, "house", `listing_type: HoUsEs
rental_type: House
	location: Nairobi
number_of_bedrooms: 3
number_of_bathrooms: 3
price_per_month: 250000
description: TO LET | KAREN
Rent: KSh 250,000 per month
`)

	listings, err := GetListings(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(listings) != 2 {
		t.Fatalf("got %d listings, want 2", len(listings))
	}

	byFolder := make(map[string]Listing, len(listings))
	for _, listing := range listings {
		byFolder[listing.Folder] = listing
	}
	item := byFolder["phone"]
	if item.Type != ListingItems || item.Item.Title != "PIXEL PHONE" || item.Item.Category != "electronics" {
		t.Fatalf("incorrect item route or fields: %+v", item)
	}
	if len(item.Item.Images) != 1 || len(item.Item.Tags) != 2 {
		t.Fatalf("incorrect item media or tags: %+v", item.Item)
	}

	house := byFolder["house"]
	if house.Type != ListingHouses || house.Rental.RentalType != "House" {
		t.Fatalf("incorrect house route or rental type: %+v", house)
	}
	if house.Rental.Bedrooms != "3" || house.Rental.Bathrooms != "3" || house.Rental.Price != "250000" {
		t.Fatalf("incorrect house fields: %+v", house.Rental)
	}
	if house.Rental.Location != "Nairobi" {
		t.Fatalf("got house location %q, want Nairobi", house.Rental.Location)
	}
	if !strings.Contains(house.Rental.Description, "Rent: KSh 250,000 per month") {
		t.Fatalf("multiline rental description was not preserved: %q", house.Rental.Description)
	}
	if len(house.Rental.Images) != 1 {
		t.Fatalf("got %d house photos, want 1", len(house.Rental.Images))
	}
}

func TestGetListingsReadsConfiguredHouseRentalSample(t *testing.T) {
	sampleFolder := os.Getenv("HOUSE_RENTAL_SAMPLE_DIR")
	if sampleFolder == "" {
		t.Skip("set HOUSE_RENTAL_SAMPLE_DIR to run against a real rental folder")
	}

	listings, err := GetListings(filepath.Dir(sampleFolder))
	if err != nil {
		t.Fatal(err)
	}
	for _, listing := range listings {
		if listing.Folder != filepath.Base(sampleFolder) {
			continue
		}
		if listing.Type != ListingHouses || listing.Rental.RentalType != "House" {
			t.Fatalf("sample did not route as a house rental")
		}
		if listing.Rental.Bedrooms != "3" || listing.Rental.Bathrooms != "3" || listing.Rental.Price != "250000" {
			t.Fatalf("sample rental fields were not parsed")
		}
		if len(listing.Rental.Images) == 0 || !strings.Contains(listing.Rental.Description, "TO LET") {
			t.Fatalf("sample rental photos or description were not loaded")
		}
		return
	}
	t.Fatalf("sample folder %q was not loaded", filepath.Base(sampleFolder))
}

func TestNormalizeListingType(t *testing.T) {
	for _, test := range []struct {
		input string
		want  ListingType
	}{
		{"item", ListingItems},
		{"ITEM", ListingItems},
		{"items", ListingItems},
		{" ITEMS ", ListingItems},
		{"Houses", ListingHouses},
		{"hOuSeS", ListingHouses},
		{"Rental", ListingHouses},
	} {
		got, err := normalizeListingType(test.input)
		if err != nil || got != test.want {
			t.Errorf("normalizeListingType(%q) = %q, %v; want %q", test.input, got, err, test.want)
		}
	}

	for _, input := range []string{"", "vehicles"} {
		if _, err := normalizeListingType(input); err == nil {
			t.Errorf("normalizeListingType(%q) unexpectedly succeeded", input)
		}
	}
}

func TestGetItemsFiltersMixedListings(t *testing.T) {
	root := t.TempDir()
	writeListingFixture(t, root, "phone", "listing_type: items\ntitle: phone\n")
	writeListingFixture(t, root, "house", `listing_type: houses
rental_type: House
	location: Nairobi
number_of_bedrooms: 3
number_of_bathrooms: 2
price_per_month: 1000
description: Rental
`)

	items, err := GetItems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Title != "PHONE" {
		t.Fatalf("GetItems returned unexpected listings: %+v", items)
	}
}

func TestGetListingsPreservesItemAndRentalPhotoLimits(t *testing.T) {
	root := t.TempDir()
	writeListingFixture(t, root, "phone", "listing_type: items\ntitle: phone\n")
	writeListingFixture(t, root, "house", `listing_type: houses
rental_type: House
	location: Nairobi
number_of_bedrooms: 3
number_of_bathrooms: 2
price_per_month: 1000
description: Rental
`)
	for _, folder := range []string{"phone", "house"} {
		for i := 1; i < 51; i++ {
			path := filepath.Join(root, folder, "photo-"+strings.Repeat("x", i)+".jpg")
			if err := os.WriteFile(path, []byte("fixture"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}

	listings, err := GetListings(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, listing := range listings {
		want := 6
		if listing.Type == ListingHouses {
			want = 50
		}
		got := len(listing.Item.Images)
		if listing.Type == ListingHouses {
			got = len(listing.Rental.Images)
		}
		if got != want {
			t.Errorf("%s listing has %d images, want %d", listing.Type, got, want)
		}
	}
}

func TestRentalTypeOptionIndex(t *testing.T) {
	for _, test := range []struct {
		value string
		want  int
	}{
		{"House", 0},
		{"townhouse", 1},
		{"Apartment/condo", 2},
		{"room only", 3},
	} {
		got, err := rentalTypeOptionIndex(test.value)
		if err != nil || got != test.want {
			t.Errorf("rentalTypeOptionIndex(%q) = %d, %v; want %d", test.value, got, err, test.want)
		}
	}
	if _, err := rentalTypeOptionIndex("Villa"); err == nil {
		t.Fatal("unsupported rental type was accepted")
	}
}

func TestBestRentalLocationOption(t *testing.T) {
	tests := []struct {
		name   string
		query  string
		labels []string
		want   int
	}{
		{
			name:  "prefers leading exact match over a later mention",
			query: "Kilimani",
			labels: []string{
				"Kilimani Rd, Nairobi, Kenya\nKilimani Rd, Nairobi, Kenya",
				"Crockett Kilimani Close, Harare, Zimbabwe",
				"Kilimani Ring Rd, Nairobi, Kenya",
			},
			want: 0,
		},
		{
			name:  "prefers exact multi-token phrase",
			query: "KILIMANI Road",
			labels: []string{
				"Kilimani Rd, Nairobi, Kenya",
				"Kilimani Road, Nairobi, Kenya",
			},
			want: 1,
		},
		{
			name:  "preserves Facebook order for equal candidates",
			query: "Nairobi",
			labels: []string{
				"Nairobi, Kenya",
				"Nairobi County, Kenya",
			},
			want: 0,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, _, err := bestRentalLocationOption(test.query, test.labels)
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Fatalf("bestRentalLocationOption() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestBestRentalLocationOptionRejectsNoMatch(t *testing.T) {
	_, _, err := bestRentalLocationOption("Kilimani", []string{
		"Nairobi, Kenya",
		"Karen, Nairobi, Kenya",
	})
	if err == nil {
		t.Fatal("location with no matching suggestion was accepted")
	}
}

func TestDisabledRentalNextButtonReturnsError(t *testing.T) {
	disabledState := "true"
	if err := rentalNextButtonStateError(&disabledState, nil); err == nil {
		t.Fatal("disabled rental next button did not return an error")
	}

	enabledState := "false"
	if err := rentalNextButtonStateError(&enabledState, nil); err != nil {
		t.Fatalf("enabled rental next button returned an error: %v", err)
	}
	if err := rentalNextButtonStateError(nil, nil); err != nil {
		t.Fatalf("button without disabled attributes returned an error: %v", err)
	}
}

func writeListingFixture(t *testing.T, root, name, info string) {
	t.Helper()
	folder := filepath.Join(root, name)
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "info.txt"), []byte(info), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "photo.jpg"), []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
}
