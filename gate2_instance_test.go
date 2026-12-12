package engine

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/contestdatabase/spec"
)

func specContests(t *testing.T) map[string]Contest {
	t.Helper()
	paths, _ := fs.Glob(spec.FS, "contests/*.acd.yaml")
	out := map[string]Contest{}
	for _, p := range paths {
		c := decodeSpec(t, p)
		out[c.Identity.Slug] = c
	}
	return out
}

func instanceOf(c Contest, start, end string) Instance {
	return Instance{ACD: "0.1", Contest: "acd:" + c.Identity.UUID + "@1", Year: 2027, StartUTC: start, EndUTC: end}
}

// The 2026 instances in spec, and the 2027 dates WA7BNM's contest calendar
// lists, all fit their windows.
func TestGate2InstanceAccepts(t *testing.T) {
	contests := specContests(t)
	paths, _ := fs.Glob(spec.FS, "instances/*.acd.yaml")
	if len(paths) != 6 {
		t.Fatalf("%d instances in spec, want 6", len(paths))
	}
	for _, p := range paths {
		var in Instance
		if err := Decode(readSpec(t, p), &in); err != nil {
			t.Fatal(err)
		}
		slug := strings.TrimSuffix(strings.TrimPrefix(p, "instances/"), "-2026.acd.yaml")
		for _, prob := range Gate2Instance(contests[slug], in) {
			t.Errorf("%s: %v", p, prob)
		}
	}
	for slug, se := range map[string][2]string{
		"arrl-dx-ssb":    {"2027-03-06T00:00Z", "2027-03-07T23:59:59Z"},
		"arrl-ss-ssb":    {"2027-11-20T21:00Z", "2027-11-22T02:59:59Z"},
		"cq-wpx-ssb":     {"2027-03-27T00:00Z", "2027-03-28T23:59:59Z"},
		"cq-ww-ssb":      {"2027-10-30T00:00Z", "2027-10-31T23:59:59Z"},
		"helvetia":       {"2027-04-24T13:00Z", "2027-04-25T12:59:59Z"},
		"iaru-r1-145mhz": {"2027-09-04T14:00Z", "2027-09-05T13:59:59Z"},
	} {
		for _, prob := range Gate2Instance(contests[slug], instanceOf(contests[slug], se[0], se[1])) {
			t.Errorf("%s 2027: %v", slug, prob)
		}
	}
}

func TestGate2InstanceRejects(t *testing.T) {
	contests := specContests(t)
	h := contests["helvetia"]
	other := instanceOf(contests["cq-ww-ssb"], "2027-04-24T13:00Z", "2027-04-25T12:59:59Z")
	cases := []struct {
		name string
		in   Instance
		path string
		msg  string
	}{
		{"another contest", other, "/contest", "names acd:9f2b6d41"},
		{"a friday", instanceOf(h, "2027-04-23T13:00Z", "2027-04-24T12:59:59Z"), "/start_utc", "Friday 13:00:00 is not saturday 13:00"},
		{"an hour late", instanceOf(h, "2027-04-24T14:00Z", "2027-04-25T13:59:59Z"), "/start_utc", "is not saturday 13:00"},
		{"end as the next minute", instanceOf(h, "2027-04-24T13:00Z", "2027-04-25T13:00Z"), "/end_utc", "is not sunday 12:59:59"},
		{"end without seconds", instanceOf(h, "2027-04-24T13:00Z", "2027-04-25T12:59Z"), "/end_utc", "is not sunday 12:59:59"},
		{"a week too long", instanceOf(h, "2027-04-24T13:00Z", "2027-05-02T12:59:59Z"), "/end_utc", "start plus PT24H"},
		{"no timestamp", instanceOf(h, "next saturday", "2027-04-25T12:59:59Z"), "/start_utc", "not a UTC timestamp"},
	}
	for _, c := range cases {
		found := false
		ps := Gate2Instance(h, c.in)
		for _, p := range ps {
			found = found || p.Path == c.path && strings.Contains(p.Message, c.msg)
		}
		if !found {
			t.Errorf("%s: no problem at %s with %q; got %v", c.name, c.path, c.msg, ps)
		}
	}
}

func TestFixedDuration(t *testing.T) {
	for s, want := range map[string]string{"PT24H": "24h0m0s", "PT30H": "30h0m0s", "P2D": "48h0m0s", "P1DT6H30M": "30h30m0s"} {
		if d, err := fixedDuration(s); err != nil || d.String() != want {
			t.Errorf("%s: %v, %v", s, d, err)
		}
	}
	if _, err := fixedDuration("P1M"); err == nil {
		t.Error("a month has a fixed length")
	}
}
