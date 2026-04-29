package discogs

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	"discotec/server/internal/db"
)

// Client è il client HTTP per l'API pubblica di Discogs.
// Rate limit: 60 req/min con autenticazione token.
type Client struct {
	token string
	http  *http.Client
}

// New crea un Client leggendo DISCOGS_TOKEN dall'ambiente.
// Ritorna nil se il token non è impostato.
func New() *Client {
	token := os.Getenv("DISCOGS_TOKEN")
	if token == "" {
		return nil
	}
	return &Client{
		token: token,
		http:  &http.Client{Timeout: 10 * time.Second},
	}
}

const baseURL = "https://api.discogs.com"

func (c *Client) get(ctx context.Context, path string, params url.Values) (*http.Response, error) {
	u, _ := url.Parse(baseURL + path)
	u.RawQuery = params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Discogs token="+c.token)
	req.Header.Set("User-Agent", "DiscotecV3/1.0")

	return c.http.Do(req)
}

type apiSearchResult struct {
	ID      int64    `json:"id"`
	Title   string   `json:"title"`
	Year    string   `json:"year"`
	Country string   `json:"country"`
	Format  []string `json:"format"`
	Label   []string `json:"label"`
}

type apiSearchResponse struct {
	Results []apiSearchResult `json:"results"`
}

// SearchByBarcode cerca nell'API Discogs per barcode e ritorna release base.
func (c *Client) SearchByBarcode(ctx context.Context, barcode string) ([]db.Release, error) {
	params := url.Values{"barcode": {barcode}, "type": {"release"}}
	return c.search(ctx, params)
}

// SearchByTitle cerca nell'API Discogs per titolo.
func (c *Client) SearchByTitle(ctx context.Context, title string, limit int) ([]db.Release, error) {
	params := url.Values{"q": {title}, "type": {"release"}}
	if limit > 0 {
		params.Set("per_page", strconv.Itoa(limit))
	}
	return c.search(ctx, params)
}

func (c *Client) search(ctx context.Context, params url.Values) ([]db.Release, error) {
	resp, err := c.get(ctx, "/database/search", params)
	if err != nil {
		return nil, fmt.Errorf("discogs search: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("discogs search: HTTP %d", resp.StatusCode)
	}

	var sr apiSearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&sr); err != nil {
		return nil, fmt.Errorf("discogs search decode: %w", err)
	}

	releases := make([]db.Release, 0, len(sr.Results))
	for _, r := range sr.Results {
		rel := db.Release{
			ReleaseID: r.ID,
			Title:     r.Title,
		}
		if r.Country != "" {
			rel.Country = &r.Country
		}
		if r.Year != "" {
			rel.ReleasedRaw = &r.Year
		}
		releases = append(releases, rel)
	}
	return releases, nil
}

type apiRelease struct {
	ID       int64  `json:"id"`
	MasterID int64  `json:"master_id"`
	Title    string `json:"title"`
	Country  string `json:"country"`
	Released string `json:"released"`
	Notes    string `json:"notes"`
	Artists  []struct {
		ID         int64  `json:"id"`
		Name       string `json:"name"`
		Anv        string `json:"anv"`
		JoinPhrase string `json:"join"`
	} `json:"artists"`
	Genres []string `json:"genres"`
	Styles []string `json:"styles"`
	Labels []struct {
		ID    int64  `json:"id"`
		Name  string `json:"name"`
		Catno string `json:"catno"`
	} `json:"labels"`
	Formats []struct {
		Name         string   `json:"name"`
		Qty          string   `json:"qty"`
		Descriptions []string `json:"descriptions"`
	} `json:"formats"`
	Identifiers []struct {
		Type  string `json:"type"`
		Value string `json:"value"`
	} `json:"identifiers"`
	Tracklist []struct {
		Position string `json:"position"`
		Title    string `json:"title"`
		Duration string `json:"duration"`
	} `json:"tracklist"`
}

