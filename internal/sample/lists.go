package sample

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"regexp"

	athenav1 "athena-erp/gen/athena/v1"
)

// ListEntry is one saved list (F4) the sample ships. Audience, when set, is
// the exclusion a message send ANDs into the list (QueueMessages
// audience_tree); it is carried here, not stored on the list, because the
// kernel keeps audiences per send.
type ListEntry struct {
	Name       string          `json:"name"`
	RecordType string          `json:"recordType"`
	Columns    []string        `json:"columns"`
	ShowOnHome bool            `json:"showOnHome"`
	Tree       json.RawMessage `json:"tree"`
	Audience   *ListAudience   `json:"audience"`
}

// ListAudience is a send's audience rule: a plain-words label and the tree.
type ListAudience struct {
	Label string          `json:"label"`
	Tree  json.RawMessage `json:"tree"`
}

func loadLists(root fs.FS, dir, name string, types map[string]*athenav1.RecordType) ([]ListEntry, error) {
	raw, err := fs.ReadFile(root, path.Join(dir, "lists", "lists.json"))
	if err != nil {
		return nil, fmt.Errorf("read sample %q lists: %w", name, err)
	}
	var file struct {
		Lists []ListEntry `json:"lists"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("read sample %q lists: %w", name, err)
	}
	for _, entry := range file.Lists {
		if types[entry.RecordType] == nil {
			return nil, fmt.Errorf("sample %q list %q names Record Type %q, which the sample does not define", name, entry.Name, entry.RecordType)
		}
		if len(entry.Tree) == 0 {
			return nil, fmt.Errorf("sample %q list %q has no condition", name, entry.Name)
		}
	}
	return file.Lists, nil
}

// seedRefPattern matches a quoted "@type:ref" value inside a list's tree.
var seedRefPattern = regexp.MustCompile(`"@([a-z][a-z0-9_]*:[a-z0-9_.]+)"`)

// withSeedIDs swaps every "@type:ref" value in a tree for the id of the
// record the seed saved under that reference.
func (s *seeder) withSeedIDs(where string, tree json.RawMessage) (string, error) {
	var missing string
	out := seedRefPattern.ReplaceAllStringFunc(string(tree), func(quoted string) string {
		ref := seedRefPattern.FindStringSubmatch(quoted)[1]
		id, ok := s.ids[ref]
		if !ok {
			missing = ref
			return quoted
		}
		return `"` + id + `"`
	})
	if missing != "" {
		return "", fmt.Errorf("%s names %s, which the seed has not created", where, missing)
	}
	return out, nil
}

// saveLists saves the sample's lists through ListService.
func (s *seeder) saveLists(lists []ListEntry) error {
	for _, entry := range lists {
		tree, err := s.withSeedIDs("list "+entry.Name, entry.Tree)
		if err != nil {
			return err
		}
		if _, err := s.k.Lists.SaveList(s.ctx, &athenav1.SaveListRequest{Name: entry.Name, RecordTypeKey: entry.RecordType, ConditionTree: tree, Columns: entry.Columns, ShowOnHome: entry.ShowOnHome}); err != nil {
			return fmt.Errorf("save list %q: %w", entry.Name, err)
		}
		s.lists++
	}
	return nil
}
