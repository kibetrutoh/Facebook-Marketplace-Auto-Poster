package utils

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

const marketplaceVehicleURL = "https://web.facebook.com/marketplace/create/vehicle"
const vehicleFormDropdownSelector = `[role="main"] label[role="combobox"][aria-haspopup="listbox"]`

var vehicleDropdownOptions = map[string][]string{
	"vehicle type":      {"Car/Truck"},
	"body style":        {"Coupe", "Truck", "Sedan", "Hatchback", "SUV", "Convertible", "Wagon", "Minivan", "Small Car", "Other"},
	"vehicle condition": {"Excellent", "Very good", "Good", "Fair", "Poor"},
	"fuel type":         {"Diesel", "Electric", "Gasoline", "Flex", "Hybrid", "Petrol", "Plug-in hybrid", "Other"},
	"transmission":      {"Manual transmission", "Automatic transmission"},
}

func CreateVehicleListing(page *rod.Page, vehicle VehicleListing, listingIndex int) (err error) {
	retrySafe := true
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("create vehicle listing: %v", recovered)
		}
		if err != nil {
			err = &listingAttemptError{err: err, retrySafe: retrySafe}
		}
	}()

	if err := validateVehicleListing(vehicle); err != nil {
		return err
	}
	if len(vehicle.Images) == 0 {
		return fmt.Errorf("vehicle listing requires at least one photo")
	}
	if len(vehicle.Images) > 20 {
		return fmt.Errorf("vehicle listing exceeds Facebook's 20-photo limit")
	}

	if err := navigateWithReconnect(page, marketplaceVehicleURL); err != nil {
		return fmt.Errorf("navigate to the vehicle listing form: %w", err)
	}
	Logger.Info("NAVIGATED TO CREATE VEHICLE LISTING PAGE")

	if err := chooseVehicleDropdown(page, "vehicle type", vehicle.VehicleType); err != nil {
		return err
	}

	photoInput, err := page.Element(`[role="main"] input[type="file"][accept*="image/"]`)
	if err != nil {
		return fmt.Errorf("find the vehicle photo input: %w", err)
	}
	if err := photoInput.SetFiles(vehicle.Images); err != nil {
		return fmt.Errorf("upload vehicle photos: %w", err)
	}
	Logger.Info("VEHICLE PHOTOS UPLOADED", "COUNT", len(vehicle.Images))

	if err := selectMarketplaceLocation(page, vehicle.Location); err != nil {
		return err
	}
	if err := chooseVehicleDropdown(page, "year", vehicle.Year); err != nil {
		return err
	}
	for _, field := range []struct {
		name  string
		value string
	}{
		{"make", vehicle.Make},
		{"model", vehicle.Model},
		{"mileage", vehicle.Mileage},
		{"price", vehicle.Price},
	} {
		if err := fillVehicleTextField(page, field.name, field.value); err != nil {
			return err
		}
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
		if err := chooseVehicleDropdown(page, field.name, field.value); err != nil {
			return err
		}
	}
	if err := setVehicleCleanTitle(page, vehicle.CleanTitle); err != nil {
		return err
	}
	if err := fillVehicleTextField(page, "description", vehicle.Description); err != nil {
		return err
	}

	Logger.Info(
		"VEHICLE LISTING FIELDS FILLED",
		"VEHICLE_TYPE", vehicle.VehicleType,
		"YEAR", vehicle.Year,
		"MAKE", vehicle.Make,
		"MODEL", vehicle.Model,
		"MILEAGE", vehicle.Mileage,
		"PRICE", vehicle.Price,
		"BODY_STYLE", vehicle.BodyStyle,
		"CLEAN_TITLE", vehicle.CleanTitle,
		"CONDITION", vehicle.Condition,
		"FUEL_TYPE", vehicle.FuelType,
		"TRANSMISSION", vehicle.Transmission,
		"LOCATION", vehicle.Location,
	)

	if err := clickNextMarketplaceStep(page); err != nil {
		return err
	}
	Logger.Info("CLICKED VEHICLE NEXT BUTTON. WAITING FOR AUDIENCE STEP...")
	if !waitForNextPage(page, "vehicle", 120) {
		return fmt.Errorf("timed out waiting for the vehicle audience step")
	}

	title := strings.TrimSpace(strings.Join([]string{vehicle.Year, vehicle.Make, vehicle.Model}, " "))
	finishMarketplaceListing(page, listingIndex, title, "vehicle", func() {
		retrySafe = false
	})
	return nil
}

