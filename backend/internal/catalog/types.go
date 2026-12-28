package catalog

import (
	"time"
)

// SubBrand is a family of products shown as "<name> by NORAVÉ".
type SubBrand struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	DisplayName  string `json:"display_name"`
	ProductCount int    `json:"product_count"`
}

// Image is one product picture. Alt text always comes from the media library.
type Image struct {
	AssetID    string `json:"asset_id"`
	URLOrig640 string `json:"url_orig_640"`
	ThumbURL   string `json:"thumb_url"`
	AltText    string `json:"alt_text"`
	Position   int    `json:"position"`
	// SmallForGoogle is true when the copy the store sends to Google Shopping is under its minimum, for Readiness (R4).
	SmallForGoogle bool `json:"-"`
}

// Look is one look of the runway lookbook: a see-through picture of the model wearing the product, and the
// pieces worn in it (other products, shown beside the look with their prices).
type Look struct {
	AssetID    string    `json:"asset_id"`
	URLOrig640 string    `json:"url_orig_640"`
	ThumbURL   string    `json:"thumb_url"`
	AltText    string    `json:"alt_text"`
	Position   int       `json:"position"`
	Pieces     []NameRef `json:"pieces"`
}

// Lookbook is the product's runway lookbook: the switch and its looks.
type Lookbook struct {
	Enabled bool   `json:"enabled"`
	Looks   []Look `json:"looks"`
}

// PriceView is a price in force or pending.
type PriceView struct {
	PricePaise int64      `json:"price_paise"`
	MRPPaise   int64      `json:"mrp_paise"`
	Kind       string     `json:"kind"`
	StartsAt   time.Time  `json:"starts_at"`
	EndsAt     *time.Time `json:"ends_at"`
}

// NextChangeView is the earliest pending price row of a variant.
type NextChangeView struct {
	PricePaise int64     `json:"price_paise"`
	Kind       string    `json:"kind"`
	StartsAt   time.Time `json:"starts_at"`
}

// Variant is one sellable combination.
type Variant struct {
	ID                string          `json:"id"`
	SKU               string          `json:"sku"`
	Size              string          `json:"size"`
	Colour            string          `json:"colour"`
	Status            string          `json:"status"`
	Position          int             `json:"position"`
	LowStockThreshold int             `json:"low_stock_threshold"`
	StockOnHand       int             `json:"stock_on_hand"`
	Reserved          int             `json:"reserved"`
	Available         int             `json:"available"`
	StockState        string          `json:"stock_state"`
	Price             *PriceView      `json:"price"`
	NextChange        *NextChangeView `json:"next_change"`
	// Barcode is the size's active barcode, or nil when it has none yet (S17a).
	Barcode *BarcodeView `json:"barcode"`
	// LabelsPrinted is how many barcode stickers this size has had printed (S17c).
	LabelsPrinted int `json:"labels_printed"`
}

// Options are the typed Size and Colour values.
type Options struct {
	Sizes   []string `json:"sizes"`
	Colours []string `json:"colours"`
}

// NameRef is an id with a name.
type NameRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// SlugHistoryItem is an old web address that is kept for redirects.
type SlugHistoryItem struct {
	OldSlug   string    `json:"old_slug"`
	CreatedAt time.Time `json:"created_at"`
}

// ReadinessItem is something a product still needs before it can be published.
type ReadinessItem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Section string `json:"section"`
	Level   string `json:"level"` // required or warning
}

