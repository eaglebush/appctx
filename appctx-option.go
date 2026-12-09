package appctx

import (
	cfg "github.com/eaglebush/config"
)

// ApplicationID sets the application id
func ApplicationID(id string) MetaOption {
	return func(d *Meta) error {
		d.ApplicationID = id
		return nil
	}
}

// ServiceID sets the service id
func ServiceID(id string) MetaOption {
	return func(d *Meta) error {
		d.ServiceID = id
		return nil
	}
}

// Config sets the configuration
func Config(cfgOpts cfg.Configuration) MetaOption {
	return func(d *Meta) error {
		d.config = &cfgOpts
		return nil
	}
}

// MiscVar sets a named value
func MiscVar(name string, value any) MetaOption {
	return func(d *Meta) error {
		d.SetVar(name, value)
		return nil
	}
}
