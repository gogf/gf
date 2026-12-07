// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gcron

import (
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestSlash(t *testing.T) {
	runs := []struct {
		spec     string
		expected map[int]struct{}
	}{
		{"0 0 0 * Feb Mon/2", map[int]struct{}{1: {}, 3: {}, 5: {}}},
		{"0 0 0 * Feb *", map[int]struct{}{1: {}, 2: {}, 3: {}, 4: {}, 5: {}, 6: {}, 0: {}}},
	}
	gtest.C(t, func(t *gtest.T) {
		for _, c := range runs {
			s, err := newSchedule(c.spec)
			if err != nil {
				t.Fatal(err)

			}
			t.AssertEQ(s.weekMap, c.expected)
		}
	})
}

// TestSlash_InvalidInterval checks that an interval below 1 is rejected,
// as it can never step through the range.
func TestSlash_InvalidInterval(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, spec := range []string{
			"*/0 * * * * *",
			"* 1-30/0 * * * *",
			"* * */-1 * * *",
		} {
			s, err := newSchedule(spec)
			t.AssertNE(err, nil)
			t.AssertNil(s)
		}
	})
}

// TestPattern_ValueOutOfRange checks that a value out of the field range is rejected,
// as it can never meet any time.
func TestPattern_ValueOutOfRange(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, spec := range []string{
			"60 * * * * *",
			"* 60 * * * *",
			"* * 24 * * *",
			"* * * 0 * *",
			"* * * 32 * *",
			"* * * * 0 *",
			"* * * * 13 *",
			"* * * * * 7",
			"0-60 * * * * *",
			"70/5 * * * * *",
			"0,61 * * * * *",
			"# 60 * * * *",
			"10-5 * * * * *",
			"* * * * * Mon-Sun",
		} {
			s, err := newSchedule(spec)
			t.AssertNE(err, nil)
			t.AssertNil(s)
		}
	})
	// The bounds of every field are still accepted.
	gtest.C(t, func(t *gtest.T) {
		for _, spec := range []string{
			"0 0 0 1 1 0",
			"59 59 23 31 12 6",
			"0-59 0-59 0-23 1-31 1-12 0-6",
			"59/5 * * * Dec Sat",
		} {
			s, err := newSchedule(spec)
			t.AssertNil(err)
			t.AssertNE(s, nil)
		}
	})
}

func TestNext(t *testing.T) {
	runs := []struct {
		time, spec string
		expected   string
	}{
		// Simple cases
		{"Mon Jul 9 14:45 2012", "0 0/15 * * * *", "Mon Jul 9 15:00 2012"},
		{"Mon Jul 9 14:59 2012", "0 0/15 * * * *", "Mon Jul 9 15:00 2012"},
		{"Mon Jul 9 14:59:59 2012", "0 0/15 * * * *", "Mon Jul 9 15:00 2012"},

		// Wrap around hours
		{"Mon Jul 9 15:45 2012", "0 20-35/15 * * * *", "Mon Jul 9 16:20 2012"},

		// Wrap around days
		{"Mon Jul 9 23:46 2012", "0 */15 * * * *", "Tue Jul 10 00:00 2012"},
		{"Mon Jul 9 23:45 2012", "0 20-35/15 * * * *", "Tue Jul 10 00:20 2012"},
		{"Mon Jul 9 23:35:51 2012", "15/35 20-35/15 * * * *", "Tue Jul 10 00:20:15 2012"},
		{"Mon Jul 9 23:35:51 2012", "15/35 20-35/15 1/2 * * *", "Tue Jul 10 01:20:15 2012"},
		{"Mon Jul 9 23:35:51 2012", "15/35 20-35/15 10-12 * * *", "Tue Jul 10 10:20:15 2012"},

		{"Mon Jul 9 23:35:51 2012", "15/35 20-35/15 1/2 */2 * *", "Thu Jul 11 01:20:15 2012"},
		{"Mon Jul 9 23:35:51 2012", "15/35 20-35/15 * 9-20 * *", "Wed Jul 10 00:20:15 2012"},
		{"Mon Jul 9 23:35:51 2012", "15/35 20-35/15 * 9-20 Jul *", "Wed Jul 10 00:20:15 2012"},

		// Wrap around months
		{"Mon Jul 9 23:35 2012", "0 0 0 9 Apr-Oct ?", "Thu Aug 9 00:00 2012"},
		{"Mon Jul 9 23:35 2012", "0 0 0 */5 Apr,Aug,Oct Mon", "Mon Aug 6 00:00 2012"},
		{"Mon Jul 9 23:35 2012", "0 0 0 */5 Oct Mon", "Mon Oct 1 00:00 2012"},

		// Wrap around years
		{"Mon Jul 9 23:35 2012", "0 0 0 * Feb Mon", "Mon Feb 4 00:00 2013"},
		{"Mon Jul 9 23:35 2012", "0 0 0 * Feb Mon/2", "Fri Feb 1 00:00 2013"},

		// Wrap around minute, hour, day, month, and year
		{"Mon Dec 31 23:59:45 2012", "0 * * * * *", "Tue Jan 1 00:00:00 2013"},

		// Leap year
		{"Mon Jul 9 23:35 2012", "0 0 0 29 Feb ?", "Mon Feb 29 00:00 2016"},

		// Predefined pattern map.
		{"Mon Jul 9 23:35 2012", "@yearly", "Sun Jan 1 00:00:00 2013"},
		{"Mon Jul 9 23:35 2012", "@annually", "Sun Jan 1 00:00:00 2013"},
		{"Mon Jul 9 23:35 2012", "@monthly", "Mon Aug 1 00:00:00 2012"},
		{"Mon Jul 9 23:35 2012", "@weekly", "Sun Jul 15 00:00:00 2012"},
		{"Mon Jul 9 23:35 2012", "@daily", "Tue Jul 10 00:00:00 2012"},
		{"Mon Jul 9 23:35 2012", "@midnight", "Tue Jul 10 00:00:00 2012"},
		{"Mon Jul 9 23:35 2012", "@hourly", "Tue Jul 10 00:00:00 2012"},

		// Ignore seconds.
		{"Mon Jul 9 23:35 2012", "# * * * * *", "Mon Jul 9 23:36 2012"},
		{"Mon Jul 9 23:35 2012", "# */2 * * * *", "Mon Jul 9 23:36 2012"},
	}

	for _, c := range runs {
		s, err := newSchedule(c.spec)
		if err != nil {
			t.Error(err)
			continue
		}
		// fmt.Printf("%+v", sched)
		actual := s.Next(getTime(c.time))
		expected := getTime(c.expected)
		if !(actual.Unix() == expected.Unix()) {
			t.Errorf(
				"%s, \"%s\": (expected) %v != %v (actual)",
				c.time, c.spec, expected, actual,
			)
		}
	}
}

func getTime(value string) time.Time {
	if value == "" {
		return time.Time{}
	}

	var location = time.Local
	if strings.HasPrefix(value, "TZ=") {
		parts := strings.Fields(value)
		loc, err := time.LoadLocation(parts[0][len("TZ="):])
		if err != nil {
			panic("could not parse location:" + err.Error())
		}
		location = loc
		value = parts[1]
	}

	var layouts = []string{
		"Mon Jan 2 15:04 2006",
		"Mon Jan 2 15:04:05 2006",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, value, location); err == nil {
			return t
		}
	}
	if t, err := time.ParseInLocation("2006-01-02T15:04:05-0700", value, location); err == nil {
		return t
	}
	panic("could not parse time value " + value)
}
