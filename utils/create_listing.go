package utils

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/input"
	"github.com/go-rod/rod/lib/proto"
)

func CreateListing(page *rod.Page, i Item, listingIndex int) (retrySafe bool, err error) {
	retrySafe = true
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("create item listing: %v", recovered)
		}
	}()

	if len(i.Images) > itemImageLimit {
		return retrySafe, fmt.Errorf("item listing exceeds Facebook's %d-photo limit", itemImageLimit)
	}
	if len(i.Images) == 0 {
		return retrySafe, fmt.Errorf("item listing requires at least one photo")
	}
	if err := navigateWithReconnect(page, "https://www.facebook.com/marketplace/create/item"); err != nil {
		panic(fmt.Errorf("navigate to the item listing form: %w", err))
	}
	Logger.Info("NAVIGATED TO CREATE ITEM PAGE")
	if page.MustHas(`div.x1n2onr6.x1ja2u2z.x9f619.x78zum5.xdt5ytf.x2lah0s.x193iq5w.xyamay9.x1l90r2v`) {
		elements := page.MustElements(`div.x1n2onr6.x1ja2u2z.x9f619.x78zum5.xdt5ytf.x2lah0s.x193iq5w.xyamay9.x1l90r2v`)

		for _, element := range elements {
			if strings.Contains(element.MustText(), "Limit reached") {
				Logger.Warn("LIMIT REACHED")
				Logger.Warn("YOU ARE NOT ABLE TO CREATE NEW LISTINGS AT THE MOMENT. WE LIMIT HOW OFTEN SELLERS CAN POST IN AN EFFORT TO BUILD A BETTER COMMUNITY FOR EVERYONE.")
				panic("Limit reached")
			}
		}
	}
	if err := uploadListingImages(page, i.Images, "item"); err != nil {
		panic(err)
	}
	page.MustElement(`div.x1n2onr6.x1ja2u2z.x9f619.x78zum5.xdt5ytf.x193iq5w.x1l7klhg.x1iyjqo2.xs83m0k.x2lwn1j.xyamay9`).MustClick()

	textInputs, err := waitForItemTextInputs(page, 2)
	if err != nil {
		panic(err)
	}
	if err := textInputs[0].Input(i.Title); err != nil {
		panic(fmt.Errorf("fill item title: %w", err))
	}
	Logger.Info("TITLE INSERTED", "TITLE", i.Title)
	if err := textInputs[1].Input(i.Price); err != nil {
		panic(fmt.Errorf("fill item price: %w", err))
	}
	Logger.Info("PRICE INSERTED", "PRICE", i.Price)

	selectDrawerOption(page, i.Category, "CATEGORY", []string{
		`div[role="button"][tabindex="0"]`,
		`div[role="button"]`,
	})
	Logger.Info("CATEGORY INSERTED", "CATEGORY", i.Category)
	selectDrawerOption(page, i.Condition, "CONDITION", []string{
		`div[role="option"]`,
		`div[role="button"][tabindex="0"]`,
		`div[role="button"]`,
	})
	Logger.Info("CONDITION INSERTED", "CONDITION", i.Condition)

	minimumTextAreas := 1
	if len(i.Tags) > 0 {
		minimumTextAreas++
	}
	textAreas, err := waitForItemTextAreas(page, minimumTextAreas)
	if err != nil {
		panic(fmt.Errorf("find item description field: %w", err))
	}
	if err := textAreas[0].Input(i.Description); err != nil {
		panic(fmt.Errorf("fill item description: %w", err))
	}

	allTags := len(i.Tags)
	if allTags > 0 {
		tagInput := textAreas[1]
		for _, tag := range i.Tags {
			tag = strings.TrimSpace(tag)
			if err := tagInput.Input(tag); err != nil {
				panic(fmt.Errorf("fill item tag %q: %w", tag, err))
			}
			if err := page.Keyboard.Press(input.Enter); err != nil {
				Logger.Error("FAILED TO PRESS ENTER FOR TAG", "TAG", tag, "ERR", err)
			}
		}
	}
	Logger.Info("TAGS INSERTED", "COUNT", allTags)

	if strings.Contains(page.MustHTML(), "Please upload at least one photo.") {
		Logger.Warn("PLEASE UPLOAD AT LEAST ONE PHOTO.")
		Logger.Warn("SOMETHING ISN'T WORKING. THIS MAY BE BECAUSE OF A TECHNICAL ERROR WE'RE WORKING TO FIX.")
		panic("Something isn't working. This may be because of a technical error we're working to fix.")
	}

	// go to next page
	if err := clickNextMarketplaceStep(page); err != nil {
		panic(err)
	}
	Logger.Info("CLICKED NEXT BUTTON. WAITING FOR AUDIENCE STEP...")
	if !waitForNextPage(page, "item", 120) {
		panic("timed out waiting for the item audience step")
	}

	finishMarketplaceListing(page, listingIndex, i.Title, "item", func() {
		retrySafe = false
	})
	return false, nil
}

