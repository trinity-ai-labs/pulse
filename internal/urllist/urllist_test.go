package urllist

import (
	"reflect"
	"strings"
	"testing"
)

// Guards the parsing contract the CLI's output order and error reasons depend on.
func TestParse(t *testing.T) {
	in := "# comment\n\n  http://a.test/x  \nnot a url\n\nftp://x/y\nhttps://b.test\n"
	got, err := Parse(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{
		{Raw: "http://a.test/x"},
		{Raw: "not a url", Invalid: true, Reason: "invalid url"},
		{Raw: "ftp://x/y", Invalid: true, Reason: "unsupported scheme"},
		{Raw: "https://b.test"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}
