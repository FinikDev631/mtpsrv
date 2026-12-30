// Command verifymark manages built-in transparent verification badges (Major /
// Hold) and grants or revokes custom verification marks directly against the
// PostgreSQL BotVerificationStore.
//
// Examples:
//
//	# Configure a bot as a verifier with the built-in transparent Major or Hold icon:
//	DSN=postgres://... verifymark -setup-verifier -verifier <botID> -badge major -company "Major" -desc "Major Verified"
//	DSN=postgres://... verifymark -setup-verifier -verifier <botID> -badge hold  -company "Hold"  -desc "Hold Verified"
//
//	# Grant a mark to a user or channel:
//	DSN=postgres://... verifymark -verifier <botID> -user <userID> -desc "Major Hold"
//	DSN=postgres://... verifymark -verifier <botID> -channel <channelID> -desc "Official Channel"
//
//	# Revoke a mark:
//	DSN=postgres://... verifymark -revoke -verifier <botID> -user <userID>
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"telesrv/internal/domain"
	"telesrv/internal/seed/badges"
	"telesrv/internal/store/postgres"
)

func main() {
	var (
		dsn           string
		verifier      int64
		user          int64
		channel       int64
		desc          string
		badge         string
		company       string
		setupVerifier bool
		revoke        bool
		listBadges    bool
	)
	flag.StringVar(&dsn, "dsn", "", "PostgreSQL DSN (defaults to DSN or TELESRV_POSTGRES_DSN env)")
	flag.Int64Var(&verifier, "verifier", 0, "verifier bot user id")
	flag.Int64Var(&user, "user", 0, "target user id")
	flag.Int64Var(&channel, "channel", 0, "target channel id (instead of -user)")
	flag.StringVar(&desc, "desc", "", "custom verification description")
	flag.StringVar(&badge, "badge", "", "built-in transparent badge key: major, hold, major_adaptive, hold_adaptive")
	flag.StringVar(&company, "company", "", "verifier company name (for -setup-verifier)")
	flag.BoolVar(&setupVerifier, "setup-verifier", false, "register/update -verifier as an enabled verifier bot with -badge")
	flag.BoolVar(&revoke, "revoke", false, "revoke mark from -user or -channel instead of granting")
	flag.BoolVar(&listBadges, "list-badges", false, "print built-in transparent badge IDs and exit")
	flag.Parse()

	if listBadges {
		for _, spec := range badges.All() {
			fmt.Printf("%-15s doc_id=%d text_color=%-5v name=%q\n",
				spec.Key, spec.DocumentID, spec.TextColor, spec.Name)
		}
		return
	}

	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("DSN"))
	}
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("TELESRV_POSTGRES_DSN"))
	}
	if dsn == "" || verifier <= 0 {
		fmt.Fprintln(os.Stderr, "need DSN/TELESRV_POSTGRES_DSN (or -dsn) and -verifier")
		os.Exit(2)
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		fatal("connect", err)
	}
	defer pool.Close()

	st := postgres.NewBotVerificationStore(pool)

	if setupVerifier {
		spec, ok := findBadge(badge)
		if !ok {
			fmt.Fprintln(os.Stderr, "-setup-verifier requires -badge (major, hold, major_adaptive, hold_adaptive)")
			os.Exit(2)
		}
		if company == "" {
			company = spec.Name
		}
		if desc == "" {
			desc = fmt.Sprintf("Verified by %s", company)
		}
		if _, err := st.UpsertVerificationIcon(ctx, domain.VerificationIcon{
			DocumentID: spec.DocumentID,
			OwnerBotID: 0,
			Name:       spec.Name,
			Active:     true,
		}); err != nil {
			fatal("UpsertVerificationIcon", err)
		}
		var version int64
		if existing, err := st.BotVerifierSettings(ctx, verifier); err == nil {
			version = existing.Version
		}
		saved, err := st.UpsertBotVerifierSettings(ctx, domain.BotVerifierSettings{
			BotID:                      verifier,
			IconDocumentID:             spec.DocumentID,
			CompanyName:                company,
			DefaultDescription:         desc,
			CanModifyCustomDescription: true,
			Enabled:                    true,
			GrantedBy:                  "verifymark",
			GrantReason:                "configured via verifymark CLI",
			Version:                    version,
		})
		if err != nil {
			fatal("UpsertBotVerifierSettings", err)
		}
		fmt.Printf("ok verifier=%d badge=%s icon=%d company=%q enabled=%v version=%d\n",
			saved.BotID, spec.Key, saved.IconDocumentID, saved.CompanyName, saved.Enabled, saved.Version)
		if user == 0 && channel == 0 {
			return
		}
	}

	if user == 0 && channel == 0 {
		fmt.Fprintln(os.Stderr, "need -user or -channel (or -setup-verifier)")
		os.Exit(2)
	}
	peer := domain.Peer{Type: domain.PeerTypeUser, ID: user}
	if channel != 0 {
		peer = domain.Peer{Type: domain.PeerTypeChannel, ID: channel}
	}

	if revoke {
		revoked, err := st.RevokeCustomVerification(ctx, verifier, peer)
		if err != nil {
			fatal("RevokeCustomVerification", err)
		}
		fmt.Printf("ok revoked=%v verifier=%d peer=%v\n", revoked, verifier, peer)
		return
	}

	mark := domain.CustomVerification{
		VerifierBotID:   verifier,
		Peer:            peer,
		Description:     desc,
		GrantedByUserID: verifier,
	}
	if badge != "" {
		spec, ok := findBadge(badge)
		if !ok {
			fatal("badge", fmt.Errorf("unknown badge %q", badge))
		}
		mark.IconDocumentID = spec.DocumentID
	}
	stored, created, err := st.GrantCustomVerification(ctx, mark)
	if err != nil {
		fatal("GrantCustomVerification", err)
	}
	fmt.Printf("ok created=%v verifier=%d peer=%v icon=%d desc=%q\n",
		created, stored.VerifierBotID, stored.Peer, stored.IconDocumentID, stored.Description)
}

func findBadge(key string) (badges.Spec, bool) {
	key = strings.ToLower(strings.TrimSpace(key))
	for _, spec := range badges.All() {
		if spec.Key == key {
			return spec, true
		}
	}
	return badges.Spec{}, false
}

func fatal(stage string, err error) {
	fmt.Fprintf(os.Stderr, "FAIL %s: %v\n", stage, err)
	os.Exit(1)
}
