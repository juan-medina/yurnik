// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT
package recap

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/juan-medina/yurnik/internal/db"
	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	_ "golang.org/x/image/webp"
)

//go:embed assets/logo-sq.png
var embeddedLogoPNG []byte

const (
	FormatLandscape = "landscape"
	FormatStory     = "story"

	ThemeYurnik  = "yurnik"
	ThemePurple  = "purple"
	ThemeEmber   = "ember"
	ThemeEmerald = "emerald"

	maxImageFetchBytes = 1 << 20 // 1 MB
	imageFetchTimeout  = 2 * time.Second
)

var (
	fontsOnce    sync.Once
	regularOTF   *opentype.Font
	boldOTF      *opentype.Font
	fontsLoadErr error

	logoOnce sync.Once
	logoImg  image.Image
)

func loadAssets() (*opentype.Font, *opentype.Font, image.Image, error) {
	fontsOnce.Do(func() {
		regularOTF, fontsLoadErr = opentype.Parse(goregular.TTF)
		if fontsLoadErr != nil {
			return
		}
		boldOTF, fontsLoadErr = opentype.Parse(gobold.TTF)
	})
	logoOnce.Do(func() {
		if img, _, err := image.Decode(bytes.NewReader(embeddedLogoPNG)); err == nil {
			logoImg = img
		}
	})
	return regularOTF, boldOTF, logoImg, fontsLoadErr
}

// CardOptions configures the generated PNG card.
type CardOptions struct {
	Format string
	Theme  string
}

// NormalizeCardOptions validates/normalizes card format and theme values.
func NormalizeCardOptions(format, theme string) CardOptions {
	f := FormatLandscape
	if strings.EqualFold(strings.TrimSpace(format), FormatStory) {
		f = FormatStory
	}
	t := ThemeYurnik
	switch strings.ToLower(strings.TrimSpace(theme)) {
	case ThemePurple, ThemeEmber, ThemeEmerald:
		t = strings.ToLower(strings.TrimSpace(theme))
	}
	return CardOptions{
		Format: f,
		Theme:  t,
	}
}

type cardPalette struct {
	bgTop      color.RGBA
	bgBottom   color.RGBA
	cardBg     color.RGBA
	cardBorder color.RGBA
	accent     color.RGBA
	accent2    color.RGBA
	pillBg     color.RGBA
	textMain   color.RGBA
	textMuted  color.RGBA
}

func paletteForTheme(theme string) cardPalette {
	switch theme {
	case ThemePurple:
		return cardPalette{
			bgTop:      color.RGBA{18, 12, 34, 255},
			bgBottom:   color.RGBA{10, 9, 18, 255},
			cardBg:     color.RGBA{28, 22, 48, 235},
			cardBorder: color.RGBA{76, 54, 130, 255},
			accent:     color.RGBA{168, 85, 247, 255},
			accent2:    color.RGBA{236, 72, 153, 255},
			pillBg:     color.RGBA{88, 28, 135, 220},
			textMain:   color.RGBA{248, 250, 252, 255},
			textMuted:  color.RGBA{176, 174, 200, 255},
		}
	case ThemeEmber:
		return cardPalette{
			bgTop:      color.RGBA{34, 16, 14, 255},
			bgBottom:   color.RGBA{15, 10, 12, 255},
			cardBg:     color.RGBA{44, 24, 22, 235},
			cardBorder: color.RGBA{124, 58, 38, 255},
			accent:     color.RGBA{249, 115, 22, 255},
			accent2:    color.RGBA{239, 68, 68, 255},
			pillBg:     color.RGBA{124, 45, 18, 220},
			textMain:   color.RGBA{250, 248, 246, 255},
			textMuted:  color.RGBA{204, 178, 168, 255},
		}
	case ThemeEmerald:
		return cardPalette{
			bgTop:      color.RGBA{10, 28, 24, 255},
			bgBottom:   color.RGBA{8, 14, 16, 255},
			cardBg:     color.RGBA{18, 40, 36, 235},
			cardBorder: color.RGBA{36, 94, 78, 255},
			accent:     color.RGBA{16, 185, 129, 255},
			accent2:    color.RGBA{6, 182, 212, 255},
			pillBg:     color.RGBA{6, 78, 59, 220},
			textMain:   color.RGBA{244, 252, 249, 255},
			textMuted:  color.RGBA{164, 198, 188, 255},
		}
	default:
		return cardPalette{
			bgTop:      color.RGBA{17, 17, 30, 255},
			bgBottom:   color.RGBA{10, 10, 15, 255},
			cardBg:     color.RGBA{24, 24, 38, 238},
			cardBorder: color.RGBA{56, 54, 84, 255},
			accent:     color.RGBA{124, 58, 237, 255},
			accent2:    color.RGBA{96, 165, 250, 255},
			pillBg:     color.RGBA{67, 42, 130, 220},
			textMain:   color.RGBA{248, 250, 252, 255},
			textMuted:  color.RGBA{168, 172, 192, 255},
		}
	}
}

// PlayerCardInput holds all fields needed to render a player's recap PNG.
type PlayerCardInput struct {
	Period      Period
	Player      db.User
	Archetype   string
	Data        db.PlayerRecapData
	FrontendURL string
}

// GlobalCardInput holds all fields needed to render the community recap PNG.
type GlobalCardInput struct {
	Period      Period
	Data        db.GlobalRecapData
	FrontendURL string
}

