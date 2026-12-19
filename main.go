package main

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"time"

	"facebook-marketplace-listing-tool/utils"
)

type appConfig struct {
	listingsPath string
}

func main() {
	config := appConfig{}
	flag.StringVar(&config.listingsPath, "listings-path", "/mnt/c/Users/KWANDAPCHUMBA/Documents/Mophones", "directory containing listing folders")
	flag.Parse()

	for {
		cycleStartedAt := time.Now()
		utils.Logger.Info("STARTING POSTING CYCLE")
		if keepBrowserOpen := runCycle(config); keepBrowserOpen {
			utils.Logger.Info("POSTING CYCLE PAUSED FOR DEBUGGING", "ACTION", "Stop the process after debugging")
			select {}
		}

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

func runCycle(config appConfig) (leaveBrowserOpen bool) {
	browser, page := utils.Login()
	defer func() {
		if leaveBrowserOpen {
			utils.Logger.Info("LEAVING BROWSER OPEN FOR DEBUGGING")
			return
		}
		if err := browser.Close(); err != nil {
			utils.Logger.Warn("FAILED TO CLOSE BROWSER", "ERR", err)
		}
	}()
	defer func() {
		if leaveBrowserOpen {
			return
		}
		if err := page.Close(); err != nil {
			utils.Logger.Warn("FAILED TO CLOSE PAGE", "ERR", err)
		}
	}()

	listingsPath := config.listingsPath

	utils.Logger.Info("LOOKING FOR LISTINGS", "PATH", listingsPath)

	listings, err := utils.GetListings(listingsPath)
	if err != nil {
		utils.Logger.Error("FAILED TO LOAD LISTINGS", "PATH", listingsPath, "ERR", err)
		return
	}

	utils.Logger.Info("LOADED LISTINGS", "COUNT", len(listings))

	startedAt := time.Now()
	createdListings := 0
	var cycleErr error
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

		if cycleErr != nil {
			utils.Logger.Error(
				fmt.Sprintf("TOOK %.2f MINUTES TO CREATE %d LISTINGS BEFORE FAILURE", duration.Minutes(), createdListings),
				"COUNT", createdListings,
				"DURATION", duration,
				"ERR", cycleErr,
			)
			return
		}

		utils.Logger.Info(
			fmt.Sprintf("TOOK %.2f MINUTES TO CREATE %d LISTINGS", duration.Minutes(), createdListings),
			"COUNT", createdListings,
			"DURATION", duration,
		)
	}()

	for i, listing := range listings {
		utils.Logger.Info("PREPARING LISTING",
			"INDEX", i+1,
			"TOTAL", len(listings),
			"LISTING_TYPE", listing.Type,
			"FOLDER", listing.Folder,
		)

		switch listing.Type {
		case utils.ListingItems:
			utils.Logger.Info("ITEM LISTING DETAILS",
				"TITLE", listing.Item.Title,
				"PRICE", listing.Item.Price,
				"CATEGORY", listing.Item.Category,
				"CONDITION", listing.Item.Condition,
				"TAGS", listing.Item.Tags,
				"IMAGES", len(listing.Item.Images),
			)
			utils.Logger.Info("CREATING ITEM LISTING", "TITLE", listing.Item.Title)
			utils.CreateListing(page, listing.Item, i)
		case utils.ListingHouses:
			utils.Logger.Info("HOUSE RENTAL DETAILS",
				"RENTAL_TYPE", listing.Rental.RentalType,
				"BEDROOMS", listing.Rental.Bedrooms,
				"BATHROOMS", listing.Rental.Bathrooms,
				"PRICE_PER_MONTH", listing.Rental.Price,
				"IMAGES", len(listing.Rental.Images),
			)
			utils.Logger.Info("CREATING HOUSE RENTAL LISTING", "FOLDER", listing.Folder)
			if err := utils.CreateHouseRentalListing(page, listing.Rental, i); err != nil {
				cycleErr = fmt.Errorf("house rental folder %q: %w", listing.Folder, err)
				leaveBrowserOpen = true
				return
			}
		case utils.ListingVehicles:
			utils.Logger.Info("VEHICLE LISTING DETAILS",
				"VEHICLE_TYPE", listing.Vehicle.VehicleType,
				"YEAR", listing.Vehicle.Year,
				"MAKE", listing.Vehicle.Make,
				"MODEL", listing.Vehicle.Model,
				"MILEAGE", listing.Vehicle.Mileage,
				"PRICE", listing.Vehicle.Price,
				"BODY_STYLE", listing.Vehicle.BodyStyle,
				"CLEAN_TITLE", listing.Vehicle.CleanTitle,
				"CONDITION", listing.Vehicle.Condition,
				"FUEL_TYPE", listing.Vehicle.FuelType,
				"TRANSMISSION", listing.Vehicle.Transmission,
				"IMAGES", len(listing.Vehicle.Images),
			)
			utils.Logger.Info("CREATING VEHICLE LISTING", "FOLDER", listing.Folder)
			if err := utils.CreateVehicleListing(page, listing.Vehicle, i); err != nil {
				cycleErr = fmt.Errorf("vehicle folder %q: %w", listing.Folder, err)
				leaveBrowserOpen = true
				return
			}
		default:
			cycleErr = fmt.Errorf("unsupported listing type %q in folder %q", listing.Type, listing.Folder)
			return
		}
		createdListings++
		utils.Logger.Info("LISTING CREATED", "FOLDER", listing.Folder, "LISTING_TYPE", listing.Type)

		if i == len(listings)-1 {
			continue
		}

		// Sleep for a random duration between 30 and 60 seconds before the next item.
		duration := time.Duration(rand.IntN(31)+30) * time.Second
		utils.Logger.Info("SLEEPING BEFORE NEXT ITEM", "DURATION", duration)
		time.Sleep(duration)
	}
	return false
}
