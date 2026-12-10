package appctx

import (
	"errors"
	"maps"
	"sync"

	cfg "github.com/eaglebush/config"
)

var (
	ErrConfigurationUnset = errors.New("configuration unset")
)

type (
	Meta struct {
		ApplicationID string
		ServiceID     string
		miscVar       map[string]any
		config        *cfg.Configuration
		lock          *sync.RWMutex
	}
	MetaOption func(do *Meta) error
)

func NewMeta(mo ...MetaOption) (*Meta, error) {
	mt := Meta{
		lock:          &sync.RWMutex{},
		miscVar:       make(map[string]any),
		ApplicationID: "DEFAULT",
		ServiceID:     "DEFAULT",
	}
	for _, o := range mo {
		if err := o(&mt); err != nil {
			return nil, err
		}
	}
	return &mt, nil
}

// Copy copies an existeng meta and then updates members via MetaOptions
func Copy(m *Meta, mo ...MetaOption) (*Meta, error) {
	mt := Meta{
		lock:          &sync.RWMutex{}, // This new copy initializes its own lock
		ApplicationID: m.ApplicationID,
		ServiceID:     m.ServiceID,
		config:        m.config,
		miscVar:       map[string]any{},
	}

	// We use the source Meta's lock to prevent map access errors
	m.lock.Lock()
	defer m.lock.Unlock()
	maps.Copy(mt.miscVar, m.miscVar)
	for _, o := range mo {
		if err := o(&mt); err != nil {
			return nil, err
		}
	}
	return &mt, nil
}

// GetVar gets the miscellaneous variable value. If it is not found, nil is returned
func (mt *Meta) GetVar[T any](name string) T {
	var def T
	mt.lock.RLock()
	defer mt.lock.RUnlock()
	value, ok := mt.miscVar[name]
	if !ok {
		return def
	}
	v, ok := value.(T)
	if !ok {
		return def
	}
	return v
}

// SetVar sets a miscellaneous variable to a value
func (mt *Meta) SetVar[T any](name string, value T) {
	mt.lock.Lock()
	defer mt.lock.Unlock()
	mt.miscVar[name] = value
}

// GetConfig returns a verified configuration
func (mt *Meta) GetConfig() (*cfg.Configuration, error) {
	if mt.config == nil {
		return nil, ErrConfigurationUnset
	}
	return mt.config, nil
}
