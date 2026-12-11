package servicectx

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/eaglebush/appctx"
	ck "github.com/eaglebush/cachekit"
	l "github.com/stdutil/log/v2"
)

var (
	ErrMetaUnset                  = errors.New("meta unset")
	ErrLogFuncUnset               = errors.New("log function unset")
	ErrRespondFunctionUnset       = errors.New("respond function unset")
	ErrRespondBytesFunctionUnset  = errors.New("respond bytes function unset")
	ErrRespondDirectFunctionUnset = errors.New("respond direct function unset")
	ErrNoSuchTopic                = errors.New("no such topic")
	ErrTopicValueMismatch         = errors.New("topic value type mismatch")
)

type ServiceContext struct {
	appctx.Meta
	Cache             ck.Cache
	tokenHandling     TokenHandlingInfo // Token handling
	logFunc           func(msgType l.LogType, message ...string)
	respondFunc       func(data any, w http.ResponseWriter, r *http.Request) error                                                // Respond function
	respondBytesFunc  func(data []byte, fileExt string, w http.ResponseWriter, r *http.Request) error                             // RespondBytes function
	respondDirectFunc func(src io.ReadCloser, w http.ResponseWriter, r *http.Request, mime string, size int64, etag string) error // RespondDirect function
	topic             *sync.Map
	idemLockMilliSecs int
}

type TokenHandlingInfo struct {
	Valid         bool
	ValidateTimes bool
	ValidateAppID bool
}

func NewServiceContext(
	mt *appctx.Meta,
	so ...ServiceOption,
) (*ServiceContext, error) {
	if mt == nil {
		return nil, ErrMetaUnset
	}
	sc := ServiceContext{
		Meta:  *mt,
		topic: &sync.Map{},
	}
	for _, o := range so {
		if err := o(&sc); err != nil {
			return nil, err
		}
	}
	return &sc, nil
}

// Log messages into the server
func (cs *ServiceContext) Log(Type l.LogType, Message ...string) error {
	if cs.logFunc == nil {
		return ErrLogFuncUnset
	}
	(cs.logFunc)(Type, Message...)
	return nil
}

// Respond to API query
func (cs *ServiceContext) Respond(data any, w http.ResponseWriter, r *http.Request) error {
	if cs.respondFunc == nil {
		return ErrRespondFunctionUnset
	}
	return (cs.respondFunc)(data, w, r)
}

// RespondBytes to API query
func (cs *ServiceContext) RespondBytes(data []byte, fileExt string, w http.ResponseWriter, r *http.Request) error {
	if cs.respondBytesFunc == nil {
		return ErrRespondBytesFunctionUnset
	}
	return (cs.respondBytesFunc)(data, fileExt, w, r)
}

// RespondDirect to API query
func (cs *ServiceContext) RespondDirect(src io.ReadCloser, w http.ResponseWriter, r *http.Request, mime string, size int64, etag string) error {
	if cs.respondDirectFunc == nil {
		return ErrRespondDirectFunctionUnset
	}
	return (cs.respondDirectFunc)(src, w, r, mime, size, etag)
}

// TokenHandling returns the token handling info
func (cs *ServiceContext) TokenHandling() TokenHandlingInfo {
	return cs.tokenHandling
}

// SetTopic stores a value marked by a topic key
func (cs *ServiceContext) SetTopic[T any](key string, value T) {
	cs.topic.Store(key, value)
}

// GetTopic retrieves a value by topic key
func (cs *ServiceContext) GetTopic[T any](key string) (T, error) {
	var def T
	v, ok := cs.topic.Load(key)
	if !ok {
		return def, ErrNoSuchTopic
	}
	tv, ok := v.(T)
	if !ok {
		return def, ErrTopicValueMismatch
	}
	return tv, nil
}

// RemoveTopic deletes a topic by key
func (cs *ServiceContext) RemoveTopic(key string) {
	cs.topic.Delete(key)
}

// StoreFirstTry stores the first try of an idempotent request in the cache
//
// This method is disabled if IdempotencyLockMilliSecs is zero. To enable, set the cache and the lock to non-zero.
func (cs *ServiceContext) StoreFirstTry[T any](r *http.Request, value T) {
	if cs.idemLockMilliSecs == 0 || !ck.OK(cs.Cache) {
		return
	}
	var idKey string
	if idKey = r.Header.Get("Idempotency-Key"); idKey == "" {
		return
	}

	b, err := json.Marshal(value)
	if err != nil {
		return
	}
	keyPrefix := strings.ReplaceAll(cs.ApplicationID, ":", "_")
	cacheKey := keyPrefix + ":" + idKey + "-value"
	_ = cs.Cache.Set(cacheKey, b, int(time.Duration(cs.idemLockMilliSecs)*time.Millisecond))
}

// IsUnsolicitedRetry checks if the request is an unsolicited retry (i.e., the idempotency key already exists)
//
// This method returns false and nil if IdempotencyLockMilliSecs is zero. To enable, set the cache and the lock to non-zero.
func (cs *ServiceContext) IsUnsolicitedRetry[T any](r *http.Request) (bool, T) {
	if cs.idemLockMilliSecs == 0 || !ck.OK(cs.Cache) {
		return false, *new(T)
	}
	var idKey string
	if idKey = r.Header.Get("Idempotency-Key"); idKey == "" {
		return false, *new(T)
	}

	var value T
	keyPrefix := strings.ReplaceAll(cs.ApplicationID, ":", "_")
	cacheKey := keyPrefix + ":" + idKey

	// Try to set the value of the idempotency key
	// Return error if the idempotency key already exists (i.e., the request is unsolicited)
	errSet := cs.Cache.SetCond(
		cacheKey,
		[]byte("processed"),
		int(time.Duration(cs.idemLockMilliSecs)*time.Millisecond),
		true,
	)

	// It is considered unsolicited when the idempotency key already exists (i.e., the request is unsolicited)
	// It should only be set once since idempotent requests should not be retried
	unSolicited := errSet != nil

	// Try getting stored value for the idempotency key
	// This will make the client think that the request was processed successfully, even if it was not
	b := cs.Cache.Get(nil, cacheKey+"-value")
	if len(b) == 0 {
		return unSolicited, *new(T)
	}
	if err := json.Unmarshal(b, &value); err != nil {
		return unSolicited, *new(T)
	}
	return unSolicited, value
}
