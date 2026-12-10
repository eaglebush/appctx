package datactx

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/eaglebush/appctx"
	ck "github.com/eaglebush/cachekit"
	di "github.com/eaglebush/datainfo"
	evt "github.com/stdutil/event"
	"golang.org/x/sync/singleflight"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

var (
	ErrMetaUnset          = errors.New("meta unset")
	ErrCacheUnset         = errors.New("cache unset")
	ErrCacheNoKeyDefined  = errors.New(`no key defined`)
	ErrCacheNoData        = errors.New(`no data from the cache`)
	ErrCacheNoDataToCache = errors.New(`no data to cache`)
)

type (
	DataContext struct {
		appctx.Meta
		di.DataInfo
		Context        context.Context
		Cache          ck.Cache
		CacheKeyPrefix string
		CacheDuration  time.Duration
		EventSubject   *evt.EventSubject // Event subject for event generation
		LibraryID      string
		ResultPrefix   string
		cacheSF        *singleflight.Group
		cacheSFOnce    *sync.Once
	}
	cacheResult[T any] struct {
		Val T
		Src CacheSource
	}
	CacheSource uint8
)

const (
	FromNone CacheSource = iota
	FromCache
	FromLoader
)

const CACHE_DURATION time.Duration = 3 * time.Second

// NewDataContext creates a new DataContext from a Meta and DataOptions
func NewDataContext(
	mt *appctx.Meta,
	do ...DataOption,
) (*DataContext, error) {
	if mt == nil {
		return nil, ErrMetaUnset
	}
	dc := DataContext{
		Meta:          *mt,
		CacheDuration: CACHE_DURATION,
		cacheSF:       &singleflight.Group{},
		cacheSFOnce:   &sync.Once{},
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
	m, err := appctx.Copy(&dc.Meta)
	if err != nil {
		return nil, err
	}
	newDC := DataContext{
		Meta:           *m,
		DataInfo:       dc.DataInfo,
		Context:        dc.Context,
		Cache:          dc.Cache,
		CacheKeyPrefix: dc.CacheKeyPrefix,
		CacheDuration:  dc.CacheDuration,
		ResultPrefix:   dc.ResultPrefix,
		cacheSF:        &singleflight.Group{},
		cacheSFOnce:    &sync.Once{},
	}

	for _, o := range do {
		if err := o(&newDC); err != nil {
			return nil, err
		}
	}
	newDC.SetEventSubject() // Internally update event subject
	return &newDC, nil
}

// Transform simplifies the customization of the DataContext (ctx) to modify the library id,
// which is in effect transforming the CacheKeyPrefix and the ResultPrefix for data management use.
//
// The libraryId parameter should be in lowercase. Multiple words should be separated by dashes.
// For example: data library should be "data-library". The word separation would be the basis of the
// library to set the CacheKeyPrefix to a proper case word.
func Transform(ctx DataContext, libraryId string) DataContext {
	lid := ctx.LibraryID
	if libraryId != "" {
		lid = strings.ToLower(strings.TrimSpace(libraryId))
	}

	m, _ := appctx.Copy(&ctx.Meta)

	// Analyze the library id, separate words and capitalize each word and assemble
	cp := ""
	words := strings.Split(lid, "-")
	enTitle := cases.Title(language.English)
	for _, word := range words {
		cp += enTitle.String(word)
	}

	dc, _ := Copy(
		ctx,
		Meta(m),
		LibraryID(lid),
		CacheKeyPrefix(m.ApplicationID+"-"+cp),
		ResultPrefix(m.ServiceID+"."+lid),
	)
	return *dc
}

// SetEventSubject sets or refreshes the event subject via parameters
func (obj *DataContext) SetEventSubject() {
	if obj.EventSubject == nil {
		obj.EventSubject = &evt.EventSubject{}
	}
	*obj.EventSubject = evt.NewEventSubjectBase(obj.ApplicationID, obj.ServiceID, obj.LibraryID)
}

// WithContext sets the context of the returned DataContext without affecting the original context
func (obj *DataContext) WithContext(ctx context.Context) DataContext {
	oc := *obj
	oc.Context = ctx
	return oc
}

// CacheGetJson retrieves JSON data from cache and converts it to the desired type
func (obj *DataContext) CacheGetJson[T any](key string) (T, error) {
	var data T
	if !ck.OK(obj.Cache) {
		return data, ErrCacheUnset
	}
	if key == "" {
		return data, ErrCacheNoKeyDefined
	}
	entry, err := obj.Cache.GetWithErr(key)
	if err != nil {
		return data, err
	}
	if len(entry) == 0 {
		return data, ErrCacheNoData
	}
	err = json.Unmarshal(entry, &data)
	if err != nil {
		return data, err
	}
	return data, nil
}

// CacheSetJson converts type to data and saves it in the cache
//
// If the exp is 0, it will use a default of 3 seconds
// If the exp is -1, it will not set an expiration
func (obj *DataContext) CacheSetJson[T any](key string, data T, exp int) error {
	if !ck.OK(obj.Cache) {
		return ErrCacheUnset
	}
	if key == "" {
		return ErrCacheNoKeyDefined
	}
	if exp == 0 {
		exp = int(obj.CacheDuration / time.Millisecond) // Convert back to milliseconds because cacheredis only accepts milliseconds
	}
	if exp == -1 {
		exp = 0
	}
	entry, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if len(entry) == 0 {
		return ErrCacheNoDataToCache
	}
	return obj.Cache.Set(key, entry, exp)
}

// CacheGetOrLoadJson tries CacheGetJson first.
// On miss/error (or empty value if allowEmpty=false), it loads via loader once (singleflight),
// then caches via CacheSetJson and returns.
//
// Parameters:
// - key: cache key
// - exp: expiry in milliseconds (same semantics as CacheSetJson). If exp is set to -1, disable cache retrieval
// - allowEmpty: if false, empty slices/maps/strings are treated as a miss
// - loader: function that fetches from DB/source
func (obj *DataContext) CacheGetOrLoadJson[T any](
	key string,
	exp int,
	allowEmpty bool,
	loader func() (T, error),
) (T, CacheSource, error) {
	var zero T
	if key == "" {
		return zero, FromLoader, ErrCacheNoKeyDefined
	}
	if loader == nil {
		return zero, FromLoader, errors.New("CacheGetOrLoadJson: loader function is not set")
	}

	sf := obj.sf()
	cacheNotOk := !ck.OK(obj.Cache)

	// If exp is set to zero, disable cache retrieval
	// This will load data from database
	if exp == -1 || cacheNotOk {
		v, loadErr := loader()
		if loadErr != nil {
			return zero, FromNone, loadErr
		}
		return v, FromLoader, nil
	}

	// 1) Fast path
	if v, err := obj.CacheGetJson[T](key); err == nil {
		if allowEmpty || !isEmptyValue(v) {
			return v, FromCache, nil
		}
	}

	// 2) Singleflight per key
	anyVal, err, _ := sf.Do(key,
		func() (any, error) {
			// Double-check cache again after joining singleflight
			if v, err := obj.CacheGetJson[T](key); err == nil {
				if allowEmpty || !isEmptyValue(v) {
					return cacheResult[T]{Val: v, Src: FromCache}, nil
				}
			}

			// Load from source (DB)
			v, loadErr := loader()
			if loadErr != nil {
				return nil, loadErr
			}

			// Cache it
			_ = obj.CacheSetJson(key, v, exp)

			return cacheResult[T]{Val: v, Src: FromLoader}, nil
		})
	if err != nil {
		return zero, FromNone, err
	}

	cr, ok := anyVal.(cacheResult[T])
	if !ok {
		return zero, FromNone, errors.New("CacheGetOrLoadJson: unexpected singleflight return type")
	}

	return cr.Val, cr.Src, nil
}

func (obj *DataContext) sf() *singleflight.Group {
	obj.cacheSFOnce.Do(func() {
		if obj.cacheSF == nil {
			obj.cacheSF = &singleflight.Group{}
		}
	})
	return obj.cacheSF
}

// isEmptyValue matches your current pattern: treat empty slices/maps/strings as "no data".
// If you *want empty slices to be valid cache hits*, set allowEmpty=true in CacheGetOrLoadJson.
func isEmptyValue[T any](v T) bool {
	rv := reflect.ValueOf(any(v))
	if !rv.IsValid() {
		return true
	}
	for rv.Kind() == reflect.Interface {
		if rv.IsNil() {
			return true
		}
		rv = rv.Elem()
	}
	switch rv.Kind() {
	case reflect.Pointer:
		return rv.IsNil()
	case reflect.Slice, reflect.Map, reflect.String, reflect.Array:
		return rv.Len() == 0
	default:
		return rv.IsZero()
	}
}
