package automation

import (
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"strings"
)

func loadJsonFile[T any](fileSys fs.FS, name string) (T, error) {
	var obj T
	data, err := fs.ReadFile(fileSys, name)
	if err != nil {
		return obj, err
	}
	err = json.Unmarshal(data, &obj)
	if err != nil {
		return obj, err
	}
	return obj, nil
}

func LoadConfig(dirname string, opts ...Option) (*Automation, error) {
	auto, err := NewAutomation(opts...)
	dfs := os.DirFS(dirname).(fs.ReadDirFS)
	entries, err := dfs.ReadDir("io")
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		vars, err := loadJsonFile[map[string]*Variable](dfs, path.Join("io", entry.Name()))
		if err != nil {
			return nil, err
		}
		for k, v := range vars {
			v.Name = k
			auto.AddVariable(v)
		}
	}
	entries, err = dfs.ReadDir("sequences")
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		seq, err := loadJsonFile[*Sequence](dfs, path.Join("sequences", entry.Name()))
		if err != nil {
			return nil, err
		}
		seq.Name = strings.TrimSuffix(entry.Name(), ".json")
		auto.AddSequence(seq)
	}
	return auto, nil
}
