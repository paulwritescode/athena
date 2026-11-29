package sample

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"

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

// saveLists saves the sample's lists through ListService.
func (s *seeder) saveLists(lists []ListEntry) error {
	for _, entry := range lists {
		if _, err := s.k.Lists.SaveList(s.ctx, &athenav1.SaveListRequest{Name: entry.Name, RecordTypeKey: entry.RecordType, ConditionTree: string(entry.Tree), Columns: entry.Columns}); err != nil {
			return fmt.Errorf("save list %q: %w", entry.Name, err)
		}
		s.lists++
	}
	return nil
}