func normalizeVehicleDropdownValue(fieldName, value string) (string, error) {
	fieldName = strings.ToLower(strings.TrimSpace(fieldName))
	value = strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
	if fieldName == "year" {
		year, err := strconv.Atoi(value)
		if err != nil || year < 1901 {
			return "", fmt.Errorf("unsupported vehicle year %q", value)
		}
		return strconv.Itoa(year), nil
	}

	options, ok := vehicleDropdownOptions[fieldName]
	if !ok {
		return "", fmt.Errorf("unsupported vehicle dropdown %q", fieldName)
	}
	for _, option := range options {
		if strings.EqualFold(value, option) {
			return option, nil
		}
	}
	return "", fmt.Errorf("unsupported %s %q; Facebook options are: %s", fieldName, value, strings.Join(options, ", "))
}

func chooseVehicleDropdown(page *rod.Page, fieldName, value string) error {
	canonical, err := normalizeVehicleDropdownValue(fieldName, value)
	if err != nil {
		return err
	}

	if err := setFormDropdownOpen(page, vehicleFormDropdownSelector, fieldName, false); err != nil {
		return fmt.Errorf("open vehicle %s dropdown: %w", fieldName, err)
	}

	options, err := waitForVehicleDropdownOptions(page, fieldName)
	if err != nil {
		return err
	}
	optionLabels := make([]string, len(options))
	selectedIndex := -1
	for index, option := range options {
		label, err := option.Text()
		if err != nil {
			return fmt.Errorf("read Facebook %s option %d: %w", fieldName, index+1, err)
		}
		optionLabels[index] = strings.TrimSpace(label)
		if strings.EqualFold(strings.Join(strings.Fields(label), " "), canonical) {
			selectedIndex = index
		}
	}
	if selectedIndex < 0 {
		return fmt.Errorf("Facebook does not offer %s %q; available options: %s", fieldName, canonical, strings.Join(optionLabels, ", "))
	}
	if err := options[selectedIndex].Click(proto.InputMouseButtonLeft, 1); err != nil {
		return fmt.Errorf("select Facebook %s %q: %w", fieldName, canonical, err)
	}
	if err := waitForVehicleDropdownSelection(page, fieldName, canonical); err != nil {
		return err
	}
	Logger.Info("VEHICLE DROPDOWN SELECTED", "FIELD", fieldName, "VALUE", canonical)
	return nil
}

func waitForVehicleDropdownOptions(page *rod.Page, fieldName string) ([]*rod.Element, error) {
	startedAt := time.Now()
	lastLog := time.Time{}
	for {
		if WaitForInternet() {
			if err := setFormDropdownOpen(page, vehicleFormDropdownSelector, fieldName, true); err != nil {
				if ResumeAfterConnectionError(err) {
					continue
				}
				return nil, fmt.Errorf("reopen vehicle %s dropdown after reconnection: %w", fieldName, err)
			}
			startedAt = time.Now()
			lastLog = time.Time{}
		}
		options, err := page.Elements(`[role="listbox"] [role="option"]`)
		if err != nil {
			optionErr := fmt.Errorf("find Facebook %s options: %w", fieldName, err)
			if ResumeAfterConnectionError(optionErr) {
				if reopenErr := setFormDropdownOpen(page, vehicleFormDropdownSelector, fieldName, true); reopenErr != nil {
					if ResumeAfterConnectionError(reopenErr) {
						continue
					}
					return nil, fmt.Errorf("reopen vehicle %s dropdown after reconnection: %w", fieldName, reopenErr)
				}
				startedAt = time.Now()
				lastLog = time.Time{}
				continue
			}
			return nil, optionErr
		}
		if len(options) > 0 {
			return options, nil
		}
		if lastLog.IsZero() || time.Since(lastLog) >= 15*time.Second {
			Logger.Info("WAITING FOR VEHICLE DROPDOWN OPTIONS", "FIELD", fieldName, "WAITED", time.Since(startedAt).Round(time.Second))
			lastLog = time.Now()
		}
		if time.Since(startedAt) >= 60*time.Second {
			return nil, fmt.Errorf("timed out waiting for Facebook %s dropdown options", fieldName)
		}
		time.Sleep(time.Second)
	}
}

