package tvmaze

import (
	"context"
	"io"
	"net/http"
	"net/url"

	"github.com/go-api-libs/api"
)

// GetImage downloads the image at u, an [Image]'s Medium or Original, from static.tvmaze.com. The caller must close it.
func (c *Client) GetImage(ctx context.Context, u url.URL) (io.ReadCloser, error) {
	req := (&http.Request{
		Header:     http.Header{"User-Agent": []string{c.userAgent}},
		Host:       u.Host,
		Method:     http.MethodGet,
		Proto:      "HTTP/1.1",
		ProtoMajor: 1,
		ProtoMinor: 1,
		URL:        &u,
	}).WithContext(ctx)

	rsp, ia, err := c.do(req)
	if err != nil {
		return nil, err
	}

	if rsp.StatusCode != http.StatusOK {
		defer rsp.Body.Close()

		return nil, c.failed(ia, api.NewErrUnknownStatusCode(rsp))
	}

	return rsp.Body, nil
}
