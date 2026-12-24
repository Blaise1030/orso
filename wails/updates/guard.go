package updates

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	stallLimit = time.Minute
	// maxDownload keeps a broken server from filling the disk. Orso is about 40 MB, unpacked.
	maxDownload = 500 << 20
)

// guard drops a request after stallLimit without a byte, and a body over maxDownload. There is no total
// time limit: on a slow connection a download can take longer than any fixed one.
type guard struct{ next http.RoundTripper }

func (g guard) RoundTrip(r *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithCancelCause(r.Context())
	stalled := time.AfterFunc(stallLimit, func() { cancel(fmt.Errorf("nothing received for %v", stallLimit)) })
	stop := func() { stalled.Stop(); cancel(nil) }
	res, err := g.next.RoundTrip(r.WithContext(ctx))
	if err != nil {
		stop()
		return nil, err
	}
	if res.StatusCode == http.StatusNotFound {
		_ = res.Body.Close()
		stop()
		// The updater package takes a 404 for "up to date". Orso always has a release, so it's a failure.
		return nil, errors.New("404 not found")
	}
	stalled.Reset(stallLimit)
	res.Body = &guardedBody{ReadCloser: res.Body, stalled: stalled, stop: stop, left: maxDownload}
	return res, nil
}

type guardedBody struct {
	io.ReadCloser
	stalled *time.Timer
	stop    func()
	left    int64
}

func (b *guardedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		b.stalled.Reset(stallLimit)
	}
	if b.left -= int64(n); b.left < 0 {
		return 0, fmt.Errorf("the download is over %d MB", maxDownload>>20)
	}
	return n, err
}

func (b *guardedBody) Close() error {
	b.stop()
	return b.ReadCloser.Close()
}