// ComputePlayerCardHash returns a deterministic cache-key hash for a player card.
func ComputePlayerCardHash(in PlayerCardInput, opts CardOptions) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "player|%s|%s|%s|%s|%s|%d|%d|%d|%d",
		in.Period.Raw, opts.Format, opts.Theme,
		in.Player.Name, in.Player.Handle,
		in.Data.JourneyCount, in.Data.TotalSeconds, in.Data.UniqueGames, in.Data.ActiveDays,
	)
	if in.Player.AvatarURL != nil {
		_, _ = fmt.Fprintf(h, "|av:%s", *in.Player.AvatarURL)
	}
	for _, g := range in.Data.TopGames {
		_, _ = fmt.Fprintf(h, "|g:%d:%d", g.IGDBID, g.TotalSeconds)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// ComputeGlobalCardHash returns a deterministic cache-key hash for the global card.
func ComputeGlobalCardHash(in GlobalCardInput, opts CardOptions) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "global|%s|%s|%s|%d|%d|%d|%d",
		in.Period.Raw, opts.Format, opts.Theme,
		in.Data.JourneyCount, in.Data.TotalSeconds, in.Data.UniqueGames, in.Data.ActivePlayers,
	)
	for _, g := range in.Data.TopGamesByHours {
		_, _ = fmt.Fprintf(h, "|g:%d:%d:%d", g.IGDBID, g.TotalSeconds, g.PlayerCount)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// isAllowedImageURL enforces strict SSRF allowlisting for remote image fetches.
func isAllowedImageURL(rawURL, r2PublicURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "images.igdb.com" || host == "cdn.discordapp.com" {
		return true
	}
	if r2PublicURL != "" {
		if r2u, err := url.Parse(r2PublicURL); err == nil && r2u.Scheme == "https" && r2u.Hostname() != "" {
			if strings.EqualFold(host, r2u.Hostname()) {
				return true
			}
		}
	}
	return false
}

// CardRenderer fetches allowlisted cover/avatar images and renders PNG cards.
type CardRenderer struct {
	httpClient  *http.Client
	r2PublicURL string
}

// NewCardRenderer constructs a CardRenderer with a bounded HTTP client.
func NewCardRenderer(r2PublicURL string, client *http.Client) *CardRenderer {
	if client == nil {
		client = &http.Client{
			Timeout: imageFetchTimeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 3 || !isAllowedImageURL(req.URL.String(), r2PublicURL) {
					return fmt.Errorf("disallowed redirect to %s", req.URL.Hostname())
				}
				return nil
			},
		}
	}
	return &CardRenderer{
		httpClient:  client,
		r2PublicURL: r2PublicURL,
	}
}

func (cr *CardRenderer) fetchImage(ctx context.Context, rawURL string) image.Image {
	if rawURL == "" || !isAllowedImageURL(rawURL, cr.r2PublicURL) {
		return nil
	}
	reqCtx, cancel := context.WithTimeout(ctx, imageFetchTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil
	}
	resp, err := cr.httpClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageFetchBytes))
	if err != nil {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	return img
}

func (cr *CardRenderer) fetchMany(ctx context.Context, urls []string) []image.Image {
	imgs := make([]image.Image, len(urls))
	var wg sync.WaitGroup
	for i, u := range urls {
		if u == "" {
			continue
		}
		wg.Add(1)
		go func(idx int, target string) {
			defer wg.Done()
			imgs[idx] = cr.fetchImage(ctx, target)
		}(i, u)
	}
	wg.Wait()
	return imgs
}

// RenderPlayerCard renders a 1200x630 or 1080x1920 PNG for a player recap.
func (cr *CardRenderer) RenderPlayerCard(ctx context.Context, in PlayerCardInput, opts CardOptions) ([]byte, error) {
	regFont, bldFont, logo, err := loadAssets()
	if err != nil {
		return nil, fmt.Errorf("load card fonts: %w", err)
	}

	urls := make([]string, 0, 4)
	avatarIdx := -1
	if in.Player.AvatarURL != nil && *in.Player.AvatarURL != "" {
		avatarIdx = len(urls)
		urls = append(urls, *in.Player.AvatarURL)
	}
	coverLimit := 3
	if len(in.Data.TopGames) < coverLimit {
		coverLimit = len(in.Data.TopGames)
	}
	coverStart := len(urls)
	for i := 0; i < coverLimit; i++ {
		u := ""
		if in.Data.TopGames[i].CoverURL != nil {
			u = *in.Data.TopGames[i].CoverURL
		}
		urls = append(urls, u)
	}
	fetched := cr.fetchMany(ctx, urls)
	var avatarImg image.Image
	if avatarIdx >= 0 {
		avatarImg = fetched[avatarIdx]
	}
	covers := make([]image.Image, coverLimit)
	for i := 0; i < coverLimit; i++ {
		covers[i] = fetched[coverStart+i]
	}

	pal := paletteForTheme(opts.Theme)
	w, h := 1200, 630
	if opts.Format == FormatStory {
		w, h = 1080, 1920
	}
	canvas := newCardCanvas(w, h, regFont, bldFont, pal)
	defer canvas.closeFaces()

	footerURL := fmt.Sprintf("%s/player/%s/recap/%s", strings.TrimRight(displayHost(in.FrontendURL), "/"), in.Player.Handle, in.Period.Raw)

	if opts.Format == FormatStory {
		renderPlayerStory(canvas, in, logo, avatarImg, covers, footerURL)
	} else {
		renderPlayerLandscape(canvas, in, logo, avatarImg, covers, footerURL)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, canvas.img); err != nil {
		return nil, fmt.Errorf("encode png: %w", err)
	}
	return buf.Bytes(), nil
}

