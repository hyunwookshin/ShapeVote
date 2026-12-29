// Package basket adds up shopping baskets.
package basket

import (
	"errors"
	"fmt"
)

// Line is one product in a basket.
type Line struct {
	Name  string
	Price int
	Count int
}

var errEmpty = errors.New("empty basket")

// Total returns the full price.
func Total(lines []Line) (int, error) {
	if len(lines) == 0 {
		return 0, errEmpty
	}
	total := 0
	for _, line := range lines {
		if line.Count < 0 {
			return 0, fmt.Errorf("bad count for %s", line.Name)
		}
		total += line.Price * line.Count
	}
	return total, nil
}

// Discounted returns the price after a percentage is taken off each line.
func Discounted(percent int, lines []Line) (int, error) {
	if len(lines) == 0 {
		return 0, errEmpty
	}
	sum := 0
	for _, item := range lines {
		if item.Count < 0 {
			return 0, fmt.Errorf("bad count for %s", item.Name)
		}
		sum += item.Price * item.Count * (100 - percent) / 100
	}
	return sum, nil
}

// Over returns the price of the lines that cost more than a limit.
func Over(limit int, currency string, basket []Line) (string, error) {
	if len(basket) == 0 {
		return "", errEmpty
	}
	cost := 0
	for _, entry := range basket {
		if entry.Count < 0 {
			return "", fmt.Errorf("bad count for %s", entry.Name)
		}
		if entry.Price > limit {
			cost += entry.Price * entry.Count
		}
	}
	return fmt.Sprint(cost, currency), nil
}
