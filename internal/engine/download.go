package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

var httpClient = &http.Client{Timeout: 0} // downloads are long; contexts bound them

// ProgressFunc receives bytes done / total for the file currently downloading.
type ProgressFunc func(done, total int64)

// download fetches url into dst with HTTP Range resume (dst+".part"), verifying size
// and sha256 when given. An existing dst that already matches is kept.
func download(ctx context.Context, url, dst string, size int64, sum string, progress ProgressFunc) error {
	if ok, _ := fileMatches(dst, size, sum, false); ok {
		if progress != nil && size > 0 {
			progress(size, size)
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	part := dst + ".part"
	var have int64
	if st, err := os.Stat(part); err == nil {
		have = st.Size()
	}
	if size > 0 && have > size {
		_ = os.Remove(part)
		have = 0
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "orbiq-mcp")
	if have > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(have, 10)+"-")
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	flags := os.O_CREATE | os.O_WRONLY
	switch resp.StatusCode {
	case http.StatusPartialContent:
		flags |= os.O_APPEND
	case http.StatusOK:
		flags |= os.O_TRUNC
		have = 0
	case http.StatusRequestedRangeNotSatisfiable:
		// .part is already complete
		resp.Body.Close()
		return finish(part, dst, size, sum)
	default:
		return fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	total := size
	if total <= 0 && resp.ContentLength > 0 {
		total = have + resp.ContentLength
	}
	f, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		return err
	}
	buf := make([]byte, 1<<20)
	done := have
	last := time.Time{}
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return werr
			}
			done += int64(n)
			if progress != nil && time.Since(last) > 200*time.Millisecond {
				progress(done, total)
				last = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if progress != nil {
		progress(done, total)
	}
	return finish(part, dst, size, sum)
}

func finish(part, dst string, size int64, sum string) error {
	if ok, err := fileMatches(part, size, sum, true); !ok {
		if err == nil {
			err = fmt.Errorf("%s: checksum mismatch", filepath.Base(dst))
		}
		_ = os.Remove(part)
		return err
	}
	_ = os.Remove(dst)
	return os.Rename(part, dst)
}

// fileMatches checks size (always) and sha256 (when deep, or when the file is small).
func fileMatches(path string, size int64, sum string, deep bool) (bool, error) {
	st, err := os.Stat(path)
	if err != nil {
		return false, nil
	}
	if size > 0 && st.Size() != size {
		return false, nil
	}
	if sum == "" || (!deep && st.Size() > 64<<20) {
		return size <= 0 || st.Size() == size, nil
	}
	got, err := sha256File(path)
	if err != nil {
		return false, err
	}
	return got == sum, nil
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.CopyBuffer(h, f, make([]byte, 4<<20)); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
