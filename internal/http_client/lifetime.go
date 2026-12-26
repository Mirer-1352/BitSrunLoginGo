package http_client

import (
	"context"
	"io"
	"net/http"
)

// 为一条线路独占的客户端绑定生命周期。网卡消失或 IP
// 改变时，连同深澜库内部发起的请求一起取消，不等旧地址超时。
type lineTransport struct {
	*http.Transport
	line context.Context
}

func (t *lineTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := t.line.Err(); err != nil {
		return nil, err
	}
	// 保留每个请求本身的超时，直到响应体关闭才释放取消回调。
	ctx, cancel := context.WithCancel(req.Context())
	stop := context.AfterFunc(t.line, cancel)
	release := func() {
		stop()
		cancel()
	}
	resp, err := t.Transport.RoundTrip(req.WithContext(ctx))
	if err != nil {
		release()
		return nil, err
	}
	resp.Body = &lineBody{resp.Body, release}
	return resp, nil
}

type lineBody struct {
	io.ReadCloser
	release func()
}

func (b *lineBody) Close() error {
	defer b.release()
	return b.ReadCloser.Close()
}
