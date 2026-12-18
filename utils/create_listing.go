package utils

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/input"
)

func CreateListing(page *rod.Page, i Item, listingIndex int) {

	page = page.MustNavigate("https://www.facebook.com/marketplace/create/item").MustWaitLoad()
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
	// insert images
	page.MustElement(`input[type="file"][accept="image/*,image/heif,image/heic"]`).MustSetFiles(i.Images...)
	Logger.Info("IMAGES UPLOADED", "COUNT", len(i.Images))
	page.MustElement(`div.x1n2onr6.x1ja2u2z.x9f619.x78zum5.xdt5ytf.x193iq5w.x1l7klhg.x1iyjqo2.xs83m0k.x2lwn1j.xyamay9`).MustClick()

	labels := page.MustElements(`label.x78zum5.xh8yej3`)
	for _, label := range labels {
		text := strings.ToLower(strings.TrimSpace(label.MustText()))
		switch text {
		case "title":
			label.MustInput(i.Title)
			Logger.Info("TITLE INSERTED", "TITLE", i.Title)
		case "price":
			label.MustInput(i.Price)
			Logger.Info("PRICE INSERTED", "PRICE", i.Price)
		case "category":
			selectDrawerOption(page, label, i.Category, "CATEGORY", []string{
				`div[role="button"][tabindex="0"]`,
				`div[role="button"]`,
			})
			Logger.Info("CATEGORY INSERTED", "CATEGORY", i.Category)
		case "condition":
			selectDrawerOption(page, label, i.Condition, "CONDITION", []string{
				`div[role="option"]`,
				`div[role="button"][tabindex="0"]`,
				`div[role="button"]`,
			})
			Logger.Info("CONDITION INSERTED", "CONDITION", i.Condition)
		case "description":
			label.MustInput(i.Description)
		case "product tags":
			allTags := len(i.Tags)
			if allTags > 0 {
				for _, tag := range i.Tags {
					tag = strings.TrimSpace(tag)
					label.MustInput(tag)
					err := page.Keyboard.Press(input.Enter)
					if err != nil {
						Logger.Error("FAILED TO PRESS ENTER FOR TAG", "TAG", tag, "ERR", err)
					}
				}

			}
			Logger.Info("TAGS INSERTED", "COUNT", allTags)
		}
	}

	if strings.Contains(page.MustHTML(), "Please upload at least one photo.") {
		Logger.Warn("PLEASE UPLOAD AT LEAST ONE PHOTO.")
		Logger.Warn("SOMETHING ISN'T WORKING. THIS MAY BE BECAUSE OF A TECHNICAL ERROR WE'RE WORKING TO FIX.")
		panic("Something isn't working. This may be because of a technical error we're working to fix.")
	}

	// go to next page
	page.MustElement(`div[aria-label="Next"]`).MustClick()
	Logger.Info("CLICKED NEXT BUTTON. WAITING FOR AUDIENCE STEP...")
	if !waitForNextPage(page, "item", 120) {
		panic("timed out waiting for the item audience step")
	}

	finishMarketplaceListing(page, listingIndex, i.Title, "item")
}

