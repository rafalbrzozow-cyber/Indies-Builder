package main

// Copying a download onto the disk while the bar keeps moving.

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"time"
)

func saveFromResponse(ctx context.Context, resp *http.Response, tmp string, base, total int64, progress func(done, total int64)) (int64, error) {
	out, err := os.Create(tmp)
	if err != nil {
		return 0, errors.New("the packs folder cannot be written to")
	}
	written := int64(0)
	br := bufio.NewReaderSize(resp.Body, 64<<10)
	buf := make([]byte, 64<<10)
	last := time.Now()
	for {
		n, rerr := br.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				out.Close()
				os.Remove(tmp)
				return 0, errors.New("the file could not be saved — a disk may be full")
			}
			written += int64(n)
			if time.Since(last) > 250*time.Millisecond {
				last = time.Now()
				progress(base+written, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			out.Close()
			os.Remove(tmp)
			if ctx.Err() != nil {
				return 0, errors.New("Stopped before it finished.")
			}
			return 0, errors.New("the connection broke during the transfer")
		}
	}
	out.Close()
	return written, nil
}

/* ---------- short links ---------- */
