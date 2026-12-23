package utils

import (
	"fmt"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

const marketplaceRentalURL = "https://web.facebook.com/marketplace/create/rental"

const (
	rentalTypeDropdownSelector = `[role="main"] [role="combobox"][aria-haspopup="listbox"]`
	rentalTextFieldsSelector   = `[role="main"] input[type="text"]:not([role="combobox"])`
	rentalDescriptionSelector  = `[role="main"] textarea`
)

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

	if err := waitForRentalFormReady(page); err != nil {
		return err
	}

	if err := chooseRentalType(page, rental.RentalType); err != nil {
		return err
	}

	if err := uploadListingImages(page, rental.Images, "rental"); err != nil {
		return err
	}

	if err := selectMarketplaceLocation(page, rental.Location); err != nil {
		return err
	}

	textFields, err := page.Elements(rentalTextFieldsSelector)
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

	descriptions, err := page.Elements(rentalDescriptionSelector)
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

type rentalFormControlCounts struct {
	rentalTypeDropdowns int
	locationInputs      int
	textFields          int
	descriptions        int
	photoInputs         int
}

func (counts rentalFormControlCounts) ready() bool {
	return counts.rentalTypeDropdowns > 0 &&
		counts.locationInputs == 1 &&
		counts.textFields >= 3 &&
		counts.descriptions == 1 &&
		counts.photoInputs == 1
}

func waitForRentalFormReady(page *rod.Page) error {
	startedAt := time.Now()
	lastLog := time.Time{}

	for {
		if WaitForInternet() {
			startedAt = time.Now()
			lastLog = time.Time{}
		}

		counts, err := readRentalFormControlCounts(page)
		if err != nil {
			if ResumeAfterConnectionError(err) {
				startedAt = time.Now()
				lastLog = time.Time{}
				continue
			}
			return fmt.Errorf("inspect rental form controls: %w", err)
		}
		if counts.ready() {
			Logger.Info(
				"RENTAL FORM READY",
				"TYPE_DROPDOWNS", counts.rentalTypeDropdowns,
				"LOCATION_INPUTS", counts.locationInputs,
				"TEXT_FIELDS", counts.textFields,
				"DESCRIPTIONS", counts.descriptions,
				"PHOTO_INPUTS", counts.photoInputs,
			)
			return nil
		}
		if lastLog.IsZero() || time.Since(lastLog) >= 15*time.Second {
			Logger.Info(
				"WAITING FOR RENTAL FORM CONTROLS",
				"WAITED", time.Since(startedAt).Round(time.Second),
				"TYPE_DROPDOWNS", counts.rentalTypeDropdowns,
				"LOCATION_INPUTS", counts.locationInputs,
				"TEXT_FIELDS", counts.textFields,
				"DESCRIPTIONS", counts.descriptions,
				"PHOTO_INPUTS", counts.photoInputs,
			)
			lastLog = time.Now()
		}
		if time.Since(startedAt) >= 60*time.Second {
			return fmt.Errorf(
				"timed out waiting for rental form controls (type dropdowns=%d, location inputs=%d, text fields=%d, descriptions=%d, photo inputs=%d)",
				counts.rentalTypeDropdowns, counts.locationInputs, counts.textFields, counts.descriptions, counts.photoInputs,
			)
		}
		time.Sleep(time.Second)
	}
}

func readRentalFormControlCounts(page *rod.Page) (rentalFormControlCounts, error) {
	var counts rentalFormControlCounts
	controls := []struct {
		name     string
		selector string
		count    *int
	}{
		{"rental type dropdowns", rentalTypeDropdownSelector, &counts.rentalTypeDropdowns},
		{"location inputs", marketplaceLocationInputSelector, &counts.locationInputs},
		{"text fields", rentalTextFieldsSelector, &counts.textFields},
		{"description fields", rentalDescriptionSelector, &counts.descriptions},
		{"photo inputs", marketplacePhotoInputSelector, &counts.photoInputs},
	}
	for _, control := range controls {
		elements, err := page.Elements(control.selector)
		if err != nil {
			return rentalFormControlCounts{}, fmt.Errorf("find rental %s: %w", control.name, err)
		}
		*control.count = len(elements)
	}
	return counts, nil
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

	if err := setFormDropdownOpen(page, rentalTypeDropdownSelector, "rental type", 0, false); err != nil {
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
			if err := setFormDropdownOpen(page, rentalTypeDropdownSelector, "rental type", 0, true); err != nil {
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
				if reopenErr := setFormDropdownOpen(page, rentalTypeDropdownSelector, "rental type", 0, true); reopenErr != nil {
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
	const nextButtonSelector = `[role="main"] [role="button"]`
	startedAt := time.Now()
	deadline := startedAt.Add(2 * time.Minute)
	lastLog := time.Time{}

	for {
		if WaitForInternet() {
			startedAt = time.Now()
			deadline = startedAt.Add(2 * time.Minute)
			lastLog = time.Time{}
		}

		buttons, err := page.Elements(nextButtonSelector)
		if err != nil {
			if ResumeAfterConnectionError(err) {
				startedAt = time.Now()
				deadline = startedAt.Add(2 * time.Minute)
				lastLog = time.Time{}
				continue
			}
			return fmt.Errorf("find listing next-step button: %w", err)
		}

		nextDisabled := true
		if len(buttons) > 0 {
			next := buttons[len(buttons)-1]
			ariaDisabled, ariaErr := next.Attribute("aria-disabled")
			disabled, disabledErr := next.Attribute("disabled")
			if ariaErr != nil || disabledErr != nil {
				return fmt.Errorf("inspect listing next-step button state")
			}
			nextDisabled = marketplaceNextButtonIsDisabled(ariaDisabled, disabled)
			if !nextDisabled {
				if err := next.Click(proto.InputMouseButtonLeft, 1); err != nil {
					return fmt.Errorf("click listing next-step button: %w", err)
				}
				return nil
			}
		}

		if lastLog.IsZero() || time.Since(lastLog) >= 15*time.Second {
			Logger.Info("WAITING FOR FACEBOOK TO ENABLE LISTING NEXT BUTTON",
				"WAITED", time.Since(startedAt).Round(time.Second),
				"BUTTONS", len(buttons),
				"DISABLED", nextDisabled,
			)
			lastLog = time.Now()
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("timed out waiting for Facebook to enable the listing Next button")
		}
		time.Sleep(time.Second)
	}
}

func marketplaceNextButtonIsDisabled(ariaDisabled, disabled *string) bool {
	return disabled != nil ||
		ariaDisabled != nil && strings.EqualFold(strings.TrimSpace(*ariaDisabled), "true")
}