func finishMarketplaceListing(page *rod.Page, listingIndex int, title, listingType string, beforePublish func()) {
	WaitForInternet()
	groups, groupKeys, err := readAudienceGroups(page)
	for err != nil {
		if !ResumeAfterConnectionError(err) {
			panic(err)
		}
		Logger.Info("RETRYING AUDIENCE GROUP DISCOVERY AFTER RECONNECTION")
		groups, groupKeys, err = readAudienceGroups(page)
	}
	Logger.Info("FOUND AUDIENCE GROUPS", "COUNT", len(groups))

	uniqueGroupOrder := audienceGroupSelectionCycle.next(groupKeys, 0)
	groupOrder := prioritizeAudienceGroupOrder(groupKeys, uniqueGroupOrder)
	Logger.Info("SELECTING AUDIENCE GROUPS",
		"STRATEGY", "ALL_VISIBLE_PRIORITIZE_CYCLE_UNIQUE",
		"LISTING_INDEX", listingIndex,
		"CYCLE_UNIQUE", len(uniqueGroupOrder),
		"VISIBLE", len(groupOrder),
	)

	tickedGroups := 0
	for _, groupKey := range groupOrder {
		checked, disabled, err := retryAudienceGroupSelection(
			groupKey,
			func() (bool, bool, error) {
				return selectAudienceGroup(page, groupKey)
			},
			func() { WaitForInternet() },
			ResumeAfterConnectionError,
		)
		if err != nil {
			panic(err)
		}
		if checked {
			audienceGroupSelectionCycle.markSelected(groupKey)
			tickedGroups++
		} else if disabled {
			Logger.Info("SKIPPING DISABLED AUDIENCE GROUP", "GROUP", groupKey)
		} else {
			Logger.Warn("AUDIENCE GROUP SELECTION NOT CONFIRMED", "GROUP", groupKey)
		}
	}
	Logger.Info("SELECTED AUDIENCE GROUPS", "COUNT", tickedGroups)

	if !waitForStructuralPostButton(page, beforePublish) {
		panic("timed out waiting for the listing publish button")
	}

	if !waitForPublishing(page, title) {
		panic("timed out waiting for listing publication confirmation")
	}

	switch listingType {
	case "item":
		Logger.Info("PUBLISHED ITEM", "TITLE", title)
	case "house_rental":
		Logger.Info("PUBLISHED HOUSE RENTAL", "TITLE", title)
	case "vehicle":
		Logger.Info("PUBLISHED VEHICLE", "TITLE", title)
	default:
		Logger.Info("PUBLISHED LISTING", "TITLE", title, "LISTING_TYPE", listingType)
	}
}

func retryAudienceGroupSelection(
	groupKey string,
	selectGroup func() (bool, bool, error),
	waitForInternet func(),
	resumeAfterError func(error) bool,
) (bool, bool, error) {
	for {
		waitForInternet()
		checked, disabled, err := selectGroup()
		if err == nil {
			return checked, disabled, nil
		}
		if !resumeAfterError(err) {
			return false, false, err
		}
		Logger.Info("RESUMING AUDIENCE GROUP SELECTION AFTER RECONNECTION", "GROUP", groupKey)
	}
}

func readAudienceGroups(page *rod.Page) (groups []*rod.Element, groupKeys []string, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("read audience groups: %v", recovered)
		}
	}()

	groups = page.MustElements(`div[role="checkbox"]`)
	groupKeys = make([]string, 0, len(groups))
	groupNameCounts := make(map[string]int, len(groups))
	for index, group := range groups {
		groupKeys = append(groupKeys, audienceGroupKey(group.MustText(), index, groupNameCounts))
	}
	return groups, groupKeys, nil
}

