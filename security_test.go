package domcrawler_test

import (
	"errors"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	domcrawler "github.com/bowerbird-si/laravel-go-dom-crawler"
)

func TestCoreIsFrameworkFree(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range file.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(path, "go.laravel.com") {
				t.Errorf("%s imports framework package %q; core must stay framework-free", name, path)
			}
		}
	}
}

func TestXMLNoXXEOrDTDExpansion(t *testing.T) {
	xxe := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE foo [
  <!ENTITY xxe SYSTEM "file:///etc/passwd">
]>
<root><item>&xxe;</item></root>`

	c, err := domcrawler.NewFromXML(xxe)
	if err != nil {
		t.Fatalf("unexpected error on XXE payload: %v", err)
	}
	// Unknown custom entity causes strict XML parse to refuse/clear without loading any external file.
	if c.Count() > 0 {
		txt, _ := c.Text()
		if strings.Contains(txt, "root:") {
			t.Fatalf("XXE entity was expanded: %q", txt)
		}
	}

	// Billion laughs entity expansion bomb must never expand.
	laughs := `<?xml version="1.0"?>
<!DOCTYPE lolz [
  <!ENTITY lol "lol">
  <!ENTITY lol2 "&lol;&lol;&lol;&lol;&lol;&lol;&lol;&lol;&lol;&lol;">
  <!ENTITY lol3 "&lol2;&lol2;&lol2;&lol2;&lol2;&lol2;&lol2;&lol2;&lol2;&lol2;">
]>
<lolz>&lol3;</lolz>`

	c2, err := domcrawler.NewFromXML(laughs)
	if err != nil {
		t.Fatalf("unexpected error on billion laughs payload: %v", err)
	}
	if c2.Count() > 0 {
		txt, _ := c2.Text()
		if len(txt) > 32 {
			t.Fatalf("entity expansion occurred: len=%d", len(txt))
		}
	}

	// Valid XML with external DOCTYPE but no custom entities still parses safely without fetching DTD.
	withDoctype := `<?xml version="1.0"?>
<!DOCTYPE note SYSTEM "http://127.0.0.1:1/never-fetch.dtd">
<note><to>Alice</to></note>`
	c3, err := domcrawler.NewFromXML(withDoctype)
	if err != nil {
		t.Fatalf("NewFromXML with DOCTYPE: %v", err)
	}
	sub, err := c3.Filter("to")
	if err != nil {
		t.Fatal(err)
	}
	got, err := sub.Text()
	if err != nil || got != "Alice" {
		t.Fatalf("got (%q, %v), want (Alice, nil)", got, err)
	}
}

func TestDocumentSizeDepthAndNodeLimits(t *testing.T) {
	small := domcrawler.DefaultLimits()
	small.MaxDocumentBytes = 64
	if _, err := domcrawler.NewFromHTML(strings.Repeat("a", 100), domcrawler.WithLimits(small)); !errors.Is(err, domcrawler.ErrLimitExceeded) {
		t.Errorf("oversized HTML err = %v, want ErrLimitExceeded", err)
	}
	if _, err := domcrawler.NewFromXML("<r>"+strings.Repeat("a", 100)+"</r>", domcrawler.WithLimits(small)); !errors.Is(err, domcrawler.ErrLimitExceeded) {
		t.Errorf("oversized XML err = %v, want ErrLimitExceeded", err)
	}

	shallow := domcrawler.DefaultLimits()
	shallow.MaxNestingDepth = 10
	deepHTML := strings.Repeat("<div>", 20) + "x" + strings.Repeat("</div>", 20)
	if _, err := domcrawler.NewFromHTML(deepHTML, domcrawler.WithLimits(shallow)); !errors.Is(err, domcrawler.ErrLimitExceeded) {
		t.Errorf("deep HTML err = %v, want ErrLimitExceeded", err)
	}
	deepXML := strings.Repeat("<a>", 20) + "x" + strings.Repeat("</a>", 20)
	if _, err := domcrawler.NewFromXML(deepXML, domcrawler.WithLimits(shallow)); !errors.Is(err, domcrawler.ErrLimitExceeded) {
		t.Errorf("deep XML err = %v, want ErrLimitExceeded", err)
	}

	fewNodes := domcrawler.DefaultLimits()
	fewNodes.MaxNodes = 15
	manyHTML := "<html><body>" + strings.Repeat("<p>x</p>", 30) + "</body></html>"
	if _, err := domcrawler.NewFromHTML(manyHTML, domcrawler.WithLimits(fewNodes)); !errors.Is(err, domcrawler.ErrLimitExceeded) {
		t.Errorf("many HTML nodes err = %v, want ErrLimitExceeded", err)
	}
	manyXML := "<root>" + strings.Repeat("<item/>", 30) + "</root>"
	if _, err := domcrawler.NewFromXML(manyXML, domcrawler.WithLimits(fewNodes)); !errors.Is(err, domcrawler.ErrLimitExceeded) {
		t.Errorf("many XML nodes err = %v, want ErrLimitExceeded", err)
	}
}

func TestXPathLimits(t *testing.T) {
	tight := domcrawler.DefaultLimits()
	tight.MaxXPathBytes = 64
	tight.MaxXPathDepth = 6
	tight.MaxXPathSteps = 20

	c, err := domcrawler.NewFromHTML("<html><body><p>1</p><p>2</p><p>3</p><p>4</p><p>5</p></body></html>", domcrawler.WithLimits(tight))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Evaluate(strings.Repeat(" ", 70) + "//p"); !errors.Is(err, domcrawler.ErrLimitExceeded) {
		t.Errorf("oversized XPath err = %v, want ErrLimitExceeded", err)
	}
	if _, err := c.Evaluate("(((((((((1)))))))))"); !errors.Is(err, domcrawler.ErrLimitExceeded) {
		t.Errorf("deep XPath err = %v, want ErrLimitExceeded", err)
	}
	if _, err := c.Evaluate("//*//*//*"); !errors.Is(err, domcrawler.ErrLimitExceeded) {
		t.Errorf("step budget XPath err = %v, want ErrLimitExceeded", err)
	}
}

func TestAddNodesDeduplicationAndCrossDocumentRejection(t *testing.T) {
	c1, err := domcrawler.NewFromHTML("<html><body><p id='a'>One</p></body></html>")
	if err != nil {
		t.Fatal(err)
	}
	c2, err := domcrawler.NewFromHTML("<html><body><p id='b'>Two</p></body></html>")
	if err != nil {
		t.Fatal(err)
	}

	p1, err := c1.Filter("#a")
	if err != nil {
		t.Fatal(err)
	}
	p2, err := c2.Filter("#b")
	if err != nil {
		t.Fatal(err)
	}

	sub, err := domcrawler.New()
	if err != nil {
		t.Fatal(err)
	}
	if err := sub.AddNode(p1.Node(0)); err != nil {
		t.Fatal(err)
	}
	// Duplicate node is ignored.
	if err := sub.AddNode(p1.Node(0)); err != nil {
		t.Fatal(err)
	}
	if sub.Count() != 1 {
		t.Fatalf("Count after duplicate = %d, want 1", sub.Count())
	}
	// Node from a second document is rejected.
	if err := sub.AddNode(p2.Node(0)); !errors.Is(err, domcrawler.ErrMultipleDocuments) {
		t.Fatalf("cross-document AddNode err = %v, want ErrMultipleDocuments", err)
	}
}

func TestCharsetMetaDetectionAndISO88591(t *testing.T) {
	// ISO-8859-1 encoded "café" (0xE9) with meta charset declaration.
	raw := "<html><head><meta charset=\"ISO-8859-1\"></head><body><p>caf\xe9</p></body></html>"
	c, err := domcrawler.NewFromContent(raw, "text/html")
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.Filter("p")
	if err != nil {
		t.Fatal(err)
	}
	txt, err := p.Text()
	if err != nil {
		t.Fatal(err)
	}
	if txt != "café" {
		t.Errorf("decoded text = %q, want %q", txt, "café")
	}
}

func TestFileFormFieldUploadAndCleanup(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(srcPath, []byte("hello example"), 0o600); err != nil {
		t.Fatal(err)
	}

	c, err := domcrawler.NewFromHTML(
		`<html><body><form action="/upload" method="post"><input type="file" name="avatar"><button type="submit">Go</button></form></body></html>`,
		domcrawler.WithURI("https://example.com/form"),
	)
	if err != nil {
		t.Fatal(err)
	}
	btn, err := c.SelectButton("Go")
	if err != nil {
		t.Fatal(err)
	}
	form, err := btn.Form(nil)
	if err != nil {
		t.Fatal(err)
	}

	rawField, err := form.Get("avatar")
	if err != nil {
		t.Fatal(err)
	}
	ff := rawField.(*domcrawler.FileFormField)
	if err := ff.Upload(srcPath); err != nil {
		t.Fatal(err)
	}

	upload := ff.FileValue()
	if upload.Error != domcrawler.UploadErrOK {
		t.Fatalf("Error = %d, want UploadErrOK", upload.Error)
	}
	if upload.Name != "sample.txt" || upload.Size != 13 {
		t.Fatalf("unexpected upload metadata: %+v", upload)
	}
	info, err := os.Stat(upload.TmpName)
	if err != nil {
		t.Fatalf("temp file missing: %v", err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Errorf("temp file mode %o is too permissive", info.Mode().Perm())
	}

	if err := form.Cleanup(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(upload.TmpName); !os.IsNotExist(err) {
		t.Errorf("temp file still exists after Cleanup: %v", err)
	}
}
