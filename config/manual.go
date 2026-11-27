package config

import "go.yaml.in/yaml/v3"

// generate descriptions for yaml dump

func (c cache) MarshalYAML() (any, error) {
	type mask cache // strip methods to avoid recursion
	var node yaml.Node
	if err := node.Encode(mask(c)); err != nil {
		return nil, err
	}
	// node.Content obeys field declaration order since it uses reflection.
	// for structs: even postion - key node, odd position - value node
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i]
		switch key.Value {
		case "capacity":
			key.HeadComment =
				"Max cache size, zero or negative values are ignored"
		}
	}
	return &node, nil
}

func (s server) MarshalYAML() (any, error) {
	var node yaml.Node
	type mask server
	if err := node.Encode(mask(s)); err != nil {
		return nil, err
	}
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i]
		switch key.Value {
		case "idle_timeout":
			key.HeadComment =
				`Corresponds to http.Server.IdleTimeout. Zero or
negative values are ignored` // cap line width under 60
		case "read_timeout":
			key.HeadComment =
				`Corresponds to http.Server.ReadTimeout. Zero or
negative values are ignored`
		case "write_timeout":
			key.HeadComment =
				`Corresponds to http.Server.WriteTimeout. Zero or
negative values are ignored`
		case "fetch_timeout":
			key.HeadComment =
				`Cancel request if upstream doesn't respond within this
duration`
		}
	}
	return &node, nil
}

func (t turnstile) MarshalYAML() (any, error) {
	type mask turnstile
	var node yaml.Node
	if err := node.Encode(mask(t)); err != nil {
		return nil, err
	}
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i]
		switch key.Value {
		case "site_key":
			key.HeadComment =
				"Your cloudflare turnstile site key and secret key"
		case "session_ttl":
			key.HeadComment =
				`Visitors are spared from another challenge for this
duration after completing one`
		case "challenge_page":
			key.HeadComment =
				`Path to an html file of a custom challenge page, you
need to include the site key into the file by yourself`
		}
	}
	return &node, nil
}

func (l log) MarshalYAML() (any, error) {
	type mask log
	var node yaml.Node
	if err := node.Encode(mask(l)); err != nil {
		return nil, err
	}
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i]
		switch key.Value {
		case "level":
			key.HeadComment =
				"Log level, e.g. debug, info, warn, error, panic, fatal"
		case "use_json":
			key.HeadComment = "Format log entries as JSON"
		case "location":
			key.HeadComment = "Log output destination"
		}
	}
	return &node, nil
}

func (r rules) MarshalYAML() (any, error) {
	type mask rules
	var node yaml.Node
	if err := node.Encode(mask(r)); err != nil {
		return nil, err
	}
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i]
		switch key.Value {
		case "targets":
			key.HeadComment =
				`Map of [request host => upstream target]. This isn't a
load balancer, it's only useful if you have multiple
different websites. This field is ignored if target is
set`
		case "target":
			key.HeadComment =
				"Set this if you don't need to deal with multiple hosts"
		case "status_filter":
			key.HeadComment =
				`List of HTTP status codes that are cacheable. Use the
empty array [] to cache any response, by default it
whitelists 200 status code if left unset`
		case "vary_headers":
			key.HeadComment =
				`Response will change along with these request headers.
e.g. adding "Origin" to prevent CORS error, or adding
"Accept-Language" to avoid breaking i18n`
		case "allow_auth":
			key.HeadComment =
				`Whether to bypass caching if the request is auth
related. The server detects common auth info such as
cookie and auth headers. When set to false, auth
headers are stripped from request to prevent sensitive
or privileged content being cached. Note that some auth
mechanisms like CSRF token validation may still break
despite this option being turned on`
		case "check_mobile":
			key.HeadComment =
				`Whether to detect mobile UA and cache the responses
separately (don't add "User-Agent" to vary_headers)`
		}
	}
	return &node, nil
}
