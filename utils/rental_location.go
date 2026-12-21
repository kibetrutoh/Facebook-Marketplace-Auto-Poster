package utils

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

const (
	marketplaceLocationInputSelector   = `[role="main"] input[role="combobox"][type="text"][autocomplete="off"]`
	marketplaceLocationOptionsSelector = `[role="listbox"] > [role="option"]`
)

func selectMarketplaceLocation(page *rod.Page, query string) error {
	query = strings.TrimSpace(query)
	if len(rentalLocationTokens(query)) == 0 {
		return fmt.Errorf("Marketplace location is empty or invalid")
	}

	fields, err := page.Elements(marketplaceLocationInputSelector)
	if err != nil {
		return fmt.Errorf("find Marketplace location input: %w", err)
	}
	if len(fields) != 1 {
		return fmt.Errorf("unsupported Marketplace form: found %d location inputs, want 1", len(fields))
	}
	currentValue, err := fields[0].Property("value")
	if err != nil {
		return fmt.Errorf("read current Marketplace location: %w", err)
	}
	if !currentValue.Nil() && strings.Join(rentalLocationTokens(currentValue.Str()), " ") == strings.Join(rentalLocationTokens(query), " ") {
		Logger.Info("MARKETPLACE LOCATION ALREADY MATCHES", "LOCATION", currentValue.Str())
		return nil
	}
	if err := fields[0].Input(query); err != nil {
		return fmt.Errorf("search Marketplace location %q: %w", query, err)
	}

	options, labels, err := waitForRentalLocationOptions(page, query)
	if err != nil {
		return fmt.Errorf("load Facebook location suggestions for %q: %w", query, err)
	}
	selectedIndex, selectedScore, err := bestRentalLocationOption(query, labels)
	for index, label := range labels {
		Logger.Info(
			"MARKETPLACE LOCATION OPTION",
			"QUERY", query,
			"INDEX", index+1,
			"OPTION", label,
			"SCORE", rentalLocationScore(query, rentalLocationPrimaryText(label)),
		)
	}
	if err != nil {
		return err
	}
	Logger.Info(
		"SELECTING BEST MARKETPLACE LOCATION",
		"QUERY", query,
		"OPTION", rentalLocationPrimaryText(labels[selectedIndex]),
		"INDEX", selectedIndex+1,
		"SCORE", selectedScore,
		"OPTIONS", len(options),
	)
	if err := options[selectedIndex].Click(proto.InputMouseButtonLeft, 1); err != nil {
		return fmt.Errorf("select Facebook location %q: %w", labels[selectedIndex], err)
	}

	expected := rentalLocationTokens(rentalLocationPrimaryText(labels[selectedIndex]))
	for range 50 {
		WaitForInternet()
		fields, err = page.Elements(marketplaceLocationInputSelector)
		if err == nil && len(fields) == 1 {
			value, valueErr := fields[0].Property("value")
			remaining, optionsErr := page.Elements(marketplaceLocationOptionsSelector)
			if valueErr == nil && optionsErr == nil && len(remaining) == 0 && !value.Nil() &&
				strings.Join(rentalLocationTokens(value.Str()), " ") == strings.Join(expected, " ") {
				Logger.Info("MARKETPLACE LOCATION SELECTION CONFIRMED", "LOCATION", value.Str())
				return nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("Facebook did not confirm the selected Marketplace location %q", rentalLocationPrimaryText(labels[selectedIndex]))
}

func waitForRentalLocationOptions(page *rod.Page, query string) ([]*rod.Element, []string, error) {
	deadline := time.Now().Add(8 * time.Second)
	lastSignature := ""
	stableSince := time.Time{}
	retypeQuery := false

	for {
		if WaitForInternet() {
			retypeQuery = true
		}
		if retypeQuery {
			if err := retypeMarketplaceLocationQuery(page, query); err != nil {
				if ResumeAfterConnectionError(err) {
					deadline = time.Now().Add(8 * time.Second)
					continue
				}
				return nil, nil, err
			}
			deadline = time.Now().Add(8 * time.Second)
			lastSignature = ""
			stableSince = time.Time{}
			retypeQuery = false
		}

		options, err := page.Elements(marketplaceLocationOptionsSelector)
		if err != nil {
			if ResumeAfterConnectionError(err) {
				retypeQuery = true
				deadline = time.Now().Add(8 * time.Second)
				continue
			}
			return nil, nil, err
		}
		labels := make([]string, len(options))
		for index, option := range options {
			text, err := option.Text()
			if err != nil {
				if ResumeAfterConnectionError(err) {
					retypeQuery = true
					deadline = time.Now().Add(8 * time.Second)
					break
				}
				return nil, nil, fmt.Errorf("read suggestion %d: %w", index+1, err)
			}
			labels[index] = rentalLocationPrimaryText(text)
		}
		if retypeQuery {
			continue
		}

		if len(options) > 0 {
			signature := strings.Join(labels, "\x00")
			if signature != lastSignature {
				lastSignature = signature
				stableSince = time.Now()
			} else if time.Since(stableSince) >= 500*time.Millisecond {
				return options, labels, nil
			}
		} else {
			lastSignature = ""
			stableSince = time.Time{}
		}
		time.Sleep(100 * time.Millisecond)
		if !time.Now().Before(deadline) {
			break
		}
	}
	return nil, nil, fmt.Errorf("no stable location suggestions appeared")
}

func retypeMarketplaceLocationQuery(page *rod.Page, query string) error {
	fields, err := page.Elements(marketplaceLocationInputSelector)
	if err != nil {
		return fmt.Errorf("find Marketplace location input after reconnection: %w", err)
	}
	if len(fields) != 1 {
		return fmt.Errorf("unsupported Marketplace form after reconnection: found %d location inputs, want 1", len(fields))
	}
	if err := fields[0].SelectAllText(); err != nil {
		return fmt.Errorf("select Marketplace location query after reconnection: %w", err)
	}
	if err := fields[0].Input(query); err != nil {
		return fmt.Errorf("retry Marketplace location search %q: %w", query, err)
	}
	return nil
}

func bestRentalLocationOption(query string, labels []string) (int, int, error) {
	bestIndex, bestScore := -1, -1
	seen := make(map[string]struct{}, len(labels))
	for index, label := range labels {
		primary := rentalLocationPrimaryText(label)
		key := strings.Join(rentalLocationTokens(primary), " ")
		if key == "" {
			continue
		}
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}

		score := rentalLocationScore(query, primary)
		if score > bestScore {
			bestIndex, bestScore = index, score
		}
	}
	if bestIndex < 0 || bestScore < 70*len(rentalLocationTokens(query)) {
		return -1, -1, fmt.Errorf("no Facebook location suggestion adequately matches %q", query)
	}
	return bestIndex, bestScore, nil
}

func rentalLocationScore(query, candidate string) int {
	queryTokens := rentalLocationTokens(query)
	candidateTokens := rentalLocationTokens(candidate)
	if len(queryTokens) == 0 || len(candidateTokens) == 0 {
		return -1
	}

	score := 0
	lastMatchedIndex := -1
	inOrder := true
	for _, queryToken := range queryTokens {
		bestIndex, bestTokenScore := -1, -1
		for index, candidateToken := range candidateTokens {
			tokenScore := 0
			switch {
			case candidateToken == queryToken:
				tokenScore = 100
			case len([]rune(queryToken)) >= 4 && strings.HasPrefix(candidateToken, queryToken):
				tokenScore = 70
			default:
				continue
			}
			if tokenScore > bestTokenScore {
				bestIndex, bestTokenScore = index, tokenScore
			}
		}
		if bestIndex < 0 {
			return -1
		}
		if bestIndex <= lastMatchedIndex {
			inOrder = false
		}
		lastMatchedIndex = bestIndex
		score += bestTokenScore
	}

	if inOrder {
		score += 50
	}
	if len(candidateTokens) >= len(queryTokens) {
		prefix := true
		for index, queryToken := range queryTokens {
			if candidateTokens[index] != queryToken && !strings.HasPrefix(candidateTokens[index], queryToken) {
				prefix = false
				break
			}
		}
		if prefix {
			score += 300
		}
	}
	if strings.Join(candidateTokens, " ") == strings.Join(queryTokens, " ") {
		score += 1000
	}
	return score
}

func rentalLocationPrimaryText(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

func rentalLocationTokens(text string) []string {
	var tokens []string
	var current strings.Builder
	flush := func() {
		if current.Len() == 0 {
			return
		}
		tokens = append(tokens, current.String())
		current.Reset()
	}
	for _, char := range text {
		if unicode.IsLetter(char) || unicode.IsNumber(char) || current.Len() > 0 && unicode.IsMark(char) {
			current.WriteRune(unicode.ToLower(char))
		} else {
			flush()
		}
	}
	flush()
	return tokens
}
