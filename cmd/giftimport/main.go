// Command giftimport bulk-imports official Telegram Star Gifts from a local
// giftfetch snapshot (data/official-gifts by default) into a running mtpsrv /
// telesrv server through its Admin API (POST /v1/official-gifts/import).
//
// Every command is idempotent (keyed by deterministic command_id), so re-running
// safely skips already-imported gifts and resumes where it left off.
//
// Usage:
//
//	TELESRV_ADMIN_API_TOKEN=... giftimport -dir data/official-gifts -api http://127.0.0.1:2599
//	TELESRV_ADMIN_API_TOKEN=... giftimport -regular-only
//	TELESRV_ADMIN_API_TOKEN=... giftimport -dry-run
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"telesrv/internal/officialgifts"
)

var fallbackRegularTitles = map[int64]string{
	5170145012310081615: "Heart",
	5170233102089322756: "Teddy Bear",
	5170250947678437525: "Gift Box",
	5168103777563050263: "Rose",
	5170144170496491616: "Cake",
	5170314324215857265: "Bouquet",
	5170564780938756245: "Rocket",
	6028601630662853006: "Champagne",
	5168043875654172773: "Trophy",
	5170690322832818290: "Ring",
	5170521118301225164: "Diamond",
	5992502615223568003: "Bear",
}

type importRequest struct {
	CommandID          string `json:"command_id"`
	Actor              string `json:"actor"`
	Reason             string `json:"reason"`
	DryRun             bool   `json:"dry_run"`
	SourceGiftID       string `json:"source_gift_id"`
	GiftID             int64  `json:"gift_id"`
	Title              string `json:"title"`
	Stars              int64  `json:"stars"`
	ConvertStars       int64  `json:"convert_stars"`
	Limited            bool   `json:"limited"`
	AvailabilityTotal  int    `json:"availability_total"`
	Enabled            bool   `json:"enabled"`
	SortOrder          int    `json:"sort_order"`
	IncludeCollectible bool   `json:"include_collectible"`
	SupplyTotal        int    `json:"supply_total,omitempty"`
}

func main() {
	var (
		dir             string
		apiURL          string
		token           string
		actor           string
		commandPrefix   string
		regularOnly     bool
		collectibleOnly bool
		noCollectibles  bool
		dryRun          bool
		defaultSupply   int
		timeout         time.Duration
	)
	flag.StringVar(&dir, "dir", "data/official-gifts", "official gifts snapshot directory produced by giftfetch")
	flag.StringVar(&apiURL, "api", "http://127.0.0.1:2599", "mtpsrv admin API base URL")
	flag.StringVar(&token, "token", "", "admin API bearer token (defaults to TELESRV_ADMIN_API_TOKEN env)")
	flag.StringVar(&actor, "actor", "admin", "operator actor recorded in audit log")
	flag.StringVar(&commandPrefix, "command-prefix", "mtpsrv-giftimport-v1", "idempotency command_id prefix")
	flag.BoolVar(&regularOnly, "regular-only", false, "import only non-limited regular gifts")
	flag.BoolVar(&collectibleOnly, "collectible-only", false, "import only upgradeable collectible gifts")
	flag.BoolVar(&noCollectibles, "no-collectibles", false, "import base gifts without collectible attribute pools")
	flag.BoolVar(&dryRun, "dry-run", false, "validate all imports without mutating database")
	flag.IntVar(&defaultSupply, "default-supply", 500, "fallback collectible/limited supply when snapshot total is 0")
	flag.DurationVar(&timeout, "timeout", 5*time.Minute, "per-gift HTTP timeout (large collectible sets can take a few seconds)")
	flag.Parse()

	if token == "" {
		token = strings.TrimSpace(os.Getenv("TELESRV_ADMIN_API_TOKEN"))
	}
	if token == "" {
		fmt.Fprintln(os.Stderr, "admin API token required via -token or TELESRV_ADMIN_API_TOKEN")
		os.Exit(2)
	}

	catalog := officialgifts.New(dir)
	items, err := catalog.List(context.Background())
	if err != nil {
		fmt.Fprintf(os.Stderr, "load official gifts snapshot %q: %v\n", dir, err)
		os.Exit(1)
	}

	endpoint := strings.TrimRight(apiURL, "/") + "/v1/official-gifts/import"
	client := &http.Client{Timeout: timeout}

	var imported, skipped, failed int
	sortOrder := 1
	for _, item := range items {
		if regularOnly && item.Limited {
			continue
		}
		if collectibleOnly && !item.CanUpgrade() {
			continue
		}

		title := strings.TrimSpace(item.Title)
		if title == "" {
			if named, ok := fallbackRegularTitles[item.ID]; ok {
				title = named
			} else {
				title = fmt.Sprintf("Gift #%d", item.ID%100000)
			}
		}

		includeCollectible := item.CanUpgrade() && !noCollectibles
		supply := item.AvailabilityTotal
		if supply <= 0 {
			supply = item.UpgradeVariants
		}
		if supply <= 0 {
			supply = defaultSupply
		}
		availTotal := 0
		if item.Limited {
			availTotal = supply
		}
		convertStars := item.ConvertStars
		if convertStars < 0 || convertStars > item.Stars {
			convertStars = item.Stars * 85 / 100
		}

		payload := importRequest{
			CommandID:          fmt.Sprintf("%s-%d", commandPrefix, item.ID),
			Actor:              actor,
			Reason:             fmt.Sprintf("Bulk import official Telegram gift %s (%d)", title, item.ID),
			DryRun:             dryRun,
			SourceGiftID:       strconv.FormatInt(item.ID, 10),
			GiftID:             0,
			Title:              title,
			Stars:              item.Stars,
			ConvertStars:       convertStars,
			Limited:            item.Limited,
			AvailabilityTotal:  availTotal,
			Enabled:            true,
			SortOrder:          sortOrder,
			IncludeCollectible: includeCollectible,
		}
		if includeCollectible {
			payload.SupplyTotal = supply
		}
		sortOrder++

		body, err := json.Marshal(payload)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[ERR] %s (%d): marshal: %v\n", title, item.ID, err)
			failed++
			continue
		}
		req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			fmt.Fprintf(os.Stderr, "[ERR] %s (%d): request: %v\n", title, item.ID, err)
			failed++
			continue
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")

		resp, err := client.Do(req)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[ERR] %s (%d): http: %v\n", title, item.ID, err)
			failed++
			continue
		}
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			mode := "regular"
			if includeCollectible {
				mode = fmt.Sprintf("collectible(%dm/%dp/%db)", item.ModelCount, item.PatternCount, item.BackdropCount)
			} else if item.Limited {
				mode = "limited"
			}
			fmt.Printf("[OK] %-24s id=%d stars=%d %s\n", title, item.ID, item.Stars, mode)
			imported++
		} else if resp.StatusCode == http.StatusConflict {
			fmt.Printf("[SKIP] %-22s id=%d (already exists)\n", title, item.ID)
			skipped++
		} else {
			fmt.Fprintf(os.Stderr, "[ERR] %-23s id=%d status=%d body=%s\n", title, item.ID, resp.StatusCode, strings.TrimSpace(string(respBody)))
			failed++
		}
	}

	fmt.Printf("\nDone: imported=%d skipped=%d failed=%d (total snapshot=%d)\n", imported, skipped, failed, len(items))
	if failed > 0 {
		os.Exit(1)
	}
}
