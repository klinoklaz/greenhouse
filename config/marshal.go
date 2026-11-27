package config

import (
	"net/url"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/klinoklaz/greenhouse/util"
)

type memory int

func (m *memory) UnmarshalJSON(data []byte) error {
	if len(data) < 3 {
		return nil
	}
	data = data[1 : len(data)-1] // unquote
	*m = memory(util.ParseByteSize(string(data)))
	return nil
}

// (implements JSON encoding)
func (m *memory) MarshalText() ([]byte, error) {
	return []byte(util.ByteSize(int(*m))), nil
}

func (m *memory) UnmarshalYAML(value *yaml.Node) error {
	*m = memory(util.ParseByteSize(value.Value))
	return nil
}

func (m memory) MarshalYAML() (any, error) {
	return util.ByteSize(int(m)), nil
}

type duration struct {
	Val time.Duration
}

func (d *duration) Valid() bool {
	return d.Val > 0
}

func (d *duration) UnmarshalJSON(data []byte) error {
	if len(data) < 3 {
		return nil
	}
	data = data[1 : len(data)-1] // unquote
	pd, err := time.ParseDuration(string(data))
	if err == nil {
		d.Val = pd
	}
	return err
}

// (implements JSON encoding)
func (d *duration) MarshalText() ([]byte, error) {
	return []byte(d.Val.String()), nil
}

func (d *duration) UnmarshalYAML(value *yaml.Node) error {
	pd, err := time.ParseDuration(value.Value)
	if err == nil {
		d.Val = pd
	}
	return err
}

func (d duration) MarshalYAML() (any, error) {
	return d.Val.String(), nil
}

type urlurl struct {
	Val *url.URL
}

func (u urlurl) Clone() urlurl {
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

func (u *urlurl) Valid() bool {
	return u.Val.Host != "" && u.Val.Scheme != ""
}

func (u *urlurl) UnmarshalJSON(data []byte) error {
	if len(data) < 3 {
		return nil
	}
	data = data[1 : len(data)-1]
	pu, err := url.Parse(string(data))
	if err == nil {
		u.Val = pu
	}
	return err
}

// (implements JSON encoding)
func (u *urlurl) MarshalText() ([]byte, error) {
	if u.Val == nil {
		return nil, nil
	}
	return u.Val.MarshalBinary()
}

func (u *urlurl) UnmarshalYAML(value *yaml.Node) error {
	if value.Value == "" {
		return nil
	}
	pu, err := url.Parse(value.Value)
	if err == nil {
		u.Val = pu
	}
	return err
}

func (u urlurl) MarshalYAML() (any, error) {
	if u.Val == nil {
		return "", nil
	}
	return u.Val.String(), nil
}
