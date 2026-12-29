package collections

import (
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Period is a year, a month or a day, by its layout.
type Period struct {
	Start  time.Time
	Layout string
}

func (p Period) String() string {
	return p.Start.Format(p.Layout)
}

// below returns the months of a year or the days of a month.
func below(p Period) []Period {
	var all []Period
	if p.Layout == "2006" {
		for m := range 12 {
			all = append(all, Period{
				p.Start.AddDate(0, m, 0), "January",
			})
		}
		return all
	}
	end := p.Start.AddDate(0, 1, 0)
	for d := p.Start; d.Before(end); d = d.AddDate(0, 0, 1) {
		all = append(all, Period{d, "Mon 2"})
	}
	return all
}

// Calendar has the days of a century. A month gets its days
// when it is opened.
func Calendar() element.Node {
	var years []Period
	for y := range 100 {
		years = append(years, Period{
			time.Date(2000+y, 1, 1, 0, 0, 0, 0, time.UTC), "2006",
		})
	}
	return component.Tree(component.TreeProps[Period]{
		Label: "Calendar", Items: years,
		Height: style.Full,
		ItemKey: func(p Period) string {
			return p.Start.Format(p.Layout + " 2006-01-02")
		},
		Children: below,
		Leaf:     func(p Period) bool { return p.Layout == "Mon 2" },
	})
}
