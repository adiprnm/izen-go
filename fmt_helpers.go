package izengo

import (
	"fmt"
	"strconv"
	"strings"
)

func fmtSprint(v any) string { return fmt.Sprint(v) }

func fmtSscan(s string, out *int64) (int, error) {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0, err
	}
	*out = n
	return 1, nil
}

func fmtSscanFloat(s string, out *float64) (int, error) {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0, err
	}
	*out = f
	return 1, nil
}