// Product is the full picture of one product.
type Product struct {
	ID                 string            `json:"id"`
	Name               string            `json:"name"`
	Slug               string            `json:"slug"`
	Status             string            `json:"status"`
	Description        string            `json:"description"`
	SKUPrefix          string            `json:"sku_prefix"`
	SubBrandID         *string           `json:"sub_brand_id"`
	SubBrand           *SubBrand         `json:"sub_brand"`
	UsesSize           bool              `json:"uses_size"`
	UsesColour         bool              `json:"uses_colour"`
	SellState          string            `json:"sell_state"`
	SEOTitle           string            `json:"seo_title"`
	SEODescription     string            `json:"seo_description"`
	HSNCode            string            `json:"hsn_code"`
	GSTRatePercent     *int              `json:"gst_rate_percent"`
	GSTOverRatePercent *int              `json:"gst_over_rate_percent"`
	GSTBandLimitPaise  *int64            `json:"gst_band_limit_paise"`
	AmazonASIN         string            `json:"amazon_asin"`
	AmazonURL          *string           `json:"amazon_url"`
	CountryOfOrigin    string            `json:"country_of_origin"`
	MakerKind          string            `json:"maker_kind"`
	MakerName          string            `json:"maker_name"`
	MakerAddress       string            `json:"maker_address"`
	NetQuantityCount   *int              `json:"net_quantity_count"`
	NetQuantityUnit    string            `json:"net_quantity_unit"`
	MadeMonth          *string           `json:"made_month"`
	MadeKind           string            `json:"made_kind"`
	CareName           string            `json:"care_name"`
	CarePhone          string            `json:"care_phone"`
	CareEmail          string            `json:"care_email"`
	Details            []Detail          `json:"details"`
	Questions          []Question        `json:"questions"`
	SizeChartID        *string           `json:"size_chart_id"`
	FitNote            string            `json:"fit_note"`
	Pairs              []PairPick        `json:"pairs"`    // Wear it with (U4), in the store's order
	MadeFor            string            `json:"made_for"` // men, women or everyone (R4)
	Version            int               `json:"version"`
	FirstPublishedAt   *time.Time        `json:"first_published_at"`
	PublishedVersion   int               `json:"published_version"`
	PublishedAt        *time.Time        `json:"published_at"`
	ArchivedAt         *time.Time        `json:"archived_at"`
	HasUnpublished     bool              `json:"has_unpublished_changes"`
	CanPublish         bool              `json:"can_publish"`
	Restorable         bool              `json:"restorable"`
	CreatedAt          time.Time         `json:"created_at"`
	UpdatedAt          time.Time         `json:"updated_at"`
	DeletedAt          *time.Time        `json:"deleted_at"`
	CanEdit            bool              `json:"can_edit"`
	Images             []Image           `json:"images"`
	Lookbook           Lookbook          `json:"lookbook"`
	Options            Options           `json:"options"`
	Variants           []Variant         `json:"variants"`
	Collections        []NameRef         `json:"collections"`
	InStoreCategory    bool              `json:"-"` // a published category holds it, for Readiness (E3c)
	SlugHistory        []SlugHistoryItem `json:"slug_history"`
	Readiness          []ReadinessItem   `json:"readiness"`
	SkippedImages      int               `json:"skipped_images,omitempty"`
}

// ProductSummary is one row of the products list.
type ProductSummary struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Slug           string     `json:"slug"`
	Status         string     `json:"status"`
	SubBrandName   string     `json:"sub_brand_name"`
	ImageURL       *string    `json:"image_url"`
	VariantCount   int        `json:"variant_count"`
	PriceMinPaise  *int64     `json:"price_min_paise"`
	PriceMaxPaise  *int64     `json:"price_max_paise"`
	OnSale         bool       `json:"on_sale"`
	AvailableTotal int        `json:"available_total"`
	StockState     string     `json:"stock_state"`
	SellState      string     `json:"sell_state"`
	MadeFor        string     `json:"made_for"`   // men, women or everyone: the sides of the store it is on
	Categories     []string   `json:"categories"` // names of the categories it is in, as the team sees them
	UpdatedAt      time.Time  `json:"updated_at"`
	DeletedAt      *time.Time `json:"deleted_at"`
	HasUnpublished bool       `json:"has_unpublished_changes"`
}

// CollectionList is the collections list: all live ones, or one page of the trash.
type CollectionList struct {
	Items []CollectionSummary `json:"items"`
	Total int64               `json:"total"`
	Page  int                 `json:"page"`
	Size  int                 `json:"size"`
}

// ProductList is one page of products.
type ProductList struct {
	Items []ProductSummary `json:"items"`
	Total int64            `json:"total"`
	Page  int              `json:"page"`
	Size  int              `json:"size"`
}

// PriceHistoryItem is one row of a variant's price history.
type PriceHistoryItem struct {
	ID            string     `json:"id"`
	Kind          string     `json:"kind"`
	PricePaise    int64      `json:"price_paise"`
	MRPPaise      int64      `json:"mrp_paise"`
	StartsAt      time.Time  `json:"starts_at"`
	EndsAt        *time.Time `json:"ends_at"`
	Status        string     `json:"status"`
	Note          string     `json:"note"`
	CreatedByName string     `json:"created_by_name"`
	CreatedAt     time.Time  `json:"created_at"`
	CancelledAt   *time.Time `json:"cancelled_at"`
}

