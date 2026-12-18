package iterate

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"
)

const migrationRoot = "migrations"

var sqlName = regexp.MustCompile(`^([0-9]{6})_([a-z][a-z0-9_]*)\.up\.sql$`)

type Migration struct {
	Source  string `json:"source"`
	Version int    `json:"version"`
	Name    string `json:"name"`
	Pending bool   `json:"pending"`
}

// Each source has its own ordered stream. No database credentials or
// assumption about the default connection belong in the scaffold.
func Migrations() ([]Migration, error) {
	if _, err := modulePath(); err != nil {
		return nil, err
	}
	results := []Migration{}
	info, err := os.Lstat(migrationRoot)
	if errors.Is(err, fs.ErrNotExist) {
		return results, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s 必须为目录", migrationRoot)
	}
	dirs, err := os.ReadDir(migrationRoot)
	if err != nil {
		return nil, err
	}
	for _, dir := range dirs {
		if !dir.IsDir() || !nameRE.MatchString(dir.Name()) {
			continue
		}
		prefix := migrationRoot + "/" + dir.Name() + "/"
		entries, err := os.ReadDir(prefix)
		if err != nil {
			return nil, err
		}
		names := map[string]bool{}
		ids := map[int]bool{}
		for _, entry := range entries {
			file := entry.Name()
			if !strings.HasSuffix(file, ".sql") {
				continue
			}
			up := strings.TrimSuffix(file, ".down.sql")
			if up != file {
				if _, e := read(prefix + up + ".up.sql"); e != nil {
					return nil, e
				}
				continue
			}
			m := sqlName.FindStringSubmatch(file)
			if m == nil || !nameRE.MatchString(m[2]) {
				return nil, fmt.Errorf("迁移文件命名不正确 %s%s", prefix, file)
			}
			id, _ := strconv.Atoi(m[1])
			if id == 0 || names[m[2]] || ids[id] {
				return nil, fmt.Errorf("%s%s 迁移版本或名称重复，或版本为零", prefix, file)
			}
			ids[id], names[m[2]] = true, true
			item := Migration{Source: dir.Name(), Version: id, Name: m[2]}
			for _, suffix := range []string{".up.sql", ".down.sql"} {
				b, e := read(prefix + strings.TrimSuffix(file, ".up.sql") + suffix)
				if e != nil {
					return nil, e
				}
				item.Pending = item.Pending || !hasStatement(b)
			}
			results = append(results, item)
		}
	}
	return results, nil
}

// Reject empty skeletons, not a SQL parser. Execution belongs to the project's migration runner.
func hasStatement(b []byte) bool {
	for _, line := range bytes.Split(b, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) > 0 && !bytes.HasPrefix(line, []byte("--")) {
			return true
		}
	}
	return false
}

func MakeMigration(source, name string) (Plan, error) {
	if !nameRE.MatchString(source) || !nameRE.MatchString(name) {
		return nil, fmt.Errorf("请指定小写蛇形命名的 --source 和迁移名")
	}
	all, err := Migrations()
	if err != nil {
		return nil, err
	}
	next := 1
	for _, m := range all {
		if m.Source != source {
			continue
		}
		if m.Name == name {
			return Plan{}, nil
		}
		next = max(next, m.Version+1)
	}
	if next > 999999 {
		return nil, fmt.Errorf("迁移序号已用尽")
	}
	p := Plan{}
	for _, dir := range []string{"up", "down"} {
		path := fmt.Sprintf("%s/%s/%06d_%s.%s.sql", migrationRoot, source, next, name, dir)
		if err = p.create(path, []byte("-- "+source+" / "+name+" / "+dir+"\n")); err != nil {
			return nil, err
		}
	}
	return p, nil
}
