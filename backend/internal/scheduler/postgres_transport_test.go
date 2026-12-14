package scheduler

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDockerBulkQueryStagesAndRemovesSQL(t *testing.T) {
	root := t.TempDir()
	t.Setenv("QF_PSQL_CONTAINER", "fixture-db")
	t.Setenv("QF_TEST_TRANSPORT_DIR", root)
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	docker := `#!/bin/sh
set -eu
case "$1:$2:$3" in
    cp:*:fixture-db:/tmp/quantforge-sql-*.sql)
        cp "$2" "$QF_TEST_TRANSPORT_DIR/staged"
        printf '%s\n' "${3#fixture-db:}" > "$QF_TEST_TRANSPORT_DIR/remote"
        ;;
    exec:fixture-db:psql)
        for arg do remote=$arg; done
        test "$remote" = "$(cat "$QF_TEST_TRANSPORT_DIR/remote")"
        test -s "$QF_TEST_TRANSPORT_DIR/staged"
        printf '1000\n'
        ;;
    exec:fixture-db:rm)
        test "$5" = "$(cat "$QF_TEST_TRANSPORT_DIR/remote")"
        rm "$QF_TEST_TRANSPORT_DIR/staged"
        ;;
    *) exit 2 ;;
esac
`
	if err := os.WriteFile(filepath.Join(root, "docker"), []byte(docker), 0700); err != nil {
		t.Fatal(err)
	}
	query := "SELECT 1000 /*" + strings.Repeat("x", 128<<10) + "*/"
	out, err := NewPostgres().Query(context.Background(), query)
	if err != nil || string(out) != "1000" {
		t.Fatalf("bulk query: %q, %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(root, "staged")); !os.IsNotExist(err) {
		t.Fatalf("staged query was not removed: %v", err)
	}
}
