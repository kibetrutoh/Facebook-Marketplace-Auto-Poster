package main

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"strings"
	"time"

	"facebook-marketplace-listing-tool/utils"

	"github.com/go-rod/rod"
)

type appConfig struct {
	listingsPath string
	minDelay     time.Duration
	maxDelay     time.Duration
}

func main() {
	config := appConfig{}
	flag.StringVar(&config.listingsPath, "listings-path", "", "directory containing listing folders (required)")
	flag.DurationVar(&config.minDelay, "min-delay", 0, "minimum randomized delay between listings (required, e.g. 30s)")
	flag.DurationVar(&config.maxDelay, "max-delay", 0, "maximum randomized delay between listings (required, e.g. 60s)")
	flag.Parse()
	if err := validateConfig(config); err != nil {
		fmt.Fprintf(os.Stderr, "configuration error: %v\n", err)
		fmt.Fprintln(os.Stderr, `Usage: go run . -listings-path="/path/to/listings" -min-delay=30s -max-delay=60s`)
		os.Exit(2)
	}

	utils.Logger.Info("LOOKING FOR LISTINGS", "PATH", config.listingsPath)
	listings, err := utils.GetListings(config.listingsPath)
	if err != nil {
		utils.Logger.Error("FAILED TO VALIDATE LISTINGS: " + err.Error())
		os.Exit(1)
	}
	utils.Logger.Info("LOADED LISTINGS", "COUNT", len(listings))

	utils.StartConnectivityMonitor()
	utils.WaitForInternet()
	runStartedAt := time.Now()
	utils.Logger.Info("STARTING POSTING RUN")
	if keepBrowserOpen := runPostingRun(config, listings); keepBrowserOpen {
		utils.Logger.Info("POSTING RUN PAUSED FOR DEBUGGING", "ACTION", "Stop the process after debugging")
		select {}
	}

	utils.Logger.Info("POSTING RUN COMPLETED", "DURATION", time.Since(runStartedAt).Round(time.Second))
}

