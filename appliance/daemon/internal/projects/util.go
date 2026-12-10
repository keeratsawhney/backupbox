package projects

import (
	"fmt"
	"strconv"
)

func fmtSscan(s string, n *int) (int, error) { return fmt.Sscanf(s, "%d", n) }
func itoa(n int) string                      { return strconv.Itoa(n) }
