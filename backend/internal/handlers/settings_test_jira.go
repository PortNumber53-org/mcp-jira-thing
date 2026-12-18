package handlers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/PortNumber53/mcp-jira-thing/backend/internal/session"
)

type jiraTestPayload struct {
	JiraBaseURL     string `json:"jira_base_url"`
	JiraEmail       string `json:"jira_email"`
	AtlassianAPIKey string `json:"atlassian_api_key"`
}

// TestJiraSettings tests Jira credentials by calling /rest/api/3/myself (falling
// back to /rest/api/2/myself). Returns the authenticated Jira profile on success.
func TestJiraSettings(cookieSecret string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, err := session.ReadSession(r, cookieSecret); err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Not authenticated"})
			return
		}

		var payload jiraTestPayload
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid JSON payload"})
			return
		}

		if payload.JiraBaseURL == "" || payload.JiraEmail == "" || payload.AtlassianAPIKey == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Missing required fields"})
			return
		}

		parsedURL, err := url.Parse(payload.JiraBaseURL)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid Jira base URL"})
			return
		}

		if parsedURL.Scheme != "http" && parsedURL.Scheme != "https" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Jira base URL must use http or https scheme"})
			return
		}

		if parsedURL.Hostname() == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Jira base URL must include a hostname"})
			return
		}

		if err := validatePublicHost(parsedURL.Hostname()); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}

		// Strip userinfo to prevent credential leakage via the URL itself.
		parsedURL.User = nil
		baseURL := strings.TrimRight(parsedURL.String(), "/")
		basicToken := base64.StdEncoding.EncodeToString([]byte(payload.JiraEmail + ":" + payload.AtlassianAPIKey))

		makeRequest := func(path string) (*http.Response, error) {
			req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, baseURL+path, nil)
			if err != nil {
				return nil, err
			}
			req.Header.Set("Accept", "application/json")
			req.Header.Set("Authorization", "Basic "+basicToken)
			// The base URL is validated above (scheme allowlist, non-empty
			// hostname, and IP classification via validatePublicHost) before
			// reaching this sink. safeHTTPClient additionally enforces dial-time
			// validation (Transport.DialContext) and re-validates every redirect
			// target (CheckRedirect), closing the DNS-rebinding and redirect
			// bypass vectors. CodeQL's taint tracker does not model these custom
			// sanitizers, so the go/request-forgery alert is a false positive.
			// codeql[go/request-forgery]
			return safeHTTPClient.Do(req)
		}

		resp, err := makeRequest("/rest/api/3/myself")
		if err != nil {
			log.Printf("TestJiraSettings: request failed: %v", err)
			writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": fmt.Sprintf("Request failed: %v", err)})
			return
		}
		defer resp.Body.Close()

		// Fall back to API v2 if v3 returns 404
		if resp.StatusCode == http.StatusNotFound {
			resp.Body.Close()
			resp, err = makeRequest("/rest/api/2/myself")
			if err != nil {
				log.Printf("TestJiraSettings: v2 fallback failed: %v", err)
				writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": fmt.Sprintf("Request failed: %v", err)})
				return
			}
			defer resp.Body.Close()
		}

		body, _ := io.ReadAll(resp.Body)

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			log.Printf("TestJiraSettings: Jira returned %d: %s", resp.StatusCode, string(body)[:min(len(body), 500)])
			writeJSON(w, resp.StatusCode, map[string]any{
				"ok":     false,
				"status": resp.StatusCode,
				"error":  string(body),
			})
			return
		}

		var profile map[string]any
		json.Unmarshal(body, &profile)

		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true,
			"account": map[string]any{
				"displayName":  profile["displayName"],
				"accountId":    profile["accountId"],
				"emailAddress": profile["emailAddress"],
			},
		})
	}
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

// lookupIPAddr is a package variable so tests can simulate DNS responses
// without touching the real resolver.
var lookupIPAddr = net.DefaultResolver.LookupIPAddr

var errBlockedAddress = fmt.Errorf("Jira base URL must not point to a private, loopback, link-local, or otherwise non-public address")

func mustCIDR(cidr string) *net.IPNet {
	_, network, err := net.ParseCIDR(cidr)
	if err != nil {
		panic(err)
	}
	return network
}