func runPostingRun(config appConfig, listings []utils.Listing) (leaveBrowserOpen bool) {
	var browser *rod.Browser
	var page *rod.Page
	defer func() {
		if recovered := recover(); recovered != nil {
			err := fmt.Errorf("posting run startup failed: %v", recovered)
			if utils.ResumeAfterConnectionError(err) {
				utils.Logger.Warn("POSTING RUN WAS INTERRUPTED BY THE CONNECTION FAILURE.")
			}
			utils.Logger.Error("POSTING RUN FAILED", "ERR", err)
			leaveBrowserOpen = false
		}
		if leaveBrowserOpen {
			utils.Logger.Info("LEAVING BROWSER OPEN FOR DEBUGGING")
			return
		}
		if page != nil {
			if err := page.Close(); err != nil {
				utils.Logger.Warn("FAILED TO CLOSE PAGE", "ERR", err)
			}
		}
		if browser != nil {
			if err := browser.Close(); err != nil {
				utils.Logger.Warn("FAILED TO CLOSE BROWSER", "ERR", err)
			}
		}
	}()
	browser, page = utils.Login()

	startedAt := time.Now()
	createdListings := 0
	var runErr error
	defer func() {
		duration := time.Since(startedAt).Round(time.Second)
		if recovered := recover(); recovered != nil {
			runErr = fmt.Errorf("posting run interrupted: %v", recovered)
			if utils.ResumeAfterConnectionError(runErr) {
				utils.Logger.Warn("CURRENT LISTING COULD NOT BE RESUMED SAFELY.")
			}
		}

		if runErr != nil {
			utils.Logger.Error(
				fmt.Sprintf("TOOK %.2f MINUTES TO CREATE %d LISTINGS BEFORE FAILURE", duration.Minutes(), createdListings),
				"COUNT", createdListings,
				"DURATION", duration,
				"ERR", runErr,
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
		utils.WaitForInternet()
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
			safeRetries := 0
			for {
				retrySafe, err := utils.CreateListing(page, listing.Item, i)
				if err == nil {
					break
				}
				if retrySafe && utils.ResumeAfterConnectionError(err) {
					utils.Logger.Info("RESTARTING ITEM LISTING AFTER RECONNECTION", "FOLDER", listing.Folder)
					continue
				}
				if retrySafe && safeRetries == 0 {
					safeRetries++
					utils.Logger.Warn("RESTARTING ITEM LISTING AFTER A RECOVERABLE PRE-PUBLISH FAILURE", "FOLDER", listing.Folder, "ERR", err)
					continue
				}
				runErr = fmt.Errorf("item folder %q: %w", listing.Folder, err)
				if !retrySafe && utils.ResumeAfterConnectionError(err) {
					utils.Logger.Warn("ITEM PUBLISH RESULT IS UNCERTAIN AFTER RECONNECTION. NOT RETRYING TO AVOID A DUPLICATE POST.")
					return
				}
				leaveBrowserOpen = true
				return
			}
		case utils.ListingHouses:
			utils.Logger.Info("HOUSE RENTAL DETAILS",
				"RENTAL_TYPE", listing.Rental.RentalType,
				"BEDROOMS", listing.Rental.Bedrooms,
				"BATHROOMS", listing.Rental.Bathrooms,
				"PRICE_PER_MONTH", listing.Rental.Price,
				"IMAGES", len(listing.Rental.Images),
			)
			utils.Logger.Info("CREATING HOUSE RENTAL LISTING", "FOLDER", listing.Folder)
			safeRetries := 0
			for {
				err := utils.CreateHouseRentalListing(page, listing.Rental, i)
				if err == nil {
					break
				}
				if utils.IsSafeToRetryListing(err) && utils.ResumeAfterConnectionError(err) {
					utils.Logger.Info("RESTARTING HOUSE RENTAL LISTING AFTER RECONNECTION", "FOLDER", listing.Folder)
					continue
				}
				if utils.IsSafeToRetryListing(err) && safeRetries == 0 {
					safeRetries++
					utils.Logger.Warn("RESTARTING HOUSE RENTAL LISTING AFTER A RECOVERABLE PRE-PUBLISH FAILURE", "FOLDER", listing.Folder, "ERR", err)
					continue
				}
				runErr = fmt.Errorf("house rental folder %q: %w", listing.Folder, err)
				if !utils.IsSafeToRetryListing(err) && utils.ResumeAfterConnectionError(err) {
					utils.Logger.Warn("HOUSE RENTAL PUBLISH RESULT IS UNCERTAIN AFTER RECONNECTION. NOT RETRYING TO AVOID A DUPLICATE POST.")
					return
				}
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
			safeRetries := 0
			for {
				err := utils.CreateVehicleListing(page, listing.Vehicle, i)
				if err == nil {
					break
				}
				if utils.IsSafeToRetryListing(err) && utils.ResumeAfterConnectionError(err) {
					utils.Logger.Info("RESTARTING VEHICLE LISTING AFTER RECONNECTION", "FOLDER", listing.Folder)
					continue
				}
				if utils.IsSafeToRetryListing(err) && safeRetries == 0 {
					safeRetries++
					utils.Logger.Warn("RESTARTING VEHICLE LISTING AFTER A RECOVERABLE PRE-PUBLISH FAILURE", "FOLDER", listing.Folder, "ERR", err)
					continue
				}
				runErr = fmt.Errorf("vehicle folder %q: %w", listing.Folder, err)
				if !utils.IsSafeToRetryListing(err) && utils.ResumeAfterConnectionError(err) {
					utils.Logger.Warn("VEHICLE PUBLISH RESULT IS UNCERTAIN AFTER RECONNECTION. NOT RETRYING TO AVOID A DUPLICATE POST.")
					return
				}
				leaveBrowserOpen = true
				return
			}
		default:
			runErr = fmt.Errorf("unsupported listing type %q in folder %q", listing.Type, listing.Folder)
			return
		}
		createdListings++
		utils.Logger.Info("LISTING CREATED", "FOLDER", listing.Folder, "LISTING_TYPE", listing.Type)

		if i == len(listings)-1 {
			continue
		}

		duration := randomizedDelay(config.minDelay, config.maxDelay)
		utils.Logger.Info("SLEEPING BEFORE NEXT ITEM", "DURATION", duration)
		time.Sleep(duration)
	}
	return false
}

func validateConfig(config appConfig) error {
	if strings.TrimSpace(config.listingsPath) == "" {
		return fmt.Errorf("-listings-path is required")
	}
	if config.minDelay <= 0 {
		return fmt.Errorf("-min-delay must be greater than zero")
	}
	if config.maxDelay <= 0 {
		return fmt.Errorf("-max-delay must be greater than zero")
	}
	if config.maxDelay < config.minDelay {
		return fmt.Errorf("-max-delay must be greater than or equal to -min-delay")
	}
	return nil
}

func randomizedDelay(minDelay, maxDelay time.Duration) time.Duration {
	return minDelay + time.Duration(rand.Int64N(int64(maxDelay-minDelay)+1))
}
