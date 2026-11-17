package leads

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Google Places (New) text search. One request per page of up to 20 places, 60 at most per query.

const (
	placesURL = "https://places.googleapis.com/v1/places:searchText"
	// placesFields is the field mask: only what the list shows, since Google bills by the fields asked for.
	placesFields = "places.id,places.displayName,places.formattedAddress,places.nationalPhoneNumber,places.websiteUri,places.googleMapsUri,places.rating,places.userRatingCount,places.primaryTypeDisplayName,nextPageToken"
	// PageSize is how many places one search answers.
	PageSize = 20
)

// shown is an error whose text is a whole sentence for the screen.
type shown string

func (s shown) Error() string { return string(s) }

// Errors a search can end with. Each reads as a sentence on screen.
const (
	ErrNotAuthorized = shown("Google did not accept the API key. Check it in Integrations and that the Places API (New) is switched on for it.")
	ErrQuota         = shown("Google says the search limit is reached for now. Try again in a minute.")
	ErrUnreachable   = shown("Google could not be reached. Try again in a moment.")
)

// Searcher finds places for a query. The service uses a Client; tests use a fake.
type Searcher interface {
	Search(ctx context.Context, query, pageToken string) (SearchResult, error)
}

// Client calls Google Places with an API key.
type Client struct {
	APIKey string
	URL    string
	HTTP   *http.Client
}

// NewClient returns a Client for the key.
func NewClient(apiKey string) *Client {
	return &Client{APIKey: apiKey, URL: placesURL, HTTP: &http.Client{Timeout: 15 * time.Second}}
}

type placesRequest struct {
	TextQuery    string `json:"textQuery"`
	PageSize     int    `json:"pageSize"`
	PageToken    string `json:"pageToken,omitempty"`
	LanguageCode string `json:"languageCode"`
}

type placesResponse struct {
	Places []struct {
		ID          string `json:"id"`
		DisplayName struct {
			Text string `json:"text"`
		} `json:"displayName"`
		FormattedAddress       string   `json:"formattedAddress"`
		NationalPhoneNumber    string   `json:"nationalPhoneNumber"`
		WebsiteURI             string   `json:"websiteUri"`
		GoogleMapsURI          string   `json:"googleMapsUri"`
		Rating                 *float64 `json:"rating"`
		UserRatingCount        *int     `json:"userRatingCount"`
		PrimaryTypeDisplayName struct {
			Text string `json:"text"`
		} `json:"primaryTypeDisplayName"`
	} `json:"places"`
	NextPageToken string `json:"nextPageToken"`
}

// Search implements Searcher.
func (c *Client) Search(ctx context.Context, query, pageToken string) (SearchResult, error) {
	body, err := json.Marshal(placesRequest{TextQuery: query, PageSize: PageSize, PageToken: pageToken, LanguageCode: "en"})
	if err != nil {
		return SearchResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return SearchResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Goog-Api-Key", c.APIKey)
	req.Header.Set("X-Goog-FieldMask", placesFields)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return SearchResult{}, fmt.Errorf("%w (%w)", ErrUnreachable, err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return SearchResult{}, fmt.Errorf("%w (%w)", ErrUnreachable, err)
	}
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return SearchResult{}, ErrNotAuthorized
	case res.StatusCode == http.StatusBadRequest && bytes.Contains(raw, []byte("API key")):
		return SearchResult{}, ErrNotAuthorized
	case res.StatusCode == http.StatusTooManyRequests:
		return SearchResult{}, ErrQuota
	case res.StatusCode != http.StatusOK:
		return SearchResult{}, fmt.Errorf("%w (Google answered %d)", ErrUnreachable, res.StatusCode)
	}
	var out placesResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return SearchResult{}, fmt.Errorf("%w (unreadable answer)", ErrUnreachable)
	}
	result := SearchResult{Places: make([]Place, 0, len(out.Places)), NextToken: out.NextPageToken}
	for _, p := range out.Places {
		if p.ID == "" || strings.TrimSpace(p.DisplayName.Text) == "" {
			continue
		}
		result.Places = append(result.Places, Place{
			PlaceID: p.ID, Name: strings.TrimSpace(p.DisplayName.Text), Category: p.PrimaryTypeDisplayName.Text,
			Phone: p.NationalPhoneNumber, Website: p.WebsiteURI, Address: p.FormattedAddress, City: cityOf(p.FormattedAddress),
			MapsURL: p.GoogleMapsURI, Rating: p.Rating, Reviews: p.UserRatingCount,
		})
	}
	return result, nil
}

// cityOf guesses the city from a formatted address: the part before the state and postcode, which Google
// writes as "..., City, State 123456, Country".
func cityOf(address string) string {
	parts := strings.Split(address, ",")
	// The city is the part just before "State 123456". Google ends with the country after it, the
	// scraper often does not, so look for the postcode instead of counting from the end.
	for i := len(parts) - 1; i > 0; i-- {
		if pinCode.MatchString(parts[i]) {
			return strings.TrimSpace(parts[i-1])
		}
	}
	if len(parts) < 3 {
		return ""
	}
	return strings.TrimSpace(parts[len(parts)-3])
}

var pinCode = regexp.MustCompile(`\b\d{6}\b`)

// Ping checks a key with the cheapest possible search.
func (c *Client) Ping(ctx context.Context) error {
	_, err := c.Search(ctx, "leather", "")
	return err
}
