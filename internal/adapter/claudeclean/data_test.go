package claudeclean

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/humaux/route-kit/data"
)

func TestBundledDataMatchesCheckout(t *testing.T) {
	want, err := LoadData(os.DirFS("../../../data"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := LoadData(data.ClaudeClean)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("bundled paths, protected entries or browser domains differ from the checkout")
	}
}

func TestLoadDataRejectsEmptyDomains(t *testing.T) {
	source := fstest.MapFS{DomainsFile: {Data: []byte("[]")}}
	for _, name := range []string{PathsFile, ProtectedFile} {
		raw, err := data.ClaudeClean.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		source[name] = &fstest.MapFile{Data: raw}
	}
	if _, err := LoadData(source); err == nil || !strings.Contains(err.Error(), DomainsFile+" has no entries") {
		t.Fatalf("got %v, want an empty browser domain list error", err)
	}
}