func selectAudienceGroup(page *rod.Page, groupKey string) (checked, disabled bool, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("select audience group %q: %v", groupKey, recovered)
		}
	}()

	groups := page.MustElements(`div[role="checkbox"]`)
	groupNameCounts := make(map[string]int, len(groups))
	for index, group := range groups {
		if audienceGroupKey(group.MustText(), index, groupNameCounts) != groupKey {
			continue
		}

		checked, disabled = audienceCheckboxState(group, groupKey, "all_visible_selection")
		if checked || disabled {
			return checked, disabled, nil
		}

		group.MustClick()
		time.Sleep(100 * time.Millisecond)
		return checkboxIsChecked(group), false, nil
	}
	return false, false, fmt.Errorf("audience group %q is no longer visible", groupKey)
}

func audienceGroupKey(name string, index int, nameCounts map[string]int) string {
	groupName := strings.ToLower(normalizeOptionText(name))
	if groupName == "" {
		groupName = fmt.Sprintf("index:%d", index)
	}

	occurrence := nameCounts[groupName]
	nameCounts[groupName]++
	if occurrence > 0 {
		return fmt.Sprintf("%s#%d", groupName, occurrence+1)
	}
	return groupName
}

func prioritizeAudienceGroupOrder(groupKeys, uniqueGroupKeys []string) []string {
	order := make([]string, 0, len(groupKeys))
	seen := make(map[string]struct{}, len(groupKeys))

	for _, key := range uniqueGroupKeys {
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		order = append(order, key)
	}

	for _, key := range groupKeys {
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		order = append(order, key)
	}

	return order
}

func audienceCheckboxState(group *rod.Element, groupKey, phase string) (checked, disabled bool) {
	checked = checkboxIsChecked(group)
	disabled = checkboxIsDisabled(group)
	Logger.Info("AUDIENCE CHECKBOX STATE",
		"GROUP", groupKey,
		"PHASE", phase,
		"STATE", audienceCheckboxStateName(checked, disabled),
		"CHECKED", checked,
		"DISABLED", disabled,
		"ENABLED", !disabled,
	)
	return checked, disabled
}

func audienceCheckboxStateName(checked, disabled bool) string {
	if checked {
		return "selected"
	}
	if disabled {
		return "disabled"
	}
	return "active_unselected"
}

func checkboxIsDisabled(group *rod.Element) bool {
	ariaDisabled := checkboxAttribute(group, "aria-disabled")
	if ariaDisabled != nil && strings.EqualFold(strings.TrimSpace(*ariaDisabled), "true") {
		return true
	}

	if checkboxAttribute(group, "disabled") != nil {
		return true
	}

	hasDisabledIcon, _, err := group.Has(`i.xmgbrsx`)
	if err != nil {
		panic(fmt.Errorf("read disabled audience group icon: %w", err))
	}
	return hasDisabledIcon
}

func checkboxIsChecked(group *rod.Element) bool {
	ariaChecked := checkboxAttribute(group, "aria-checked")
	return ariaChecked != nil && strings.EqualFold(strings.TrimSpace(*ariaChecked), "true")
}

func checkboxAttribute(group *rod.Element, name string) *string {
	value, err := group.Attribute(name)
	if err != nil {
		panic(fmt.Errorf("read %s from audience group checkbox: %w", name, err))
	}
	return value
}

func waitForNextPage(page *rod.Page, listingType string, timeoutSeconds int) bool {
	maxRetries := timeoutSeconds / 3 // Convert timeout to retry count

	for i := range maxRetries {
		WaitForInternet()
		currentURL := page.MustInfo().URL

		current, err := url.Parse(currentURL)
		if err == nil && current.Path == "/marketplace/create/"+listingType && current.Query().Get("step") == "audience" {
			Logger.Info("SUCCESSFULLY REACHED AUDIENCE STEP")
			time.Sleep(3 * time.Second)
			return true
		}

		Logger.Info("WAITING FOR NEXT PAGE", "RETRY", i+1)
		time.Sleep(3 * time.Second)
	}

	Logger.Warn("TIMEOUT REACHED WHILE WAITING FOR THE AUDIENCE STEP")
	return false
}