// RenderGlobalCard renders a 1200x630 or 1080x1920 PNG for the community recap.
func (cr *CardRenderer) RenderGlobalCard(ctx context.Context, in GlobalCardInput, opts CardOptions) ([]byte, error) {
	regFont, bldFont, logo, err := loadAssets()
	if err != nil {
		return nil, fmt.Errorf("load card fonts: %w", err)
	}

	coverLimit := 3
	if len(in.Data.TopGamesByHours) < coverLimit {
		coverLimit = len(in.Data.TopGamesByHours)
	}
	urls := make([]string, coverLimit)
	for i := 0; i < coverLimit; i++ {
		if in.Data.TopGamesByHours[i].CoverURL != nil {
			urls[i] = *in.Data.TopGamesByHours[i].CoverURL
		}
	}
	covers := cr.fetchMany(ctx, urls)

	pal := paletteForTheme(opts.Theme)
	w, h := 1200, 630
	if opts.Format == FormatStory {
		w, h = 1080, 1920
	}
	canvas := newCardCanvas(w, h, regFont, bldFont, pal)
	defer canvas.closeFaces()

	footerURL := fmt.Sprintf("%s/recap/%s", strings.TrimRight(displayHost(in.FrontendURL), "/"), in.Period.Raw)

	if opts.Format == FormatStory {
		renderGlobalStory(canvas, in, logo, covers, footerURL)
	} else {
		renderGlobalLandscape(canvas, in, logo, covers, footerURL)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, canvas.img); err != nil {
		return nil, fmt.Errorf("encode png: %w", err)
	}
	return buf.Bytes(), nil
}

func displayHost(frontendURL string) string {
	if frontendURL == "" {
		return "yurnik.social"
	}
	if u, err := url.Parse(frontendURL); err == nil && u.Host != "" {
		return u.Host
	}
	return "yurnik.social"
}

// --- Layout implementations ---

func renderPlayerLandscape(c *cardCanvas, in PlayerCardInput, logo, avatar image.Image, covers []image.Image, footerURL string) {
	c.drawBackground()
	c.drawHeaderBrand(logo, fmt.Sprintf("YURNIK RECAP · %s", strings.ToUpper(in.Period.Label)), 48, 36)

	// Player identity + archetype pill
	c.drawAvatar(avatar, in.Player.Name, parseHexColor(in.Player.Color, c.pal.accent), 48, 92, 64)
	c.drawText(truncateText(c.face(30, true), in.Player.Name, 540), 128, 120, 30, true, c.pal.textMain)
	c.drawText("@"+in.Player.Handle, 128, 148, 18, false, c.pal.textMuted)
	c.drawPill(strings.ToUpper(archetypeDisplayName(in.Archetype)), 1152, 92, true)

	// Hero stats row (4 cards)
	stats := []struct{ label, val string }{
		{"PLAYTIME", formatDurationShort(in.Data.TotalSeconds)},
		{"JOURNEYS", fmt.Sprintf("%d", in.Data.JourneyCount)},
		{"GAMES", fmt.Sprintf("%d", in.Data.UniqueGames)},
		{"ACTIVE DAYS", fmt.Sprintf("%d", in.Data.ActiveDays)},
	}
	statW := 262
	gap := 18
	for i, st := range stats {
		sx := 48 + i*(statW+gap)
		c.drawStatBox(sx, 178, statW, 86, st.val, st.label)
	}

	// Left panel: Top Games with cover art
	c.drawCard(48, 286, 650, 274, 16)
	c.drawText("TOP GAMES", 72, 320, 14, true, c.pal.textMuted)
	if len(in.Data.TopGames) == 0 {
		c.drawText("No journeys logged in this period yet.", 72, 376, 20, false, c.pal.textMuted)
	} else {
		coverW, coverH := 102, 136
		for i := 0; i < len(covers) && i < 3; i++ {
			g := in.Data.TopGames[i]
			tx := 72 + i*(coverW+18)
			c.drawCoverTile(covers[i], g.Name, tx, 338, coverW, coverH, 10)
			c.drawRankBadge(fmt.Sprintf("#%d", i+1), tx+8, 346)
		}
		listX := 442
		maxList := len(in.Data.TopGames)
		if maxList > 4 {
			maxList = 4
		}
		for i := 0; i < maxList; i++ {
			g := in.Data.TopGames[i]
			ry := 356 + i*48
			c.drawText(fmt.Sprintf("%d.", i+1), listX, ry, 16, true, c.pal.accent2)
			c.drawText(truncateText(c.face(17, true), g.Name, 215), listX+28, ry, 17, true, c.pal.textMain)
			c.drawText(fmt.Sprintf("%s · %d sessions", formatDurationShort(g.TotalSeconds), g.JourneyCount), listX+28, ry+20, 13, false, c.pal.textMuted)
		}
	}

	// Right panel: Top Genres
	c.drawCard(720, 286, 432, 274, 16)
	c.drawText("TOP GENRES", 744, 320, 14, true, c.pal.textMuted)
	if len(in.Data.GenreHours) == 0 {
		c.drawText("No genre data", 744, 356, 16, false, c.pal.textMuted)
	} else {
		maxG := len(in.Data.GenreHours)
		if maxG > 5 {
			maxG = 5
		}
		maxSec := in.Data.GenreHours[0].Seconds
		for i := 0; i < maxG; i++ {
			gh := in.Data.GenreHours[i]
			c.drawGenreRow(gh.Genre, formatDurationShort(gh.Seconds), gh.Seconds, maxSec, 744, 342+i*40, 384)
		}
	}

	c.drawFooter(footerURL)
}