// PriceHistory is one page of a variant's price history.
type PriceHistory struct {
	Items []PriceHistoryItem `json:"items"`
	Total int64              `json:"total"`
}

// CreatedPrice is a row written by a price call.
type CreatedPrice struct {
	ID         string     `json:"id"`
	VariantID  string     `json:"variant_id"`
	SKU        string     `json:"sku"`
	Kind       string     `json:"kind"`
	PricePaise int64      `json:"price_paise"`
	MRPPaise   int64      `json:"mrp_paise"`
	StartsAt   time.Time  `json:"starts_at"`
	EndsAt     *time.Time `json:"ends_at"`
}

// MovementItem is one line of the stock log.
type MovementItem struct {
	ID        int64     `json:"id"`
	Delta     int       `json:"delta"`
	Reason    string    `json:"reason"`
	Actor     string    `json:"actor"`
	Note      string    `json:"note"`
	OrderID   *string   `json:"order_id"`
	CreatedAt time.Time `json:"created_at"`
}

// MovementPage is one page of the stock log with the current numbers.
type MovementPage struct {
	Items       []MovementItem `json:"items"`
	Total       int64          `json:"total"`
	StockOnHand int            `json:"stock_on_hand"`
	Reserved    int            `json:"reserved"`
	Available   int            `json:"available"`
}

// StockResult is the answer to a stock adjustment.
type StockResult struct {
	StockOnHand int    `json:"stock_on_hand"`
	Delta       int    `json:"delta"`
	Reserved    int    `json:"reserved"`
	Available   int    `json:"available"`
	StockState  string `json:"stock_state"`
}

// GenerateResult is the answer to creating variants.
type GenerateResult struct {
	Created  []Variant `json:"created"`
	Existing int       `json:"existing"`
	Product  *Product  `json:"product"`
}

// CollectionSummary is one row of the collections list.
type CollectionSummary struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Slug           string     `json:"slug"`
	Status         string     `json:"status"`
	Position       int        `json:"position"`
	ProductCount   int        `json:"product_count"`
	LiveCount      int        `json:"live_count"` // published products in it
	CoverThumbURL  *string    `json:"cover_thumb_url"`
	UpdatedAt      time.Time  `json:"updated_at"`
	DeletedAt      *time.Time `json:"deleted_at"`
	HasUnpublished bool       `json:"has_unpublished_changes"`
}

// CollectionProduct is a product inside a collection.
type CollectionProduct struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Slug       string  `json:"slug"`
	ImageURL   *string `json:"image_url"`
	StockState string  `json:"stock_state"`
	Position   int     `json:"position"`
	// Status is the product's own state (active means on the store); the AI writer names only live pieces.
	Status string `json:"status"`
}

// CollectionCover is the picture of a collection.
type CollectionCover struct {
	AssetID  string `json:"asset_id"`
	URL      string `json:"url"`
	ThumbURL string `json:"thumb_url"`
	AltText  string `json:"alt_text"`
}

// Collection is the full picture of one collection.
type Collection struct {
	ID                string              `json:"id"`
	Name              string              `json:"name"`
	Slug              string              `json:"slug"`
	Status            string              `json:"status"`
	Description       string              `json:"description"`
	Position          int                 `json:"position"`
	SEOTitle          string              `json:"seo_title"`
	SEODescription    string              `json:"seo_description"`
	Version           int                 `json:"version"`
	FirstPublishedAt  *time.Time          `json:"first_published_at"`
	PublishedVersion  int                 `json:"published_version"`
	PublishedAt       *time.Time          `json:"published_at"`
	ArchivedAt        *time.Time          `json:"archived_at"`
	HasUnpublished    bool                `json:"has_unpublished_changes"`
	CanPublish        bool                `json:"can_publish"`
	Restorable        bool                `json:"restorable"`
	Readiness         []ReadinessItem     `json:"readiness"`
	UnpublishedInside int                 `json:"unpublished_products"`
	CreatedAt         time.Time           `json:"created_at"`
	UpdatedAt         time.Time           `json:"updated_at"`
	DeletedAt         *time.Time          `json:"deleted_at"`
	CanEdit           bool                `json:"can_edit"`
	Cover             *CollectionCover    `json:"cover"`
	Products          []CollectionProduct `json:"products"`
	SlugHistory       []SlugHistoryItem   `json:"slug_history"`
}
