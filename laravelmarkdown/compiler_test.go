package laravelmarkdown_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"testing"
	"testing/fstest"

	"github.com/bowerbird-si/laravel-go-markdown"
	"github.com/bowerbird-si/laravel-go-markdown/laravelmarkdown"
)

func TestCompilePlainMarkdownFixture(t *testing.T) {
	var cases struct {
		Cases []struct{ ID, Input string }
	}
	var fixtures struct {
		Cases []struct {
			ID  string
			Out []string
		}
	}
	for name, target := range map[string]any{"cases": &cases, "fixtures": &fixtures} {
		data, err := os.ReadFile("../testdata/conformance/" + name + "/views.json")
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, target); err != nil {
			t.Fatal(err)
		}
	}
	var input, want string
	for _, row := range cases.Cases {
		if row.ID == "plain-md" {
			input = row.Input
		}
	}
	for _, row := range fixtures.Cases {
		if row.ID == "plain-md" && len(row.Out) > 0 {
			want = row.Out[0]
		}
	}
	if input == "" || want == "" {
		t.Fatal("missing plain-md fixture")
	}
	compiler := laravelmarkdown.NewCommonMarkCompiler(nil, nil, "")
	got, err := compiler.CompileFS(fstest.MapFS{"plain.md": {Data: []byte(input)}}, "plain.md")
	if err != nil || got != want {
		t.Fatalf("plain-md: %q, %v, want %q", got, err, want)
	}
}

func TestCompileFSRejectsInvalidSources(t *testing.T) {
	cfg := markdown.DefaultConfig()
	cfg.MaxInputBytes = 4
	converter, err := markdown.NewConverter(markdown.NewEnvironment(cfg))
	if err != nil {
		t.Fatal(err)
	}
	compiler := laravelmarkdown.NewCommonMarkCompiler(converter, nil, "")
	files := fstest.MapFS{
		"ok.md":      {Data: []byte("text")},
		"long.md":    {Data: []byte("texts")},
		"bad.md":     {Data: []byte{0xff}},
		"link.md":    {Mode: fs.ModeSymlink, Data: []byte("ok.md")},
		"dir":        {Mode: fs.ModeSymlink, Data: []byte("real")},
		"real/ok.md": {Data: []byte("real")},
		"unsafe.php": {Data: []byte("text")},
		"folder.md":  {Mode: fs.ModeDir},
		"channel.md": {Mode: fs.ModeNamedPipe},
	}
	for name, want := range map[string]error{
		"long.md": markdown.ErrInputTooLarge, "bad.md": fs.ErrInvalid,
		"dir/ok.md": markdown.ErrViewNotFound, "link.md": markdown.ErrViewNotFound,
		"real/../ok.md": markdown.ErrViewNotFound, "unsafe.php": markdown.ErrViewNotFound,
		"folder.md": markdown.ErrViewNotFound, "channel.md": markdown.ErrViewNotFound,
	} {
		if _, err := compiler.CompileFS(files, name); !errors.Is(err, want) {
			t.Errorf("compile %q: %v, want %v", name, err, want)
		}
	}
	if html, err := compiler.CompileFS(files, "ok.md"); err != nil || html != "<p>text</p>\n" {
		t.Fatalf("compile at byte limit: %q, %v", html, err)
	}
}
