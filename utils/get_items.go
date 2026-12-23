package utils

import (
	"bufio"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

type Item struct {
	Images      []string
	Title       string
	Price       string
	Category    string
	Condition   string
	Description string
	Tags        []string
}

type HouseRental struct {
	Images      []string
	RentalType  string
	Bedrooms    string
	Bathrooms   string
	Price       string
	Location    string
	Description string
}

type VehicleListing struct {
	Images       []string
	VehicleType  string
	Location     string
	Year         string
	Make         string
	Model        string
	Mileage      string
	Price        string
	BodyStyle    string
	CleanTitle   bool
	Condition    string
	FuelType     string
	Transmission string
	Description  string
}

type ListingType string

const (
	ListingItems    ListingType = "items"
	ListingHouses   ListingType = "houses"
	ListingVehicles ListingType = "vehicles"
)

type Listing struct {
	Type    ListingType
	Folder  string
	Item    Item
	Rental  HouseRental
	Vehicle VehicleListing
}

const itemImageLimit = 10

var listingInfoKeys = map[string]struct{}{
	"listing_type":        {},
	"rental_type":         {},
	"number_of_bedrooms":  {},
	"number_of_bathrooms": {},
	"price_per_month":     {},
	"location":            {},
	"vehicle_type":        {},
	"year":                {},
	"make":                {},
	"model":               {},
	"mileage":             {},
	"body_style":          {},
	"clean_title":         {},
	"vehicle_condition":   {},
	"fuel_type":           {},
	"transmission":        {},
	"title":               {},
	"price":               {},
	"category":            {},
	"condition":           {},
	"description":         {},
	"tags":                {},
}

func GetItems(path string) ([]Item, error) {
	listings, err := GetListings(path)
	if err != nil {
		return nil, err
	}

	items := make([]Item, 0, len(listings))
	for _, listing := range listings {
		if listing.Type == ListingItems {
			items = append(items, listing.Item)
		}
	}
	return items, nil
}

func GetListings(path string) ([]Listing, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, fmt.Errorf("error reading root directory: %w", err)
	}

	listings := make([]Listing, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		folderPath := filepath.Join(path, entry.Name())
		infoPath := filepath.Join(folderPath, "info.txt")
		fields, err := readListingInfo(infoPath)
		if err != nil {
			return nil, fmt.Errorf("read listing info %q: %w", infoPath, err)
		}

		rawType := strings.TrimSpace(fields["listing_type"])
		Logger.Info("LISTING TYPE DETECTED", "FOLDER", entry.Name(), "LISTING_TYPE", rawType)
		listingType, err := normalizeListingType(rawType)
		if err != nil {
			return nil, fmt.Errorf("listing folder %q: %w", entry.Name(), err)
		}

		imageLimit := itemImageLimit
		if listingType == ListingHouses {
			imageLimit = 50
		} else if listingType == ListingVehicles {
			imageLimit = 20
		}
		images, err := listingImages(folderPath, imageLimit)
		if err != nil {
			return nil, fmt.Errorf("listing %q: %w", entry.Name(), err)
		}

		switch listingType {
		case ListingItems:
			tags := strings.Split(fields["tags"], ",")
			for i, tag := range slices.Backward(tags) {
				if strings.TrimSpace(tag) == "" {
					tags = tags[:i]
				} else {
					break
				}
			}
			listings = append(listings, Listing{
				Type:   ListingItems,
				Folder: entry.Name(),
				Item: Item{
					Images:      images,
					Title:       strings.ToUpper(strings.TrimSpace(fields["title"])),
					Price:       strings.TrimSpace(fields["price"]),
					Category:    strings.ToLower(strings.TrimSpace(fields["category"])),
					Condition:   strings.ToLower(strings.TrimSpace(fields["condition"])),
					Description: fields["description"],
					Tags:        tags,
				},
			})
		case ListingHouses:
			rental := HouseRental{
				Images:      images,
				RentalType:  strings.TrimSpace(fields["rental_type"]),
				Bedrooms:    strings.TrimSpace(fields["number_of_bedrooms"]),
				Bathrooms:   strings.TrimSpace(fields["number_of_bathrooms"]),
				Price:       strings.TrimSpace(fields["price_per_month"]),
				Location:    strings.TrimSpace(fields["location"]),
				Description: fields["description"],
			}
			if err := validateHouseRental(rental); err != nil {
				return nil, fmt.Errorf("listing folder %q: %w", entry.Name(), err)
			}
			listings = append(listings, Listing{
				Type:   ListingHouses,
				Folder: entry.Name(),
				Rental: rental,
			})
		case ListingVehicles:
			cleanTitle, err := strconv.ParseBool(strings.TrimSpace(fields["clean_title"]))
			if err != nil {
				return nil, fmt.Errorf("listing folder %q: clean_title must be true or false", entry.Name())
			}
			vehicle := VehicleListing{
				Images:       images,
				VehicleType:  strings.TrimSpace(fields["vehicle_type"]),
				Location:     strings.TrimSpace(fields["location"]),
				Year:         strings.TrimSpace(fields["year"]),
				Make:         strings.TrimSpace(fields["make"]),
				Model:        strings.TrimSpace(fields["model"]),
				Mileage:      strings.TrimSpace(fields["mileage"]),
				Price:        strings.TrimSpace(fields["price"]),
				BodyStyle:    strings.TrimSpace(fields["body_style"]),
				CleanTitle:   cleanTitle,
				Condition:    strings.TrimSpace(fields["vehicle_condition"]),
				FuelType:     strings.TrimSpace(fields["fuel_type"]),
				Transmission: strings.TrimSpace(fields["transmission"]),
				Description:  fields["description"],
			}
			if err := validateVehicleListing(vehicle); err != nil {
				return nil, fmt.Errorf("listing folder %q: %w", entry.Name(), err)
			}
			listings = append(listings, Listing{
				Type:    ListingVehicles,
				Folder:  entry.Name(),
				Vehicle: vehicle,
			})
		}
	}

	rand.Shuffle(len(listings), func(i, j int) {
		listings[i], listings[j] = listings[j], listings[i]
	})
	return listings, nil
}