func renderPlayerStory(c *cardCanvas, in PlayerCardInput, logo, avatar image.Image, covers []image.Image, footerURL string) {
	c.drawBackground()
	c.drawHeaderBrand(logo, fmt.Sprintf("YURNIK RECAP · %s", strings.ToUpper(in.Period.Label)), 64, 64)

	// Player identity centered block
	c.drawAvatar(avatar, in.Player.Name, parseHexColor(in.Player.Color, c.pal.accent), 64, 154, 96)
	c.drawText(truncateText(c.face(44, true), in.Player.Name, 780), 184, 198, 44, true, c.pal.textMain)
	c.drawText("@"+in.Player.Handle, 184, 240, 24, false, c.pal.textMuted)
	c.drawPill(strings.ToUpper(archetypeDisplayName(in.Archetype)), 64, 284, false)

	// 2x2 hero stats
	stats := []struct{ label, val string }{
		{"PLAYTIME", formatDurationShort(in.Data.TotalSeconds)},
		{"JOURNEYS", fmt.Sprintf("%d", in.Data.JourneyCount)},
		{"GAMES", fmt.Sprintf("%d", in.Data.UniqueGames)},
		{"ACTIVE DAYS", fmt.Sprintf("%d", in.Data.ActiveDays)},
	}
	for i, st := range stats {
		col := i % 2
		row := i / 2
		c.drawStatBox(64+col*488, 360+row*148, 464, 126, st.val, st.label)
	}

	// Top games section
	c.drawCard(64, 672, 952, 560, 24)
	c.drawText("TOP GAMES", 104, 720, 18, true, c.pal.textMuted)
	if len(in.Data.TopGames) == 0 {
		c.drawText("No journeys logged in this period yet.", 104, 790, 28, false, c.pal.textMuted)
	} else {
		coverW, coverH := 196, 260
		for i := 0; i < len(covers) && i < 3; i++ {
			g := in.Data.TopGames[i]
			tx := 104 + i*(coverW+28)
			c.drawCoverTile(covers[i], g.Name, tx, 748, coverW, coverH, 14)
			c.drawRankBadge(fmt.Sprintf("#%d", i+1), tx+12, 760)
		}
		maxList := len(in.Data.TopGames)
		if maxList > 4 {
			maxList = 4
		}
		for i := 0; i < maxList; i++ {
			g := in.Data.TopGames[i]
			ry := 1054 + i*44
			c.drawText(fmt.Sprintf("%d.", i+1), 104, ry, 22, true, c.pal.accent2)
			c.drawText(truncateText(c.face(22, true), g.Name, 540), 146, ry, 22, true, c.pal.textMain)
			dur := formatDurationShort(g.TotalSeconds)
			c.drawRightText(dur, 976, ry, 22, true, c.pal.textMuted)
		}
	}

	// Genres
	c.drawCard(64, 1264, 952, 520, 24)
	c.drawText("TOP GENRES", 104, 1312, 18, true, c.pal.textMuted)
	if len(in.Data.GenreHours) > 0 {
		maxG := len(in.Data.GenreHours)
		if maxG > 6 {
			maxG = 6
		}
		maxSec := in.Data.GenreHours[0].Seconds
		for i := 0; i < maxG; i++ {
			gh := in.Data.GenreHours[i]
			c.drawGenreRow(gh.Genre, formatDurationShort(gh.Seconds), gh.Seconds, maxSec, 104, 1352+i*62, 872)
		}
	}

	c.drawFooter(footerURL)
}

