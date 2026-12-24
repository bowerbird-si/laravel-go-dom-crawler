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
	"github.com/bowerbird-si/laravel-go-dom-crawler/cssselector"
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

func TestXMLRejectsDoctypeAndExternalEntities(t *testing.T) {
	_, err := domcrawler.NewFromXML(`<?xml version="1.0"?>
<!DOCTYPE foo [
  <!ENTITY xxe SYSTEM "file:///etc/passwd">
]>
<root>&xxe;</root>`)
	requireKind(t, err, domcrawler.KindXmlParse)
}

func TestXMLRejectsBillionLaughsDTD(t *testing.T) {
	_, err := domcrawler.NewFromXML(`<?xml version="1.0"?>
<!DOCTYPE lolz [
  <!ENTITY lol "lol">
  <!ENTITY lol2 "&lol;&lol;&lol;&lol;&lol;&lol;&lol;&lol;&lol;&lol;">
]>
<root>&lol2;</root>`)
	requireKind(t, err, domcrawler.KindXmlParse)
}

func TestHTMLEnforcesMaxDocumentBytes(t *testing.T) {
	limits := domcrawler.DefaultLimits()
	limits.MaxDocumentBytes = 64
	crawler, err := domcrawler.New(domcrawler.WithLimits(limits))
	if err != nil {
		t.Fatal(err)
	}
	err = crawler.AddHTMLContent("<html><body>"+strings.Repeat("a", 200)+"</body></html>", "UTF-8")
	requireLimit(t, err, "max_document_bytes", 64)
}

func TestHTMLEnforcesMaxNodes(t *testing.T) {
	limits := domcrawler.DefaultLimits()
	limits.MaxNodes = 20
	crawler, err := domcrawler.New(domcrawler.WithLimits(limits))
	if err != nil {
		t.Fatal(err)
	}
	err = crawler.AddHTMLContent("<html><body>"+strings.Repeat("<span>x</span>", 50)+"</body></html>", "UTF-8")
	requireLimit(t, err, "max_nodes", 20)
}

func TestHTMLEnforcesMaxNestingDepth(t *testing.T) {
	limits := domcrawler.DefaultLimits()
	limits.MaxNestingDepth = 16
	_, err := domcrawler.NewFromHTML("<html><body>"+strings.Repeat("<div>", 40)+"leaf"+strings.Repeat("</div>", 40)+"</body></html>", domcrawler.WithLimits(limits))
	requireLimit(t, err, "max_nesting_depth", 16)
}

// The HTML parser keeps at most 512 elements open: a document nested deeper is over the nesting
// limit, as one nested over `MaxNestingDepth` is, and the error is the port's.
func TestHTMLReportsTheParsersDepthBoundAsTheNestingLimit(t *testing.T) {
	deep := strings.Repeat("<div>", 600) + "leaf" + strings.Repeat("</div>", 600)
	_, err := domcrawler.NewFromHTML(deep)
	requireLimit(t, err, "max_nesting_depth", 256)
	limits := domcrawler.DefaultLimits()
	limits.MaxNestingDepth = 1000
	_, err = domcrawler.NewFromHTML(deep, domcrawler.WithLimits(limits))
	requireLimit(t, err, "max_nesting_depth", 512)
}

func TestXMLEnforcesMaxNestingDepth(t *testing.T) {
	limits := domcrawler.DefaultLimits()
	limits.MaxNestingDepth = 10
	_, err := domcrawler.NewFromXML(`<?xml version="1.0"?>`+strings.Repeat("<a>", 25)+"x"+strings.Repeat("</a>", 25), domcrawler.WithLimits(limits))
	requireLimit(t, err, "max_nesting_depth", 10)
}

func TestCSSSelectorEnforcesPartsAndNestingLimits(t *testing.T) {
	converter, err := cssselector.NewConverter(cssselector.WithHTML(true))
	if err != nil {
		t.Fatal(err)
	}
	// More than 512 parts is Symfony's `SyntaxErrorException`.
	for name, selector := range map[string]string{
		"many classes": "div" + strings.Repeat(".a", 520),
		"deep :is()":   strings.Repeat(":is(", 18) + "p" + strings.Repeat(")", 18),
		"deep :has()":  strings.Repeat(":has(", 18) + "p" + strings.Repeat(")", 18),
	} {
		if _, err := converter.ToXPath(selector); !errors.Is(err, cssselector.ErrSyntax) {
			t.Errorf("%s: err = %v, want ErrSyntax", name, err)
		}
	}
}

