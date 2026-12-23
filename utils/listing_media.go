package utils

import (
	"fmt"
	"strings"

	"github.com/go-rod/rod"
)

const (
	marketplacePhotoInputSelector = `[role="main"] input[type="file"][accept*="image/"]`
)

func uploadListingImages(page *rod.Page, images []string, listingType string) error {
	photoInput, err := page.Element(marketplacePhotoInputSelector)
	if err != nil {
		return fmt.Errorf("find the %s photo input: %w", listingType, err)
	}
	if err := photoInput.SetFiles(images); err != nil {
		return fmt.Errorf("upload %s photos: %w", listingType, err)
	}
	Logger.Info(strings.ToUpper(listingType)+" PHOTOS UPLOADED", "COUNT", len(images))
	return nil
}