var blockedIPv4Nets = []*net.IPNet{
	mustCIDR("0.0.0.0/8"),
	mustCIDR("10.0.0.0/8"),
	mustCIDR("100.64.0.0/10"),
	mustCIDR("127.0.0.0/8"),
	mustCIDR("169.254.0.0/16"),
	mustCIDR("172.16.0.0/12"),
	mustCIDR("192.0.0.0/24"),
	mustCIDR("192.0.2.0/24"),
	mustCIDR("192.168.0.0/16"),
	mustCIDR("198.18.0.0/15"),
	mustCIDR("198.51.100.0/24"),
	mustCIDR("203.0.113.0/24"),
	mustCIDR("224.0.0.0/4"),
	mustCIDR("240.0.0.0/4"),
	mustCIDR("255.255.255.255/32"),
}

var blockedIPv6Nets = []*net.IPNet{
	mustCIDR("::/128"),
	mustCIDR("::1/128"),
	mustCIDR("64:ff9b::/96"),
	mustCIDR("64:ff9b:1::/48"),
	mustCIDR("2001:db8::/32"),
	mustCIDR("fc00::/7"),
	mustCIDR("fe80::/10"),
	mustCIDR("fec0::/10"),
	mustCIDR("ff00::/8"),
}

// isBlockedIP reports whether ip is not a public unicast address. It covers
// loopback, private, link-local, CGNAT, benchmark, multicast, reserved, and
// IPv4-mapped IPv6 ranges.
func isBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsInterfaceLocalMulticast() {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		for _, network := range blockedIPv4Nets {
			if network.Contains(v4) {
				return true
			}
		}
		return false
	}
	for _, network := range blockedIPv6Nets {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

// resolvePublicIPs resolves hostname once and rejects the result if any
// returned address is not public. DialContext uses the returned IPs directly,
// so the address that was checked is the address that gets dialed.
func resolvePublicIPs(ctx context.Context, hostname string) ([]net.IP, error) {
	if hostname == "" {
		return nil, fmt.Errorf("hostname is empty")
	}
	if ip := net.ParseIP(hostname); ip != nil {
		if isBlockedIP(ip) {
			return nil, errBlockedAddress
		}
		return []net.IP{ip}, nil
	}
	addrs, err := lookupIPAddr(ctx, hostname)
	if err != nil {
		return nil, fmt.Errorf("unable to resolve hostname: %w", err)
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("hostname %q resolved to no addresses", hostname)
	}
	ips := make([]net.IP, 0, len(addrs))
	for _, addr := range addrs {
		if isBlockedIP(addr.IP) {
			return nil, errBlockedAddress
		}
		ips = append(ips, addr.IP)
	}
	return ips, nil
}

// validatePublicHost checks that a hostname resolves only to public addresses,
// preventing SSRF attacks where an authenticated user supplies an internal URL
// as the Jira base URL.
func validatePublicHost(hostname string) error {
	_, err := resolvePublicIPs(context.Background(), hostname)
	return err
}

// safeHTTPClient is a dedicated HTTP client that guards against SSRF bypasses:
//   - CheckRedirect validates the scheme, hostname, and credentials of every
//     redirect target, then re-checks that the host is public.
//   - DialContext resolves the hostname once, validates every returned IP, and
//     dials the validated IP directly, closing the DNS rebinding / TOCTOU window.
//   - A timeout prevents indefinite hangs on attacker-controlled URLs.
var safeHTTPClient = &http.Client{
	Timeout: 15 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return fmt.Errorf("too many redirects")
		}
		if req.URL == nil {
			return fmt.Errorf("redirect URL is missing")
		}
		if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
			return fmt.Errorf("disallowed redirect scheme")
		}
		if req.URL.User != nil {
			return fmt.Errorf("redirect URL must not include credentials")
		}
		if req.URL.Hostname() == "" {
			return fmt.Errorf("redirect URL must include a hostname")
		}
		if err := validatePublicHost(req.URL.Hostname()); err != nil {
			return err
		}
		return nil
	},
	Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if ctx == nil {
				ctx = context.Background()
			}
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, fmt.Errorf("invalid address %q: %w", addr, err)
			}
			ips, err := resolvePublicIPs(ctx, host)
			if err != nil {
				return nil, err
			}
			dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
			var lastErr error
			for _, ip := range ips {
				conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				if err == nil {
					return conn, nil
				}
				lastErr = err
			}
			if lastErr == nil {
				lastErr = fmt.Errorf("no addresses to dial for %q", host)
			}
			return nil, lastErr
		},
	},
}
