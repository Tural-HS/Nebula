package store_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/Tural-HS/Nebula/internal/database"
)

// Migration 00063 Down drops document_templates; DROP TABLE fires no row
// triggers, so the template blobs must be queued for purging first.
func TestDocumentTemplatesMigrationDownQueuesBlobs(t *testing.T) {
	f := newSearchFixture(t)
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	key := strings.Repeat("ab", 32)
	if _, err := f.owner.Exec(ctx, `INSERT INTO document_templates (id, workspace_id, project_id, name, file_name, storage_key, size_bytes, sha256)
		VALUES (gen_random_uuid(), $1, $2, 'Sınaq', 'sinaq.docx', $3, 10, '\x00')`, f.wsID, f.project, key); err != nil {
		t.Fatal(err)
	}
	version := func() int {
		var v int
		if err := f.owner.QueryRow(ctx, `SELECT max(version_id) FROM goose_db_version WHERE is_applied`).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	for version() >= 63 {
		if err := database.Migrate(ctx, f.owner, "down", logger); err != nil {
			t.Fatal(err)
		}
	}
	var queued int
	if err := f.owner.QueryRow(ctx, `SELECT count(*) FROM attachment_blob_purges WHERE storage_key = $1 AND kind = 'deleted'`, key).Scan(&queued); err != nil {
		t.Fatal(err)
	}
	if queued != 1 {
		t.Fatalf("template blob not queued for purge: %d", queued)
	}
	if err := database.Migrate(ctx, f.owner, "up", logger); err != nil {
		t.Fatal(err)
	}
}