func TestXPathEnforcesStepBudget(t *testing.T) {
	limits := domcrawler.DefaultLimits()
	limits.MaxXPathSteps = 5
	crawler, err := domcrawler.NewFromHTML("<html><body><div><p>1</p><p>2</p><p>3</p><p>4</p><p>5</p></div></body></html>", domcrawler.WithLimits(limits))
	if err != nil {
		t.Fatal(err)
	}
	_, err = crawler.FilterXPath("//p")
	requireLimit(t, err, "max_xpath_steps", 5)
}

func TestXPathEnforcesBytesAndDepth(t *testing.T) {
	limits := domcrawler.DefaultLimits()
	limits.MaxXPathBytes = 64
	limits.MaxXPathDepth = 6
	crawler, err := domcrawler.NewFromHTML("<html><body><p>1</p><p>2</p><p>3</p><p>4</p><p>5</p></body></html>", domcrawler.WithLimits(limits))
	if err != nil {
		t.Fatal(err)
	}
	_, err = crawler.Evaluate(strings.Repeat(" ", 70) + "//p")
	requireLimit(t, err, "max_xpath_bytes", 64)
	_, err = crawler.Evaluate("(((((((((1)))))))))")
	requireLimit(t, err, "max_xpath_depth", 6)
}

func TestAddNodesDeduplicationAndCrossDocumentRejection(t *testing.T) {
	first, err := domcrawler.NewFromHTML("<html><body><p>A</p><p>B</p></body></html>")
	if err != nil {
		t.Fatal(err)
	}
	second, err := domcrawler.NewFromHTML("<html><body><p>C</p></body></html>")
	if err != nil {
		t.Fatal(err)
	}
	paragraphs, err := first.Filter("p")
	if err != nil {
		t.Fatal(err)
	}
	firstP, secondP := paragraphs.Node(0), paragraphs.Node(1)
	otherP, err := second.Filter("p")
	if err != nil {
		t.Fatal(err)
	}

	manual, err := domcrawler.New()
	if err != nil {
		t.Fatal(err)
	}
	if err := manual.AddNode(firstP); err != nil {
		t.Fatal(err)
	}
	// The same node twice is one node.
	if err := manual.AddNode(firstP); err != nil {
		t.Fatal(err)
	}
	if err := manual.AddNodes([]*domcrawler.Node{firstP, secondP}); err != nil {
		t.Fatal(err)
	}
	if manual.Count() != 2 {
		t.Fatalf("Count = %d, want 2", manual.Count())
	}
	// A node of another document is refused.
	if err := manual.AddNode(otherP.Node(0)); !errors.Is(err, domcrawler.ErrMultipleDocuments) {
		t.Fatalf("cross-document AddNode err = %v, want ErrMultipleDocuments", err)
	}
}

func TestCharsetMetaDetectionAndISO88591(t *testing.T) {
	// ISO-8859-1 encoded "café" (0xE9) with a meta charset declaration.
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
	button, err := c.SelectButton("Go")
	if err != nil {
		t.Fatal(err)
	}
	form, err := button.Form(nil)
	if err != nil {
		t.Fatal(err)
	}
	field, err := form.File("avatar")
	if err != nil {
		t.Fatal(err)
	}
	if err := field.Upload(srcPath); err != nil {
		t.Fatal(err)
	}

	upload, ok := field.FileValue()
	if !ok {
		t.Fatalf("value = %#v, want an uploaded file", field.Value())
	}
	if upload.Error != domcrawler.UploadErrOK {
		t.Fatalf("Error = %d, want UploadErrOK", upload.Error)
	}
	if upload.Name != "sample.txt" || upload.Size != 13 || !strings.HasSuffix(upload.TmpName, ".txt") {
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

	// A path that is not a readable file leaves `UPLOAD_ERR_NO_FILE`, as in PHP.
	if err := field.Upload(filepath.Join(dir, "missing.txt")); err != nil {
		t.Fatal(err)
	}
	upload, ok = field.FileValue()
	if !ok || upload.Error != domcrawler.UploadErrNoFile || upload.Name != "" || upload.Size != 0 {
		t.Fatalf("after a missing path: %#v, want UPLOAD_ERR_NO_FILE", field.Value())
	}
}

// requireKind fails unless err is one of the port's errors of the kind.
func requireKind(t *testing.T, err error, kind domcrawler.ErrorKind) {
	t.Helper()
	var portErr *domcrawler.Error
	if !errors.As(err, &portErr) || portErr.Kind != kind {
		t.Fatalf("err = %v, want an error of kind %d", err, kind)
	}
}

// requireLimit fails unless err is the limit error of the named limit.
func requireLimit(t *testing.T, err error, limit string, max int) {
	t.Helper()
	var portErr *domcrawler.Error
	if !errors.As(err, &portErr) || portErr.Kind != domcrawler.KindLimitExceeded || portErr.Limit != limit || portErr.Max != max {
		t.Fatalf("err = %v, want the limit %s (max %d)", err, limit, max)
	}
}