func waitForVehicleDropdownSelection(page *rod.Page, fieldName, expected string) error {
	for range 50 {
		WaitForInternet()
		dropdowns, err := page.Elements(vehicleFormDropdownSelector)
		if err == nil {
			for _, dropdown := range dropdowns {
				text, textErr := dropdown.Text()
				if textErr == nil &&
					strings.EqualFold(vehicleDropdownPrimaryLabel(text), fieldName) &&
					strings.EqualFold(vehicleDropdownSelectedValue(text), expected) {
					return nil
				}
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("Facebook did not confirm vehicle %s selection %q", fieldName, expected)
}

func fillVehicleTextField(page *rod.Page, fieldName, value string) error {
	label, err := waitForVehicleTextField(page, fieldName)
	if err != nil {
		return err
	}
	if err := label.Input(value); err != nil {
		return fmt.Errorf("fill vehicle %s: %w", fieldName, err)
	}
	return nil
}

func waitForVehicleTextField(page *rod.Page, fieldName string) (*rod.Element, error) {
	startedAt := time.Now()
	lastLog := time.Time{}
	for {
		WaitForInternet()
		labels, err := page.Elements(`[role="main"] label`)
		if err != nil {
			return nil, fmt.Errorf("find vehicle form labels: %w", err)
		}
		for _, label := range labels {
			text, err := label.Text()
			if err != nil {
				return nil, fmt.Errorf("read vehicle form label %q: %w", fieldName, err)
			}
			if strings.EqualFold(vehicleDropdownPrimaryLabel(text), fieldName) {
				return label, nil
			}
		}
		if lastLog.IsZero() || time.Since(lastLog) >= 15*time.Second {
			Logger.Info("WAITING FOR VEHICLE FORM FIELD", "FIELD", fieldName, "WAITED", time.Since(startedAt).Round(time.Second))
			lastLog = time.Now()
		}
		time.Sleep(time.Second)
	}
}

func setVehicleCleanTitle(page *rod.Page, cleanTitle bool) error {
	checkbox, err := page.Element(`[role="main"] input[type="checkbox"][aria-label="This vehicle has a clean title."]`)
	if err != nil {
		return fmt.Errorf("find vehicle clean-title checkbox: %w", err)
	}
	checked, err := checkbox.Property("checked")
	if err != nil {
		return fmt.Errorf("read vehicle clean-title checkbox: %w", err)
	}
	if checked.Bool() == cleanTitle {
		return nil
	}
	label, err := page.Element(`[role="main"] label:has(input[type="checkbox"][aria-label="This vehicle has a clean title."])`)
	if err != nil {
		return fmt.Errorf("find vehicle clean-title control: %w", err)
	}
	if err := label.Click(proto.InputMouseButtonLeft, 1); err != nil {
		return fmt.Errorf("set vehicle clean-title checkbox: %w", err)
	}
	checked, err = checkbox.Property("checked")
	if err != nil {
		return fmt.Errorf("confirm vehicle clean-title checkbox: %w", err)
	}
	if checked.Bool() != cleanTitle {
		return fmt.Errorf("Facebook did not confirm clean-title state %t", cleanTitle)
	}
	return nil
}

func vehicleDropdownPrimaryLabel(text string) string {
	lines := strings.Split(text, "\n")
	if len(lines) == 0 {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(lines[0]))
}

func vehicleDropdownSelectedValue(text string) string {
	lines := strings.Split(text, "\n")
	if len(lines) < 2 {
		return ""
	}
	return strings.Join(strings.Fields(strings.TrimSpace(lines[len(lines)-1])), " ")
}
