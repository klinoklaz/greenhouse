package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

func Cache() *cache {
	return &cfg.Load().Cache
}

func Server() *server {
	return &cfg.Load().Server
}

func Log() *log {
	return &cfg.Load().Log
}

func Rules() *rules {
	return &cfg.Load().Rules
}

func Turnstile() *turnstile {
	return &cfg.Load().Turnstile
}

type LoadFunc func(string) (*everything, error)

func LoadSimple(target string) (*everything, error) {
	tmp := defaults.Clone()
	t, err := url.Parse(target)
	if err == nil && t.Host != "" && t.Scheme != "" {
		tmp.Rules.Target.Val = t
		cfg.Store(&tmp)
		// return &tmp guarantees causality
		return &tmp, nil
	} else if err != nil {
		return nil, fmt.Errorf("invalid target url: %w", err)
	}
	return nil, fmt.Errorf("incomplete target url: %s", target)
}

var savedFilePath string

func LoadFile(file string) (*everything, error) {
	isReload := file == "" && savedFilePath != ""
	if isReload {
		file = savedFilePath
	} else {
		savedFilePath, _ = filepath.Abs(file)
	}

	data, err := os.ReadFile(file)
	if err != nil {
		if !isReload || !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("reading config: %w", err)
		}
		// re-generate the file
		f, err := os.OpenFile(file, os.O_CREATE|os.O_RDWR, 0644)
		if err == nil {
			defer f.Close()
			err = Dump(f, false)
		}
		if err != nil {
			err = fmt.Errorf("recreating config: %w", err)
		}
		return cfg.Load(), err
	}

	var tmp everything
	if strings.HasSuffix(file, ".json") {
		err = json.Unmarshal(data, &tmp)
	} else {
		err = yaml.Unmarshal(data, &tmp)
	}
	if err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	// can't switch between single- & multi-target on the fly,
	// it will change generated hash key
	if !tmp.Rules.SingleTarget() && !Rules().SingleTarget() {
		if len(tmp.Rules.Targets) == 0 {
			return nil, errors.New("no target url provided")
		}
		for _, t := range tmp.Rules.Targets {
			if !t.Valid() {
				return nil, fmt.Errorf(
					"incomplete target url: '%s'", t.Val)
			}
		}
	} else if !tmp.Rules.Target.Valid() {
		return nil, fmt.Errorf(
			"incomplete target url: '%s'", tmp.Rules.Target.Val)
	}

	// handle optional fields, use default or old value if absent
	if tmp.Cache.Capacity <= 0 {
		tmp.Cache.Capacity = Cache().Capacity
	}
	if tmp.Server.ListenAddr == "" {
		tmp.Server.ListenAddr = Server().ListenAddr
	}
	if tmp.Log.Level == "" {
		tmp.Log.Level = Log().Level
	}
	if tmp.Log.Location == "" {
		tmp.Log.Location = Log().Location
	}
	if tmp.Rules.StatusFilter == nil {
		tmp.Rules.StatusFilter = Rules().StatusFilter
	}
	if !tmp.Turnstile.SessionTTL.Valid() {
		tmp.Turnstile.SessionTTL = Turnstile().SessionTTL
	}

	// check turnstile custom challenge
	if cp := tmp.Turnstile.ChallengePage; cp != "" {
		f, err := os.OpenFile(cp, os.O_RDONLY, 0)
		if err != nil {
			return nil, fmt.Errorf(
				"unusable custom challenge page: %w", err)
		}
		f.Close()
	}

	// not having timeouts doesn't make sense
	if !tmp.Server.IdleTimeout.Valid() {
		tmp.Server.IdleTimeout = Server().IdleTimeout
	}
	if !tmp.Server.ReadTimeout.Valid() {
		tmp.Server.ReadTimeout = Server().ReadTimeout
	}
	if !tmp.Server.WriteTimeout.Valid() {
		tmp.Server.WriteTimeout = Server().WriteTimeout
	}
	if !tmp.Server.FetchTimeout.Valid() {
		tmp.Server.FetchTimeout = Server().FetchTimeout
	}

	cfg.Store(&tmp)
	return &tmp, nil
}
