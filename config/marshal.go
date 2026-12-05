package config

import (
	"encoding/json"
	"net/url"
	"time"

	"github.com/goccy/go-yaml"

	"github.com/klinoklaz/greenhouse/util"
)

type memory int

// (implements JSON encoding)
func (m *memory) MarshalText() ([]byte, error) {
	return []byte(util.ByteSize(int(*m))), nil
}

func (m memory) MarshalYAML() ([]byte, error) {
	return []byte(util.ByteSize(int(m))), nil
}

func (m *memory) UnmarshalJSON(data []byte) error {
	var s string
	err := json.Unmarshal(data, &s)
	if err != nil {
		return err
	}
	size, err := util.ParseByteSize(s)
	if err == nil {
		*m = memory(size)
	}
	return err
}

func (m *memory) UnmarshalYAML(data []byte) error {
	var s string
	err := yaml.Unmarshal(data, &s)
	if err != nil {
		return err
	}
	size, err := util.ParseByteSize(s)
	if err == nil {
		*m = memory(size)
	}
	return err
}

type duration struct {
	Val time.Duration
}

func (d *duration) valid() bool {
	return d.Val > 0
}

// (implements JSON encoding)
func (d *duration) MarshalText() ([]byte, error) {
	return []byte(d.Val.String()), nil
}

func (d duration) MarshalYAML() ([]byte, error) {
	return []byte(d.Val.String()), nil
}

func (d *duration) UnmarshalJSON(data []byte) error {
	var s string
	err := json.Unmarshal(data, &s)
	if err != nil {
		return err
	}
	pd, err := time.ParseDuration(s)
	if err == nil {
		d.Val = pd
	}
	return err
}

func (d *duration) UnmarshalYAML(data []byte) error {
	var s string
	err := yaml.Unmarshal(data, &s)
	if err != nil {
		return err
	}
	pd, err := time.ParseDuration(s)
	if err == nil {
		d.Val = pd
	}
	return err
}

type urlurl struct {
	Val *url.URL
}

func (u urlurl) clone() urlurl {
	cln := u
	if u.Val != nil {
		cln.Val = new(url.URL)
		*cln.Val = *u.Val
		if u.Val.User != nil {
			cln.Val.User = new(url.Userinfo)
			*cln.Val.User = *u.Val.User
		}
	}
	return cln
}

func (u *urlurl) valid() bool {
	return u.Val.Host != "" && u.Val.Scheme != ""
}

// (implements JSON encoding)
func (u *urlurl) MarshalText() ([]byte, error) {
	if u.Val == nil {
		return nil, nil
	}
	return u.Val.MarshalBinary()
}

func (u urlurl) MarshalYAML() ([]byte, error) {
	if u.Val == nil {
		return []byte(`""`), nil
	}
	return []byte(u.Val.String()), nil
}

func (u *urlurl) UnmarshalJSON(data []byte) error {
	var s string
	err := json.Unmarshal(data, &s)
	if err != nil {
		return err
	}
	pu, err := url.Parse(s)
	if err == nil {
		u.Val = pu
	}
	return err
}

func (u *urlurl) UnmarshalYAML(data []byte) error {
	var s string
	err := yaml.Unmarshal(data, &s)
	if err != nil {
		return err
	}
	if len(s) == 0 {
		return nil
	}
	pu, err := url.Parse(s)
	if err == nil {
		u.Val = pu
	}
	return err
}
