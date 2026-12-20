package migrations

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/pressly/goose/v3"
)

func TestMigrationsRoundTrip(t *testing.T) {
	connectionString := os.Getenv("TEST_DATABASE_URL")
	if connectionString == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL migration integration tests")
	}

	schema := fmt.Sprintf("migration_test_%d", time.Now().UnixNano())
	database, err := sql.Open("postgres", connectionString)
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)

	if _, err := database.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	t.Cleanup(func() {
		if _, err := database.Exec("DROP SCHEMA IF EXISTS " + schema + " CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
		if err := database.Close(); err != nil {
			t.Errorf("close test database: %v", err)
		}
	})
	if _, err := database.Exec("SET search_path TO " + schema); err != nil {
		t.Fatalf("select test schema: %v", err)
	}

	if err := setup(); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpTo(database, "sql", 2); err != nil {
		t.Fatalf("apply pre-0.3 migrations: %v", err)
	}
	var userID int64
	if err := database.QueryRow(`INSERT INTO users (full_name) VALUES ('Migration user') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("create migration fixture user: %v", err)
	}
	fixtureTx, err := database.Begin()
	if err != nil {
		t.Fatalf("begin 0.2 proposal fixtures: %v", err)
	}
	var acceptedID, rejectedID int64
	if err := fixtureTx.QueryRow(`
		INSERT INTO curriculum_proposals (title, rationale, status, created_at)
		VALUES ('Accepted proposal', 'Existing accepted work', 'draft', '2026-08-01T10:00:00Z')
		RETURNING id
	`).Scan(&acceptedID); err != nil {
		_ = fixtureTx.Rollback()
		t.Fatalf("create accepted 0.2 proposal: %v", err)
	}
	if err := fixtureTx.QueryRow(`
		INSERT INTO curriculum_proposals (title, rationale, status, created_at)
		VALUES ('Rejected proposal', 'Existing rejected work', 'draft', '2026-08-03T12:00:00Z')
		RETURNING id
	`).Scan(&rejectedID); err != nil {
		_ = fixtureTx.Rollback()
		t.Fatalf("create rejected 0.2 proposal: %v", err)
	}
	if _, err := fixtureTx.Exec(`
		INSERT INTO curriculum_proposal_authors (proposal_id, user_id)
		VALUES ($1, $3), ($2, $3)
	`, acceptedID, rejectedID, userID); err != nil {
		_ = fixtureTx.Rollback()
		t.Fatalf("create 0.2 proposal authors: %v", err)
	}
	var unitID int64
	if err := fixtureTx.QueryRow(`INSERT INTO curriculum_proposal_changes (proposal_id, kind) VALUES ($1, 'create_unit') RETURNING id`, acceptedID).Scan(&unitID); err != nil {
		t.Fatal(err)
	}
	if _, err := fixtureTx.Exec(`INSERT INTO curriculum_unit_creations (change_id, name, content) VALUES ($1, 'Migration unit', 'Existing content')`, unitID); err != nil {
		t.Fatal(err)
	}
	if _, err := fixtureTx.Exec(`
		UPDATE curriculum_proposals
		SET status = 'accepted', accepted_at = '2026-08-02T11:00:00Z'
		WHERE id = $1
	`, acceptedID); err != nil {
		_ = fixtureTx.Rollback()
		t.Fatalf("accept 0.2 proposal: %v", err)
	}
	if _, err := fixtureTx.Exec(`UPDATE curriculum_projection_state SET proposal_id = $1 WHERE singleton = TRUE`, acceptedID); err != nil {
		_ = fixtureTx.Rollback()
		t.Fatalf("project accepted 0.2 proposal: %v", err)
	}
	if _, err := fixtureTx.Exec(`UPDATE curriculum_proposals SET status = 'rejected' WHERE id = $1`, rejectedID); err != nil {
		_ = fixtureTx.Rollback()
		t.Fatalf("reject 0.2 proposal: %v", err)
	}
	if err := fixtureTx.Commit(); err != nil {
		t.Fatalf("commit 0.2 proposal fixtures: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO unit_completions (user_id, unit_id, curriculum_proposal_id) VALUES ($1, $2, $3)`, userID, unitID, acceptedID); err != nil {
		t.Fatal(err)
	}
	var existingPathID int64
	if err := database.QueryRow(`INSERT INTO learning_paths (user_id, name) VALUES ($1, 'Existing path') RETURNING id`, userID).Scan(&existingPathID); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpTo(database, "sql", 9); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec("INSERT INTO units(id,name,content) VALUES ($1,'Migration unit','Existing content') ON CONFLICT DO NOTHING", unitID); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec("INSERT INTO learning_path_units(path_id,unit_id) VALUES ($1,$2)", existingPathID, unitID); err != nil {
		t.Fatal(err)
	}
	if err := goose.Up(database, "sql"); err != nil {
		t.Fatalf("upgrade populated 0.5.3 schema: %v", err)
	}
	var manual float64
	if err := database.QueryRow("SELECT weight FROM learning_targets WHERE path_id=$1 AND unit_id=$2", existingPathID, unitID).Scan(&manual); err != nil || manual != 1 {
		t.Fatalf("legacy target weight: %v, %v", manual, err)
	}
	if _, err := database.Exec("UPDATE learning_path_units SET weight=0.1 WHERE path_id=$1", existingPathID); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO unit_embeddings SELECT id,md5(jsonb_build_array(name,content)::text),'space','[1,0]'::public.vector FROM units WHERE id=$1`, unitID); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO learning_path_goals(path_id,description,threshold,gain,space,embedding)
 VALUES ($1,'Existing goal',0.5,0.7,'space','[1,0]'),($1,'Different dimensions',0,1,'space','[1,0,0]')`, existingPathID); err != nil {
		t.Fatal(err)
	}
	var weight float64
	if err := database.QueryRow("SELECT weight FROM learning_targets WHERE path_id=$1 AND unit_id=$2", existingPathID, unitID).Scan(&weight); err != nil || weight != 0.7 {
		t.Fatalf("resolved target weight: %v, %v", weight, err)
	}
	var revision int64
	var shareToken sql.NullString
	if err := database.QueryRow(`SELECT revision, share_token FROM learning_paths WHERE id = $1`, existingPathID).Scan(&revision, &shareToken); err != nil || revision != 1 || shareToken.Valid {
		t.Fatalf("existing path should remain private at revision 1: revision %d, has a token %t, error %v", revision, shareToken.Valid, err)
	}
	var firstProposalID int64
	if err := database.QueryRow(`SELECT first_curriculum_proposal_id FROM unit_completions WHERE user_id = $1 AND unit_id = $2`, userID, unitID).Scan(&firstProposalID); err != nil || firstProposalID != acceptedID {
		t.Fatalf("backfilled evidence = %d, want %d, err = %v", firstProposalID, acceptedID, err)
	}
	for _, test := range []struct {
		id     int64
		status string
	}{
		{id: acceptedID, status: "accepted"},
		{id: rejectedID, status: "rejected"},
	} {
		var timestampsMatch bool
		if err := database.QueryRow(`
			SELECT submitted_at = COALESCE(accepted_at, created_at)
			   AND decided_at = COALESCE(accepted_at, created_at)
			FROM curriculum_proposals
			WHERE id = $1 AND status = $2
		`, test.id, test.status).Scan(&timestampsMatch); err != nil {
			t.Fatalf("read upgraded %s proposal: %v", test.status, err)
		}
		if !timestampsMatch {
			t.Fatalf("%s proposal timestamps were not backfilled", test.status)
		}
	}
	clientID := "https://client.example/metadata.json"
	var connectionID int64
	if _, err := database.Exec(`
		INSERT INTO oauth_authorization_codes (
			code_hash, user_id, client_id, client_name, redirect_uri, resource,
			scope, code_challenge, expires_at
		)
		VALUES (
			$1, $2, $3, 'Example client', 'https://client.example/callback',
			'https://curriculum.example/mcp', 'mcp', $4,
			clock_timestamp() + INTERVAL '5 minutes'
		)
	`, strings.Repeat("c", 64), userID, clientID, strings.Repeat("v", 43)); err != nil {
		t.Fatalf("create authorization-code fixture: %v", err)
	}
	if err := database.QueryRow(`
		INSERT INTO oauth_connections (user_id, client_id, client_name, resource)
		VALUES ($1, $2, 'Example client', 'https://curriculum.example/mcp')
		RETURNING id
	`, userID, clientID).Scan(&connectionID); err != nil {
		t.Fatalf("create connection fixture: %v", err)
	}
	if _, err := database.Exec(`
		INSERT INTO oauth_access_tokens (token_hash, connection_id, scope, expires_at)
		VALUES ($1, $2, 'mcp', clock_timestamp() + INTERVAL '1 hour')
	`, strings.Repeat("a", 64), connectionID); err != nil {
		t.Fatalf("create access-token fixture: %v", err)
	}
	if _, err := database.Exec(`
		INSERT INTO oauth_refresh_tokens (token_hash, connection_id, scope, expires_at)
		VALUES ($1, $2, 'mcp', clock_timestamp() + INTERVAL '1 day')
	`, strings.Repeat("b", 64), connectionID); err != nil {
		t.Fatalf("create refresh-token fixture: %v", err)
	}
	var linkedTokens int
	if err := database.QueryRow(`
		SELECT (SELECT count(*) FROM oauth_access_tokens WHERE connection_id = $1) +
		       (SELECT count(*) FROM oauth_refresh_tokens WHERE connection_id = $1)
	`, connectionID).Scan(&linkedTokens); err != nil {
		t.Fatalf("count linked tokens: %v", err)
	}
	if linkedTokens != 2 {
		t.Fatalf("linked tokens = %d", linkedTokens)
	}
	if err := goose.DownTo(database, "sql", 0); err != nil {
		t.Fatalf("roll back migrations: %v", err)
	}
	if err := goose.Up(database, "sql"); err != nil {
		t.Fatalf("reapply migrations: %v", err)
	}
}
