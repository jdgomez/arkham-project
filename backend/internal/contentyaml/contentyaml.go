// Package contentyaml reads the game content from the YAML files of the
// content directory (D13), one file per content type.
package contentyaml

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"

	"gopkg.in/yaml.v3"

	"github.com/jdgomez/arkham-project/backend/internal/content"
)

// Load reads and validates all the content files in the file system. Unknown
// fields, empty files and files with more than one YAML document are errors.
func Load(files fs.FS) (content.Content, error) {
	placed, err := decodeFile[location](files, "locations.yaml")
	if err != nil {
		return content.Content{}, err
	}
	locations := make([]content.Area, len(placed))
	districtOf := map[string]string{}
	for i, entry := range placed {
		locations[i] = entry.Area
		if entry.District != "" {
			districtOf[entry.ID] = entry.District
		}
	}
	streets, err := decodeFile[content.Area](files, "streets.yaml")
	if err != nil {
		return content.Content{}, err
	}
	investigators, err := decodeFile[content.Investigator](files, "investigators.yaml")
	if err != nil {
		return content.Content{}, err
	}
	if err := requireKeys(files, "investigators.yaml", requiredSheetKeys); err != nil {
		return content.Content{}, err
	}
	ancientOnes, err := decodeFile[content.AncientOne](files, "ancient-ones.yaml")
	if err != nil {
		return content.Content{}, err
	}
	encounters, err := decodeFile[content.EncounterCard](files, "encounters.yaml")
	if err != nil {
		return content.Content{}, err
	}
	loaded, err := content.New(locations, streets, investigators, ancientOnes)
	if err != nil {
		return content.Content{}, err
	}
	return loaded.WithEncounters(districtOf, encounters)
}

// location is a board location as written in locations.yaml: an area with the
// district whose encounter deck it draws from.
type location struct {
	content.Area `yaml:",inline"`
	District     string `yaml:"district"`
}

// decodeFile reads the one YAML document of the file: a non-empty list.
func decodeFile[T any](files fs.FS, name string) ([]T, error) {
	data, err := fs.ReadFile(files, name)
	if err != nil {
		return nil, fmt.Errorf("reading content: %w", err)
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	var entries []T
	if err := decoder.Decode(&entries); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("%s: no entries", name)
	}
	switch err := decoder.Decode(new(any)); {
	case err == nil:
		return nil, fmt.Errorf("%s: more than one document", name)
	case !errors.Is(err, io.EOF):
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return entries, nil
}

// requiredSheetKeys are the keys every investigator sheet must write down. Zero
// is a legitimate value for them (Michael has no clues), so a missing key
// cannot be told from a zero once decoded and is checked in the YAML itself.
var requiredSheetKeys = []string{"sanity", "stamina", "focus", "money", "clues"}

// requireKeys fails when an entry of the file lacks one of the keys or gives it
// a null value (`~` or an empty value), naming the entry and the key.
func requireKeys(files fs.FS, name string, keys []string) error {
	data, err := fs.ReadFile(files, name)
	if err != nil {
		return fmt.Errorf("reading content: %w", err)
	}
	var entries []map[string]any
	if err := yaml.Unmarshal(data, &entries); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	for i, entry := range entries {
		for _, key := range keys {
			value, ok := entry[key]
			if !ok {
				return fmt.Errorf("%s: entry %d (%v) has no %s", name, i+1, entry["id"], key)
			}
			if value == nil {
				return fmt.Errorf("%s: entry %d (%v) has a null %s", name, i+1, entry["id"], key)
			}
		}
	}
	return nil
}
