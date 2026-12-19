# Facebook Marketplace Auto Poster

Locally automate filling out Facebook Marketplace listings from folders of
listing details and photos.

## Features

- Item, house-rental, and vehicle listings.
- Fills listing details, uploads photos, and selects suggested audience groups.
- Automatically uses the first installed browser in this order: Chrome, Brave,
  then Microsoft Edge. If none are found, Rod manages a Chromium fallback.
- Stores browser sessions separately in `browser_profiles/`.

## Requirements

- Go 1.27 or newer.
- GNU Make to use the commands below.
- Chrome, Brave, or Edge is recommended. If none is installed, Rod can download
  Chromium on first launch; this requires an internet connection.

Firefox is not supported.

## Build and run

```sh
git clone https://github.com/kibetrutoh/Facebook-Marketplace-Auto-Poster.git
cd Facebook-Marketplace-Auto-Poster
go mod download
make run
```

By default, listings are read from
`/mnt/c/Users/KWANDAPCHUMBA/Documents/Mophones`. To use another folder:

```sh
make run LISTINGS_PATH="/path/to/listings"
```

The app opens Facebook in the selected browser. Sign in when prompted; that
browser's profile keeps the session for future runs.

## Listing folders

Put each listing in its own subfolder under the listings directory. Each
subfolder needs an `info.txt` file and its photos. Set `listing_type` to
`items`, `houses`, or `vehicles` (values are case-insensitive).

Item fields include `title`, `price`, `category`, `condition`, `description`,
and optional comma-separated `tags`. House rentals require `rental_type`,
`location`, `number_of_bedrooms`, `number_of_bathrooms`, `price_per_month`,
and `description`. Vehicles require `vehicle_type`, `location`, `year`, `make`,
`model`, `mileage`, `price`, `body_style`, `clean_title`, `vehicle_condition`,
`fuel_type`, `transmission`, and `description`.

Numbered photos such as `0.jpg`, `1.png`, and `2.webp` upload in numeric order.
Limits are 6 photos for items, 50 for rentals, and 20 for vehicles.

## Configuration

`make run` passes `LISTINGS_PATH` to the app as `-listings-path`. The Makefile
and CLI default to `/mnt/c/Users/KWANDAPCHUMBA/Documents/Mophones`.

To run without Make, pass the path directly:

```sh
go run . -listings-path="/path/to/listings"
```

The app selects Chrome, Brave, then Edge automatically. It uses separate
profiles for each browser; changing browsers does not share cookies or logins.
If none are detected, Rod manages the Chromium fallback and downloads its
binary if needed.

## Privacy

Browser profile data contains cookies and login state. The `browser_profiles/`
directory is excluded from Git; do not share it. This tool does not provide
anonymity or prevent websites from associating accounts. Follow Meta's terms
and applicable laws, and review listings before publishing.

## Development

```sh
make test
go vet ./...
```

## Support

- Email: [haronkibetrutoh@gmail.com](mailto:haronkibetrutoh@gmail.com)
- WhatsApp: [+254 718 448 461](https://wa.me/254718448461)

## License

Proprietary software. All rights reserved.
