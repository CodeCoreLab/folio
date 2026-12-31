package format

import (
	"errors"
	"strings"
	"testing"
)

func TestFormatGo(t *testing.T) {
	got, err := Format("main.go", "package main\nfunc main(){println(\"x\")}\n")
	if err != nil {
		t.Fatal(err)
	}
	want := "package main\n\nfunc main() { println(\"x\") }\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFormatInvalidGoFails(t *testing.T) {
	if _, err := Format("broken.go", "package main\nfunc {"); err == nil {
		t.Error("expected an error for invalid Go")
	}
}

func TestFormatJSON(t *testing.T) {
	got, err := Format("data.json", `{"a":1,"b":[1,2]}`)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"a\": 1,\n  \"b\": [\n    1,\n    2\n  ]\n}\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFormatUnsupportedIsRecognisable(t *testing.T) {
	_, err := Format("notes.docx", "x")
	if !errors.Is(err, ErrUnsupported) {
		t.Errorf("err = %v, want ErrUnsupported", err)
	}
}

func TestFormatGoKeepsImportsGrouped(t *testing.T) {
	src := "package main\nimport (\n\"os\"\n\"fmt\"\n)\nvar _ = fmt.Sprint(os.Args)\n"
	got, err := Format("x.go", src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "\"fmt\"\n\t\"os\"") {
		t.Errorf("imports not sorted:\n%s", got)
	}
}
