package datactx

import (
	"context"
	"errors"
	"time"

	"github.com/eaglebush/appctx"
	ck "github.com/eaglebush/cachekit"
	di "github.com/eaglebush/datainfo"
)

var (
	ErrMetaUnset = errors.New("meta unset")
)

type DataContext struct {
	appctx.Meta
	di.DataInfo
	Context        context.Context
	Cache          ck.Cache
	CacheKeyPrefix string
	CacheDuration  time.Duration
	ResultPrefix   string
}

// NewDataContext creates a new DataContext from a Meta and DataOptions
func NewDataContext(
	mt *appctx.Meta,
	do ...DataOption,
) (*DataContext, error) {
	if mt == nil {
		return nil, ErrMetaUnset
	}
	dc := DataContext{
		Meta: *mt,
	}
	for _, o := range do {
		if err := o(&dc); err != nil {
			return nil, err
		}
	}
	dc.SetEventSubject() // Internally update event subject
	return &dc, nil
}

// Copy copies a DataContext and set DataOptions
func Copy(dc DataContext, do ...DataOption) (*DataContext, error) {
	newDC := DataContext{
		Meta:           dc.Meta,
		DataInfo:       dc.DataInfo,
		Context:        dc.Context,
		Cache:          dc.Cache,
		CacheKeyPrefix: dc.CacheKeyPrefix,
		CacheDuration:  dc.CacheDuration,
		ResultPrefix:   dc.ResultPrefix,
	}
	for _, o := range do {
		if err := o(&newDC); err != nil {
			return nil, err
		}
	}
	newDC.SetEventSubject() // Internally update event subject
	return &newDC, nil
}

// WithContext sets the context of the returned DataContext without affecting the original context
func (obj *DataContext) WithContext(ctx context.Context) DataContext {
	oc := *obj
	oc.Context = ctx
	return oc
}