func renderGlobalLandscape(c *cardCanvas, in GlobalCardInput, logo image.Image, covers []image.Image, footerURL string) {
	c.drawBackground()
	c.drawHeaderBrand(logo, fmt.Sprintf("YURNIK COMMUNITY RECAP · %s", strings.ToUpper(in.Period.Label)), 48, 36)

	c.drawText("Community Gaming Recap", 48, 122, 34, true, c.pal.textMain)
	c.drawText("What players across Yurnik played together", 48, 152, 18, false, c.pal.textMuted)

	stats := []struct{ label, val string }{
		{"COMMUNITY HOURS", formatDurationShort(in.Data.TotalSeconds)},
		{"JOURNEYS", fmt.Sprintf("%d", in.Data.JourneyCount)},
		{"GAMES PLAYED", fmt.Sprintf("%d", in.Data.UniqueGames)},
		{"ACTIVE PLAYERS", fmt.Sprintf("%d", in.Data.ActivePlayers)},
	}
	statW := 262
	gap := 18
	for i, st := range stats {
		sx := 48 + i*(statW+gap)
		c.drawStatBox(sx, 180, statW, 86, st.val, st.label)
	}

	c.drawCard(48, 288, 650, 272, 16)
	c.drawText("MOST PLAYED GAMES", 72, 322, 14, true, c.pal.textMuted)
	if len(in.Data.TopGamesByHours) == 0 {
		c.drawText("No community journeys in this period yet.", 72, 376, 20, false, c.pal.textMuted)
	} else {
		coverW, coverH := 102, 136
		for i := 0; i < len(covers) && i < 3; i++ {
			g := in.Data.TopGamesByHours[i]
			tx := 72 + i*(coverW+18)
			c.drawCoverTile(covers[i], g.Name, tx, 340, coverW, coverH, 10)
			c.drawRankBadge(fmt.Sprintf("#%d", i+1), tx+8, 348)
		}
		listX := 442
		maxList := len(in.Data.TopGamesByHours)
		if maxList > 4 {
			maxList = 4
		}
		for i := 0; i < maxList; i++ {
			g := in.Data.TopGamesByHours[i]
			ry := 358 + i*48
			c.drawText(fmt.Sprintf("%d.", i+1), listX, ry, 16, true, c.pal.accent2)
			c.drawText(truncateText(c.face(17, true), g.Name, 215), listX+28, ry, 17, true, c.pal.textMain)
			c.drawText(fmt.Sprintf("%s · %d players", formatDurationShort(g.TotalSeconds), g.PlayerCount), listX+28, ry+20, 13, false, c.pal.textMuted)
		}
	}

	c.drawCard(720, 288, 432, 272, 16)
	c.drawText("COMMUNITY GENRES", 744, 322, 14, true, c.pal.textMuted)
	if len(in.Data.GenreHours) > 0 {
		maxG := len(in.Data.GenreHours)
		if maxG > 5 {
			maxG = 5
		}
		maxSec := in.Data.GenreHours[0].Seconds
		for i := 0; i < maxG; i++ {
			gh := in.Data.GenreHours[i]
			c.drawGenreRow(gh.Genre, formatDurationShort(gh.Seconds), gh.Seconds, maxSec, 744, 344+i*40, 384)
		}
	}

	c.drawFooter(footerURL)
}

func renderGlobalStory(c *cardCanvas, in GlobalCardInput, logo image.Image, covers []image.Image, footerURL string) {
	c.drawBackground()
	c.drawHeaderBrand(logo, fmt.Sprintf("YURNIK COMMUNITY RECAP · %s", strings.ToUpper(in.Period.Label)), 64, 64)

	c.drawText("Community Gaming Recap", 64, 210, 48, true, c.pal.textMain)
	c.drawText("What players across Yurnik played together", 64, 258, 24, false, c.pal.textMuted)

	stats := []struct{ label, val string }{
		{"COMMUNITY HOURS", formatDurationShort(in.Data.TotalSeconds)},
		{"JOURNEYS", fmt.Sprintf("%d", in.Data.JourneyCount)},
		{"GAMES PLAYED", fmt.Sprintf("%d", in.Data.UniqueGames)},
		{"ACTIVE PLAYERS", fmt.Sprintf("%d", in.Data.ActivePlayers)},
	}
	for i, st := range stats {
		col := i % 2
		row := i / 2
		c.drawStatBox(64+col*488, 330+row*148, 464, 126, st.val, st.label)
	}

	c.drawCard(64, 650, 952, 580, 24)
	c.drawText("MOST PLAYED GAMES", 104, 698, 18, true, c.pal.textMuted)
	if len(in.Data.TopGamesByHours) > 0 {
		coverW, coverH := 196, 260
		for i := 0; i < len(covers) && i < 3; i++ {
			g := in.Data.TopGamesByHours[i]
			tx := 104 + i*(coverW+28)
			c.drawCoverTile(covers[i], g.Name, tx, 728, coverW, coverH, 14)
			c.drawRankBadge(fmt.Sprintf("#%d", i+1), tx+12, 740)
		}
		maxList := len(in.Data.TopGamesByHours)
		if maxList > 4 {
			maxList = 4
		}
		for i := 0; i < maxList; i++ {
			g := in.Data.TopGamesByHours[i]
			ry := 1036 + i*44
			c.drawText(fmt.Sprintf("%d.", i+1), 104, ry, 22, true, c.pal.accent2)
			c.drawText(truncateText(c.face(22, true), g.Name, 520), 146, ry, 22, true, c.pal.textMain)
			c.drawRightText(fmt.Sprintf("%s · %dp", formatDurationShort(g.TotalSeconds), g.PlayerCount), 976, ry, 20, true, c.pal.textMuted)
		}
	}

	c.drawCard(64, 1264, 952, 520, 24)
	c.drawText("COMMUNITY GENRES", 104, 1312, 18, true, c.pal.textMuted)
	if len(in.Data.GenreHours) > 0 {
		maxG := len(in.Data.GenreHours)
		if maxG > 6 {
			maxG = 6
		}
		maxSec := in.Data.GenreHours[0].Seconds
		for i := 0; i < maxG; i++ {
			gh := in.Data.GenreHours[i]
			c.drawGenreRow(gh.Genre, formatDurationShort(gh.Seconds), gh.Seconds, maxSec, 104, 1352+i*62, 872)
		}
	}

	c.drawFooter(footerURL)
}

// --- Low-level canvas & drawing helpers ---

type cardCanvas struct {
	img     *image.RGBA
	w, h    int
	regFont *opentype.Font
	bldFont *opentype.Font
	faces   map[string]font.Face
	pal     cardPalette
}

func newCardCanvas(w, h int, reg, bld *opentype.Font, pal cardPalette) *cardCanvas {
	return &cardCanvas{
		img:     image.NewRGBA(image.Rect(0, 0, w, h)),
		w:       w,
		h:       h,
		regFont: reg,
		bldFont: bld,
		faces:   make(map[string]font.Face),
		pal:     pal,
	}
}

