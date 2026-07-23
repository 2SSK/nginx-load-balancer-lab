package handlers

import (
	"net/http"
	"strconv"
	"strings"
)

// parsePathInt trims prefix from path and parses the remainder as an int
// bounded to [min, max]. Used by endpoints where an out-of-range or
// unparseable value is a caller error worth a 400, not something to paper
// over — e.g. an explicit /delay/{n} or /status/{code}.
func parsePathInt(path, prefix string, min, max int) (int, bool) {
	raw := strings.TrimPrefix(path, prefix)
	n, err := strconv.Atoi(raw)
	if err != nil || n < min || n > max {
		return 0, false
	}
	return n, true
}

// queryIntWithDefault parses the named query parameter as an int bounded to
// [min, max], falling back to def on any parse error or out-of-range value.
// Unlike parsePathInt, an invalid value here isn't rejected: these are
// stress-test knobs (e.g. /cpu?seconds=, /memory?mb=) where a safe default
// is more useful than a 400.
func queryIntWithDefault(r *http.Request, key string, def, min, max int) int {
	n, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil || n < min || n > max {
		return def
	}
	return n
}