func normalizeListingType(value string) (ListingType, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "item", "items":
		return ListingItems, nil
	case "houses", "house", "rental":
		return ListingHouses, nil
	case "vehicle", "vehicles":
		return ListingVehicles, nil
	default:
		if strings.TrimSpace(value) == "" {
			return "", fmt.Errorf("info.txt is missing listing_type")
		}
		return "", fmt.Errorf("unsupported listing_type %q", value)
	}
}

func validateHouseRental(rental HouseRental) error {
	if rental.RentalType == "" {
		return fmt.Errorf("info.txt is missing rental_type")
	}
	if rental.Location == "" {
		return fmt.Errorf("info.txt is missing location")
	}
	if rental.Bedrooms == "" || rental.Bathrooms == "" || rental.Price == "" || strings.TrimSpace(rental.Description) == "" {
		return fmt.Errorf("rental listing requires number_of_bedrooms, number_of_bathrooms, price_per_month, and description")
	}
	return nil
}

func validateVehicleListing(vehicle VehicleListing) error {
	required := []struct {
		name  string
		value string
	}{
		{"vehicle_type", vehicle.VehicleType},
		{"location", vehicle.Location},
		{"year", vehicle.Year},
		{"make", vehicle.Make},
		{"model", vehicle.Model},
		{"mileage", vehicle.Mileage},
		{"price", vehicle.Price},
		{"body_style", vehicle.BodyStyle},
		{"vehicle_condition", vehicle.Condition},
		{"fuel_type", vehicle.FuelType},
		{"transmission", vehicle.Transmission},
	}
	for _, field := range required {
		if strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("info.txt is missing %s", field.name)
		}
	}
	if strings.TrimSpace(vehicle.Description) == "" {
		return fmt.Errorf("info.txt is missing description")
	}
	if _, err := normalizeVehicleDropdownValue("vehicle type", vehicle.VehicleType); err != nil {
		return err
	}
	if _, err := normalizeVehicleDropdownValue("year", vehicle.Year); err != nil {
		return err
	}
	for _, field := range []struct {
		name  string
		value string
	}{
		{"body style", vehicle.BodyStyle},
		{"vehicle condition", vehicle.Condition},
		{"fuel type", vehicle.FuelType},
		{"transmission", vehicle.Transmission},
	} {
		if _, err := normalizeVehicleDropdownValue(field.name, field.value); err != nil {
			return err
		}
	}
	mileage := strings.ReplaceAll(strings.TrimSpace(vehicle.Mileage), ",", "")
	if _, err := strconv.ParseUint(mileage, 10, 64); err != nil {
		return fmt.Errorf("vehicle mileage %q must be a non-negative whole number", vehicle.Mileage)
	}
	return nil
}

