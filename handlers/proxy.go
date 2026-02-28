package handlers

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

func NewProxy(target string) (gin.HandlerFunc, error) {
	url, err := url.Parse(target)
	if err != nil {
		return nil, err
	}

	proxy := httputil.NewSingleHostReverseProxy(url)

	proxy.Transport = &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 100,
		IdleConnTimeout:     90 * time.Second,
	}

	proxy.BufferPool = NewBufferPool()

	return func(c *gin.Context) {
		c.Request.Header.Set("X-Forwarded-Host", c.Request.Host)
		proxy.ServeHTTP(c.Writer, c.Request)
	}, nil
}

type realBufferPool struct {
	pool sync.Pool
}

func NewBufferPool() *realBufferPool {
	return &realBufferPool{
		pool: sync.Pool{
			// CRITICAL: This function runs when the pool is empty.
			// If you miss this, Get() returns nil and causes the panic.
			New: func() interface{} {
				return make([]byte, 32*1024) // Create a new 32KB buffer
			},
		},
	}
}

func (b *realBufferPool) Get() []byte {
	// b.pool.Get() calls the 'New' function above if the pool is empty.
	// Since 'New' guarantees a return value, this type assertion will now differ fail.
	return b.pool.Get().([]byte)
}

func (b *realBufferPool) Put(x []byte) {
	// Reset the buffer before putting it back (optional but good practice)
	// x = x[:0]
	b.pool.Put(x)
}
