package main

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// Site is what a brand's own home page shows a visitor.
type Site struct {
	Photos    []string
	Instagram string
	Email     string
}

// siteClient only reaches public addresses, because the address to read comes
// from people and from the model.
var siteClient = &http.Client{
	Timeout:   12 * time.Second,
	Transport: &http.Transport{DialContext: (&net.Dialer{Timeout: 5 * time.Second, Control: publicOnly}).DialContext},
	CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 3 || r.URL.Scheme != "https" {
			return errors.New("redirección no permitida")
		}
		return nil
	},
}

func publicOnly(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	_, shared, _ := net.ParseCIDR("100.64.0.0/10")
	if ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || shared.Contains(ip) {
		return errors.New("dirección no pública")
	}
	return nil
}

var (
	tagPattern       = regexp.MustCompile(`(?is)<(meta|img)\s[^>]*>`)
	attrPattern      = regexp.MustCompile(`(?is)([a-z:-]+)\s*=\s*("[^"]*"|'[^']*')`)
	instagramPattern = regexp.MustCompile(`(?i)instagram\.com/([a-z0-9_.]{2,30})`)
	emailPattern     = regexp.MustCompile(`(?i)mailto:([a-z0-9._%+-]+@[a-z0-9.-]+\.[a-z]{2,})`)
	decoration       = regexp.MustCompile(`(?i)logo|icon|sprite|pixel|placeholder|loading|badge|flag|payment|\.svg|\.gif`)
)

func parseSite(page string, base *url.URL) Site {
	site := Site{Photos: []string{}}
	shared, others := []string{}, []string{}
	for _, tag := range tagPattern.FindAllStringSubmatch(page, -1) {
		attrs := map[string]string{}
		for _, a := range attrPattern.FindAllStringSubmatch(tag[0], -1) {
			attrs[strings.ToLower(a[1])] = html.UnescapeString(a[2][1 : len(a[2])-1])
		}
		if strings.EqualFold(tag[1], "meta") {
			if attrs["property"] == "og:image" || attrs["name"] == "og:image" {
				shared = append(shared, attrs["content"])
			}
			continue
		}
		src := attrs["data-src"]
		if src == "" {
			src = attrs["src"]
		}
		others = append(others, src)
	}
	seen := map[string]bool{}
	for _, raw := range append(shared, others...) {
		ref, err := url.Parse(strings.ReplaceAll(strings.TrimSpace(raw), "{width}", "800"))
		if err != nil || raw == "" || decoration.MatchString(raw) {
			continue
		}
		u := base.ResolveReference(ref)
		if u.Scheme == "http" {
			u.Scheme = "https"
		}
		// The same picture is often listed once per size.
		if u.Scheme != "https" || seen[u.Path] || len(site.Photos) == 3 {
			continue
		}
		seen[u.Path] = true
		site.Photos = append(site.Photos, u.String())
	}
	for _, m := range instagramPattern.FindAllStringSubmatch(page, -1) {
		switch handle := strings.ToLower(strings.TrimSuffix(m[1], ".")); handle {
		case "p", "reel", "reels", "explore", "stories", "share", "accounts", "embed.js", "tv":
		default:
			site.Instagram = handle
		}
		if site.Instagram != "" {
			break
		}
	}
	if m := emailPattern.FindStringSubmatch(page); m != nil {
		site.Email = strings.ToLower(m[1])
	}
	return site
}

func readSite(ctx context.Context, host string) (Site, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", "https://"+host+"/", nil)
	if err != nil {
		return Site{}, err
	}
	req.Header.Set("User-Agent", "VistoProspects/1.0")
	res, err := siteClient.Do(req)
	if err != nil {
		return Site{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return Site{}, errors.New("el sitio respondió " + res.Status)
	}
	page, err := io.ReadAll(io.LimitReader(res.Body, 3<<20))
	if err != nil {
		return Site{}, err
	}
	return parseSite(string(page), res.Request.URL), nil
}

// enrich reads the home page of one company that has not been read yet. It
// costs nothing, and a site that fails is not tried again until re-research.
func enrich() (bool, error) {
	var id int
	var host string
	// Claiming first keeps two workers from reading the same site.
	err := db.QueryRow(`UPDATE companies SET site_at=now() WHERE id=(SELECT c.id FROM companies c
 WHERE c.site_at IS NULL AND EXISTS(SELECT 1 FROM leads l WHERE l.company_id=c.id) ORDER BY c.id LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING id,domain`).Scan(&id, &host)
	if err != nil {
		return false, ignoreNoRows(err)
	}
	site, err := readSite(context.Background(), host)
	if err != nil {
		log.Printf("sitio %s: %v", host, err)
		return true, nil
	}
	photos, err := json.Marshal(site.Photos)
	if err != nil {
		return true, err
	}
	_, err = db.Exec("UPDATE companies SET photos=$2,instagram=$3,email=$4 WHERE id=$1", id, string(photos), site.Instagram, site.Email)
	return true, err
}
