package datactx

import (
	"context"
	"time"

	"github.com/eaglebush/appctx"
	"github.com/eaglebush/cachekit"
	"github.com/eaglebush/datainfo"
)

type DataOption func(so *DataContext) error

// Meta copies the application context to the data context
func Meta(m *appctx.Meta) DataOption {
	return func(dc *DataContext) error {
		meta, err := appctx.Copy(m)
		if err != nil {
			return err
		}
		dc.Meta = *meta
		return nil
	}
}

// ResultPrefix sets the prefix of the result
func ResultPrefix(pfx string) DataOption {
	return func(dc *DataContext) error {
		dc.ResultPrefix = pfx
		return nil
	}
}

// CacheKeyPrefix sets the cache prefix of the data
func CacheKeyPrefix(pfx string) DataOption {
	return func(dc *DataContext) error {
		dc.CacheKeyPrefix = pfx
		return nil
	}
}

// Cache sets the cache interface
func Cache(c cachekit.Cache) DataOption {
	return func(dc *DataContext) error {
		dc.Cache = c
		return nil
	}
}

// CacheDuration sets the cache duration
func CacheDuration(durInMilSecs int) DataOption {
	return func(dc *DataContext) error {
		dc.CacheDuration = time.Duration(durInMilSecs) * time.Millisecond
		return nil
	}
}

// Context sets the context
func Context(ctx context.Context) DataOption {
	return func(dc *DataContext) error {
		dc.Context = ctx
		return nil
	}
}

// DataInfo sets the database info
func DataInfo(dain ...datainfo.DataOption) DataOption {
	return func(dc *DataContext) error {
		for _, o := range dain {
			if err := o(&dc.DataInfo); err != nil {
				return err
			}
		}
		return nil
	}
}

// LibraryID sets the library id
func LibraryID(id string) DataOption {
	return func(dc *DataContext) error {
		dc.LibraryID = id
		return nil
	}
}