func waitForStructuralPostButton(page *rod.Page, beforePublish func()) bool {
	maxRetries := 60

	for range maxRetries {
		WaitForInternet()
		buttons := page.MustElements(`[role="main"] [role="button"]`)
		if len(buttons) == 0 {
			Logger.Info("POST BUTTON NOT FOUND, RETRYING")
			time.Sleep(2 * time.Second)
			continue
		}

		postButton := buttons[len(buttons)-1]
		ariaDisabled, ariaErr := postButton.Attribute("aria-disabled")
		disabled, disabledErr := postButton.Attribute("disabled")
		isDisabled := disabled != nil || ariaErr == nil && ariaDisabled != nil && strings.EqualFold(strings.TrimSpace(*ariaDisabled), "true")
		if ariaErr == nil && disabledErr == nil && !isDisabled {
			Logger.Info("POST BUTTON IS READY, CLICKING")
			if beforePublish != nil {
				beforePublish()
			}
			postButton.MustClick()
			return true
		}

		Logger.Info("POST BUTTON IS NOT READY YET, RETRYING")
		time.Sleep(2 * time.Second)
	}

	Logger.Warn("TIMEOUT REACHED WHILE WAITING FOR THE POST BUTTON")
	return false
}

func waitForPublishing(page *rod.Page, title string) bool {
	maxRetries := 60 // (2 seconds per retry → 120 seconds total)

	for i := range maxRetries {
		WaitForInternet()
		currentURL := page.MustInfo().URL

		// First, check if the item was published
		if strings.Contains(currentURL, "marketplace/you/selling") {
			Logger.Info("ITEM PUBLISHED SUCCESSFULLY", "TITLE", title)
			return true
		}

		// Check for the "Something isn't working" error
		somethingIsntWorking := strings.Contains(page.MustHTML(), "Something isn't working. This may be because of a technical error we're working to fix.")
		if somethingIsntWorking {
			panic("Something isn't working. This may be because of a technical error we're working to fix.")
		}

		// If neither condition is met, continue waiting
		Logger.Info("WAITING FOR PUBLISHING TO COMPLETE", "TITLE", title, "RETRY", i+1, "MAX_RETRIES", maxRetries)
		time.Sleep(2 * time.Second)
	}

	Logger.Warn("TIMEOUT REACHED WHILE PUBLISHING ITEM")
	return false
}

func waitForItemTextInputs(page *rod.Page, minimum int) ([]*rod.Element, error) {
	startedAt := time.Now()
	lastLog := time.Time{}

	for {
		WaitForInternet()
		inputs, err := page.Elements(`[role="main"] input[type="text"]`)
		if err != nil {
			return nil, fmt.Errorf("find item text fields: %w", err)
		}
		if len(inputs) >= minimum {
			return inputs, nil
		}
		if lastLog.IsZero() || time.Since(lastLog) >= 15*time.Second {
			Logger.Info(
				"WAITING FOR ITEM TEXT FIELDS",
				"FOUND", len(inputs),
				"NEED", minimum,
				"WAITED", time.Since(startedAt).Round(time.Second),
			)
			lastLog = time.Now()
		}
		if time.Since(startedAt) >= 60*time.Second {
			return nil, fmt.Errorf("timed out waiting for item text fields: found %d, need %d", len(inputs), minimum)
		}
		time.Sleep(time.Second)
	}
}

func waitForItemTextAreas(page *rod.Page, minimum int) ([]*rod.Element, error) {
	startedAt := time.Now()
	lastLog := time.Time{}

	for {
		WaitForInternet()
		fields, err := page.Elements(`[role="main"] textarea`)
		if err != nil {
			return nil, fmt.Errorf("find item text areas: %w", err)
		}
		if len(fields) >= minimum {
			return fields, nil
		}
		if lastLog.IsZero() || time.Since(lastLog) >= 15*time.Second {
			Logger.Info(
				"WAITING FOR ITEM TEXT AREAS",
				"FOUND", len(fields),
				"NEED", minimum,
				"WAITED", time.Since(startedAt).Round(time.Second),
			)
			lastLog = time.Now()
		}
		if time.Since(startedAt) >= 60*time.Second {
			return nil, fmt.Errorf("timed out waiting for item text areas: found %d, need %d", len(fields), minimum)
		}
		time.Sleep(time.Second)
	}
}

