package static

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// NotifyReload POSTs to the Vite dev server's reload endpoint.
func NotifyReload(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, http.NoBody)
	if err != nil {
		return err
	}
	resp, err := (&http.Client{Timeout: 2 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("vite reload: %s", resp.Status)
	}
	return nil
}
