package utils

import (
	"fmt"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

const marketplaceRentalURL = "https://web.facebook.com/marketplace/create/rental"
const rentalTypeDropdownSelector = `[role="main"] label[role="combobox"][aria-haspopup="listbox"]`

func CreateHouseRentalListing(page *rod.Page, rental HouseRental, listingIndex int) (err error) {
	retrySafe := true
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("create house rental listing: %v", recovered)
		}
		if err != nil {
			err = &listingAttemptError{err: err, retrySafe: retrySafe}
		}
	}()

	if err := validateHouseRental(rental); err != nil {
		return err
	}
	if len(rental.Images) == 0 {
		return fmt.Errorf("house rental listing requires at least one photo")
	}
	if len(rental.Images) > 50 {
		return fmt.Errorf("house rental listing exceeds Facebook's 50-photo limit")
	}

	if err := navigateWithReconnect(page, marketplaceRentalURL); err != nil {
		return fmt.Errorf("navigate to the house rental form: %w", err)
	}
	Logger.Info("NAVIGATED TO CREATE HOUSE RENTAL PAGE")

	if err := chooseRentalType(page, rental.RentalType); err != nil {
		return err
	}

	photoInput, err := page.Element(`[role="main"] input[type="file"][accept*="image/"]`)
	if err != nil {
		return fmt.Errorf("find the rental photo input: %w", err)
	}
	if err := photoInput.SetFiles(rental.Images); err != nil {
		return fmt.Errorf("upload rental photos: %w", err)
	}
	Logger.Info("RENTAL PHOTOS UPLOADED", "COUNT", len(rental.Images))

	if err := selectMarketplaceLocation(page, rental.Location); err != nil {
		return err
	}

	textFields, err := page.Elements(`[role="main"] input[type="text"]:not([role="combobox"])`)
	if err != nil {
		return fmt.Errorf("find rental text fields: %w", err)
	}
	if len(textFields) < 3 {
		return fmt.Errorf("unsupported rental form: found %d standard text fields, need at least 3", len(textFields))
	}
	for _, field := range []struct {
		name  string
		input string
		elem  *rod.Element
	}{
		{"bedrooms", rental.Bedrooms, textFields[0]},
		{"bathrooms", rental.Bathrooms, textFields[1]},
		{"price per month", rental.Price, textFields[2]},
	} {
		if err := field.elem.Input(field.input); err != nil {
			return fmt.Errorf("fill rental %s: %w", field.name, err)
		}
	}

	descriptions, err := page.Elements(`[role="main"] textarea`)
	if err != nil {
		return fmt.Errorf("find rental description field: %w", err)
	}
	if len(descriptions) != 1 {
		return fmt.Errorf("unsupported rental form: found %d description fields, want 1", len(descriptions))
	}
	if err := descriptions[0].Input(rental.Description); err != nil {
		return fmt.Errorf("fill rental description: %w", err)
	}
	Logger.Info("HOUSE RENTAL FIELDS FILLED",
		"RENTAL_TYPE", rental.RentalType,
		"BEDROOMS", rental.Bedrooms,
		"BATHROOMS", rental.Bathrooms,
		"PRICE_PER_MONTH", rental.Price,
		"LOCATION", rental.Location,
	)

	if err := clickNextMarketplaceStep(page); err != nil {
		return err
	}
	Logger.Info("CLICKED RENTAL NEXT BUTTON. WAITING FOR AUDIENCE STEP...")
	if !waitForNextPage(page, "rental", 120) {
		return fmt.Errorf("timed out waiting for the rental audience step")
	}

	title := strings.TrimSpace(strings.SplitN(rental.Description, "\n", 2)[0])
	finishMarketplaceListing(page, listingIndex, title, "house_rental", func() {
		retrySafe = false
	})
	return nil
}

func rentalTypeOptionIndex(value string) (int, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "house":
		return 0, nil
	case "townhouse":
		return 1, nil
	case "apartment/condo", "apartment", "condo":
		return 2, nil
	case "room only":
		return 3, nil
	default:
		return 0, fmt.Errorf("unsupported rental_type %q", value)
	}
}

