package beacon

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

// Open before inspecting metadata so a replaced name cannot redirect the
// subsequent read. Never wait for a pipe writer. Config may be mounted by
// the operator via a symlink, but credentials must be direct regular files.
func readLocal(path string, limit int64, credential bool) ([]byte, error) {
	how := unix.OpenHow{Flags: unix.O_RDONLY | unix.O_NONBLOCK | unix.O_NOCTTY | unix.O_CLOEXEC}
	if credential {
		how.Resolve = unix.RESOLVE_NO_SYMLINKS
	}
	fd, err := unix.Openat2(unix.AT_FDCWD, path, &how)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Size > limit ||
		(credential && (st.Nlink != 1 || st.Mode&0002 != 0)) {
		return nil, errors.New("invalid local file type, permissions or size")
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, errors.New("cannot read bounded local file")
	}
	return b, nil
}

// The Go struct decoder accepts repeated keys and case variations. An
// operator must not end up approving a different action or destination from
// the one they read. Only check shapes already accepted by the typed decoder.
func uniqueFields(data []byte, config bool) bool {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var value func(bool) bool
	value = func(nullable bool) bool {
		tok, err := d.Token()
		if err != nil {
			return false
		}
		open, isContainer := tok.(json.Delim)
		if !isContainer {
			return tok != nil || !config || nullable
		}
		seen := map[string]bool{}
		for d.More() {
			// A JSON null silently leaves a Go scalar at its default, e.g.
			// disabling RequireMount. Keep nil slices and rule pointers
			// produced by the existing configuration encoder compatible.
			allowNull := false
			if open == '{' {
				raw, err := d.Token()
				key, ok := raw.(string)
				if err != nil || !ok || !asciiField(key) {
					return false
				}
				key = strings.ToLower(key)
				if seen[key] {
					return false
				}
				seen[key] = true
				allowNull = key == "volumes" || key == "providers" || key == "rules"
			}
			if !value(allowNull) {
				return false
			}
		}
		_, err = d.Token()
		return err == nil
	}
	return value(false)
}

func asciiField(key string) bool {
	for i := 0; i < len(key); i++ {
		if key[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
