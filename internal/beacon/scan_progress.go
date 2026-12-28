package beacon

import (
	"bufio"
	"context"
	"encoding/binary"
	"io"
	"time"
)

// Progress is advisory, never a result or a comparison baseline. Use a
// count instead of a percentage: the number of files isn't known in advance.
type progressKey struct{}

func withProgress(ctx context.Context, send func(int) bool) context.Context {
	next := time.Now()
	return context.WithValue(ctx, progressKey{}, func(n int) bool {
		now := time.Now()
		if now.Before(next) {
			return true
		}
		next = now.Add(time.Second)
		return send(n)
	})
}

func (s *scans) track(ctx context.Context, id string) context.Context {
	s.entries = 0
	return withProgress(ctx, func(n int) bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.current != id || ctx.Err() != nil {
			return false
		}
		s.entries = n
		return true
	})
}

func (s *scans) progressFor(id string) int {
	if id == "" {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == id {
		return s.entries
	}
	return 0
}

// The private stream carries at most one count per second for ten minutes,
// followed by the same validated JSON report. No filenames in progress frames.
func readScanStream(ctx context.Context, r io.Reader) (Scan, bool) {
	br := bufio.NewReader(r)
	previous := 0
	report, _ := ctx.Value(progressKey{}).(func(int) bool)
	for frames := 0; ; frames++ {
		b, err := br.Peek(1)
		if err != nil {
			return Scan{}, false
		}
		if b[0] != '+' {
			break
		}
		if frames >= 600 {
			return Scan{}, false
		}
		br.Discard(1)
		var count uint32
		if binary.Read(br, binary.BigEndian, &count) != nil || count <= uint32(previous) || count > 2_000_000 || count%256 != 0 {
			return Scan{}, false
		}
		previous = int(count)
		if report != nil && !report(previous) {
			return Scan{}, false
		}
	}
	data, err := io.ReadAll(io.LimitReader(br, replyLimit+1))
	if err != nil || ctx.Err() != nil {
		return Scan{}, false
	}
	result, ok := validFolderReply(data)
	if !ok || result.Entries < previous {
		return Scan{}, false
	}
	return result, true
}