func selectDrawerOption(page *rod.Page, value string, fieldName string, selectors []string) {
	normalizedValue := strings.ToLower(strings.TrimSpace(value))
	triggerSelector := ""
	triggerIndex := 0
	switch strings.ToUpper(fieldName) {
	case "CATEGORY":
		triggerSelector = `[role="main"] [role="combobox"]:not([aria-haspopup])`
	case "CONDITION":
		triggerSelector = `[role="main"] [role="combobox"][aria-haspopup="listbox"]`
	default:
		panic(fmt.Errorf("unsupported listing dropdown field %q", fieldName))
	}

	reopenAfterReconnect := false
	if err := setFormDropdownOpen(page, triggerSelector, fieldName, triggerIndex, false); err != nil {
		if !ResumeAfterConnectionError(err) {
			panic(err)
		}
		reopenAfterReconnect = true
	}
	startedAt := time.Now()
	lastLog := time.Time{}

	for {
		if WaitForInternet() {
			reopenAfterReconnect = true
			startedAt = time.Now()
		}
		if reopenAfterReconnect {
			Logger.Info("REOPENING ITEM DROPDOWN AFTER RECONNECTION", "FIELD", fieldName)
			if err := setFormDropdownOpen(page, triggerSelector, fieldName, triggerIndex, true); err != nil {
				if ResumeAfterConnectionError(err) {
					startedAt = time.Now()
					continue
				}
				panic(err)
			}
			reopenAfterReconnect = false
		}

		for _, selector := range selectors {
			selected, err := clickMatchingOption(page, selector, normalizedValue, value, fieldName)
			if err != nil {
				if ResumeAfterConnectionError(err) {
					reopenAfterReconnect = true
					startedAt = time.Now()
					break
				}
				panic(err)
			}
			if selected {
				return
			}
		}
		if reopenAfterReconnect {
			continue
		}
		if lastLog.IsZero() || time.Since(lastLog) >= 15*time.Second {
			Logger.Info(
				"WAITING FOR DRAWER OPTION",
				"FIELD", fieldName,
				"TARGET", value,
				"WAITED", time.Since(startedAt).Round(time.Second),
			)
			lastLog = time.Now()
		}
		if time.Since(startedAt) >= 60*time.Second {
			panic(fmt.Errorf("timed out waiting for %s dropdown option %q", strings.ToLower(fieldName), value))
		}
		time.Sleep(time.Second)
	}
}

func setFormDropdownOpen(page *rod.Page, selector, fieldName string, dropdownIndex int, reopen bool) error {
	for attempt := 1; attempt <= 3; attempt++ {
		trigger, err := waitForFormDropdown(page, selector, fieldName, dropdownIndex)
		if err != nil {
			return err
		}

		expanded, err := trigger.Attribute("aria-expanded")
		if err != nil {
			return fmt.Errorf("read %s dropdown state: %w", strings.ToLower(fieldName), err)
		}
		isExpanded := expanded != nil && strings.EqualFold(strings.TrimSpace(*expanded), "true")
		if isExpanded && !reopen {
			return nil
		}
		if isExpanded {
			if err := trigger.Click(proto.InputMouseButtonLeft, 1); err != nil {
				return fmt.Errorf("close %s dropdown before reopening: %w", strings.ToLower(fieldName), err)
			}
			if err := waitForFormDropdownState(page, selector, fieldName, dropdownIndex, false); err != nil {
				return err
			}
			trigger, err = waitForFormDropdown(page, selector, fieldName, dropdownIndex)
			if err != nil {
				return err
			}
		}
		if err := trigger.Click(proto.InputMouseButtonLeft, 1); err != nil {
			return fmt.Errorf("open %s dropdown: %w", strings.ToLower(fieldName), err)
		}
		if err := waitForFormDropdownState(page, selector, fieldName, dropdownIndex, true); err == nil {
			return nil
		} else {
			Logger.Warn("ITEM DROPDOWN DID NOT OPEN", "FIELD", fieldName, "ATTEMPT", attempt, "ERR", err)
		}
		reopen = false
	}
	return fmt.Errorf("could not open %s dropdown after three attempts", strings.ToLower(fieldName))
}