func (c *cardCanvas) face(size float64, bold bool) font.Face {
	key := fmt.Sprintf("%.1f:%t", size, bold)
	if f, ok := c.faces[key]; ok {
		return f
	}
	src := c.regFont
	if bold {
		src = c.bldFont
	}
	f, err := opentype.NewFace(src, &opentype.FaceOptions{
		Size:    size,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return nil
	}
	c.faces[key] = f
	return f
}

func (c *cardCanvas) closeFaces() {
	for _, f := range c.faces {
		_ = f.Close()
	}
}

func (c *cardCanvas) drawBackground() {
	for y := 0; y < c.h; y++ {
		t := float64(y) / float64(c.h-1)
		col := lerpColor(c.pal.bgTop, c.pal.bgBottom, t)
		for x := 0; x < c.w; x++ {
			c.img.SetRGBA(x, y, col)
		}
	}
	// Subtle top-right and bottom-left glow circles.
	c.drawSoftGlow(int(float64(c.w)*0.85), int(float64(c.h)*0.12), int(float64(c.w)*0.34), c.pal.accent, 42)
	c.drawSoftGlow(int(float64(c.w)*0.12), int(float64(c.h)*0.90), int(float64(c.w)*0.28), c.pal.accent2, 28)
}

func (c *cardCanvas) drawSoftGlow(cx, cy, radius int, col color.RGBA, maxAlpha uint8) {
	if radius <= 0 {
		return
	}
	minX := maxInt(0, cx-radius)
	maxX := minInt(c.w-1, cx+radius)
	minY := maxInt(0, cy-radius)
	maxY := minInt(c.h-1, cy+radius)
	r2 := float64(radius * radius)
	for y := minY; y <= maxY; y++ {
		dy := float64(y - cy)
		for x := minX; x <= maxX; x++ {
			dx := float64(x - cx)
			d2 := dx*dx + dy*dy
			if d2 >= r2 {
				continue
			}
			factor := 1.0 - math.Sqrt(d2)/float64(radius)
			a := uint8(float64(maxAlpha) * factor * factor)
			blendPixel(c.img, x, y, color.RGBA{col.R, col.G, col.B, a})
		}
	}
}

func (c *cardCanvas) drawHeaderBrand(logo image.Image, label string, x, y int) {
	if logo != nil {
		sz := 28
		if c.w == 1080 {
			sz = 36
		}
		dst := image.Rect(x, y, x+sz, y+sz)
		draw.BiLinear.Scale(c.img, dst, logo, logo.Bounds(), draw.Over, nil)
		c.drawText(label, x+sz+12, y+sz-6, float64(sz-12), true, c.pal.accent2)
		return
	}
	c.drawText(label, x, y+22, 16, true, c.pal.accent2)
}

func (c *cardCanvas) drawStatBox(x, y, w, h int, value, label string) {
	c.drawCard(x, y, w, h, 14)
	valSize := 28.0
	lblSize := 12.0
	valY := y + 44
	lblY := y + 68
	if c.w == 1080 {
		valSize = 40
		lblSize = 16
		valY = y + 66
		lblY = y + 100
	}
	c.drawText(value, x+20, valY, valSize, true, c.pal.textMain)
	c.drawText(label, x+20, lblY, lblSize, true, c.pal.textMuted)
}

func (c *cardCanvas) drawCard(x, y, w, h, r int) {
	c.fillRoundedRect(x, y, w, h, r, c.pal.cardBg)
	c.strokeRoundedRect(x, y, w, h, r, c.pal.cardBorder)
}

func (c *cardCanvas) drawPill(text string, xOrRight, y int, alignRight bool) {
	fontSize := 13.0
	padX, pillH := 16, 30
	if c.w == 1080 {
		fontSize = 18
		padX, pillH = 22, 42
	}
	f := c.face(fontSize, true)
	tw := measureText(f, text)
	pw := tw + padX*2
	px := xOrRight
	if alignRight {
		px = xOrRight - pw
	}
	c.fillRoundedRect(px, y, pw, pillH, pillH/2, c.pal.pillBg)
	c.strokeRoundedRect(px, y, pw, pillH, pillH/2, c.pal.accent)
	c.drawText(text, px+padX, y+pillH/2+int(fontSize*0.35), fontSize, true, c.pal.textMain)
}

func (c *cardCanvas) drawRankBadge(text string, x, y int) {
	pw, ph := 36, 22
	fontSize := 12.0
	if c.w == 1080 {
		pw, ph = 52, 32
		fontSize = 16
	}
	c.fillRoundedRect(x, y, pw, ph, ph/2, color.RGBA{12, 12, 20, 210})
	c.drawText(text, x+9, y+ph/2+int(fontSize*0.35), fontSize, true, c.pal.textMain)
}

func (c *cardCanvas) drawGenreRow(genre, dur string, secs, maxSecs, x, y, w int) {
	fontSize := 14.0
	barH := 7
	barTop := y + 18
	if c.w == 1080 {
		fontSize = 20
		barH = 10
		barTop = y + 26
	}
	c.drawText(truncateText(c.face(fontSize, true), genre, w-90), x, y+int(fontSize), fontSize, true, c.pal.textMain)
	c.drawRightText(dur, x+w, y+int(fontSize), fontSize, false, c.pal.textMuted)
	c.fillRoundedRect(x, barTop, w, barH, barH/2, color.RGBA{45, 45, 68, 255})
	fillW := 0
	if maxSecs > 0 {
		fillW = int(math.Round(float64(w) * float64(secs) / float64(maxSecs)))
	}
	if fillW < barH && secs > 0 {
		fillW = barH
	}
	if fillW > 0 {
		c.fillRoundedRect(x, barTop, fillW, barH, barH/2, genreColorForName(genre))
	}
}

func (c *cardCanvas) drawDivider(x, y, w int) {
	for px := x; px < x+w && px < c.w; px++ {
		c.img.SetRGBA(px, y, c.pal.cardBorder)
	}
}

func (c *cardCanvas) drawFooter(footerURL string) {
	if c.w == 1080 {
		c.drawText(footerURL, 64, c.h-64, 22, false, c.pal.textMuted)
		c.drawRightText("yurnik.social", c.w-64, c.h-64, 22, true, c.pal.accent2)
		return
	}
	c.drawText(footerURL, 48, c.h-30, 15, false, c.pal.textMuted)
	c.drawRightText("yurnik.social", c.w-48, c.h-30, 15, true, c.pal.accent2)
}

func (c *cardCanvas) drawAvatar(avatar image.Image, name string, fallback color.RGBA, x, y, size int) {
	cx := float64(x) + float64(size)/2
	cy := float64(y) + float64(size)/2
	r := float64(size) / 2

	if avatar != nil {
		scaled := image.NewRGBA(image.Rect(0, 0, size, size))
		srcRect := squareCenterCrop(avatar.Bounds())
		draw.BiLinear.Scale(scaled, scaled.Bounds(), avatar, srcRect, draw.Src, nil)
		for py := 0; py < size; py++ {
			for px := 0; px < size; px++ {
				dx := float64(x+px) + 0.5 - cx
				dy := float64(y+py) + 0.5 - cy
				if dx*dx+dy*dy <= r*r {
					c.img.SetRGBA(x+px, y+py, scaled.RGBAAt(px, py))
				}
			}
		}
		return
	}

	for py := y; py < y+size; py++ {
		for px := x; px < x+size; px++ {
			dx := float64(px) + 0.5 - cx
			dy := float64(py) + 0.5 - cy
			if dx*dx+dy*dy <= r*r {
				c.img.SetRGBA(px, py, fallback)
			}
		}
	}
	initial := "?"
	if runes := []rune(strings.TrimSpace(name)); len(runes) > 0 {
		initial = strings.ToUpper(string(runes[0]))
	}
	fSize := float64(size) * 0.44
	f := c.face(fSize, true)
	tw := measureText(f, initial)
	c.drawText(initial, x+(size-tw)/2, y+size/2+int(fSize*0.36), fSize, true, color.RGBA{255, 255, 255, 255})
}

func (c *cardCanvas) drawCoverTile(cover image.Image, title string, x, y, w, h, radius int) {
	if cover != nil {
		scaled := image.NewRGBA(image.Rect(0, 0, w, h))
		srcRect := aspectCenterCrop(cover.Bounds(), float64(w)/float64(h))
		draw.BiLinear.Scale(scaled, scaled.Bounds(), cover, srcRect, draw.Src, nil)
		for py := 0; py < h; py++ {
			for px := 0; px < w; px++ {
				if insideRoundedRect(px, py, w, h, radius) {
					c.img.SetRGBA(x+px, y+py, scaled.RGBAAt(px, py))
				}
			}
		}
		c.strokeRoundedRect(x, y, w, h, radius, c.pal.cardBorder)
		return
	}

	c.fillRoundedRect(x, y, w, h, radius, color.RGBA{38, 36, 58, 255})
	c.strokeRoundedRect(x, y, w, h, radius, c.pal.cardBorder)
	c.drawWrappedText(title, x+10, y+h/2-8, w-20, 14, 18, 3, true, c.pal.textMuted)
}

func (c *cardCanvas) fillRoundedRect(x, y, w, h, r int, col color.RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	for py := 0; py < h; py++ {
		if y+py < 0 || y+py >= c.h {
			continue
		}
		for px := 0; px < w; px++ {
			if x+px < 0 || x+px >= c.w {
				continue
			}
			if insideRoundedRect(px, py, w, h, r) {
				blendPixel(c.img, x+px, y+py, col)
			}
		}
	}
}

func (c *cardCanvas) strokeRoundedRect(x, y, w, h, r int, col color.RGBA) {
	for py := 0; py < h; py++ {
		if y+py < 0 || y+py >= c.h {
			continue
		}
		for px := 0; px < w; px++ {
			if x+px < 0 || x+px >= c.w {
				continue
			}
			if insideRoundedRect(px, py, w, h, r) &&
				(!insideRoundedRect(px-1, py, w, h, r) ||
					!insideRoundedRect(px+1, py, w, h, r) ||
					!insideRoundedRect(px, py-1, w, h, r) ||
					!insideRoundedRect(px, py+1, w, h, r)) {
				blendPixel(c.img, x+px, y+py, col)
			}
		}
	}
}

func (c *cardCanvas) drawText(text string, x, y int, size float64, bold bool, col color.RGBA) {
	f := c.face(size, bold)
	if f == nil || text == "" {
		return
	}
	d := &font.Drawer{
		Dst:  c.img,
		Src:  image.NewUniform(col),
		Face: f,
		Dot:  fixed.P(x, y),
	}
	d.DrawString(text)
}

func (c *cardCanvas) drawRightText(text string, rightX, y int, size float64, bold bool, col color.RGBA) {
	f := c.face(size, bold)
	if f == nil || text == "" {
		return
	}
	tw := measureText(f, text)
	c.drawText(text, rightX-tw, y, size, bold, col)
}

func (c *cardCanvas) drawWrappedText(text string, x, y, maxW int, size float64, lineHeight, maxLines int, bold bool, col color.RGBA) {
	f := c.face(size, bold)
	if f == nil || text == "" {
		return
	}
	words := strings.Fields(text)
	if len(words) == 0 {
		return
	}
	var lines []string
	cur := words[0]
	for _, w := range words[1:] {
		candidate := cur + " " + w
		if measureText(f, candidate) <= maxW {
			cur = candidate
		} else {
			lines = append(lines, cur)
			cur = w
			if len(lines) == maxLines-1 {
				break
			}
		}
	}
	if len(lines) < maxLines {
		lines = append(lines, truncateText(f, cur, maxW))
	} else if len(lines) > 0 {
		lines[len(lines)-1] = truncateText(f, lines[len(lines)-1]+"…", maxW)
	}
	for i, line := range lines {
		c.drawText(line, x, y+i*lineHeight, size, bold, col)
	}
}

func measureText(f font.Face, s string) int {
	if f == nil {
		return 0
	}
	return font.MeasureString(f, s).Ceil()
}

func truncateText(f font.Face, s string, maxW int) string {
	if f == nil || measureText(f, s) <= maxW {
		return s
	}
	runes := []rune(s)
	for len(runes) > 1 {
		runes = runes[:len(runes)-1]
		cand := string(runes) + "…"
		if measureText(f, cand) <= maxW {
			return cand
		}
	}
	return "…"
}

func insideRoundedRect(px, py, w, h, r int) bool {
	if px < 0 || py < 0 || px >= w || py >= h {
		return false
	}
	if r <= 0 {
		return true
	}
	if px < r && py < r {
		return (px-r)*(px-r)+(py-r)*(py-r) <= r*r
	}
	if px >= w-r && py < r {
		dx := px - (w - r - 1)
		return dx*dx+(py-r)*(py-r) <= r*r
	}
	if px < r && py >= h-r {
		dy := py - (h - r - 1)
		return (px-r)*(px-r)+dy*dy <= r*r
	}
	if px >= w-r && py >= h-r {
		dx := px - (w - r - 1)
		dy := py - (h - r - 1)
		return dx*dx+dy*dy <= r*r
	}
	return true
}

func squareCenterCrop(b image.Rectangle) image.Rectangle {
	return aspectCenterCrop(b, 1.0)
}

func aspectCenterCrop(b image.Rectangle, targetRatio float64) image.Rectangle {
	bw, bh := b.Dx(), b.Dy()
	if bw <= 0 || bh <= 0 {
		return b
	}
	curRatio := float64(bw) / float64(bh)
	if math.Abs(curRatio-targetRatio) < 0.01 {
		return b
	}
	if curRatio > targetRatio {
		newW := int(float64(bh) * targetRatio)
		dx := (bw - newW) / 2
		return image.Rect(b.Min.X+dx, b.Min.Y, b.Min.X+dx+newW, b.Max.Y)
	}
	newH := int(float64(bw) / targetRatio)
	dy := (bh - newH) / 2
	return image.Rect(b.Min.X, b.Min.Y+dy, b.Max.X, b.Min.Y+dy+newH)
}

func blendPixel(dst *image.RGBA, x, y int, src color.RGBA) {
	if src.A == 255 {
		dst.SetRGBA(x, y, src)
		return
	}
	if src.A == 0 {
		return
	}
	bg := dst.RGBAAt(x, y)
	sa := float64(src.A) / 255.0
	inv := 1.0 - sa
	dst.SetRGBA(x, y, color.RGBA{
		R: uint8(float64(src.R)*sa + float64(bg.R)*inv),
		G: uint8(float64(src.G)*sa + float64(bg.G)*inv),
		B: uint8(float64(src.B)*sa + float64(bg.B)*inv),
		A: 255,
	})
}

func lerpColor(a, b color.RGBA, t float64) color.RGBA {
	return color.RGBA{
		R: uint8(float64(a.R) + (float64(b.R)-float64(a.R))*t),
		G: uint8(float64(a.G) + (float64(b.G)-float64(a.G))*t),
		B: uint8(float64(a.B) + (float64(b.B)-float64(a.B))*t),
		A: 255,
	}
}

func parseHexColor(hexStr string, fallback color.RGBA) color.RGBA {
	s := strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	if len(s) != 6 {
		return fallback
	}
	var r, g, b uint8
	if _, err := fmt.Sscanf(s, "%02x%02x%02x", &r, &g, &b); err != nil {
		return fallback
	}
	return color.RGBA{r, g, b, 255}
}

var genrePalette = []color.RGBA{
	{168, 85, 247, 255},
	{16, 185, 129, 255},
	{239, 68, 68, 255},
	{6, 182, 212, 255},
	{59, 130, 246, 255},
	{20, 184, 166, 255},
	{249, 115, 22, 255},
	{236, 72, 153, 255},
	{139, 92, 246, 255},
	{245, 158, 11, 255},
	{14, 165, 233, 255},
	{244, 63, 94, 255},
}

func genreColorForName(genre string) color.RGBA {
	var h int32
	for _, r := range genre {
		h = h*31 + r
	}
	if h < 0 {
		h = -h
	}
	return genrePalette[int(h)%len(genrePalette)]
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
