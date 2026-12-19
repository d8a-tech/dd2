package camera

import (
	"testing"

	"github.com/d8a-tech/dd2/v2/pkg/common"
)

// The earlier rule has no keyword and the later one does; the earlier rule
// must still win, with and without a scan.
func TestFileOrderWinsOverKeywordHit(t *testing.T) {
	patterns := []*brandPattern{
		{Brand: "First", Regex: `\w+`, Device: "camera"},
		{Brand: "Second", Regex: `zzcam`, Device: "camera"},
	}
	cfg := common.ApplyFactoryOptions(nil)
	f := &ParserFactory{patterns: patterns}
	f.index = common.NewRuleIndex(patterns, cfg)
	if err := f.compileAll(common.NewRegexCompiler(common.Auto)); err != nil {
		t.Fatal(err)
	}

	m := f.Parse("zzcam")
	if m == nil || m.Brand != "First" {
		t.Fatalf("no scan: got %+v, want brand First", m)
	}

	shared := &common.SharedMatcher{}
	f2 := &ParserFactory{patterns: patterns}
	cfg.Shared = shared
	f2.index = common.NewRuleIndex(patterns, cfg)
	if err := shared.Build(); err != nil {
		t.Fatal(err)
	}
	m = f2.NewParser("zzcam").ParseWithScan(shared.NewScan())
	if m == nil || m.Brand != "First" {
		t.Fatalf("scan: got %+v, want brand First", m)
	}
}