func waitForFormDropdownState(page *rod.Page, selector, fieldName string, dropdownIndex int, wantExpanded bool) error {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if WaitForInternet() {
			deadline = time.Now().Add(5 * time.Second)
		}
		dropdowns, err := page.Elements(selector)
		if err != nil {
			return fmt.Errorf("check %s dropdown state: %w", strings.ToLower(fieldName), err)
		}
		if len(dropdowns) > dropdownIndex {
			expanded, err := dropdowns[dropdownIndex].Attribute("aria-expanded")
			if err != nil {
				return fmt.Errorf("read %s dropdown state: %w", strings.ToLower(fieldName), err)
			}
			isExpanded := expanded != nil && strings.EqualFold(strings.TrimSpace(*expanded), "true")
			if isExpanded == wantExpanded {
				return nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("%s dropdown did not become expanded=%t", strings.ToLower(fieldName), wantExpanded)
}

func waitForFormDropdown(page *rod.Page, selector, fieldName string, dropdownIndex int) (*rod.Element, error) {
	startedAt := time.Now()
	lastLog := time.Time{}

	for {
		if WaitForInternet() {
			startedAt = time.Now()
		}
		dropdowns, err := page.Elements(selector)
		if err != nil {
			return nil, fmt.Errorf("find %s dropdown: %w", strings.ToLower(fieldName), err)
		}
		found := len(dropdowns)
		if len(dropdowns) > dropdownIndex {
			Logger.Info("FORM DROPDOWN READY", "FIELD", fieldName, "INDEX", dropdownIndex)
			return dropdowns[dropdownIndex], nil
		}
		if lastLog.IsZero() || time.Since(lastLog) >= 15*time.Second {
			Logger.Info(
				"WAITING FOR FORM DROPDOWN",
				"FIELD", fieldName,
				"WAITED", time.Since(startedAt).Round(time.Second),
				"SELECTOR", selector,
				"FOUND", found,
				"INDEX", dropdownIndex,
			)
			lastLog = time.Now()
		}
		if time.Since(startedAt) >= 60*time.Second {
			return nil, fmt.Errorf(
				"timed out waiting for %s dropdown at index %d: found %d using %q",
				strings.ToLower(fieldName), dropdownIndex, found, selector,
			)
		}
		time.Sleep(time.Second)
	}
}

func clickMatchingOption(page *rod.Page, selector string, normalizedValue string, rawValue string, fieldName string) (bool, error) {
	options, err := page.Elements(selector)
	if err != nil {
		return false, fmt.Errorf("find %s options using %q: %w", strings.ToLower(fieldName), selector, err)
	}
	if len(options) == 0 {
		return false, nil
	}

	for _, option := range options {
		text, err := option.Text()
		if err != nil {
			return false, fmt.Errorf("read %s option text: %w", strings.ToLower(fieldName), err)
		}
		optionText := normalizeOptionText(text)
		if optionText == "" {
			continue
		}

		if optionText == normalizedValue {
			Logger.Info("MATCHED DRAWER OPTION", "FIELD", fieldName, "TARGET", rawValue, "SELECTOR", selector, "OPTION_TEXT", text)
			if err := option.Click(proto.InputMouseButtonLeft, 1); err != nil {
				return false, fmt.Errorf("select %s option %q: %w", strings.ToLower(fieldName), rawValue, err)
			}
			time.Sleep(500 * time.Millisecond)
			return true, nil
		}
	}

	for _, option := range options {
		text, err := option.Text()
		if err != nil {
			return false, fmt.Errorf("read %s option text: %w", strings.ToLower(fieldName), err)
		}
		optionText := normalizeOptionText(text)
		if optionText == "" || !strings.Contains(optionText, normalizedValue) {
			continue
		}

		Logger.Info("MATCHED DRAWER OPTION", "FIELD", fieldName, "TARGET", rawValue, "SELECTOR", selector, "OPTION_TEXT", text)
		if err := option.Click(proto.InputMouseButtonLeft, 1); err != nil {
			return false, fmt.Errorf("select %s option %q: %w", strings.ToLower(fieldName), rawValue, err)
		}
		time.Sleep(500 * time.Millisecond)
		return true, nil
	}

	return false, nil
}

func normalizeOptionText(text string) string {
	text = strings.ToLower(strings.TrimSpace(text))
	if text == "" {
		return ""
	}

	lines := strings.Split(text, "\n")
	primary := strings.TrimSpace(lines[0])
	if primary != "" {
		return primary
	}

	return text
}
