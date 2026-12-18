package utils

import (
	"bufio"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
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

type ListingType string

const (
	ListingItems  ListingType = "items"
	ListingHouses ListingType = "houses"
)

type Listing struct {
	Type   ListingType
	Folder string
	Item   Item
	Rental HouseRental
}

var listingInfoKeys = map[string]struct{}{
	"listing_type":        {},
	"rental_type":         {},
	"number_of_bedrooms":  {},
	"number_of_bathrooms": {},
	"price_per_month":     {},
	"location":            {},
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

		imageLimit := 6
		if listingType == ListingHouses {
			imageLimit = 50
		}
		images, err := listingImages(folderPath, imageLimit)
		if err != nil {
			return nil, fmt.Errorf("read listing files %q: %w", folderPath, err)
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

func readListingInfo(path string) (map[string]string, error) {
	file, err := os.Open(path)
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
	for _, entry := range entries {
		if entry.IsDir() || strings.EqualFold(filepath.Ext(entry.Name()), ".txt") {
			continue
		}
		images = append(images, filepath.Join(folderPath, entry.Name()))
	}
	rand.Shuffle(len(images), func(i, j int) {
		images[i], images[j] = images[j], images[i]
	})
	if len(images) > limit {
		images = images[:limit]
	}
	return images, nil
}
