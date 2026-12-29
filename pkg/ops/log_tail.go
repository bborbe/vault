// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"
	"io"
	"os"
	"strings"

	"github.com/bborbe/errors"

	"github.com/bborbe/vault/pkg/config"
)

const (
	// logTailMaxBytes is the maximum number of bytes the tail reads from a log
	// file, regardless of the file size.
	logTailMaxBytes = 262144
	// logTailChunkSize is the fixed read chunk size, one boundary byte included.
	logTailChunkSize = 65536
)

//counterfeiter:generate -o ../../mocks/log-tail-operation.go --fake-name LogTailOperation . LogTailOperation

// LogTailOperation returns the newest dated entries of a page's log file.
type LogTailOperation interface {
	Tail(
		ctx context.Context,
		vault *config.Vault,
		pageType PageType,
		pageName string,
		n int,
	) ([]string, error)
}

// LogFile is the read handle the tail uses. *os.File satisfies it.
type LogFile interface {
	io.ReaderAt
	Stat() (os.FileInfo, error)
	Close() error
}

// LogFileOpenFunc opens a log file read-only. Tests inject a counting
// wrapper to assert the tail reads only the end of the file.
type LogFileOpenFunc func(path string) (LogFile, error)

// NewLogTailOperation returns a tail operation reading log files with os.Open.
func NewLogTailOperation() LogTailOperation {
	return NewLogTailOperationWithOpen(func(path string) (LogFile, error) {
		return os.Open(path)
	})
}

// NewLogTailOperationWithOpen returns a tail operation opening log files with open.
func NewLogTailOperationWithOpen(open LogFileOpenFunc) LogTailOperation {
	return &logTailOperation{open: open}
}

type logTailOperation struct {
	open LogFileOpenFunc
}

// Tail returns the newest n dated entries of the page's log file, oldest to
// newest. It reads at most logTailMaxBytes from the end of the file. A missing
// log file returns an empty slice and no error.
func (o *logTailOperation) Tail(
	ctx context.Context,
	vault *config.Vault,
	pageType PageType,
	pageName string,
	n int,
) ([]string, error) {
	logPath, err := LogPath(ctx, vault.Path, pageType, pageName)
	if err != nil {
		return nil, err
	}
	f, err := o.open(logPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []string{}, nil
		}
		return nil, errors.Wrapf(ctx, err, "open log file %s", logPath)
	}
	defer func() { _ = f.Close() }()
	if n < 1 {
		return []string{}, nil
	}
	info, err := f.Stat()
	if err != nil {
		return nil, errors.Wrapf(ctx, err, "stat log file %s", logPath)
	}
	if info.Size() <= 0 {
		return []string{}, nil
	}
	return tailLogEntries(ctx, f, info.Size(), n)
}

// tailLogEntries grows a read window backwards from the end of the file until
// it holds n complete entries or the byte budget is spent, then returns the
// newest n entries in file order.
func tailLogEntries(
	ctx context.Context,
	f LogFile,
	size int64,
	n int,
) ([]string, error) {
	remainingBudget := int64(logTailMaxBytes)
	windowStart := size
	boundaryByte := byte('\n')
	window := make([]byte, 0, logTailMaxBytes)

	for {
		entries := parseTailWindow(window, windowStart, boundaryByte)
		if len(entries) >= n {
			return entries[len(entries)-n:], nil
		}
		if windowStart == 0 || remainingBudget <= 0 {
			return entries, nil
		}
		maxRead := int64(logTailChunkSize)
		if maxRead > remainingBudget {
			maxRead = remainingBudget
		}
		content, newStart, newBoundary, ok, err := readTailChunk(
			ctx, f, windowStart, maxRead,
		)
		if err != nil {
			return nil, err
		}
		if !ok {
			return entries, nil
		}
		window = prependBytes(content, window)
		windowStart = newStart
		if windowStart > 0 {
			boundaryByte = newBoundary
		}
		remainingBudget -= int64(len(content))
		if newStart > 0 {
			remainingBudget--
		}
	}
}

// readTailChunk reads the next chunk backwards from windowStart. When the read
// extends a non-zero window it reserves one leading boundary byte. It returns
// the new content, the new window start, the boundary byte and whether the read
// made progress.
func readTailChunk(
	ctx context.Context,
	f LogFile,
	windowStart int64,
	maxRead int64,
) ([]byte, int64, byte, bool, error) {
	if maxRead <= 0 {
		return nil, windowStart, 0, false, nil
	}
	var readStart, readLen, newStart int64
	needsBoundary := false
	if windowStart <= maxRead {
		newStart = 0
		readStart = 0
		readLen = windowStart
	} else {
		contentLen := maxRead - 1
		if contentLen <= 0 {
			return nil, windowStart, 0, false, nil
		}
		newStart = windowStart - contentLen
		readStart = newStart - 1
		readLen = maxRead
		needsBoundary = true
	}
	buf := make([]byte, readLen)
	readN, err := f.ReadAt(buf, readStart)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, windowStart, 0, false, errors.Wrapf(
			ctx, err, "read log tail at %d", readStart,
		)
	}
	if readN == 0 {
		return nil, windowStart, 0, false, nil
	}
	buf = buf[:readN]
	if needsBoundary {
		return buf[1:], newStart, buf[0], true, nil
	}
	return buf, newStart, 0, true, nil
}

// prependBytes returns content followed by window in a new slice.
func prependBytes(content, window []byte) []byte {
	merged := make([]byte, 0, len(content)+len(window))
	merged = append(merged, content...)
	merged = append(merged, window...)
	return merged
}

// parseTailWindow drops a partial leading entry when the window does not start
// at offset 0 and the byte before the window is not a newline, then parses the
// remaining dated entries.
func parseTailWindow(window []byte, windowStart int64, boundaryByte byte) []string {
	content := string(window)
	if windowStart > 0 && boundaryByte != '\n' {
		idx := strings.IndexByte(content, '\n')
		if idx < 0 {
			return []string{}
		}
		content = content[idx+1:]
	}
	// A trailing newline terminates the last line rather than forming an empty
	// line that ParseLogEntries would append to the last entry.
	content = strings.TrimSuffix(content, "\n")
	return ParseLogEntries(content)
}