func finishMarketplaceListing(page *rod.Page, listingIndex int, title, listingType string) {
	// select suggested groups
	groups := page.MustElements(`div[role="checkbox"]`)
	Logger.Info("FOUND AUDIENCE GROUPS", "COUNT", len(groups))

	groupIndexes := make(map[string]int, len(groups))
	groupKeys := make([]string, 0, len(groups))
	groupNameCounts := make(map[string]int, len(groups))
	for index, group := range groups {
		groupName := strings.ToLower(normalizeOptionText(group.MustText()))
		if groupName == "" {
			groupName = fmt.Sprintf("index:%d", index)
		}

		occurrence := groupNameCounts[groupName]
		groupNameCounts[groupName]++
		groupKey := groupName
		if occurrence > 0 {
			groupKey = fmt.Sprintf("%s#%d", groupName, occurrence+1)
		}

		groupIndexes[groupKey] = index
		groupKeys = append(groupKeys, groupKey)
	}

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
		group := groups[groupIndexes[groupKey]]
		checked, disabled := audienceCheckboxState(group, groupKey, "all_visible_selection")
		if checked {
			audienceGroupSelectionCycle.markSelected(groupKey)
			tickedGroups++
			continue
		}
		if disabled {
			Logger.Info("SKIPPING DISABLED AUDIENCE GROUP", "GROUP", groupKey)
			continue
		}

		group.MustClick()
		time.Sleep(100 * time.Millisecond)
		if checkboxIsChecked(group) {
			audienceGroupSelectionCycle.markSelected(groupKey)
			tickedGroups++
		} else {
			Logger.Warn("AUDIENCE GROUP SELECTION NOT CONFIRMED", "GROUP", groupKey)
		}
	}
	Logger.Info("SELECTED AUDIENCE GROUPS", "COUNT", tickedGroups)

	if listingType == "house_rental" {
		if !waitForStructuralPostButton(page) {
			panic("timed out waiting for the rental publish button")
		}
	} else if !waitForPostButton(page) {
		panic("timed out waiting for the item publish button")
	}

	if !waitForPublishing(page, title) {
		panic("timed out waiting for listing publication confirmation")
	}

	if listingType == "item" {
		Logger.Info("PUBLISHED ITEM", "TITLE", title)
		return
	}
	Logger.Info("PUBLISHED HOUSE RENTAL", "TITLE", title)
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

func waitForPostButton(page *rod.Page) bool {
	maxRetries := 60 // Max retries (2 seconds per retry → 120 seconds)
	var postButton *rod.Element

	for range maxRetries {
		postButton = page.MustElement(`div[aria-label="Publish"]`)
		if postButton == nil {
			Logger.Info("POST BUTTON NOT FOUND, RETRYING")
			time.Sleep(2 * time.Second)
			continue
		}

		ariaDisabled, err := postButton.Attribute("aria-disabled")
		if err == nil && ariaDisabled == nil {
			Logger.Info("POST BUTTON IS READY, CLICKING")
			postButton.MustClick()
			return true
		}

		Logger.Info("POST BUTTON IS NOT READY YET, RETRYING")
		time.Sleep(2 * time.Second)
	}

	Logger.Warn("TIMEOUT REACHED WHILE WAITING FOR THE POST BUTTON")
	return false
}

func waitForStructuralPostButton(page *rod.Page) bool {
	maxRetries := 60

	for range maxRetries {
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

func selectDrawerOption(page *rod.Page, trigger *rod.Element, value string, fieldName string, selectors []string) {
	normalizedValue := strings.ToLower(strings.TrimSpace(value))
	trigger.MustClick()
	time.Sleep(1 * time.Second)

	for attempt := range 5 {
		for _, selector := range selectors {
			if clickMatchingOption(page, selector, normalizedValue, value, fieldName) {
				return
			}
		}

		Logger.Info("WAITING FOR DRAWER OPTIONS", "FIELD", fieldName, "TARGET", value, "ATTEMPT", attempt+1)
		time.Sleep(500 * time.Millisecond)
	}

	panic("failed to select " + fieldName + ": " + value)
}

func clickMatchingOption(page *rod.Page, selector string, normalizedValue string, rawValue string, fieldName string) bool {
	options := page.MustElements(selector)
	if len(options) == 0 {
		return false
	}

	for _, option := range options {
		optionText := normalizeOptionText(option.MustText())
		if optionText == "" {
			continue
		}

		if optionText == normalizedValue {
			Logger.Info("MATCHED DRAWER OPTION", "FIELD", fieldName, "TARGET", rawValue, "SELECTOR", selector, "OPTION_TEXT", option.MustText())
			option.MustClick()
			time.Sleep(500 * time.Millisecond)
			return true
		}
	}

	for _, option := range options {
		optionText := normalizeOptionText(option.MustText())
		if optionText == "" || !strings.Contains(optionText, normalizedValue) {
			continue
		}

		Logger.Info("MATCHED DRAWER OPTION", "FIELD", fieldName, "TARGET", rawValue, "SELECTOR", selector, "OPTION_TEXT", option.MustText())
		option.MustClick()
		time.Sleep(500 * time.Millisecond)
		return true
	}

	return false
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