func chooseRentalType(page *rod.Page, value string) error {
	index, err := rentalTypeOptionIndex(value)
	if err != nil {
		return err
	}

	if err := setFormDropdownOpen(page, rentalTypeDropdownSelector, "rental type", false); err != nil {
		return fmt.Errorf("open rental type dropdown: %w", err)
	}
	options, err := waitForRentalTypeOptions(page)
	if err != nil {
		return err
	}
	if err := options[index].Click(proto.InputMouseButtonLeft, 1); err != nil {
		return fmt.Errorf("select rental type option %d: %w", index, err)
	}

	for range 30 {
		WaitForInternet()
		dropdowns, queryErr := page.Elements(rentalTypeDropdownSelector)
		if queryErr == nil && len(dropdowns) > 0 {
			expanded, attrErr := dropdowns[0].Attribute("aria-expanded")
			if attrErr == nil && (expanded == nil || !strings.EqualFold(strings.TrimSpace(*expanded), "true")) {
				Logger.Info("RENTAL TYPE SELECTED", "RENTAL_TYPE", value, "OPTION_INDEX", index)
				return nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("Facebook did not confirm the rental type selection")
}

func waitForRentalTypeOptions(page *rod.Page) ([]*rod.Element, error) {
	startedAt := time.Now()
	lastLog := time.Time{}

	for {
		if WaitForInternet() {
			if err := setFormDropdownOpen(page, rentalTypeDropdownSelector, "rental type", true); err != nil {
				if ResumeAfterConnectionError(err) {
					continue
				}
				return nil, fmt.Errorf("reopen rental type dropdown after reconnection: %w", err)
			}
			startedAt = time.Now()
			lastLog = time.Time{}
		}
		options, err := page.Elements(`[role="listbox"] [role="option"]`)
		if err != nil {
			optionErr := fmt.Errorf("find rental type options: %w", err)
			if ResumeAfterConnectionError(optionErr) {
				if reopenErr := setFormDropdownOpen(page, rentalTypeDropdownSelector, "rental type", true); reopenErr != nil {
					if ResumeAfterConnectionError(reopenErr) {
						continue
					}
					return nil, fmt.Errorf("reopen rental type dropdown after reconnection: %w", reopenErr)
				}
				startedAt = time.Now()
				lastLog = time.Time{}
				continue
			}
			return nil, optionErr
		}
		if len(options) == 4 {
			return options, nil
		}
		if lastLog.IsZero() || time.Since(lastLog) >= 15*time.Second {
			Logger.Info(
				"WAITING FOR RENTAL TYPE OPTIONS",
				"WAITED", time.Since(startedAt).Round(time.Second),
				"OPTIONS_FOUND", len(options),
			)
			lastLog = time.Now()
		}
		if time.Since(startedAt) >= 60*time.Second {
			return nil, fmt.Errorf("unsupported rental-type menu: found %d options, want 4", len(options))
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func clickNextMarketplaceStep(page *rod.Page) error {
	buttons, err := page.Elements(`[role="main"] [role="button"]`)
	if err != nil {
		return fmt.Errorf("find the listing next-step button: %w", err)
	}
	if len(buttons) == 0 {
		return fmt.Errorf("listing form has no next-step button")
	}

	next := buttons[len(buttons)-1]
	ariaDisabled, ariaErr := next.Attribute("aria-disabled")
	disabled, disabledErr := next.Attribute("disabled")
	if ariaErr != nil || disabledErr != nil {
		return fmt.Errorf("could not inspect rental next-step button")
	}
	if err := rentalNextButtonStateError(ariaDisabled, disabled); err != nil {
		return err
	}
	if err := next.Click(proto.InputMouseButtonLeft, 1); err != nil {
		return fmt.Errorf("click the rental next-step button: %w", err)
	}
	return nil
}

func rentalNextButtonStateError(ariaDisabled, disabled *string) error {
	if disabled != nil || ariaDisabled != nil && strings.EqualFold(strings.TrimSpace(*ariaDisabled), "true") {
		return fmt.Errorf("rental form is not ready to continue; Facebook still reports Next as disabled")
	}
	return nil
}
