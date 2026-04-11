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
			New: func() interface{} {
				return make([]byte, 32*1024)
			},
		},
	}
}

func (b *realBufferPool) Get() []byte {
	return b.pool.Get().([]byte)
}

func (b *realBufferPool) Put(x []byte) {
	b.pool.Put(x)
}
