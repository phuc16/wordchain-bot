package dictionary

import (
	"bufio"
	"fmt"
	"math/rand"
	"os"
	"strings"

	"github.com/phuc16/wordchain-bot/internal/textnorm"
)

// Dictionary is a read-only, in-memory wordlist loaded once at startup.
// Lookups are diacritic-insensitive; entries preserve their original,
// display-form spelling for seeding/display purposes.
type Dictionary struct {
	entries          []string
	lookup           map[string]struct{}
	bySyllablePrefix map[string][]string // first syllable -> comparable keys (Vietnamese-style multi-syllable entries)
	byFirstLetter    map[rune][]string   // first rune -> comparable keys (English-style single-token entries)
}

// Load reads path (one word/phrase per line, blank lines ignored) and
// returns a Dictionary. Returns an error if the file can't be read or
// contains no usable entries.
func Load(path string) (*Dictionary, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open wordlist %s: %w", path, err)
	}
	defer f.Close()

	d := &Dictionary{
		lookup:           make(map[string]struct{}),
		bySyllablePrefix: make(map[string][]string),
		byFirstLetter:    make(map[rune][]string),
	}

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		key := textnorm.ComparableKey(line)
		d.entries = append(d.entries, line)
		d.lookup[key] = struct{}{}

		if syllables := textnorm.Syllables(key); len(syllables) > 0 {
			first := syllables[0]
			d.bySyllablePrefix[first] = append(d.bySyllablePrefix[first], key)
		}
		if r, ok := textnorm.FirstRune(key); ok {
			d.byFirstLetter[r] = append(d.byFirstLetter[r], key)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read wordlist %s: %w", path, err)
	}
	if len(d.entries) == 0 {
		return nil, fmt.Errorf("wordlist %s is empty", path)
	}

	return d, nil
}

// Contains reports whether word (in any casing/diacritic form) exists in
// the dictionary.
func (d *Dictionary) Contains(word string) bool {
	_, ok := d.lookup[textnorm.ComparableKey(word)]
	return ok
}

// Random returns a random display-form entry from the dictionary.
func (d *Dictionary) Random(rng *rand.Rand) string {
	return d.entries[rng.Intn(len(d.entries))]
}

// Size returns the number of entries loaded.
func (d *Dictionary) Size() int {
	return len(d.entries)
}

// HasContinuationBySyllable reports whether at least one dictionary entry
// starts with syllable (in any casing/diacritic form — Vietnamese-style
// first-syllable match) and is not present in exclude (comparable-key
// form, e.g. a game's already-used set). exclude may be nil.
func (d *Dictionary) HasContinuationBySyllable(syllable string, exclude map[string]struct{}) bool {
	for _, key := range d.bySyllablePrefix[textnorm.ComparableKey(syllable)] {
		if _, used := exclude[key]; !used {
			return true
		}
	}
	return false
}

// HasContinuationByLetter reports whether at least one dictionary entry
// starts with r (English-style first-letter match) and is not present in
// exclude (comparable-key form, e.g. a game's already-used set). exclude
// may be nil.
func (d *Dictionary) HasContinuationByLetter(r rune, exclude map[string]struct{}) bool {
	for _, key := range d.byFirstLetter[r] {
		if _, used := exclude[key]; !used {
			return true
		}
	}
	return false
}
