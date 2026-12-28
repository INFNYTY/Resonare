package protocol

import (
	"net/url"
	"strings"
)

type ChannelAddress struct {
	Slug       string
	HostServer string
	Token      string
	Private    bool
}

func isValidSlugChar(r byte) bool {
	return (r >= 'a' && r <= 'z') ||
		(r >= '0' && r <= '9') ||
		r == '.' || r == '_' || r == '-'
}

func isValidSlug(slug string) bool {
	if len(slug) == 0 || len(slug) > MaxSlugLength {
		return false
	}
	first := slug[0]
	last := slug[len(slug)-1]
	if !((first >= 'a' && first <= 'z') || (first >= '0' && first <= '9')) {
		return false
	}
	if !((last >= 'a' && last <= 'z') || (last >= '0' && last <= '9')) {
		return false
	}
	prevDot := false
	for i := range len(slug) {
		c := slug[i]
		if !isValidSlugChar(c) {
			return false
		}
		if c == '.' {
			if prevDot {
				return false
			}
			prevDot = true
		} else {
			prevDot = false
		}
	}
	return true
}

func isValidHost(host string) bool {
	if len(host) == 0 || len(host) > MaxHostLength {
		return false
	}
	if strings.ContainsAny(host, " /\\?#") {
		return false
	}
	return !strings.HasPrefix(host, ".") && !strings.HasSuffix(host, ".") && !strings.Contains(host, "..")
}

func ParseChannelAddress(raw string) (ChannelAddress, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ChannelAddress{}, ErrInvalidChannelAddress
	}

	if strings.HasPrefix(trimmed, PublicChannelPrefix) {
		body := strings.TrimPrefix(trimmed, PublicChannelPrefix)
		slug, host, hasHost := strings.Cut(body, "@")
		slug = strings.ToLower(slug)
		host = strings.ToLower(host)
		if !isValidSlug(slug) {
			return ChannelAddress{}, ErrInvalidChannelAddress
		}
		if hasHost && !isValidHost(host) {
			return ChannelAddress{}, ErrInvalidChannelAddress
		}
		return ChannelAddress{
			Slug:       slug,
			HostServer: host,
			Private:    false,
		}, nil
	}

	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme != PrivateChannelScheme || parsed.Host != PrivateChannelHost {
		return ChannelAddress{}, ErrInvalidChannelAddress
	}
	path := strings.TrimPrefix(parsed.Path, "/")
	slug, host, hasHost := strings.Cut(path, "@")
	slug = strings.ToLower(slug)
	host = strings.ToLower(host)
	token := strings.TrimSpace(parsed.Query().Get(PrivateTokenQueryKey))
	if !hasHost || !isValidSlug(slug) || !isValidHost(host) || token == "" {
		return ChannelAddress{}, ErrInvalidChannelAddress
	}
	return ChannelAddress{
		Slug:       slug,
		HostServer: host,
		Token:      token,
		Private:    true,
	}, nil
}

func (a ChannelAddress) String() string {
	if a.Private {
		q := url.Values{}
		q.Set(PrivateTokenQueryKey, a.Token)
		return PrivateChannelScheme + "://" + PrivateChannelHost + "/" + a.Slug + "@" + a.HostServer + "?" + q.Encode()
	}
	if a.HostServer == "" {
		return PublicChannelPrefix + a.Slug
	}
	return PublicChannelPrefix + a.Slug + "@" + a.HostServer
}
