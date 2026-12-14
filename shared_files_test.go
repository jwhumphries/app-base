package appbase

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var flavors = []string{"spa", "templ"}

func sharedFiles(t *testing.T) []string {
	t.Helper()
	f, err := os.Open("shared-files.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var paths []string
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if seen[line] {
			t.Errorf("shared-files.txt lists %s twice", line)
		}
		seen[line] = true
		paths = append(paths, line)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("shared-files.txt lists no files")
	}
	return paths
}

func TestSharedFilesAreIdentical(t *testing.T) {
	for _, path := range sharedFiles(t) {
		var first []byte
		for i, flavor := range flavors {
			b, err := os.ReadFile(filepath.Join(flavor, path))
			if err != nil {
				t.Errorf("%s: %v", path, err)
				break
			}
			if i == 0 {
				first = b
				continue
			}
			if !bytes.Equal(first, b) {
				t.Errorf("%s differs between %s/ and %s/; change both copies", path, flavors[0], flavor)
			}
		}
	}
}