func readListingInfo(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		file, err = os.Open(path + ".txt")
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()

	fields := make(map[string]string)
	var descriptionLines []string
	currentField := ""

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		key, value, hasSeparator := strings.Cut(line, ":")
		normalizedKey := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(key), " ", "_"))
		_, knownField := listingInfoKeys[normalizedKey]
		if hasSeparator && knownField {
			currentField = normalizedKey
			if currentField == "description" {
				descriptionLines = []string{strings.TrimSpace(value)}
			} else {
				fields[currentField] = strings.TrimSpace(value)
			}
			continue
		}
		if currentField == "description" {
			descriptionLines = append(descriptionLines, line)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan info.txt: %w", err)
	}
	if descriptionLines != nil {
		fields["description"] = strings.Join(descriptionLines, "\n")
	}
	return fields, nil
}

func listingImages(folderPath string, limit int) ([]string, error) {
	entries, err := os.ReadDir(folderPath)
	if err != nil {
		return nil, err
	}

	images := make([]string, 0, len(entries))
	numberedImages := make([]numberedImage, 0, len(entries))
	allImagesNumbered := true
	for _, entry := range entries {
		if entry.IsDir() || strings.EqualFold(filepath.Ext(entry.Name()), ".txt") {
			continue
		}
		extension := strings.ToLower(filepath.Ext(entry.Name()))
		if isListingVideoExtension(extension) {
			continue
		}
		path := filepath.Join(folderPath, entry.Name())
		images = append(images, path)

		number, ok := numberedImageNumber(entry.Name())
		if !ok {
			allImagesNumbered = false
			continue
		}
		numberedImages = append(numberedImages, numberedImage{path: path, number: number, name: entry.Name()})
	}
	if allImagesNumbered && len(numberedImages) > 0 {
		sort.SliceStable(numberedImages, func(i, j int) bool {
			if numberedImages[i].number == numberedImages[j].number {
				return numberedImages[i].name < numberedImages[j].name
			}
			return numberedImages[i].number < numberedImages[j].number
		})
		for i := range numberedImages {
			images[i] = numberedImages[i].path
		}
	} else {
		rand.Shuffle(len(images), func(i, j int) {
			images[i], images[j] = images[j], images[i]
		})
	}
	if len(images) > limit {
		images = images[:limit]
	}
	return images, nil
}

func isListingVideoExtension(extension string) bool {
	switch strings.ToLower(extension) {
	case ".3g2", ".3gp", ".3gpp", ".asf", ".avi", ".dat", ".divx", ".dv", ".f4v", ".flv",
		".m2ts", ".m4v", ".m4p", ".mkv", ".mod", ".mov", ".mp4", ".mpe", ".mpeg",
		".mpeg4", ".mpg", ".mts", ".nsv", ".ogm", ".ogv", ".qt", ".tod", ".ts", ".vob",
		".webm", ".wmv":
		return true
	default:
		return false
	}
}

type numberedImage struct {
	path   string
	number uint64
	name   string
}

func numberedImageNumber(name string) (uint64, bool) {
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	if stem == "" {
		return 0, false
	}
	for _, character := range stem {
		if character < '0' || character > '9' {
			return 0, false
		}
	}
	number, err := strconv.ParseUint(stem, 10, 64)
	return number, err == nil
}
