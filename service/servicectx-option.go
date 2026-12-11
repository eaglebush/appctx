package servicectx

import (
	"io"
	"net/http"

	"github.com/eaglebush/cachekit"
	l "github.com/stdutil/log/v2"
)

type ServiceOption func(so *ServiceContext) error

// Cache sets the cache
func Cache(c cachekit.Cache) ServiceOption {
	return func(sc *ServiceContext) error {
		sc.Cache = c
		return nil
	}
}

// LogFunc sets the Log function
func LogFunc(f func(msgType l.LogType, message ...string)) ServiceOption {
	return func(sc *ServiceContext) error {
		sc.logFunc = f
		return nil
	}
}

// RespondFunc sets the Respond function
func RespondFunc(f func(data any, w http.ResponseWriter, r *http.Request) error) ServiceOption {
	return func(sc *ServiceContext) error {
		sc.respondFunc = f
		return nil
	}
}

// RespondBytesFunc sets the respondBytes function
func RespondBytesFunc(f func(data []byte, fileExt string, w http.ResponseWriter, r *http.Request) error) ServiceOption {
	return func(sc *ServiceContext) error {
		sc.respondBytesFunc = f
		return nil
	}
}

// RespondDirectFunc sets the responseDirect function
func RespondDirectFunc(f func(src io.ReadCloser, w http.ResponseWriter, r *http.Request, mime string, size int64, etag string) error) ServiceOption {
	return func(sc *ServiceContext) error {
		sc.respondDirectFunc = f
		return nil
	}
}

// TokenHandling sets the token handling
func TokenHandling(th TokenHandlingInfo) ServiceOption {
	return func(sc *ServiceContext) error {
		sc.tokenHandling = th
		return nil
	}
}

// IdempotencyLockMilliSecs sets the idempotency lock in milliseconds
func IdempotencyLockMilliSecs(milliSecs int) ServiceOption {
	return func(sc *ServiceContext) error {
		sc.idemLockMilliSecs = milliSecs
		return nil
	}
}
