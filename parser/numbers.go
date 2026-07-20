package parser

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

const numberPattern = `\d+(?:[.,]\d{3})*`

func parseDecimal(raw string) (float64, error) {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, ".", "")
	s = strings.ReplaceAll(s, ",", ".")
	return strconv.ParseFloat(s, 64)
}

func FormatDecimal(value float64) string {
	sign := ""
	if value < 0 {
		sign = "-"
		value = -value
	}
	rounded := int64(math.Round(value * 1000))
	whole := rounded / 1000
	frac := rounded % 1000
	return sign + groupThousands(whole) + "," + fmt.Sprintf("%03d", frac)
}

func groupThousands(value int64) string {
	s := strconv.FormatInt(value, 10)
	if len(s) <= 3 {
		return s
	}
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	return strings.Join(parts, ".")
}
