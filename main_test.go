package main

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestConvert(t *testing.T) {
	const bom = "\xef\xbb\xbf"
	type row = map[string]string
	for name, c := range map[string]struct {
		in   string
		want []row
	}{
		"rows in order":           {"a,b\n1,2\n3,4\n", []row{{"a": "1", "b": "2"}, {"a": "3", "b": "4"}}},
		"no final newline":        {"a\n1", []row{{"a": "1"}}},
		"CRLF":                    {"a,b\r\n1,2\r\n", []row{{"a": "1", "b": "2"}}},
		"quoted cells":            {"a,b\n\"x,\"\"y\"\"\",\"l1\nl2\"\n", []row{{"a": `x,"y"`, "b": "l1\nl2"}}},
		"empty cell":              {"a,b\n,2\n", []row{{"a": "", "b": "2"}}},
		"not ASCII":               {"名前\n<東京>\n", []row{{"名前": "<東京>"}}},
		"header only":             {"a,b\n", []row{}},
		"byte order mark":         {bom + "a,b\n1,2\n", []row{{"a": "1", "b": "2"}}},
		"mark, quoted header":     {bom + "\"a,x\",b\n1,2\n", []row{{"a,x": "1", "b": "2"}}},
		"mark inside a cell":      {"a\n" + bom + "1\n", []row{{"a": bom + "1"}}},
		"empty unnamed columns":   {"a,,\n1,,\n", []row{{"a": "1", "": ""}}},
		"one unnamed column":      {",a\nx,1\n", []row{{"": "x", "a": "1"}}},
		"names differing in case": {"a,A\n1,2\n", []row{{"a": "1", "A": "2"}}},
		"shorter than the mark":   {"a", []row{}},
	} {
		t.Run(name, func(t *testing.T) {
			var out strings.Builder
			if err := convert(strings.NewReader(c.in), &out); err != nil {
				t.Fatal(err)
			}
			var got []row
			if err := json.Unmarshal([]byte(out.String()), &got); err != nil {
				t.Fatalf("not a JSON array of objects: %v\n%s", err, out.String())
			}
			if !reflect.DeepEqual(got, c.want) { // null would decode to a nil slice
				t.Errorf("got %#v, want %#v", got, c.want)
			}
			if !strings.HasSuffix(out.String(), "]\n") {
				t.Errorf("output does not end with a newline: %q", out.String())
			}
		})
	}
}

func TestConvertRefuses(t *testing.T) {
	for name, in := range map[string]string{
		"empty": "", "mark only": "\xef\xbb\xbf", "short row": "a,b\n1\n", "long row": "a\n1,2\n", "open quote": "a\n\"1\n",
		"name used twice": "a,b,a\n1,2,3\n", "name used twice, no rows": "a,a\n",
		"value in first unnamed": ",\nx,\n", "value in second unnamed": ",\n,x\n",
	} {
		var out strings.Builder
		if err := convert(strings.NewReader(in), &out); err == nil || out.Len() != 0 {
			t.Errorf("%s: err %v, output %q; want an error and no output", name, err, out.String())
		}
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestConvertReportsAWriteFailure(t *testing.T) {
	if err := convert(strings.NewReader("a\n1\n"), failingWriter{}); err == nil {
		t.Error("a failed write was not reported")
	}
}
