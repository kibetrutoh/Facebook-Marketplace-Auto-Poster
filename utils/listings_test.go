package utils

import (
	"os"
	"path/filepath"
	"strconv"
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
		{"vehicle", ListingVehicles},
		{"VEHICLES", ListingVehicles},
	} {
		got, err := normalizeListingType(test.input)
		if err != nil || got != test.want {
			t.Errorf("normalizeListingType(%q) = %q, %v; want %q", test.input, got, err, test.want)
		}
	}
	for _, input := range []string{"", "boats"} {
		if _, err := normalizeListingType(input); err == nil {
			t.Errorf("normalizeListingType(%q) unexpectedly succeeded", input)
		}
	}
}

func TestGetListingsParsesVehicleFixture(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "car")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	info := `listing_type: Vehicle
vehicle_type: car/truck
location: Nairobi
year: 2019
make: Mazda
model: CX-8
mileage: 127421
price: 3750000
body_style: suv
clean_title: true
vehicle_condition: excellent
fuel_type: diesel
transmission: automatic transmission
description: Mazda vehicle
`
	if err := os.WriteFile(filepath.Join(folder, "info.txt"), []byte(info), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "photo.jpg"), []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}

	listings, err := GetListings(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(listings) != 1 || listings[0].Type != ListingVehicles {
		t.Fatalf("GetListings returned unexpected listings: %+v", listings)
	}
	vehicle := listings[0].Vehicle
	if vehicle.VehicleType != "car/truck" || vehicle.Year != "2019" || vehicle.Make != "Mazda" ||
		vehicle.Model != "CX-8" || vehicle.BodyStyle != "suv" || vehicle.Condition != "excellent" ||
		vehicle.FuelType != "diesel" || vehicle.Transmission != "automatic transmission" || !vehicle.CleanTitle {
		t.Fatalf("vehicle data was not parsed: %+v", vehicle)
	}
	if len(vehicle.Images) != 1 {
		t.Fatalf("got %d vehicle photos, want 1", len(vehicle.Images))
	}
}

