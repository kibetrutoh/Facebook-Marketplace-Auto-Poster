package main

import (
	"facebook-marketplace-listing-tool/utils"
	"fmt"
	"math/rand/v2"
	"time"
)

func main() {
	for {
		cycleStartedAt := time.Now()
		utils.Logger.Info("STARTING POSTING CYCLE")
		runCycle()

		cycleDuration := time.Since(cycleStartedAt).Round(time.Second)
		cycleInterval := time.Duration(rand.IntN(11)+20) * time.Minute
		utils.Logger.Info(
			"POSTING CYCLE COMPLETED",
			"DURATION", cycleDuration,
			"NEXT_CYCLE_IN", cycleInterval,
		)
		time.Sleep(cycleInterval)
	}
}

func runCycle() {
	browser, page := utils.Login()
	defer browser.MustClose()
	defer page.MustClose()

	itemsPath := "/mnt/c/Users/KWANDAPCHUMBA/Documents/Mophones"

	utils.Logger.Info("LOOKING FOR ITEMS", "PATH", itemsPath)

	items, err := utils.GetItems(itemsPath)
	if err != nil {
		utils.Logger.Error("FAILED TO LOAD ITEMS", "PATH", itemsPath, "ERR", err)
		return
	}

	utils.Logger.Info("LOADED ITEMS", "COUNT", len(items))

	startedAt := time.Now()
	createdListings := 0
	defer func() {
		duration := time.Since(startedAt).Round(time.Second)
		if recovered := recover(); recovered != nil {
			utils.Logger.Error(
				fmt.Sprintf("TOOK %.2f MINUTES TO CREATE %d LISTINGS BEFORE FAILURE", duration.Minutes(), createdListings),
				"COUNT", createdListings,
				"DURATION", duration,
				"ERR", recovered,
			)
			panic(recovered)
		}

		utils.Logger.Info(
			fmt.Sprintf("TOOK %.2f MINUTES TO CREATE %d LISTINGS", duration.Minutes(), createdListings),
			"COUNT", createdListings,
			"DURATION", duration,
		)
	}()

	for i, item := range items {
		utils.Logger.Info("PREPARING LISTING",
			"INDEX", i+1,
			"TOTAL", len(items),
			"TITLE", item.Title,
			"PRICE", item.Price,
			"CATEGORY", item.Category,
			"CONDITION", item.Condition,
			"TAGS", item.Tags,
			"IMAGES", len(item.Images),
		)

		utils.Logger.Info("CREATING LISTING", "TITLE", item.Title)
		utils.CreateListing(page, item, i)
		createdListings++
		utils.Logger.Info("LISTING CREATED", "TITLE", item.Title)

		if i == len(items)-1 {
			continue
		}

		// Sleep for a random duration between 30 and 60 seconds before the next item.
		duration := time.Duration(rand.IntN(31)+30) * time.Second
		utils.Logger.Info("SLEEPING BEFORE NEXT ITEM", "DURATION", duration)
		time.Sleep(duration)
	}
}