// GetReleaseCompleto carica una release completa dall'API e la mappa su db.ReleaseCompleto.
func (c *Client) GetReleaseCompleto(ctx context.Context, releaseID int64) (db.ReleaseCompleto, error) {
	resp, err := c.get(ctx, "/releases/"+strconv.FormatInt(releaseID, 10), nil)
	if err != nil {
		return db.ReleaseCompleto{}, fmt.Errorf("discogs get release: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return db.ReleaseCompleto{}, fmt.Errorf("discogs get release %d: non trovata", releaseID)
	}
	if resp.StatusCode != http.StatusOK {
		return db.ReleaseCompleto{}, fmt.Errorf("discogs get release %d: HTTP %d", releaseID, resp.StatusCode)
	}

	var ar apiRelease
	if err := json.NewDecoder(resp.Body).Decode(&ar); err != nil {
		return db.ReleaseCompleto{}, fmt.Errorf("discogs get release decode: %w", err)
	}

	rc := db.ReleaseCompleto{
		Release: db.Release{
			ReleaseID: ar.ID,
			Title:     ar.Title,
		},
		Artists:     make([]db.ReleaseArtistCredit, 0, len(ar.Artists)),
		Genres:      make([]db.ReleaseGenre, 0, len(ar.Genres)),
		Styles:      make([]db.ReleaseStyle, 0, len(ar.Styles)),
		Labels:      make([]db.ReleaseLabel, 0, len(ar.Labels)),
		Formats:     make([]db.ReleaseFormat, 0, len(ar.Formats)),
		Identifiers: make([]db.ReleaseIdentifier, 0, len(ar.Identifiers)),
		Tracks:      make([]db.Track, 0, len(ar.Tracklist)),
	}

	if ar.MasterID != 0 {
		rc.MasterID = &ar.MasterID
	}
	if ar.Country != "" {
		rc.Country = &ar.Country
	}
	if ar.Released != "" {
		rc.ReleasedRaw = &ar.Released
	}
	if ar.Notes != "" {
		rc.Notes = &ar.Notes
	}

	for i, a := range ar.Artists {
		credit := db.ReleaseArtistCredit{ArtistName: a.Name, SeqNo: i + 1}
		if a.ID != 0 {
			credit.ArtistID = &a.ID
		}
		if a.Anv != "" {
			credit.Anv = &a.Anv
		}
		if a.JoinPhrase != "" {
			credit.JoinPhrase = &a.JoinPhrase
		}
		rc.Artists = append(rc.Artists, credit)
	}

	for i, g := range ar.Genres {
		rc.Genres = append(rc.Genres, db.ReleaseGenre{Genre: g, SeqNo: i + 1})
	}
	for i, s := range ar.Styles {
		rc.Styles = append(rc.Styles, db.ReleaseStyle{Style: s, SeqNo: i + 1})
	}

	for i, l := range ar.Labels {
		rl := db.ReleaseLabel{LabelName: l.Name, SeqNo: i + 1}
		if l.ID != 0 {
			rl.LabelID = &l.ID
		}
		if l.Catno != "" {
			rl.Catno = &l.Catno
		}
		rc.Labels = append(rc.Labels, rl)
	}

	for i, f := range ar.Formats {
		rf := db.ReleaseFormat{Name: f.Name, SeqNo: i + 1}
		if q, err := strconv.Atoi(f.Qty); err == nil {
			rf.Qty = &q
		}
		if len(f.Descriptions) > 0 {
			desc := f.Descriptions[0]
			rf.TextDesc = &desc
		}
		rc.Formats = append(rc.Formats, rf)
	}

	for i, id := range ar.Identifiers {
		rc.Identifiers = append(rc.Identifiers, db.ReleaseIdentifier{
			IdentifierType: id.Type,
			Value:          id.Value,
			SeqNo:          i + 1,
		})
	}

	for i, t := range ar.Tracklist {
		track := db.Track{Title: t.Title, SeqNo: i + 1}
		if t.Position != "" {
			track.PositionRaw = &t.Position
		}
		if t.Duration != "" {
			track.DurationRaw = &t.Duration
		}
		rc.Tracks = append(rc.Tracks, track)
	}

	return rc, nil
}