func TestGetListingsIgnoresVideoFiles(t *testing.T) {
	root := t.TempDir()
	writeListingFixture(t, root, "phone", "listing_type: items\ntitle: phone\n")
	for _, name := range []string{"clip.mp4", "clip.MP4", "clip.mov", "clip.webm"} {
		if err := os.WriteFile(filepath.Join(root, "phone", name), []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	listings, err := GetListings(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(listings) != 1 || listings[0].Type != ListingItems {
		t.Fatalf("GetListings returned unexpected listings: %+v", listings)
	}
	if got := listings[0].Item.Images; len(got) != 1 || filepath.Base(got[0]) != "photo.jpg" {
		t.Fatalf("listing photos = %v, want only photo.jpg", got)
	}
}

func TestConfiguredVehicleSamples(t *testing.T) {
	root := os.Getenv("VEHICLE_SAMPLE_ROOT")
	if root == "" {
		t.Skip("set VEHICLE_SAMPLE_ROOT to run against the vehicle sample folders")
	}
	listings, err := GetListings(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(listings) != 2 {
		t.Fatalf("loaded %d vehicle sample listings, want 2", len(listings))
	}
	for _, listing := range listings {
		if listing.Type != ListingVehicles {
			t.Errorf("folder %q routed to %q, want vehicles", listing.Folder, listing.Type)
		}
		lastNumber := -1
		for i, path := range listing.Vehicle.Images {
			name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
			number, err := strconv.Atoi(name)
			if err != nil {
				t.Errorf("folder %q photo %d has non-numeric name %q", listing.Folder, i, name)
				continue
			}
			if number <= lastNumber {
				t.Errorf("folder %q photo numbers are not ascending: %d follows %d", listing.Folder, number, lastNumber)
			}
			lastNumber = number
		}
	}
}

func TestVehicleDropdownValuesMustMatchFacebookOptions(t *testing.T) {
	for _, test := range []struct {
		field string
		input string
		want  string
	}{
		{"vehicle type", "car/truck", "Car/Truck"},
		{"body style", "suv", "SUV"},
		{"vehicle condition", "excellent", "Excellent"},
		{"fuel type", "hybrid", "Hybrid"},
		{"transmission", "automatic transmission", "Automatic transmission"},
		{"year", "2019", "2019"},
	} {
		t.Run(test.field, func(t *testing.T) {
			got, err := normalizeVehicleDropdownValue(test.field, test.input)
			if err != nil || got != test.want {
				t.Fatalf("normalizeVehicleDropdownValue(%q, %q) = %q, %v; want %q", test.field, test.input, got, err, test.want)
			}
		})
	}
	if _, err := normalizeVehicleDropdownValue("body style", "Crossover"); err == nil {
		t.Fatal("unsupported Facebook body style was accepted")
	}
}

func TestVehicleFormFieldIndexes(t *testing.T) {
	for _, test := range []struct {
		field string
		index int
	}{
		{"vehicle type", 0},
		{"year", 1},
		{"body style", 2},
		{"vehicle condition", 3},
		{"fuel type", 4},
		{"transmission", 5},
	} {
		t.Run(test.field+" dropdown", func(t *testing.T) {
			got, err := vehicleDropdownIndex(test.field)
			if err != nil || got != test.index {
				t.Fatalf("vehicleDropdownIndex(%q) = %d, %v; want %d", test.field, got, err, test.index)
			}
		})
	}

	for _, test := range []struct {
		field string
		index int
	}{
		{"make", 0},
		{"model", 1},
		{"mileage", 2},
		{"price", 3},
	} {
		t.Run(test.field+" text field", func(t *testing.T) {
			got, err := vehicleTextFieldIndex(test.field)
			if err != nil || got != test.index {
				t.Fatalf("vehicleTextFieldIndex(%q) = %d, %v; want %d", test.field, got, err, test.index)
			}
		})
	}

	if _, err := vehicleDropdownIndex("unknown"); err == nil {
		t.Fatal("unsupported vehicle dropdown was accepted")
	}
	if _, err := vehicleTextFieldIndex("unknown"); err == nil {
		t.Fatal("unsupported vehicle text field was accepted")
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
		want := 10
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

func TestCreateListingRejectsMoreThanTenPhotos(t *testing.T) {
	retrySafe, err := CreateListing(nil, Item{Images: make([]string, 11)}, 0)
	if err == nil {
		t.Fatal("item listing with more than 10 photos was accepted")
	}
	if !retrySafe {
		t.Fatal("photo limit validation should be safe to retry")
	}
}

func TestListingImagesSortsNumberedPhotosBeforeApplyingLimit(t *testing.T) {
	folder := t.TempDir()
	for _, name := range []string{"10.jpg", "2.jpg", "0.jpg", "1.jpg"} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(folder, "clip.mp4"), []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}

	images, err := listingImages(folder, 3)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"0.jpg", "1.jpg", "2.jpg"}
	if len(images) != len(want) {
		t.Fatalf("got %d images, want %d", len(images), len(want))
	}
	for i, path := range images {
		if got := filepath.Base(path); got != want[i] {
			t.Errorf("image %d is %q, want %q", i, got, want[i])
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

func TestRentalFormControlCountsReady(t *testing.T) {
	tests := []struct {
		name   string
		counts rentalFormControlCounts
		want   bool
	}{
		{
			name:   "complete rental form",
			counts: rentalFormControlCounts{rentalTypeDropdowns: 5, locationInputs: 1, textFields: 4, descriptions: 1, photoInputs: 1},
			want:   true,
		},
		{
			name:   "missing rental type",
			counts: rentalFormControlCounts{locationInputs: 1, textFields: 4, descriptions: 1, photoInputs: 1},
		},
		{
			name:   "missing location",
			counts: rentalFormControlCounts{rentalTypeDropdowns: 5, textFields: 4, descriptions: 1, photoInputs: 1},
		},
		{
			name:   "missing standard text field",
			counts: rentalFormControlCounts{rentalTypeDropdowns: 5, locationInputs: 1, textFields: 2, descriptions: 1, photoInputs: 1},
		},
		{
			name:   "missing description",
			counts: rentalFormControlCounts{rentalTypeDropdowns: 5, locationInputs: 1, textFields: 4, photoInputs: 1},
		},
		{
			name:   "missing photo input",
			counts: rentalFormControlCounts{rentalTypeDropdowns: 5, locationInputs: 1, textFields: 4, descriptions: 1},
		},
		{
			name:   "duplicate location fields",
			counts: rentalFormControlCounts{rentalTypeDropdowns: 5, locationInputs: 2, textFields: 4, descriptions: 1, photoInputs: 1},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.counts.ready(); got != test.want {
				t.Fatalf("rentalFormControlCounts.ready() = %t, want %t", got, test.want)
			}
		})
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

func TestMarketplaceNextButtonDisabledState(t *testing.T) {
	disabledState := "true"
	if !marketplaceNextButtonIsDisabled(&disabledState, nil) {
		t.Fatal("aria-disabled=true was not recognized")
	}
	disabledAttribute := ""
	if !marketplaceNextButtonIsDisabled(nil, &disabledAttribute) {
		t.Fatal("disabled attribute was not recognized")
	}
	enabledState := "false"
	if marketplaceNextButtonIsDisabled(&enabledState, nil) {
		t.Fatal("aria-disabled=false was treated as disabled")
	}
	if marketplaceNextButtonIsDisabled(nil, nil) {
		t.Fatal("button without disabled attributes was treated as disabled")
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
